// Package web serves the Keston Social web app (the built files in a folder):
// index.html for the app's own routes, long caching for hashed files, and
// /config.json, which tells the app where Keston ID is.
package web

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Handler serves the app in dir. idURL is Keston ID's public address, for the
// app to sign in with ("" lets the app work it out from its own address).
func Handler(dir, idURL string) http.Handler {
	config, _ := json.Marshal(map[string]string{"idUrl": strings.TrimRight(idURL, "/"), "apiUrl": ""})
	page, _ := os.ReadFile(filepath.Join(dir, "index.html"))
	policy := csp(idURL, styleHashes(page))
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
			h.Set("Cache-Control", "no-cache")
			if serveFile(w, r, filepath.Join(dir, filepath.FromSlash(p))) {
				return
			}
			http.NotFound(w, r)
			return
		case strings.HasPrefix(p, "/assets/"):
			// Hashed file names: safe to cache for a year. One from an older
			// version is gone: say so (404), rather than sending index.html,
			// so the app can tell and reload (lib/staleBuild.ts).
			if serveFile(w, r, filepath.Join(dir, filepath.FromSlash(p))) {
				h.Set("Cache-Control", "public, max-age=31536000, immutable")
				return
			}
			http.NotFound(w, r)
			return
		}
		if p != "/" && p != "/index.html" && serveFile(w, r, filepath.Join(dir, filepath.FromSlash(p))) {
			return
		}
		// The app's own routes.
		h.Set("Cache-Control", "no-cache")
		serveFile(w, r, filepath.Join(dir, "index.html"))
	}))
}

// csp is the policy for the app's pages: scripts, styles and fonts only from
// this origin, no plugins, no inline script. The only inline styles allowed
// are index.html's own <style> blocks, by their hashes (the start screen,
// which must draw before any other file has loaded). The app also talks to Keston ID
// (sign-in, and people's pictures), so its address is allowed for requests and
// images. Unknown (the app then works it out itself): any https address.
// Violations are POSTed to /csp-report and logged.
func csp(idURL string, styles []string) string {
	id := "https:"
	if u, err := url.Parse(idURL); err == nil && u.Scheme != "" && u.Host != "" {
		id = u.Scheme + "://" + u.Host
	}
	// Images from any https address: GIFs (Giphy), and the app launcher's
	// logos (an organisation's own apps can have theirs anywhere), as Keston
	// ID's pages allow. Pictures, voice messages and videos come from /media.
	style := "'self'"
	for _, h := range styles {
		style += " '" + h + "'"
	}
	return "default-src 'none'; script-src 'self'; style-src " + style + "; img-src 'self' data: blob: https:; media-src 'self' blob:; " +
		"font-src 'self' data:; connect-src 'self' " + id + " https://api.giphy.com; manifest-src 'self'; worker-src 'self'; form-action 'self'; " +
		"base-uri 'none'; object-src 'none'; frame-ancestors 'none'; report-uri /csp-report"
}

var styleBlock = regexp.MustCompile(`(?s)<style>(.*?)</style>`)

// styleHashes are the CSP hashes ("sha256-…") of a page's <style> blocks.
func styleHashes(page []byte) []string {
	var out []string
	for _, m := range styleBlock.FindAllSubmatch(page, -1) {
		sum := sha256.Sum256(m[1])
		out = append(out, "sha256-"+base64.StdEncoding.EncodeToString(sum[:]))
	}
	return out
}

// serveFile sends a file, or says false (nothing sent) when it isn't one.
func serveFile(w http.ResponseWriter, r *http.Request, name string) bool {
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
	http.ServeContent(w, r, name, st.ModTime(), f)
	return true
}

type gzipWriter struct {
	http.ResponseWriter
	gz *gzip.Writer
}

func (g gzipWriter) Write(b []byte) (int, error) { return g.gz.Write(b) }

// The compressed length isn't the file's.
func (g gzipWriter) WriteHeader(code int) {
	g.Header().Del("Content-Length")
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
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
		gz := gzip.NewWriter(io.Discard)
		gz.Reset(w)
		defer gz.Close()
		next.ServeHTTP(gzipWriter{ResponseWriter: w, gz: gz}, r)
	})
}

func compressible(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case "", ".html", ".js", ".css", ".json", ".svg", ".txt", ".map":
		return true
	}
	return false
}
