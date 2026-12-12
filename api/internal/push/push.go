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
	"net"
	"net/http"
	"net/url"
	"sync"
	"syscall"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"github.com/thekestongroup/social/api/internal/netutil"
	"github.com/thekestongroup/social/api/internal/store"
)

// Notification: what the device shows. The service worker shows it in the
// device's language where it can (Kind and the fields), and Title and Body
// as they are otherwise.
type Notification struct {
	// message (in a chat), mention, reply (in a channel), reaction (to your
	// message) or live (your video or Short has finished processing: Attachment
	// says which, video or short; Text is its title or description).
	Kind string `json:"kind"`
	// Reactions: which emoji.
	Emoji string `json:"emoji,omitempty"`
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

// PublicOnly blocks dialing loopback, private, link-local, CGNAT, or
// multicast addresses so user-supplied push endpoints cannot probe internal
// services.
func PublicOnly(network, address string, c syscall.RawConn) error {
	return netutil.PublicOnly(network, address, c)
}

// New: nil (nothing's sent) without keys.
func New(st *store.Store, public, private, subject string) *Sender {
	if public == "" || private == "" {
		return nil
	}
	client := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			Proxy:       nil,
			DialContext: (&net.Dialer{Timeout: 5 * time.Second, Control: PublicOnly}).DialContext,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return &Sender{st: st, public: public, private: private, subject: subject, client: client}
}

// PublicKey: for the app to subscribe with ("" without keys).
func (s *Sender) PublicKey() string {
	if s == nil {
		return ""
	}
	return s.public
}

// ReadWithin: how long a chat's message has to be read in (on a device
// that's on the chat, in front) before its notification's sent.
var ReadWithin = 4 * time.Second

// Send n to userIDs' devices, in the background: it doesn't hold up whoever
// sent the message.
func (s *Sender) Send(userIDs []string, n Notification) {
	s.send(userIDs, n, nil)
}

// SendUnread: n, about a message sent to chatID at at, to those of userIDs
// who haven't read it within ReadWithin. Someone on that chat (in front, on
// any device) reads it as it arrives, so isn't told; everyone else is, on
// all their devices, even with Keston Social open elsewhere.
func (s *Sender) SendUnread(chatID string, at time.Time, userIDs []string, n Notification) {
	s.send(userIDs, n, func(ctx context.Context, ids []string) ([]string, error) {
		select {
		case <-time.After(ReadWithin):
		case <-ctx.Done():
		}
		return s.st.UnreadBy(ctx, chatID, at, ids)
	})
}

// SendNow: Send, but waits until it's sent (for the video worker, which
// may stop as soon as it's done).
func (s *Sender) SendNow(userIDs []string, n Notification) {
	if s == nil || len(userIDs) == 0 {
		return
	}
	s.sendAll(userIDs, n, nil)
}

func (s *Sender) send(userIDs []string, n Notification, still func(context.Context, []string) ([]string, error)) {
	if s == nil || len(userIDs) == 0 {
		return
	}
	go s.sendAll(userIDs, n, still)
}

func (s *Sender) sendAll(userIDs []string, n Notification, still func(context.Context, []string) ([]string, error)) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if still != nil {
		ids, err := still(ctx, userIDs)
		if err != nil {
			slog.Warn("push unread", "error", err)
			return
		}
		userIDs = ids
	}
	if len(userIDs) == 0 {
		return
	}
	subs, err := s.st.PushTargets(ctx, userIDs)
	if err != nil {
		slog.Warn("push targets", "error", err)
		return
	}
	unread, err := s.st.UnreadCounts(ctx, userIDs)
	if err != nil {
		slog.Warn("push unread counts", "error", err)
	}
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for _, sub := range subs {
		msg := n
		msg.Badge = unread[sub.UserID]
		payload, _ := json.Marshal(msg)
		wg.Add(1)
		go func(sub store.PushSubscription, payload []byte) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if gone := s.deliver(ctx, sub, payload); gone {
				_ = s.st.DeletePush(ctx, sub.Endpoint, "")
			}
		}(sub, payload)
	}
	wg.Wait()
}

// deliver: sends one, encrypted for the device and signed with the VAPID
// keys. gone: the device's subscription has ended (notifications turned
// off, or the app removed).
func (s *Sender) deliver(ctx context.Context, sub store.PushSubscription, payload []byte) (gone bool) {
	// No Topic: Apple turns it into a collapse ID, so a chat's notifications
	// replaced each other (or were dropped) on iPhones. Every message is its own.
	res, err := webpush.SendNotificationWithContext(ctx, payload, &webpush.Subscription{
		Endpoint: sub.Endpoint, Keys: webpush.Keys{P256dh: sub.P256dh, Auth: sub.Auth},
	}, &webpush.Options{
		HTTPClient: s.client, Subscriber: s.subject, VAPIDPublicKey: s.public, VAPIDPrivateKey: s.private,
		TTL: 24 * 60 * 60, Urgency: webpush.UrgencyHigh,
	})
	host := ""
	if u, perr := url.Parse(sub.Endpoint); perr == nil {
		host = u.Host
	}
	if err != nil {
		slog.Warn("push", "user", sub.UserID, "service", host, "error", err)
		return false
	}
	res.Body.Close()
	// Every send, so a notification that didn't arrive can be traced: the
	// push service (Apple, Google, Mozilla) and what it said.
	slog.Info("push sent", "user", sub.UserID, "service", host, "status", res.StatusCode)
	if res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone {
		return true
	}
	if res.StatusCode >= 400 {
		slog.Warn("push", "user", sub.UserID, "service", host, "status", res.StatusCode)
	}
	return false
}
