// Package golive tells people their video or Short is live: once the
// worker's processed it, on the bell and on their devices. Until then, only
// they can see it (store's visible).
package golive

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	"github.com/thekestongroup/social/api/internal/live"
	"github.com/thekestongroup/social/api/internal/push"
	"github.com/thekestongroup/social/api/internal/store"
)

// Notifier: for the worker's Live. hub and sender can be nil (no live
// events, or no push set up here): the bell still gets it.
func Notifier(st *store.Store, hub *live.Hub, sender *push.Sender) func(ctx context.Context, mediaID string) {
	return func(ctx context.Context, mediaID string) {
		posts, err := st.PostsUsingMedia(ctx, mediaID)
		if err != nil {
			slog.Warn("golive: posts", "error", err)
			return
		}
		for _, p := range posts {
			n := Notification(p)
			data, _ := json.Marshal(n)
			if err := st.AddNotifications(ctx, store.NewNotification{UserIDs: []string{p.AuthorID}, Kind: "live", Tag: n.Tag,
				ActorID: p.AuthorID, Data: data}); err != nil {
				slog.Warn("golive: notification", "error", err)
				continue
			}
			if hub != nil {
				hub.Publish(ctx, live.Event{To: []string{p.AuthorID}, Type: "notification"})
			}
			sender.SendNow([]string{p.AuthorID}, n)
		}
	}
}

// Notification: "Your video is live" (or Short), with its title (or the
// start of its description). English for devices without the app's words.
func Notification(p store.LivePost) push.Notification {
	text := strings.TrimSpace(p.Title)
	if text == "" {
		text = strings.Join(strings.Fields(p.Body), " ")
		if r := []rune(text); len(r) > 140 {
			text = string(r[:139]) + "…"
		}
	}
	title := "Your video is live"
	if p.Kind == "short" {
		title = "Your Short is live"
	}
	body := text
	if body == "" {
		body = "Tap to watch it."
	}
	return push.Notification{Kind: "live", Attachment: p.Kind, Text: text, Title: title, Body: body,
		URL: "/posts/" + p.ID, Tag: "post-" + p.ID}
}
