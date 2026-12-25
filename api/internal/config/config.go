// Package config reads Keston Social's settings from environment variables.
package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	// Where to listen.
	Addr string
	// Keston ID's public address: tokens' issuer, and where the web app signs in.
	IDURL string
	// How this server reaches Keston ID (its keys, and people's profiles).
	// Blank: IDURL.
	IDInternalURL string
	// Postgres.
	DatabaseURL string
	// How many database connections one copy may open (serve keeps one of them
	// for live updates).
	DatabaseMaxConns int
	// Where uploads go: "azure://<account>/<container>", or a folder.
	Media string
	// Social's client ID and secret in Keston ID (like a Discord app's). The
	// web app signs in without the secret; this server uses it to send
	// Keston ID its settings (internal/appsettings). No secret: not sent.
	ClientID     string
	ClientSecret string
	// Giphy's API key. Blank: no GIFs.
	GiphyKey string
	// The built web app.
	WebDir string
	// Whether "serve" also processes uploaded videos (internal/worker):
	// "on" (the default, when ffmpeg is installed) or "off" (when a separate
	// "keston-social worker" does it).
	Worker string
	// The Azure Container Apps job that processes videos (its resource ID),
	// started when a video's uploaded. Blank: none (serve does it, or a
	// separate "keston-social worker").
	WorkerJob string
	// Notifications (Web Push): Social's VAPID keys (base64url, as
	// "web-push generate-vapid-keys" makes them), and who they're from (an
	// https: or mailto: address). No keys: no notifications.
	VAPIDPublic  string
	VAPIDPrivate string
	VAPIDSubject string
}

func Load() (*Config, error) {
	c := &Config{
		Addr:          env("KESTON_SOCIAL_ADDR", ":8080"),
		IDURL:         strings.TrimRight(os.Getenv("KESTON_ID_URL"), "/"),
		IDInternalURL: strings.TrimRight(os.Getenv("KESTON_ID_INTERNAL_URL"), "/"),
		DatabaseURL:   os.Getenv("KESTON_SOCIAL_DATABASE_URL"),
		Media:         env("KESTON_SOCIAL_MEDIA", "media"),
		ClientID:      env("KESTON_SOCIAL_CLIENT_ID", "social"),
		ClientSecret:  os.Getenv("KESTON_SOCIAL_CLIENT_SECRET"),
		GiphyKey:      os.Getenv("KESTON_SOCIAL_GIPHY_KEY"),
		WebDir:        env("KESTON_SOCIAL_WEB_DIR", "/srv"),
		Worker:        env("KESTON_SOCIAL_WORKER", "on"),
		WorkerJob:     os.Getenv("KESTON_SOCIAL_WORKER_JOB"),
		VAPIDPublic:   os.Getenv("KESTON_SOCIAL_VAPID_PUBLIC_KEY"),
		VAPIDPrivate:  os.Getenv("KESTON_SOCIAL_VAPID_PRIVATE_KEY"),
		VAPIDSubject:  env("KESTON_SOCIAL_VAPID_SUBJECT", "https://social.keston.co"),
	}
	var err error
	if c.DatabaseMaxConns, err = maxConns("KESTON_SOCIAL_DATABASE_MAX_CONNS", 2); err != nil {
		return nil, err
	}
	if c.IDInternalURL == "" {
		c.IDInternalURL = c.IDURL
	}
	// The database can be given as another one on the same server: a URL
	// (e.g. Keston ID's) and KESTON_SOCIAL_DATABASE_NAME for this one's name.
	if name := os.Getenv("KESTON_SOCIAL_DATABASE_NAME"); name != "" && c.DatabaseURL != "" {
		u, err := url.Parse(c.DatabaseURL)
		if err != nil {
			return nil, fmt.Errorf("KESTON_SOCIAL_DATABASE_URL: %w", err)
		}
		u.Path = "/" + name
		c.DatabaseURL = u.String()
	}
	switch {
	case c.IDURL == "":
		return nil, fmt.Errorf("KESTON_ID_URL is required")
	case c.DatabaseURL == "":
		return nil, fmt.Errorf("KESTON_SOCIAL_DATABASE_URL is required")
	}
	return c, nil
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// maxConns reads how many database connections one copy may open. Blank: 10.
func maxConns(name string, least int) (int, error) {
	v := os.Getenv(name)
	if v == "" {
		return 10, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < least || n > 100 {
		return 0, fmt.Errorf("%s must be a whole number from %d to 100", name, least)
	}
	return n, nil
}
