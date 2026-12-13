package server

import (
	"crypto/sha256"
	"encoding/hex"
	"html/template"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/mertgundoganx/gload/v2/internal/auth"
	"github.com/mertgundoganx/gload/v2/internal/logger"
)

// staticHandler serves the embedded assets with strong ETags. Embedded files
// have no modification time, so without ETags browsers would re-download the
// ~400 KB app.js on every page load; with them, a reload is a 304.
type staticHandler struct {
	fsys  fs.FS
	etags map[string]string
}

func newStaticHandler(fsys fs.FS) (*staticHandler, error) {
	h := &staticHandler{fsys: fsys, etags: map[string]string{}}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		h.etags[p] = `"` + hex.EncodeToString(sum[:8]) + `"`
		return nil
	})
	return h, err
}

func (h *staticHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	etag, ok := h.etags[name]
	// Only known files are served: no directory listings, no dotfiles.
	if !ok || strings.HasPrefix(path.Base(name), ".") {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(h.fsys, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if ct := mime.TypeByExtension(path.Ext(name)); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	// Revalidate on every load (assets are not fingerprinted), but cheaply.
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", etag)
	http.ServeContent(w, r, name, time.Time{}, strings.NewReader(string(data)))
}

var loginPage = template.Must(template.New("login").Parse(`<!DOCTYPE html>
<html lang="en" class="h-full">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>gload | Sign in</title>
<link rel="stylesheet" href="/static/fonts/fonts.css">
<link rel="stylesheet" href="/static/css/tailwind.css">
<link rel="stylesheet" href="/static/css/app.css">
</head>
<body class="h-full font-sans antialiased" style="background:var(--bg);color:var(--text);">
<main class="min-h-full flex items-center justify-center p-6">
  <form method="POST" action="/login" class="card p-8 w-full" style="max-width:380px;">
    <h1 class="text-2xl font-extrabold tracking-tight text-gradient mb-1">gload</h1>
    <p class="text-sm mb-6" style="color:var(--text-muted);">This server requires an access token (GLOAD_TOKEN).</p>
    {{if .Failed}}<p class="text-sm mb-4" style="color:#ef4444;" role="alert">Invalid token.</p>{{end}}
    <label for="token" class="block text-xs font-medium mb-1.5" style="color:var(--text-muted);">Access token</label>
    <input id="token" name="token" type="password" autocomplete="current-password" required autofocus class="input-dark w-full mb-5">
    <button type="submit" class="btn btn-primary w-full">Sign in</button>
  </form>
</main>
</body>
</html>`))

// handleLogin shows the token form and, on POST, exchanges a valid token for
// the session cookie. Without authentication configured it just goes home.
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.guard.Enabled() {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	switch r.Method {
	case http.MethodGet:
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = loginPage.Execute(w, struct{ Failed bool }{r.URL.Query().Get("failed") == "1"})
	case http.MethodPost:
		if !s.guard.CheckToken(r.PostFormValue("token")) {
			// Slow down online guessing; tokens are long, this just makes
			// brute force pointless rather than merely impractical.
			time.Sleep(750 * time.Millisecond)
			logger.Warn("failed login", logger.Fields("remote", r.RemoteAddr))
			http.Redirect(w, r, "/login?failed=1", http.StatusSeeOther)
			return
		}
		http.SetCookie(w, s.guard.SessionCookie(r))
		http.Redirect(w, r, "/", http.StatusSeeOther)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleLogout clears the session cookie.
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	http.SetCookie(w, auth.ClearCookie(r))
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
