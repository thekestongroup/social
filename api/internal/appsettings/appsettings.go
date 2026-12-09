// Package appsettings: Keston Social's settings in Keston Admin (Apps →
// Keston Social → Settings). Social declares them to Keston ID itself
// (settings.json, sent with its client ID and secret), organisations set
// them in Keston Admin, and Keston ID works out each person's answers.
package appsettings

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

//go:embed settings.json
var declaration []byte

// The keys in settings.json.
const (
	EditMessages = "messages.edit"
	EditWindow   = "messages.editWindow"
	Outside      = "contact.outside"
	PublicPosts  = "posts.public"
	Emails       = "people.emails"
	Presence     = "people.presence"
	Receipts     = "messages.readReceipts"
	Limit        = "messages.limitReactions"
	ReactionSet  = "messages.reactionSet"
)

// Abilities: what one person can do, from their organisation's settings.
type Abilities struct {
	Edit bool
	// How long after sending a message it can be edited: "15m", "1h",
	// "24h" or "always".
	EditWindow string
	Outside    bool
	Public     bool
	// See colleagues' email addresses.
	Emails bool
	// Share when they're online and last seen (and so see others').
	Presence bool
	// Send read receipts in chats (and so see others').
	Receipts bool
	// React only with ReactionSet's emoji (organisations only).
	LimitReactions bool
	ReactionSet    string
}

// Defaults: what settings.json says, for anything an organisation hasn't set.
func Defaults() Abilities {
	var d struct {
		Policies []struct {
			Key     string `json:"key"`
			Default bool   `json:"default"`
			Choices []struct {
				Key     string `json:"key"`
				Default string `json:"default"`
			} `json:"choices"`
		} `json:"policies"`
	}
	if err := json.Unmarshal(declaration, &d); err != nil {
		panic("appsettings: settings.json: " + err.Error())
	}
	var a Abilities
	for _, p := range d.Policies {
		switch p.Key {
		case EditMessages:
			a.Edit = p.Default
			for _, c := range p.Choices {
				if c.Key == EditWindow {
					a.EditWindow = c.Default
				}
			}
		case Outside:
			a.Outside = p.Default
		case PublicPosts:
			a.Public = p.Default
		case Emails:
			a.Emails = p.Default
		case Presence:
			a.Presence = p.Default
		case Receipts:
			a.Receipts = p.Default
		case Limit:
			a.LimitReactions = p.Default
			for _, c := range p.Choices {
				if c.Key == ReactionSet {
					a.ReactionSet = c.Default
				}
			}
		}
	}
	return a
}

// Resolved: Keston ID's answers for someone (GET /v1/me/app-settings).
// Anything left out is the organisation not having set it.
type Resolved struct {
	Policies map[string]bool   `json:"policies"`
	Choices  map[string]string `json:"choices"`
}

// Apply: the defaults, with the organisation's answers over them.
func (r Resolved) Apply() Abilities {
	a := Defaults()
	if v, ok := r.Policies[EditMessages]; ok {
		a.Edit = v
	}
	if v, ok := r.Choices[EditWindow]; ok && WindowValid(v) {
		a.EditWindow = v
	}
	if v, ok := r.Policies[Outside]; ok {
		a.Outside = v
	}
	if v, ok := r.Policies[PublicPosts]; ok {
		a.Public = v
	}
	if v, ok := r.Policies[Emails]; ok {
		a.Emails = v
	}
	if v, ok := r.Policies[Presence]; ok {
		a.Presence = v
	}
	if v, ok := r.Policies[Receipts]; ok {
		a.Receipts = v
	}
	if v, ok := r.Policies[Limit]; ok {
		a.LimitReactions = v
	}
	if v, ok := r.Choices[ReactionSet]; ok && reactionSets[v] != nil {
		a.ReactionSet = v
	}
	return a
}

// WindowValid: one of the edit window's options.
func WindowValid(v string) bool {
	_, ok := windows[v]
	return ok
}

var windows = map[string]time.Duration{"15m": 15 * time.Minute, "1h": time.Hour, "24h": 24 * time.Hour, "always": 0}

// CanEditNow: a message sent at sent can still be edited.
func (a Abilities) CanEditNow(sent, now time.Time) bool {
	if !a.Edit {
		return false
	}
	d, ok := windows[a.EditWindow]
	return ok && (d == 0 || now.Sub(sent) <= d)
}

// The set lists of reactions (messages.reactionSet's options).
var reactionSets = map[string][]string{
	"everyday": {"👍", "❤️", "😂", "😮", "😢", "🙏"},
	"work":     {"👍", "✅", "👀", "🙏", "🎉", "❤️"},
	"approval": {"👍", "👎", "✅", "❌", "👀"},
}

// Reactions: the emoji they may react with, or nil for any.
func (a Abilities) Reactions() []string {
	if !a.LimitReactions {
		return nil
	}
	if s := reactionSets[a.ReactionSet]; s != nil {
		return s
	}
	return reactionSets["work"]
}

// MayReact: emoji is one they may react with.
func (a Abilities) MayReact(emoji string) bool {
	set := a.Reactions()
	if set == nil {
		return true
	}
	for _, e := range set {
		if e == emoji {
			return true
		}
	}
	return false
}

// EditWindowSeconds: for the web app; 0 is any time.
func (a Abilities) EditWindowSeconds() int { return int(windows[a.EditWindow] / time.Second) }

// Declare sends settings.json to Keston ID with Social's client ID and
// secret, retrying until it's taken (Keston ID may be starting too), or ctx
// ends. A rejected declaration is logged, not retried.
func Declare(ctx context.Context, client *http.Client, idURL, clientID, secret string) {
	wait := 5 * time.Second
	for {
		err := declare(ctx, client, idURL, clientID, secret)
		var rejected rejectedError
		switch {
		case err == nil:
			slog.Info("app settings declared to Keston ID")
			return
		case errors.As(err, &rejected):
			slog.Error("Keston ID rejected the app settings", "error", err)
			return
		}
		slog.Warn("declare app settings: will retry", "error", err, "in", wait)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(wait*2, 5*time.Minute)
	}
}

type rejectedError struct{ msg string }

func (e rejectedError) Error() string { return e.msg }

func declare(ctx context.Context, client *http.Client, idURL, clientID, secret string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, idURL+"/v1/app/settings", bytes.NewReader(declaration))
	if err != nil {
		return err
	}
	req.SetBasicAuth(clientID, secret)
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 4<<10))
	switch {
	case res.StatusCode == http.StatusOK:
		return nil
	case res.StatusCode == http.StatusBadRequest || res.StatusCode == http.StatusUnauthorized:
		return rejectedError{fmt.Sprintf("%s: %s", res.Status, body)}
	default:
		return fmt.Errorf("%s: %s", res.Status, body)
	}
}
