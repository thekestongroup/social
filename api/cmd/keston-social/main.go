// Keston Social: the web app and its API (/api) in one container.
//
//	keston-social serve         run it (migrating the database first); it
//	                            processes videos too, unless KESTON_SOCIAL_WORKER=off
//	keston-social worker        only process videos (internal/worker); with
//	                            --until-empty it stops when none are left
//	                            (for a job started when there's work)
//	keston-social healthcheck   for Docker: exits 0 when it's running
package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/thekestongroup/id/kit/auth"
	"github.com/thekestongroup/social/api/internal/appsettings"
	"github.com/thekestongroup/social/api/internal/azjob"
	"github.com/thekestongroup/social/api/internal/config"
	"github.com/thekestongroup/social/api/internal/db"
	"github.com/thekestongroup/social/api/internal/golive"
	"github.com/thekestongroup/social/api/internal/httpapi"
	"github.com/thekestongroup/social/api/internal/live"
	"github.com/thekestongroup/social/api/internal/media"
	"github.com/thekestongroup/social/api/internal/push"
	"github.com/thekestongroup/social/api/internal/store"
	"github.com/thekestongroup/social/api/internal/web"
	"github.com/thekestongroup/social/api/internal/worker"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "serve":
		cfg, err := config.Load()
		if err != nil {
			fatal(err)
		}
		serve(cfg)
	case "worker":
		cfg, err := config.Load()
		if err != nil {
			fatal(err)
		}
		work(cfg, len(os.Args) > 2 && os.Args[2] == "--until-empty")
	case "healthcheck":
		healthcheck()
	default:
		fatal(errors.New("unknown command " + cmd + " (serve, worker, healthcheck)"))
	}
}

func serve(cfg *config.Config) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.OpenMax(ctx, cfg.DatabaseURL, cfg.DatabaseMaxConns)
	if err != nil {
		fatal(err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		fatal(err)
	}
	st := store.New(pool)
	key, err := st.Secret(ctx, "media-links")
	if err != nil {
		fatal(err)
	}
	files, err := media.Open(cfg.Media)
	if err != nil {
		fatal(err)
	}
	hub := live.New(pool)
	go hub.Run(ctx)
	// Notifications, with Social's VAPID keys.
	sender := push.New(st, cfg.VAPIDPublic, cfg.VAPIDPrivate, cfg.VAPIDSubject)
	if sender == nil {
		slog.Warn("KESTON_SOCIAL_VAPID_PUBLIC_KEY and KESTON_SOCIAL_VAPID_PRIVATE_KEY aren't set: no notifications")
	}
	working := make(chan struct{})
	if cfg.Worker != "off" {
		if wk, err := worker.New(st, files); err != nil {
			slog.Warn("videos won't be processed: ffmpeg isn't installed", "error", err)
			close(working)
		} else {
			wk.Live = golive.Notifier(st, hub, sender)
			go func() { wk.Run(ctx); close(working) }()
		}
	} else {
		close(working)
	}

	// Social's settings, for organisations to set in Keston Admin.
	if cfg.ClientSecret != "" {
		go appsettings.Declare(ctx, &http.Client{Timeout: 15 * time.Second}, cfg.IDInternalURL, cfg.ClientID, cfg.ClientSecret)
	} else {
		slog.Warn("KESTON_SOCIAL_CLIENT_SECRET isn't set: Keston Admin won't show Social's settings")
	}

	// A separate job processes videos: start it when one's uploaded.
	var processing func()
	if cfg.WorkerJob != "" {
		job, err := azjob.New(cfg.WorkerJob)
		if err != nil {
			fatal(err)
		}
		processing = job.Start
	}

	api := httpapi.New(httpapi.Options{
		Store: st, Hub: hub, Files: files, Signer: media.Signer{Key: key},
		Verifier: auth.NewVerifier(cfg.IDURL, cfg.ClientID, auth.NewRemoteKeys(cfg.IDInternalURL)),
		IDURL:    cfg.IDInternalURL, GiphyKey: cfg.GiphyKey, Processing: processing,
		Push: sender,
	}).Handler()
	app := web.Handler(cfg.WebDir, cfg.IDURL)

	mux := http.NewServeMux()
	mux.Handle("/healthz", statusCORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })))
	mux.Handle("/readyz", statusCORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := pool.Ping(r.Context()); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/media/") {
			api.ServeHTTP(w, r)
			return
		}
		app.ServeHTTP(w, r)
	})

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           accessLog(mux),
		ReadHeaderTimeout: 10 * time.Second,
		// No overall read or write timeouts: uploads can be big, and the
		// live events stream stays open.
		IdleTimeout: 120 * time.Second,
	}
	go func() {
		slog.Info("keston-social listening", "addr", cfg.Addr)
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			fatal(err)
		}
	}()
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdown)
	// Let the worker hand back a video it was part-way through.
	select {
	case <-working:
	case <-shutdown.Done():
	}
}

// work only processes videos, until stopped.
func work(cfg *config.Config, untilEmpty bool) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	pool, err := db.OpenMax(ctx, cfg.DatabaseURL, cfg.DatabaseMaxConns)
	if err != nil {
		fatal(err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		fatal(err)
	}
	files, err := media.Open(cfg.Media)
	if err != nil {
		fatal(err)
	}
	st := store.New(pool)
	wk, err := worker.New(st, files)
	if err != nil {
		fatal(err)
	}
	// Telling people their video's live: the bell (and their open apps, by
	// Postgres NOTIFY) and their devices, if this job has the VAPID keys.
	wk.Live = golive.Notifier(st, live.New(pool), push.New(st, cfg.VAPIDPublic, cfg.VAPIDPrivate, cfg.VAPIDSubject))
	if untilEmpty {
		wk.RunUntilEmpty(ctx)
		return
	}
	wk.Run(ctx)
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Flush: the live events stream needs it through the wrapper.
func (s *statusWriter) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			return
		}
		slog.Info("request", "method", r.Method, "path", r.URL.Path, "status", sw.status,
			"ms", time.Since(start).Milliseconds())
	})
}

func isStatusOrigin(origin string) bool {
	if origin == "https://status.keston.co" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "http" || u.Path != "" {
		return false
	}
	h := u.Hostname()
	return h == "localhost" || h == "127.0.0.1"
}

func statusCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if isStatusOrigin(origin) {
			h := w.Header()
			h.Add("Vary", "Origin")
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func healthcheck() {
	addr := os.Getenv("KESTON_SOCIAL_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	_, port, _ := net.SplitHostPort(addr)
	c := &http.Client{Timeout: 2 * time.Second}
	res, err := c.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil || res.StatusCode != http.StatusOK {
		os.Exit(1)
	}
}

func fatal(err error) {
	slog.Error("keston-social", "error", err)
	os.Exit(1)
}
