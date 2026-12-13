package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mertgundoganx/gload/v2/internal/storage"
	"github.com/mertgundoganx/gload/v2/pkg/config"
)

const testToken = "test-token-0123456789abcdef"

func newSecuredServer(t *testing.T, token string) *httptest.Server {
	t.Helper()
	store, err := storage.New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	srv := New(store)
	srv.SetToken(token)
	httpSrv, err := srv.CreateHTTPServer("127.0.0.1", 0)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(httpSrv.Handler)
	t.Cleanup(ts.Close)
	return ts
}

func noRedirectClient() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func TestTokenRequiredForAPI(t *testing.T) {
	ts := newSecuredServer(t, testToken)

	resp, _ := http.Get(ts.URL + "/api/services")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("no token: %d, want 401", resp.StatusCode)
	}

	req, _ := http.NewRequest("GET", ts.URL+"/api/services", nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	resp, _ = http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("bearer token: %d, want 200", resp.StatusCode)
	}

	// The UI page redirects to the login form.
	resp, _ = noRedirectClient().Get(ts.URL + "/")
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Errorf("/ without session: %d -> %q, want 303 -> /login", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestLoginIssuesSessionCookie(t *testing.T) {
	ts := newSecuredServer(t, testToken)
	c := noRedirectClient()

	resp, _ := c.PostForm(ts.URL+"/login", url.Values{"token": {"wrong"}})
	resp.Body.Close()
	if loc := resp.Header.Get("Location"); loc != "/login?failed=1" {
		t.Errorf("bad token redirected to %q", loc)
	}

	resp, _ = c.PostForm(ts.URL+"/login", url.Values{"token": {testToken}})
	resp.Body.Close()
	var session *http.Cookie
	for _, ck := range resp.Cookies() {
		if ck.Name == "gload_session" {
			session = ck
		}
	}
	if session == nil || !session.HttpOnly || session.SameSite != http.SameSiteStrictMode {
		t.Fatalf("session cookie = %+v, want HttpOnly SameSite=Strict", session)
	}
	if strings.Contains(session.Value, testToken) {
		t.Error("the raw token is stored in the cookie")
	}

	req, _ := http.NewRequest("GET", ts.URL+"/api/services", nil)
	req.AddCookie(session)
	resp, _ = http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("with session cookie: %d, want 200", resp.StatusCode)
	}
}

func TestHealthHidesInternalsWithoutAuth(t *testing.T) {
	ts := newSecuredServer(t, testToken)
	resp, _ := http.Get(ts.URL + "/health")
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("health: %d", resp.StatusCode)
	}
	for _, leak := range []string{"db_path", "memory", "goroutines"} {
		if strings.Contains(string(body), leak) {
			t.Errorf("unauthenticated /health exposes %q: %s", leak, body)
		}
	}
}

func TestCrossSiteWritesRejected(t *testing.T) {
	ts := newSecuredServer(t, "") // loopback mode: no token, so CSRF is the only guard

	// A form-style cross-site POST (what a malicious page can send).
	req, _ := http.NewRequest("POST", ts.URL+"/api/services", strings.NewReader(`{"name":"x","url":"http://a","concurrency":1,"duration":"1s","timeout":"1s"}`))
	req.Header.Set("Content-Type", "text/plain")
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	resp, _ := http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("cross-site POST: %d, want 403", resp.StatusCode)
	}

	// Same-origin requests from the UI still work.
	req, _ = http.NewRequest("POST", ts.URL+"/api/services", strings.NewReader(`{"name":"x","url":"http://a","method":"GET","concurrency":1,"duration":"1s","timeout":"1s"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	resp, _ = http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Errorf("same-origin POST: %d, want 2xx", resp.StatusCode)
	}
}

func TestForeignHostRejectedWithoutToken(t *testing.T) {
	ts := newSecuredServer(t, "")
	req, _ := http.NewRequest("GET", ts.URL+"/api/services/export", nil)
	req.Host = "attacker.example" // DNS rebinding: attacker's name, our IP
	resp, _ := http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusMisdirectedRequest {
		t.Errorf("foreign Host: %d, want 421", resp.StatusCode)
	}
}

func TestSecurityHeadersAndStaticCaching(t *testing.T) {
	ts := newSecuredServer(t, "")
	resp, _ := http.Get(ts.URL + "/static/js/app.js")
	resp.Body.Close()
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") {
		t.Errorf("CSP = %q", csp)
	}
	etag := resp.Header.Get("ETag")
	if etag == "" {
		t.Fatal("static asset has no ETag")
	}
	req, _ := http.NewRequest("GET", ts.URL+"/static/js/app.js", nil)
	req.Header.Set("If-None-Match", etag)
	req.Header.Set("Accept-Encoding", "gzip")
	resp, _ = http.DefaultTransport.RoundTrip(req)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotModified || len(body) != 0 {
		t.Errorf("revalidation: %d with %d body bytes, want 304 and empty", resp.StatusCode, len(body))
	}

	// No directory listings.
	resp, _ = http.Get(ts.URL + "/static/js/")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("directory listing: %d, want 404", resp.StatusCode)
	}
}

func TestServiceMethodValidated(t *testing.T) {
	ts := newSecuredServer(t, "")
	req, _ := http.NewRequest("POST", ts.URL+"/api/services", strings.NewReader(
		`{"name":"x","url":"http://a","method":"<img src=x onerror=alert(1)>","concurrency":1,"duration":"1s","timeout":"1s"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, _ := http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("markup in method: %d, want 400", resp.StatusCode)
	}
}

func TestRunOnDeletedServiceIsNotFound(t *testing.T) {
	store, err := storage.New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	srv := New(store)
	srv.mu.Lock()
	err = srv.canStartLocked(424242)
	srv.mu.Unlock()
	if err != errServiceGone {
		t.Errorf("canStartLocked(missing) = %v, want errServiceGone", err)
	}
}

func TestSplitConfigAcrossWorkers(t *testing.T) {
	cfg := config.Config{Concurrency: 10, RPS: 7, ArrivalRate: 0, Duration: time.Second, Timeout: time.Second, URL: "http://x"}
	n := usableWorkers(&cfg, 3)
	if n != 3 {
		t.Fatalf("usableWorkers = %d, want 3", n)
	}
	var conc, rps int
	for i := range n {
		p := splitConfig(cfg, i, n)
		if p.RPS < 1 {
			t.Errorf("worker %d got RPS %d: 0 would mean unlimited", i, p.RPS)
		}
		conc += p.Concurrency
		rps += p.RPS
	}
	if conc != 10 || rps != 7 {
		t.Errorf("shares add up to concurrency=%d rps=%d, want 10 and 7", conc, rps)
	}

	// A limit smaller than the worker count caps the workers used.
	small := config.Config{Concurrency: 50, RPS: 2}
	if got := usableWorkers(&small, 5); got != 2 {
		t.Errorf("usableWorkers with RPS 2 = %d, want 2", got)
	}
	unlimited := config.Config{Concurrency: 50}
	if got := usableWorkers(&unlimited, 5); got != 5 {
		t.Errorf("usableWorkers unlimited = %d, want 5", got)
	}

	// Stages are split too, and the original slice is not modified.
	staged := config.Config{Stages: []config.Stage{{Duration: time.Second, Target: 9, RPS: 3}}}
	sum := 0
	for i := range 3 {
		sum += splitConfig(staged, i, 3).Stages[0].Target
	}
	if sum != 9 || staged.Stages[0].Target != 9 {
		t.Errorf("stage targets sum to %d (orig %d), want 9", sum, staged.Stages[0].Target)
	}
}
