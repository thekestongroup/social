package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"github.com/thekestongroup/social/api/internal/live"
	"github.com/thekestongroup/social/api/internal/push"
	"github.com/thekestongroup/social/api/internal/store"
)

// ── Notifications (Web Push) ────────────────────────────────────────────

// GET /api/push: {publicKey} to subscribe with ("" when notifications
// aren't set up here).
func (a *API) pushKey(w http.ResponseWriter, r *http.Request, c *caller) {
	writeJSON(w, http.StatusOK, map[string]string{"publicKey": a.push.PublicKey()})
}

// POST /api/push/subscriptions {endpoint, keys: {p256dh, auth}}: notifications
// on for this device (the browser's PushSubscription, as JSON).
func (a *API) subscribePush(w http.ResponseWriter, r *http.Request, c *caller) {
	var in struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	u, err := url.Parse(in.Endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(in.Endpoint) > 2000 ||
		in.Keys.P256dh == "" || in.Keys.Auth == "" || len(in.Keys.P256dh) > 200 || len(in.Keys.Auth) > 100 {
		invalid(w, "badRequest", "That isn't a push subscription.")
		return
	}
	if addr, err := netip.ParseAddr(u.Hostname()); err == nil {
		if push.PublicOnly("", net.JoinHostPort(addr.String(), "443"), nil) != nil {
			invalid(w, "badRequest", "That isn't a push subscription.")
			return
		}
	}
	if err := a.st.SavePush(r.Context(), store.PushSubscription{Endpoint: in.Endpoint, UserID: c.user.ID,
		P256dh: in.Keys.P256dh, Auth: in.Keys.Auth}); err != nil {
		serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DELETE /api/push/subscriptions {endpoint}: notifications off for this device.
func (a *API) unsubscribePush(w http.ResponseWriter, r *http.Request, c *caller) {
	var in struct {
		Endpoint string `json:"endpoint"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := a.st.DeletePush(r.Context(), in.Endpoint, c.user.ID); err != nil {
		serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// What a message says, for a notification: its text (shortened), or what
// it sent instead.
func preview(m *store.Message) (text, attachment string) {
	text = strings.Join(strings.Fields(m.Body), " ")
	if r := []rune(text); len(r) > 140 {
		text = string(r[:139]) + "…"
	}
	if text == "" {
		var att []struct {
			Kind string `json:"kind"`
		}
		_ = json.Unmarshal(m.Attachments, &att)
		attachment = "picture"
		if len(att) > 0 && att[0].Kind != "" && att[0].Kind != "image" {
			attachment = att[0].Kind
		}
	}
	return text, attachment
}

var attachmentWords = map[string]string{"picture": "Sent a picture", "video": "Sent a video", "voice": "Sent a voice message", "gif": "Sent a GIF"}

func englishText(text, attachment string) string {
	if text != "" {
		return text
	}
	if w, ok := attachmentWords[attachment]; ok {
		return w
	}
	return attachmentWords["picture"]
}

// notifyChat: everyone else in the chat. The bell lists it (one per chat,
// the latest); their devices are told if they haven't read it within a few
// seconds (push.ReadWithin). Those it mentions are told about it as a
// message, like any other.
func (a *API) notifyChat(ctx context.Context, c *caller, chatID string, m *store.Message, memberIDs []string) {
	ch, err := a.st.Chat(ctx, chatID, c.user.ID)
	if err != nil {
		return
	}
	text, att := preview(m)
	n := push.Notification{Kind: "message", From: c.user.Name, Text: text, Attachment: att,
		Title: c.user.Name, Body: englishText(text, att), URL: "/messages/" + chatID, Tag: "chat-" + chatID,
		Icon: c.user.Picture}
	if ch.IsGroup {
		n.Where = ch.Name
		if n.Where != "" {
			n.Title = n.Where
			n.Body = c.user.Name + ": " + n.Body
		}
	}
	// Not those who've muted it.
	to, err := a.st.Unmuted(ctx, chatID, uniqueIDs(memberIDs, c.user.ID))
	if err != nil || len(to) == 0 {
		return
	}
	a.record(ctx, to, n, c.user.ID, m.ID)
	if a.push != nil {
		a.push.SendUnread(chatID, m.CreatedAt, to, n)
	}
}

// notifyMentions: those a channel message or a post mentions.
func (a *API) notifyMentions(c *caller, ids []string, where, text, url, tag string) {
	ids = uniqueIDs(ids, c.user.ID)
	if len(ids) == 0 {
		return
	}
	title := c.user.Name + " mentioned you"
	if where != "" {
		title += " in " + where
	}
	n := push.Notification{Kind: "mention", From: c.user.Name, Where: where, Text: text,
		Title: title, Body: text, URL: url, Tag: tag, Icon: c.user.Picture}
	a.record(context.Background(), ids, n, c.user.ID, "")
	if a.push != nil {
		a.push.Send(ids, n)
	}
}

// notifyReply: whoever wrote the message a channel message replies to (in a
// chat, the new message's own notification tells them).
func (a *API) notifyReply(ctx context.Context, c *caller, m *store.Message, to, where, url, tag string) {
	if to == c.user.ID {
		return
	}
	text, att := preview(m)
	n := push.Notification{Kind: "reply", From: c.user.Name, Where: where, Text: text, Attachment: att,
		Title: c.user.Name + " replied to you in " + where, Body: englishText(text, att), URL: url, Tag: tag, Icon: c.user.Picture}
	a.record(ctx, []string{to}, n, c.user.ID, m.ID)
	if a.push != nil {
		a.push.Send([]string{to}, n)
	}
}

// notifyChannel: members who chose to hear about every message in a server.
// The bell has one per channel (the latest, with how many); their devices
// are told about each.
func (a *API) notifyChannel(ctx context.Context, c *caller, m *store.Message, ids []string, where, url, tag string) {
	if len(ids) == 0 {
		return
	}
	text, att := preview(m)
	n := push.Notification{Kind: "message", From: c.user.Name, Where: where, Text: text, Attachment: att,
		Title: where, Body: c.user.Name + ": " + englishText(text, att), URL: url, Tag: tag, Icon: c.user.Picture}
	a.record(ctx, ids, n, c.user.ID, m.ID)
	if a.push != nil {
		a.push.Send(ids, n)
	}
}

// notifyReaction: whoever wrote a message someone's reacted to (not their
// own reaction). The bell lists it and their devices are told; taking the
// reaction back takes it off the bell.
func (a *API) notifyReaction(ctx context.Context, c *caller, m *store.Message, emoji string, added bool) {
	if m.Author == nil || m.Author.ID == c.user.ID {
		return
	}
	if !added {
		if err := a.st.RemoveReactionNotification(ctx, m.ID, c.user.ID, emoji); err == nil {
			a.hub.Publish(ctx, live.Event{To: []string{m.Author.ID}, Type: "notification"})
		}
		return
	}
	text, att := preview(m)
	n := push.Notification{Kind: "reaction", Emoji: emoji, From: c.user.Name, Text: text, Attachment: att,
		Title: c.user.Name + " reacted " + emoji + " to your message", Body: englishText(text, att), Icon: c.user.Picture}
	switch {
	case m.ChatID != nil:
		n.URL, n.Tag = "/messages/"+*m.ChatID, "chat-"+*m.ChatID
		// Not if they've muted the chat.
		if to, err := a.st.Unmuted(ctx, *m.ChatID, []string{m.Author.ID}); err != nil || len(to) == 0 {
			return
		}
		if ch, err := a.st.Chat(ctx, *m.ChatID, m.Author.ID); err == nil && ch.IsGroup {
			n.Where = ch.Name
		}
	case m.ChannelID != nil:
		ch, err := a.st.Channel(ctx, *m.ChannelID)
		if err != nil {
			return
		}
		s, err := a.st.Server(ctx, ch.ServerID, m.Author.ID)
		// Not if they've chosen to hear nothing from the server.
		if err != nil || s.Notify == "none" {
			return
		}
		n.Where, n.URL, n.Tag = s.Name+" #"+ch.Name, "/servers/"+s.ID+"/"+ch.ID, "channel-"+ch.ID
	}
	a.recordReaction(ctx, m.Author.ID, n, c.user.ID, m.ID, emoji)
	if a.push != nil {
		a.push.Send([]string{m.Author.ID}, n)
	}
}

// record: adds n to the bell of each of ids, and tells their open apps.
func (a *API) record(ctx context.Context, ids []string, n push.Notification, actorID, messageID string) {
	data, _ := json.Marshal(n)
	if err := a.st.AddNotifications(ctx, store.NewNotification{UserIDs: ids, Kind: n.Kind, Tag: n.Tag, ActorID: actorID,
		MessageID: messageID, Data: data}); err != nil {
		slog.Warn("notifications", "error", err)
		return
	}
	a.hub.Publish(ctx, live.Event{To: ids, Type: "notification"})
}

func (a *API) recordReaction(ctx context.Context, to string, n push.Notification, actorID, messageID, emoji string) {
	data, _ := json.Marshal(n)
	// The same reaction again (taken back and given again): once on the bell.
	_ = a.st.RemoveReactionNotification(ctx, messageID, actorID, emoji)
	if err := a.st.AddNotifications(ctx, store.NewNotification{UserIDs: []string{to}, Kind: "reaction", Tag: n.Tag,
		ActorID: actorID, MessageID: messageID, Emoji: emoji, Data: data}); err != nil {
		slog.Warn("notifications", "error", err)
		return
	}
	a.hub.Publish(ctx, live.Event{To: []string{to}, Type: "notification"})
}

func intersect(a, b []string) []string {
	in := map[string]bool{}
	for _, id := range b {
		in[id] = true
	}
	var out []string
	for _, id := range a {
		if in[id] {
			out = append(out, id)
		}
	}
	return out
}

// canSeePost: those of ids who can see a post: anyone, if it's public;
// otherwise those in its organisation.
func (a *API) canSeePost(ctx context.Context, ids []string, public bool, orgID string) []string {
	if public {
		return ids
	}
	var out []string
	for _, id := range ids {
		if u, err := a.st.User(ctx, id); err == nil && u.OrganisationID == orgID {
			out = append(out, id)
		}
	}
	return out
}
