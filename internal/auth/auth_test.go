package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const tok = "0123456789abcdef-token"

func TestCheckBind(t *testing.T) {
	cases := []struct {
		bind, token string
		ok          bool
	}{
		{"127.0.0.1", "", true},
		{"localhost", "", true},
		{"::1", "", true},
		{"[::1]", "", true},
		{"0.0.0.0", "", false},
		{"", "", false}, // all interfaces
		{"192.168.1.10", "", false},
		{"0.0.0.0", tok, true},
		{"127.0.0.1", "short", false}, // a configured token must be long enough
	}
	for _, c := range cases {
		err := CheckBind(c.bind, c.token, "GLOAD_TOKEN")
		if (err == nil) != c.ok {
			t.Errorf("CheckBind(%q, %q) = %v, want ok=%v", c.bind, c.token, err, c.ok)
		}
	}
	if err := CheckBind("0.0.0.0", "", "GLOAD_WORKER_TOKEN"); err == nil || !strings.Contains(err.Error(), "GLOAD_WORKER_TOKEN") {
		t.Errorf("error should name the variable to set: %v", err)
	}
}

func TestAuthorized(t *testing.T) {
	g := New(tok, nil)
	req := func(mod func(*http.Request)) *http.Request {
		r := httptest.NewRequest("GET", "/api/services", nil)
		mod(r)
		return r
	}
	if g.Authorized(req(func(*http.Request) {})) {
		t.Error("no credentials accepted")
	}
	if !g.Authorized(req(func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+tok) })) {
		t.Error("valid bearer rejected")
	}
	if !g.Authorized(req(func(r *http.Request) { r.Header.Set("Authorization", "bearer "+tok) })) {
		t.Error("scheme should be case-insensitive")
	}
	if g.Authorized(req(func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+tok+"x") })) {
		t.Error("wrong bearer accepted")
	}
	// The raw token is not a valid session cookie; only the derived value is.
	if g.Authorized(req(func(r *http.Request) { r.AddCookie(&http.Cookie{Name: CookieName, Value: tok}) })) {
		t.Error("raw token accepted as session cookie")
	}
	ck := g.SessionCookie(httptest.NewRequest("POST", "/login", nil))
	if !g.Authorized(req(func(r *http.Request) { r.AddCookie(ck) })) {
		t.Error("issued session cookie rejected")
	}
	if !ck.HttpOnly || ck.SameSite != http.SameSiteStrictMode || ck.Secure {
		t.Errorf("cookie flags: %+v", ck)
	}
	// A cookie from another token is useless.
	other := New(tok+"-other", nil).SessionCookie(httptest.NewRequest("POST", "/login", nil))
	if g.Authorized(req(func(r *http.Request) { r.AddCookie(other) })) {
		t.Error("session from a different token accepted")
	}

	if !New("", nil).Authorized(req(func(*http.Request) {})) {
		t.Error("token-less guard should authorize everything")
	}
	if g.CheckToken("") || New("", nil).CheckToken("") {
		t.Error("empty candidate must never match")
	}
}

func TestHostAllowed(t *testing.T) {
	g := New("", []string{"Proxy.Internal"})
	for host, want := range map[string]bool{
		"localhost:8080":      true,
		"127.0.0.1:8080":      true,
		"[::1]:8080":          true,
		"app.localhost":       true,
		"proxy.internal:80":   true,
		"attacker.example":    false,
		"127.0.0.1.nip.io":    false,
		"localhost.evil.test": false,
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Host = host
		if got := g.HostAllowed(r); got != want {
			t.Errorf("HostAllowed(%q) = %v, want %v", host, got, want)
		}
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.Host = "gload.example.com"
	if !New(tok, nil).HostAllowed(r) {
		t.Error("with a token any Host is accepted")
	}
}

func TestMiddleware(t *testing.T) {
	g := New(tok, nil)
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	h := g.Middleware(ok, func(p string) bool { return p == "/health" },
		func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusUnauthorized) })

	do := func(method, path string, mod func(*http.Request)) int {
		r := httptest.NewRequest(method, path, nil)
		if mod != nil {
			mod(r)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if c := do("GET", "/health", nil); c != 200 {
		t.Errorf("public path: %d", c)
	}
	if c := do("GET", "/api/x", nil); c != 401 {
		t.Errorf("protected path without token: %d", c)
	}
	bearer := func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+tok) }
	if c := do("POST", "/api/x", bearer); c != 200 {
		t.Errorf("POST with bearer (non-browser client): %d", c)
	}
	crossSite := func(r *http.Request) {
		bearer(r)
		r.Header.Set("Sec-Fetch-Site", "cross-site")
	}
	if c := do("POST", "/api/x", crossSite); c != http.StatusForbidden {
		t.Errorf("cross-site POST: %d, want 403", c)
	}
	if c := do("GET", "/api/x", crossSite); c != 200 {
		t.Errorf("cross-site GET is safe and allowed: %d", c)
	}
}

func TestWorkerTokenFallback(t *testing.T) {
	t.Setenv("GLOAD_TOKEN", "main-token-0123456789")
	t.Setenv("GLOAD_WORKER_TOKEN", "")
	if got := WorkerTokenFromEnv(); got != "main-token-0123456789" {
		t.Errorf("fallback: %q", got)
	}
	t.Setenv("GLOAD_WORKER_TOKEN", " worker-token-0123456789 ")
	if got := WorkerTokenFromEnv(); got != "worker-token-0123456789" {
		t.Errorf("worker token: %q", got)
	}
}
