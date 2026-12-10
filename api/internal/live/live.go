// Package live tells people's open apps about new messages as they happen.
// An event is published with Postgres NOTIFY, so every replica hears it, and
// each passes it to the people connected to it who should see it.
package live

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const channel = "keston_social"

// Event: something changed. To: who it's for (user IDs). The app fetches
// what changed itself, so events stay small.
type Event struct {
	To   []string `json:"to"`
	Type string   `json:"type"` // message, chat, server, typing, presence, read, listen, profile, notification
	// Where: the chat, or the server and channel.
	ChatID    string `json:"chatId,omitempty"`
	ServerID  string `json:"serverId,omitempty"`
	ChannelID string `json:"channelId,omitempty"`
	MessageID string `json:"messageId,omitempty"`
	// Typing: who (it's not stored anywhere, so the name comes with it).
	// Presence: whose online status changed. Read: who read the chat.
	// Profile: whose name or picture changed.
	UserID   string `json:"userId,omitempty"`
	UserName string `json:"userName,omitempty"`
	// Listen: someone's listening to a voice message (MessageID, MediaID):
	// the parts they've heard, where they are, whether it's playing and how fast.
	MediaID  string       `json:"mediaId,omitempty"`
	Ranges   [][2]float64 `json:"ranges,omitempty"`
	Position *float64     `json:"position,omitempty"`
	Playing  bool         `json:"playing,omitempty"`
	Rate     float64      `json:"rate,omitempty"`
}

type Hub struct {
	db   *pgxpool.Pool
	mu   sync.Mutex
	subs map[string]map[chan Event]struct{}
}

func New(db *pgxpool.Pool) *Hub {
	return &Hub{db: db, subs: map[string]map[chan Event]struct{}{}}
}

// Publish sends an event to everyone it's for, on every replica. Postgres
// limits a notification to 8000 bytes: a big audience is sent in parts.
func (h *Hub) Publish(ctx context.Context, e Event) {
	const per = 150 // 150 UUIDs ≈ 6 KB
	for start := 0; start < len(e.To); start += per {
		part := e
		part.To = e.To[start:min(start+per, len(e.To))]
		b, _ := json.Marshal(part)
		if _, err := h.db.Exec(ctx, "SELECT pg_notify($1, $2)", channel, string(b)); err != nil {
			slog.Warn("live: publish", "error", err)
		}
	}
}

// Subscribe: events for userID, until cancel is called.
func (h *Hub) Subscribe(userID string) (<-chan Event, func()) {
	ch := make(chan Event, 32)
	h.mu.Lock()
	if h.subs[userID] == nil {
		h.subs[userID] = map[chan Event]struct{}{}
	}
	h.subs[userID][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs[userID], ch)
		if len(h.subs[userID]) == 0 {
			delete(h.subs, userID)
		}
		h.mu.Unlock()
	}
}

// Connected: userID has the app open on this replica.
func (h *Hub) Connected(userID string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs[userID]) > 0
}

func (h *Hub) deliver(e Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, id := range e.To {
		for ch := range h.subs[id] {
			select {
			case ch <- e:
			default: // a slow app: it catches up when it next fetches
			}
		}
	}
}

// Run listens for events until ctx ends, reconnecting if the connection drops.
func (h *Hub) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := h.listen(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("live: listen", "error", err)
			select {
			case <-ctx.Done():
			case <-time.After(2 * time.Second):
			}
		}
	}
}

func (h *Hub) listen(ctx context.Context) error {
	conn, err := h.db.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "LISTEN "+channel); err != nil {
		return err
	}
	for {
		n, err := conn.Conn().WaitForNotification(ctx)
		if err != nil {
			// Don't hand a connection that's still listening back to the pool.
			conn.Conn().Close(context.WithoutCancel(ctx))
			return err
		}
		var e Event
		if json.Unmarshal([]byte(n.Payload), &e) == nil {
			h.deliver(e)
		}
	}
}
