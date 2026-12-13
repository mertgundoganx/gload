// Package auth guards gload's HTTP servers (the web UI and the distributed
// worker): the bind-address policy, optional token authentication, a Host
// allowlist against DNS rebinding, and cross-origin (CSRF) protection.
//
// The model:
//   - By default a server binds to loopback and needs no token. Browsers on the
//     same machine are still protected: state-changing cross-origin requests are
//     rejected, and only localhost Host headers are accepted, so a malicious
//     website can neither forge requests nor reach the API through DNS
//     rebinding.
//   - Binding to any other address requires a token (GLOAD_TOKEN). Clients send
//     it as "Authorization: Bearer <token>"; the web UI exchanges it once on
//     /login for an HttpOnly, SameSite=Strict session cookie.
package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

// CookieName is the session cookie set by the web UI login.
const CookieName = "gload_session"

// MinTokenLength is the shortest accepted token; short tokens are guessable.
const MinTokenLength = 16

// TokenFromEnv returns the configured access token (GLOAD_TOKEN).
func TokenFromEnv() string { return strings.TrimSpace(os.Getenv("GLOAD_TOKEN")) }

// IsLoopback reports whether a bind host only accepts local connections.
func IsLoopback(host string) bool {
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// CheckBind enforces the bind policy: a server reachable from other machines
// must have a token, and a configured token must be long enough.
func CheckBind(bind, token, envName string) error {
	if token != "" && len(token) < MinTokenLength {
		return fmt.Errorf("%s must be at least %d characters", envName, MinTokenLength)
	}
	if !IsLoopback(bind) && token == "" {
		return fmt.Errorf("refusing to listen on %s without authentication: set %s "+
			"(e.g. %s=$(openssl rand -hex 24)) or bind to 127.0.0.1", bind, envName, envName)
	}
	return nil
}

// Guard authenticates requests and validates their Host header.
type Guard struct {
	token   string
	session string
	// hosts lists accepted Host names when running without a token.
	hosts map[string]bool
}

// New returns a Guard for the given token ("" disables authentication).
// extraHosts are additional Host names accepted in token-less mode, on top of
// localhost, 127.0.0.1 and ::1 (see GLOAD_ALLOWED_HOSTS).
func New(token string, extraHosts []string) *Guard {
	g := &Guard{token: token, hosts: map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true}}
	if token != "" {
		g.session = sessionValue(token)
	}
	for _, h := range extraHosts {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
			g.hosts[h] = true
		}
	}
	return g
}

// AllowedHostsFromEnv parses GLOAD_ALLOWED_HOSTS (comma-separated host names).
func AllowedHostsFromEnv() []string {
	v := os.Getenv("GLOAD_ALLOWED_HOSTS")
	if v == "" {
		return nil
	}
	return strings.Split(v, ",")
}

// Enabled reports whether token authentication is on.
func (g *Guard) Enabled() bool { return g.token != "" }

// Authorized reports whether the request carries valid credentials. Without a
// token every request is authorized (loopback-only mode).
func (g *Guard) Authorized(r *http.Request) bool {
	if g.token == "" {
		return true
	}
	if h := r.Header.Get("Authorization"); len(h) > 7 && strings.EqualFold(h[:7], "Bearer ") {
		if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(h[7:])), []byte(g.token)) == 1 {
			return true
		}
	}
	if c, err := r.Cookie(CookieName); err == nil {
		return subtle.ConstantTimeCompare([]byte(c.Value), []byte(g.session)) == 1
	}
	return false
}

// CheckToken reports whether a candidate token (e.g. from the login form)
// matches, in constant time.
func (g *Guard) CheckToken(candidate string) bool {
	return g.token != "" && subtle.ConstantTimeCompare([]byte(candidate), []byte(g.token)) == 1
}

// SessionCookie returns the session cookie issued after a successful login.
func (g *Guard) SessionCookie(r *http.Request) *http.Cookie {
	return &http.Cookie{
		Name:     CookieName,
		Value:    g.session,
		Path:     "/",
		MaxAge:   int((30 * 24 * time.Hour).Seconds()),
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteStrictMode,
	}
}

// ClearCookie returns a cookie that removes the session.
func ClearCookie(r *http.Request) *http.Cookie {
	return &http.Cookie{Name: CookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
		Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode}
}

// HostAllowed reports whether the request's Host header is acceptable. With a
// token, any Host is fine: a DNS-rebinding page cannot present the credentials
// (the session cookie is scoped to the real host). Without one, only local
// names are accepted, which defeats DNS rebinding against a loopback server.
func (g *Guard) HostAllowed(r *http.Request) bool {
	if g.token != "" {
		return true
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.ToLower(strings.Trim(host, "[]"))
	return g.hosts[host] || strings.HasSuffix(host, ".localhost")
}

// Middleware applies, in order: the Host check, cross-origin protection for
// state-changing requests, and authentication. public reports paths that skip
// authentication (they still get the Host and cross-origin checks);
// unauthorized handles requests that fail authentication.
func (g *Guard) Middleware(next http.Handler, public func(path string) bool, unauthorized http.HandlerFunc) http.Handler {
	cop := http.NewCrossOriginProtection()
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !public(r.URL.Path) && !g.Authorized(r) {
			unauthorized(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
	protected := cop.Handler(inner)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !g.HostAllowed(r) {
			http.Error(w, "invalid Host header (set GLOAD_ALLOWED_HOSTS to allow it)", http.StatusMisdirectedRequest)
			return
		}
		protected.ServeHTTP(w, r)
	})
}

// sessionValue derives the cookie value from the token, so the raw token is
// never stored in the browser.
func sessionValue(token string) string {
	mac := hmac.New(sha256.New, []byte(token))
	mac.Write([]byte("gload-session-v1"))
	return hex.EncodeToString(mac.Sum(nil))
}

// SetBearer adds the token to an outgoing request (no-op for an empty token).
func SetBearer(req *http.Request, token string) {
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
}

// WorkerTokenFromEnv is the token the web UI presents to distributed workers:
// GLOAD_WORKER_TOKEN, falling back to the server's own GLOAD_TOKEN.
func WorkerTokenFromEnv() string {
	if t := strings.TrimSpace(os.Getenv("GLOAD_WORKER_TOKEN")); t != "" {
		return t
	}
	return TokenFromEnv()
}
