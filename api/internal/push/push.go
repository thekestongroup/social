// Package push sends notifications (Web Push) to people's devices: phones
// (including iPhones, for Keston Social on the home screen), computers and
// browsers. Signed with Social's VAPID keys, so the push services (Apple's,
// Google's, Mozilla's) know they're from it; encrypted, so only the device
// can read them.
package push

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"github.com/thekestongroup/social/api/internal/store"
)

// Notification: what the device shows. The service worker shows it in the
// device's language where it can (Kind and the fields), and Title and Body
// as they are otherwise.
type Notification struct {
	// message (in a chat) or mention.
	Kind string `json:"kind"`
	// Who it's from, and the chat's name (groups), the server and channel
	// (mentions in a channel), or nothing (mentions in a post).
	From  string `json:"from"`
	Where string `json:"where,omitempty"`
	// The message's text, or what was sent without any: picture, video,
	// voice or gif.
	Text       string `json:"text,omitempty"`
	Attachment string `json:"attachment,omitempty"`
	// English, for a device that doesn't have the app's words yet.
	Title string `json:"title"`
	Body  string `json:"body"`
	// Where tapping it goes, and its tag: a newer one with the same tag
	// replaces it (one per chat).
	URL string `json:"url"`
	Tag string `json:"tag"`
	// The sender's picture, shown on the notification where the device can
	// (Android and computers; iPhones always show the app's icon).
	Icon string `json:"icon,omitempty"`
	// Their unread messages in all chats, for the number on the app's icon
	// (each person's own).
	Badge int `json:"badge"`
}

type Sender struct {
	st      *store.Store
	public  string
	private string
	subject string
	client  *http.Client
}

// New: nil (nothing's sent) without keys.
func New(st *store.Store, public, private, subject string) *Sender {
	if public == "" || private == "" {
		return nil
	}
	return &Sender{st: st, public: public, private: private, subject: subject, client: &http.Client{Timeout: 15 * time.Second}}
}

// PublicKey: for the app to subscribe with ("" without keys).
func (s *Sender) PublicKey() string {
	if s == nil {
		return ""
	}
	return s.public
}

// Send n to userIDs' devices, unless they're using Keston Social right now.
// In the background: it doesn't hold up whoever sent the message.
func (s *Sender) Send(userIDs []string, n Notification) {
	if s == nil || len(userIDs) == 0 {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		subs, err := s.st.PushTargets(ctx, userIDs)
		if err != nil {
			slog.Warn("push targets", "error", err)
			return
		}
		unread, err := s.st.UnreadCounts(ctx, userIDs)
		if err != nil {
			slog.Warn("push unread counts", "error", err)
		}
		for _, sub := range subs {
			n.Badge = unread[sub.UserID]
			payload, _ := json.Marshal(n)
			if gone := s.deliver(ctx, sub, payload); gone {
				_ = s.st.DeletePush(ctx, sub.Endpoint, "")
			}
		}
	}()
}

// deliver: sends one, encrypted for the device and signed with the VAPID
// keys. gone: the device's subscription has ended (notifications turned
// off, or the app removed).
func (s *Sender) deliver(ctx context.Context, sub store.PushSubscription, payload []byte) (gone bool) {
	var n struct {
		Tag string `json:"tag"`
	}
	_ = json.Unmarshal(payload, &n)
	res, err := webpush.SendNotificationWithContext(ctx, payload, &webpush.Subscription{
		Endpoint: sub.Endpoint, Keys: webpush.Keys{P256dh: sub.P256dh, Auth: sub.Auth},
	}, &webpush.Options{
		HTTPClient: s.client, Subscriber: s.subject, VAPIDPublicKey: s.public, VAPIDPrivateKey: s.private,
		TTL: 24 * 60 * 60, Urgency: webpush.UrgencyHigh, Topic: topic(n.Tag),
	})
	if err != nil {
		slog.Warn("push", "error", err)
		return false
	}
	res.Body.Close()
	if res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone {
		return true
	}
	if res.StatusCode >= 400 {
		slog.Warn("push", "status", res.StatusCode)
	}
	return false
}

// topic: a push service keeps only the latest waiting message per topic
// (up to 32 URL-safe characters): the tag's letters and digits, the last 32
// (an ID's, without its dashes).
func topic(tag string) string {
	var out []rune
	for _, r := range tag {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			out = append(out, r)
		}
	}
	if len(out) > 32 {
		out = out[len(out)-32:]
	}
	return string(out)
}
