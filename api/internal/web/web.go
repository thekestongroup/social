// Package web serves the Keston Social web app (the built files in a folder):
// index.html for the app's own routes, long caching for hashed files, and
// /config.json, which tells the app where Keston ID is.
//
// Canonical shared implementation lives in github.com/thekestongroup/id/kit/web;
// kept standalone here so Docker builds need no external replace directive.
package web

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Handler serves the app in dir. idURL is Keston ID's public address, for the
// app to sign in with ("" lets the app work it out from its own address).
func Handler(dir, idURL string) http.Handler {
	config, _ := json.Marshal(map[string]string{"idUrl": strings.TrimRight(idURL, "/"), "apiUrl": ""})
	policy := csp(idURL)
	return gzipped(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/csp-report" {
			body, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<10))
			slog.Warn("csp violation", "report", string(body))
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", policy)

		p := path.Clean("/" + r.URL.Path)
		switch {
		case p == "/config.json":
			h.Set("Content-Type", "application/json")
			h.Set("Cache-Control", "no-store")
			_, _ = w.Write(config)
			return
		case p == "/sw.js" || p == "/manifest.webmanifest":
			// The installed app's worker and description: always checked,
			// so a new version is found (the worker keeps the app's files).
			if p == "/manifest.webmanifest" {
				h.Set("Content-Type", "application/manifest+json")
			}
			if serveFile(w, r, filepath.Join(dir, filepath.FromSlash(p)), "no-cache") {
				return
			}
			http.NotFound(w, r)
			return
		case strings.HasPrefix(p, "/assets/"):
			// Hashed file names: safe to cache for a year. One from an older
			// version is gone: say so (404), rather than sending index.html,
			// so the app can tell and reload (lib/staleBuild.ts).
			if serveFile(w, r, filepath.Join(dir, filepath.FromSlash(p)), "public, max-age=31536000, immutable") {
				return
			}
			http.NotFound(w, r)
			return
		}
		if p != "/" && p != "/index.html" && serveFile(w, r, filepath.Join(dir, filepath.FromSlash(p)), "") {
			return
		}
		// The app's own routes.
		serveFile(w, r, filepath.Join(dir, "index.html"), "no-cache")
	}))
}

// csp is the policy for the app's pages: scripts, styles and fonts only from
// this origin, no plugins, no inline script. The app also talks to Keston ID
// (sign-in, and people's pictures), so its address is allowed for requests and
// images. Unknown (the app then works it out itself): any https address.
// Violations are POSTed to /csp-report and logged.
func csp(idURL string) string {
	id := "https:"
	if u, err := url.Parse(idURL); err == nil && u.Scheme != "" && u.Host != "" {
		id = u.Scheme + "://" + u.Host
	}
	// Images from any https address: GIFs (Giphy), and the app launcher's
	// logos (an organisation's own apps can have theirs anywhere), as Keston
	// ID's pages allow. Pictures, voice messages and videos come from /media.
	return "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data: blob: https:; media-src 'self' blob:; " +
		"font-src 'self' data:; connect-src 'self' " + id + " https://api.giphy.com; manifest-src 'self'; worker-src 'self'; form-action 'self'; " +
		"base-uri 'none'; object-src 'none'; frame-ancestors 'none'; report-uri /csp-report"
}

// serveFile sends a file, or says false (nothing sent) when it isn't one.
func serveFile(w http.ResponseWriter, r *http.Request, name, cacheControl string) bool {
	f, err := os.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		return false
	}
	if ct := mime.TypeByExtension(filepath.Ext(name)); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	if cacheControl != "" {
		w.Header().Set("Cache-Control", cacheControl)
	}
	http.ServeContent(w, r, name, st.ModTime(), f)
	return true
}

type gzipWriter struct {
	http.ResponseWriter
	gz         *gzip.Writer
	wroteBody  bool
	skipGzip   bool
	headerSent bool
}

func (g *gzipWriter) Write(b []byte) (int, error) {
	if !g.headerSent {
		g.WriteHeader(http.StatusOK)
	}
	if g.skipGzip {
		return g.ResponseWriter.Write(b)
	}
	g.wroteBody = true
	return g.gz.Write(b)
}

// The compressed length isn't the file's.
func (g *gzipWriter) WriteHeader(code int) {
	if g.headerSent {
		return
	}
	g.headerSent = true
	if code == http.StatusNoContent || code == http.StatusNotModified || code < 200 {
		g.skipGzip = true
		g.ResponseWriter.WriteHeader(code)
		return
	}
	h := g.Header()
	h.Del("Content-Length")
	h.Set("Content-Encoding", "gzip")
	h.Add("Vary", "Accept-Encoding")
	g.ResponseWriter.WriteHeader(code)
}

// gzipped compresses text responses for browsers that accept it.
func gzipped(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") || r.Method == http.MethodHead ||
			!compressible(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		gz := gzip.NewWriter(w)
		gw := &gzipWriter{ResponseWriter: w, gz: gz}
		defer func() {
			if gw.wroteBody && !gw.skipGzip {
				_ = gz.Close()
			}
		}()
		next.ServeHTTP(gw, r)
	})
}

func compressible(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case "", ".html", ".js", ".css", ".json", ".svg", ".txt", ".map":
		return true
	}
	return false
}
