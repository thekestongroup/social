package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/thekestongroup/social/api/internal/text"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/thekestongroup/social/api/internal/live"
	"github.com/thekestongroup/social/api/internal/store"
)

// ── Attachments ─────────────────────────────────────────────────────────

// attachment: a picture, voice message or video someone uploaded (mediaId),
// or a GIF from Giphy (url). Stored as given; links to files are added when
// they're sent to someone (withLinks).
type attachment struct {
	Kind        string   `json:"kind"`
	MediaID     string   `json:"mediaId,omitempty"`
	ContentType string   `json:"contentType,omitempty"`
	Duration    *float32 `json:"duration,omitempty"`
	URL         string   `json:"url,omitempty"`
	Preview     string   `json:"preview,omitempty"`
	Width       int      `json:"width,omitempty"`
	Height      int      `json:"height,omitempty"`
	Title       string   `json:"title,omitempty"`
	// A ThumbHash of the picture or video poster, for a blurry version of
	// it while it loads. Added as they're sent.
	Placeholder string `json:"placeholder,omitempty"`
	// A voice message's loudness, 48 levels from 0 to 1, for its waveform.
	// Added as they're sent.
	Waveform []float32 `json:"waveform,omitempty"`
	// Added as they're sent, for a processed video: its HLS stream and
	// poster. Processing: it's still being processed (it plays as uploaded).
	Stream     string `json:"stream,omitempty"`
	Poster     string `json:"poster,omitempty"`
	Processing bool   `json:"processing,omitempty"`
}

const maxAttachments = 10

// checkAttachments: what's attached is the author's own uploads, or GIFs
// from Giphy. It returns them as they're stored.
func (a *API) checkAttachments(ctx context.Context, authorID string, in []attachment) (json.RawMessage, error) {
	if len(in) > maxAttachments {
		return nil, keyed{"tooManyAttachments", "You can attach up to 10 things."}
	}
	out := make([]attachment, 0, len(in))
	for _, at := range in {
		switch at.Kind {
		case "image", "voice", "video":
			m, err := a.st.Media(ctx, at.MediaID)
			if err != nil || m.OwnerID != authorID || m.Kind != at.Kind || m.Status == "uploading" {
				return nil, keyed{"notYourFile", "One of the files isn't one you uploaded."}
			}
			out = append(out, attachment{Kind: m.Kind, MediaID: m.ID, ContentType: m.ContentType, Duration: m.Duration,
				Width: m.Width, Height: m.Height})
		case "gif":
			if !giphyURL(at.URL) || (at.Preview != "" && !giphyURL(at.Preview)) {
				return nil, keyed{"gifsFromGiphy", "GIFs come from Giphy."}
			}
			out = append(out, attachment{Kind: "gif", URL: at.URL, Preview: at.Preview, Width: at.Width,
				Height: at.Height, Title: truncate(at.Title, 200)})
		default:
			return nil, keyed{"attachmentType", "You can attach pictures, voice messages, videos and GIFs."}
		}
	}
	b, _ := json.Marshal(out)
	return b, nil
}

func giphyURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && (u.Host == "giphy.com" || strings.HasSuffix(u.Host, ".giphy.com"))
}

// withLinks adds a signed link to each uploaded file in each list of
// attachments, and for a video, its stream and poster once it's processed
// (with its real size and length). Lists are changed in place.
func (a *API) withLinks(ctx context.Context, lists ...*json.RawMessage) {
	parsed := make([][]attachment, len(lists))
	var ids []string
	for i, raw := range lists {
		if json.Unmarshal(*raw, &parsed[i]) != nil {
			parsed[i] = nil
		}
		for _, at := range parsed[i] {
			if (at.Kind == "video" || at.Kind == "image" || at.Kind == "voice") && at.MediaID != "" {
				ids = append(ids, at.MediaID)
			}
		}
	}
	files, err := a.st.MediaByID(ctx, ids)
	if err != nil {
		slog.Error("media for links", "error", err)
	}
	for i, list := range parsed {
		if len(list) == 0 {
			*lists[i] = json.RawMessage("[]")
			continue
		}
		for j := range list {
			at := &list[j]
			if at.MediaID == "" {
				continue
			}
			at.URL = a.signer.URL(at.MediaID)
			m := files[at.MediaID]
			if m == nil {
				continue
			}
			folder := a.signer.Folder(m.ID)
			if m.Stream {
				at.Stream = folder + "hls/master.m3u8"
				if !m.Original {
					at.URL = at.Stream
				}
			}
			if m.Poster {
				at.Poster = folder + "poster.jpg"
			}
			at.Processing = m.Status == "processing"
			if m.Width > 0 && m.Height > 0 {
				at.Width, at.Height = m.Width, m.Height
			}
			if m.Duration != nil {
				at.Duration = m.Duration
			}
			if m.Placeholder != nil {
				at.Placeholder = *m.Placeholder
			} else {
				a.makePlaceholder(m)
			}
			if m.Kind == "voice" {
				if m.Waveform != nil {
					at.Waveform = m.Waveform
				} else {
					a.makeWaveform(m)
				}
			}
		}
		b, _ := json.Marshal(list)
		*lists[i] = b
	}
}

// linkMessages: links for the attachments, who's mentioned, and reactions
// (as viewer sees them).
func (a *API) linkMessages(ctx context.Context, viewer string, ms []store.Message) []store.Message {
	var ids, messageIDs []string
	lists := make([]*json.RawMessage, len(ms))
	for i := range ms {
		lists[i] = &ms[i].Attachments
		ids = append(ids, ms[i].MentionIDs...)
		messageIDs = append(messageIDs, ms[i].ID)
	}
	a.withLinks(ctx, lists...)
	people := a.people(ctx, ids)
	reactions := a.reactions(ctx, store.OnMessages, messageIDs, viewer)
	listens := a.listens(ctx, messageIDs, viewer)
	for i := range ms {
		ms[i].Mentions = pick(people, ms[i].MentionIDs)
		ms[i].Reactions = nonNilReactions(reactions[ms[i].ID])
		ms[i].Listens = listens[ms[i].ID]
	}
	return ms
}

func (a *API) linkMessage(ctx context.Context, viewer string, m *store.Message) *store.Message {
	return &a.linkMessages(ctx, viewer, []store.Message{*m})[0]
}

// people: these people, by ID (best effort: a mention is shown as plain text
// without them).
func (a *API) people(ctx context.Context, ids []string) map[string]store.User {
	out := map[string]store.User{}
	if len(ids) == 0 {
		return out
	}
	list, err := a.st.UsersByIDs(ctx, ids)
	if err != nil {
		slog.WarnContext(ctx, "mentions", "error", err)
	}
	for _, u := range list {
		out[u.ID] = u
	}
	return out
}

func pick(people map[string]store.User, ids []string) []store.User {
	out := []store.User{}
	for _, id := range ids {
		if u, ok := people[id]; ok {
			out = append(out, u)
		}
	}
	return out
}

// mentions: the people body @mentions whom the caller may mention (the rest
// stay plain text). Best effort: if it can't tell, no one.
func (a *API) mentions(ctx context.Context, c *caller, body string) []string {
	handles := text.Mentions(body)
	if len(handles) == 0 {
		return nil
	}
	users, err := a.st.UsersByHandles(ctx, handles)
	if err != nil {
		slog.WarnContext(ctx, "mentions", "error", err)
		return nil
	}
	var ids []string
	for i := range users {
		if ok, err := a.st.MayMention(ctx, c.user, &users[i]); err == nil && ok {
			ids = append(ids, users[i].ID)
		}
	}
	return ids
}

// membersOf: who's in a chat, or in a channel's server (as a set), for
// mentionsIn.
func (a *API) membersOf(ctx context.Context, chatID, channelID *string) map[string]string {
	var ids []string
	switch {
	case chatID != nil:
		ids, _ = a.st.ChatMemberIDs(ctx, *chatID)
	case channelID != nil:
		if ch, err := a.st.Channel(ctx, *channelID); err == nil {
			ids, _ = a.st.ServerMemberIDs(ctx, ch.ServerID)
		}
	}
	set := make(map[string]string, len(ids))
	for _, id := range ids {
		set[id] = ""
	}
	return set
}

// mentionsIn: those a message @mentions: anyone in its chat or server
// (whatever their mention settings), and others the sender may mention
// anywhere (members: those in the chat or server).
func (a *API) mentionsIn(ctx context.Context, c *caller, body string, members map[string]string) []string {
	handles := text.Mentions(body)
	if len(handles) == 0 {
		return nil
	}
	users, err := a.st.UsersByHandles(ctx, handles)
	if err != nil {
		slog.WarnContext(ctx, "mentions", "error", err)
		return nil
	}
	var ids []string
	for i := range users {
		if _, in := members[users[i].ID]; in {
			ids = append(ids, users[i].ID)
		} else if ok, err := a.st.MayMention(ctx, c.user, &users[i]); err == nil && ok {
			ids = append(ids, users[i].ID)
		}
	}
	return ids
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

type messageIn struct {
	Body        string       `json:"body"`
	Attachments []attachment `json:"attachments"`
	// The message it replies to (in the same chat or channel), if any.
	ReplyTo string `json:"replyTo"`
}

// isUUID: an ID as the database writes them (36 characters, hex and dashes).
func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, r := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if r != '-' {
				return false
			}
		} else if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return false
		}
	}
	return true
}

// readMessage: a message to send, checked.
func (a *API) readMessage(w http.ResponseWriter, r *http.Request, c *caller) (string, json.RawMessage, string, bool) {
	var in messageIn
	if !readJSON(w, r, &in) {
		return "", nil, "", false
	}
	if !isUUID(in.ReplyTo) {
		in.ReplyTo = ""
	}
	body := strings.TrimSpace(in.Body)
	if utf8.RuneCountInString(body) > 4000 {
		invalid(w, "messageTooLong", "Messages can be up to 4,000 characters.")
		return "", nil, "", false
	}
	att, err := a.checkAttachments(r.Context(), c.user.ID, in.Attachments)
	if err != nil {
		invalid(w, keyOf(err), err.Error())
		return "", nil, "", false
	}
	if body == "" && string(att) == "[]" {
		invalid(w, "empty", "Write something or attach something.")
		return "", nil, "", false
	}
	return body, att, in.ReplyTo, true
}

// ── Chats ───────────────────────────────────────────────────────────────

func (a *API) chats(w http.ResponseWriter, r *http.Request, c *caller) {
	list, err := a.st.Chats(r.Context(), c.user.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	var lists []*json.RawMessage
	for i := range list {
		if list[i].Last != nil {
			lists = append(lists, &list[i].Last.Attachments)
		}
	}
	a.withLinks(r.Context(), lists...)
	for i := range list {
		a.signChatIcon(&list[i])
		if list[i].Reads, err = a.st.ChatReads(r.Context(), list[i].ID, c.user); err != nil {
			serverError(w, r, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) signChatIcon(ch *store.Chat) {
	if ch.IconMediaID != nil && *ch.IconMediaID != "" {
		ch.Icon = a.signer.URL(*ch.IconMediaID)
	}
}

// contactable: everyone in ids exists and the caller may chat with them.
func (a *API) contactable(r *http.Request, c *caller, ids []string) error {
	for _, id := range ids {
		u, err := a.st.User(r.Context(), id)
		if err != nil {
			return err
		}
		if !store.CanContact(c.user, u) {
			return store.ErrForbidden
		}
		if blocked, err := a.st.BlockedBetween(r.Context(), c.user.ID, id); err != nil {
			return err
		} else if blocked {
			return store.ErrForbidden
		}
	}
	return nil
}

func uniqueIDs(ids []string, except string) []string {
	seen := map[string]bool{except: true}
	out := []string{}
	for _, id := range ids {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func (a *API) createChat(w http.ResponseWriter, r *http.Request, c *caller) {
	var in struct {
		UserIDs []string `json:"userIds"`
		Name    string   `json:"name"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ids := uniqueIDs(in.UserIDs, c.user.ID)
	name := truncate(strings.TrimSpace(in.Name), 100)
	if len(ids) == 0 {
		invalid(w, "choosePeople", "Choose who to chat with.")
		return
	}
	if len(ids) > 250 {
		invalid(w, "groupTooBig", "Groups can have up to 250 people.")
		return
	}
	if err := a.contactable(r, c, ids); err != nil {
		if errors.Is(err, store.ErrForbidden) || errors.Is(err, store.ErrNotFound) {
			forbidden(w, "cantChat", "You can't chat with one of those people.")
			return
		}
		serverError(w, r, err)
		return
	}
	var id string
	var err error
	if len(ids) == 1 && name == "" {
		id, err = a.st.DirectChat(r.Context(), c.user.ID, ids[0])
	} else {
		id, err = a.st.CreateChat(r.Context(), c.user.ID, name, true, ids)
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	a.hub.Publish(r.Context(), live.Event{To: append(ids, c.user.ID), Type: "chat", ChatID: id})
	a.writeChat(w, r, c, id, http.StatusCreated)
}

func (a *API) writeChat(w http.ResponseWriter, r *http.Request, c *caller, id string, status int) {
	ch, err := a.st.Chat(r.Context(), id, c.user.ID)
	if err != nil {
		storeError(w, r, err)
		return
	}
	a.signChatIcon(ch)
	if ch.Last != nil {
		a.withLinks(r.Context(), &ch.Last.Attachments)
	}
	if ch.Reads, err = a.st.ChatReads(r.Context(), ch.ID, c.user); err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, status, ch)
}

func (a *API) chat(w http.ResponseWriter, r *http.Request, c *caller) {
	a.writeChat(w, r, c, r.PathValue("id"), http.StatusOK)
}

// inChat: the caller is in the chat (and it exists).
func (a *API) inChat(w http.ResponseWriter, r *http.Request, c *caller) (string, bool) {
	id := r.PathValue("id")
	ok, err := a.st.InChat(r.Context(), id, c.user.ID)
	if err != nil || !ok {
		storeError(w, r, errors.Join(err, store.ErrNotFound))
		return "", false
	}
	return id, true
}

func (a *API) chatAdmin(w http.ResponseWriter, r *http.Request, c *caller) (string, *store.Chat, bool) {
	id, ok := a.inChat(w, r, c)
	if !ok {
		return "", nil, false
	}
	ch, err := a.st.Chat(r.Context(), id, c.user.ID)
	if err != nil {
		storeError(w, r, err)
		return "", nil, false
	}
	if !ch.IsGroup {
		invalid(w, "startGroup", "Start a group to chat with more people.")
		return "", nil, false
	}
	if ch.MyRole != "admin" {
		forbidden(w, "chatAdminsOnly", "Only the group's admins can do that.")
		return "", nil, false
	}
	return id, ch, true
}

func (a *API) updateChat(w http.ResponseWriter, r *http.Request, c *caller) {
	id, _, ok := a.chatAdmin(w, r, c)
	if !ok {
		return
	}
	var in struct {
		Name        *string `json:"name"`
		IconMediaID *string `json:"iconMediaId"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	var name *string
	if in.Name != nil {
		v := truncate(strings.TrimSpace(*in.Name), 100)
		name = &v
	}
	var clearIcon bool
	var iconID *string
	if in.IconMediaID != nil {
		if *in.IconMediaID == "" {
			clearIcon = true
		} else {
			files, err := a.st.MediaByID(r.Context(), []string{*in.IconMediaID})
			if err != nil {
				serverError(w, r, err)
				return
			}
			m := files[*in.IconMediaID]
			if m == nil || m.OwnerID != c.user.ID {
				invalid(w, "notYourFile", "One of the files isn't one you uploaded.")
				return
			}
			if m.Kind != "image" {
				invalid(w, "attachmentType", "A group icon must be a picture.")
				return
			}
			iconID = &m.ID
		}
	}
	if err := a.st.UpdateChat(r.Context(), id, name, clearIcon, iconID); err != nil {
		serverError(w, r, err)
		return
	}
	a.publishChat(r.Context(), id)
	a.writeChat(w, r, c, id, http.StatusOK)
}

func (a *API) publishChat(ctx context.Context, id string) {
	if ids, err := a.st.ChatMemberIDs(ctx, id); err == nil {
		a.hub.Publish(ctx, live.Event{To: ids, Type: "chat", ChatID: id})
	}
}

func (a *API) addChatMembers(w http.ResponseWriter, r *http.Request, c *caller) {
	id, ch, ok := a.chatAdmin(w, r, c)
	if !ok {
		return
	}
	var in struct {
		UserIDs []string `json:"userIds"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ids := uniqueIDs(in.UserIDs, c.user.ID)
	if len(ch.Members)+len(ids) > 250 {
		invalid(w, "groupTooBig", "Groups can have up to 250 people.")
		return
	}
	if err := a.contactable(r, c, ids); err != nil {
		forbidden(w, "cantAdd", "You can't add one of those people.")
		return
	}
	if err := a.st.AddChatMembers(r.Context(), id, ids); err != nil {
		serverError(w, r, err)
		return
	}
	a.publishChat(r.Context(), id)
	a.writeChat(w, r, c, id, http.StatusOK)
}

func (a *API) removeChatMember(w http.ResponseWriter, r *http.Request, c *caller) {
	id, _, ok := a.chatAdmin(w, r, c)
	if !ok {
		return
	}
	target := r.PathValue("user")
	if target == c.user.ID {
		invalid(w, "badRequest", "Use Leave group to leave the group yourself.")
		return
	}
	if err := a.st.RemoveChatMember(r.Context(), id, target); err != nil {
		storeError(w, r, err)
		return
	}
	if ids, err := a.st.ChatMemberIDs(r.Context(), id); err == nil {
		a.hub.Publish(r.Context(), live.Event{To: append(ids, target), Type: "chat", ChatID: id})
	}
	a.writeChat(w, r, c, id, http.StatusOK)
}

func (a *API) setChatRole(w http.ResponseWriter, r *http.Request, c *caller) {
	id, _, ok := a.chatAdmin(w, r, c)
	if !ok {
		return
	}
	var in struct {
		Role string `json:"role"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Role != "admin" && in.Role != "member" {
		invalid(w, "chooseRole", "Choose admin or member.")
		return
	}
	err := a.st.SetChatRole(r.Context(), id, r.PathValue("user"), in.Role)
	if errors.Is(err, store.ErrLastAdmin) {
		invalid(w, "lastChatAdmin", "A group needs at least one admin.")
		return
	}
	if err != nil {
		storeError(w, r, err)
		return
	}
	a.publishChat(r.Context(), id)
	a.writeChat(w, r, c, id, http.StatusOK)
}

func (a *API) leaveChat(w http.ResponseWriter, r *http.Request, c *caller) {
	id, ok := a.inChat(w, r, c)
	if !ok {
		return
	}
	if err := a.st.LeaveChat(r.Context(), id, c.user.ID); err != nil {
		serverError(w, r, err)
		return
	}
	a.publishChat(r.Context(), id)
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) chatMessages(w http.ResponseWriter, r *http.Request, c *caller) {
	id, ok := a.inChat(w, r, c)
	if !ok {
		return
	}
	ms, err := a.st.ChatMessages(r.Context(), id, before(r), limit(r, 50, 100))
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, a.linkMessages(r.Context(), c.user.ID, ms))
}

func (a *API) sendChatMessage(w http.ResponseWriter, r *http.Request, c *caller) {
	id, ok := a.inChat(w, r, c)
	if !ok {
		return
	}
	if ch, err := a.st.Chat(r.Context(), id, c.user.ID); err == nil && !ch.IsGroup {
		for _, member := range ch.Members {
			if member.ID == c.user.ID {
				continue
			}
			if blocked, err := a.st.BlockedBetween(r.Context(), c.user.ID, member.ID); err == nil && blocked {
				forbidden(w, "blockedChat", "You can't message each other while one of you is blocked.")
				return
			}
		}
	}
	body, att, replyTo, ok := a.readMessage(w, r, c)
	if !ok {
		return
	}
	m, err := a.st.AddMessage(r.Context(), &id, nil, c.user.ID, body, att, a.mentionsIn(r.Context(), c, body, a.membersOf(r.Context(), &id, nil)), replyTo)
	if err != nil {
		serverError(w, r, err)
		return
	}
	if ids, err := a.st.ChatMemberIDs(r.Context(), id); err == nil {
		a.hub.Publish(r.Context(), live.Event{To: ids, Type: "message", ChatID: id, MessageID: m.ID})
		a.notifyChat(r.Context(), c, id, m, ids)
	}
	writeJSON(w, http.StatusCreated, a.linkMessage(r.Context(), c.user.ID, m))
}

// PUT /api/chats/{id}/mute {minutes} (negative: until it's unmuted): no
// notifications from it for a while; DELETE: unmute.
func (a *API) muteChat(w http.ResponseWriter, r *http.Request, c *caller) {
	id, ok := a.inChat(w, r, c)
	if !ok {
		return
	}
	var body struct {
		Minutes int `json:"minutes"`
	}
	if r.Method == http.MethodPut {
		if !readJSON(w, r, &body) {
			return
		}
		if body.Minutes == 0 || body.Minutes > 60*24*366 {
			invalid(w, "muteMinutes", "Choose how long to mute it for.")
			return
		}
	}
	err := a.st.MuteChat(r.Context(), id, c.user.ID, time.Duration(max(body.Minutes, 0))*time.Minute, body.Minutes < 0)
	if err != nil {
		storeError(w, r, err)
		return
	}
	// Your other devices.
	a.hub.Publish(r.Context(), live.Event{To: []string{c.user.ID}, Type: "chat", ChatID: id})
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/chats/{id}/close: off your list (under Closed chats) until
// there's a new message; DELETE: back on it.
func (a *API) closeChat(w http.ResponseWriter, r *http.Request, c *caller) {
	id, ok := a.inChat(w, r, c)
	if !ok {
		return
	}
	if err := a.st.CloseChat(r.Context(), id, c.user.ID, r.Method == http.MethodPost); err != nil {
		storeError(w, r, err)
		return
	}
	// Your other devices.
	a.hub.Publish(r.Context(), live.Event{To: []string{c.user.ID}, Type: "chat", ChatID: id})
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) readChat(w http.ResponseWriter, r *http.Request, c *caller) {
	id, ok := a.inChat(w, r, c)
	if !ok {
		return
	}
	if err := a.st.MarkChatRead(r.Context(), id, c.user.ID); err != nil {
		serverError(w, r, err)
		return
	}
	// Its new messages (and reactions in it) on the bell: seen too.
	if err := a.st.ReadNotifications(r.Context(), c.user.ID, "chat-"+id); err == nil {
		a.hub.Publish(r.Context(), live.Event{To: []string{c.user.ID}, Type: "notification"})
	}
	// Read receipts: tell the others, so "Seen" shows straight away.
	if c.user.SendsReceipts() {
		if ids, err := a.st.ChatMemberIDs(r.Context(), id); err == nil {
			a.hub.Publish(r.Context(), live.Event{To: uniqueIDs(ids, c.user.ID), Type: "read", ChatID: id, UserID: c.user.ID})
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// ── Servers and channels ────────────────────────────────────────────────

func (a *API) servers(w http.ResponseWriter, r *http.Request, c *caller) {
	list, err := a.st.MyServers(r.Context(), c.user.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) discoverServers(w http.ResponseWriter, r *http.Request, c *caller) {
	list, err := a.st.OpenServers(r.Context(), c.user.ID, c.org.ID, strings.TrimSpace(r.URL.Query().Get("q")))
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

type serverIn struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Open        bool   `json:"open"`
	// Open, but joining needs an owner or admin's approval.
	Approval bool `json:"approval"`
}

func (in *serverIn) check(w http.ResponseWriter) bool {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = truncate(strings.TrimSpace(in.Description), 500)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 100 {
		invalid(w, "nameNeeded", "Give it a name (up to 100 characters).")
		return false
	}
	return true
}

func (a *API) createServer(w http.ResponseWriter, r *http.Request, c *caller) {
	var in serverIn
	if !readJSON(w, r, &in) || !in.check(w) {
		return
	}
	id, err := a.st.CreateServer(r.Context(), c.org.ID, c.user.ID, in.Name, in.Description, in.Open, in.Approval)
	if err != nil {
		serverError(w, r, err)
		return
	}
	a.writeServer(w, r, c, id, http.StatusCreated)
}

// serverFor: the server, if the caller may see it (they're in it, or it's
// open to their organisation).
func (a *API) serverFor(w http.ResponseWriter, r *http.Request, c *caller, id string) (*store.Server, bool) {
	s, err := a.st.Server(r.Context(), id, c.user.ID)
	if err == nil && s.Role == "" && !(s.Open && s.OrganisationID == c.org.ID) {
		err = store.ErrNotFound
	}
	if err != nil {
		storeError(w, r, err)
		return nil, false
	}
	return s, true
}

func (a *API) writeServer(w http.ResponseWriter, r *http.Request, c *caller, id string, status int) {
	if s, ok := a.serverFor(w, r, c, id); ok {
		if s.Role == "" {
			s.Channels = nil // what's inside is for members
		}
		writeJSON(w, status, s)
	}
}

func (a *API) server(w http.ResponseWriter, r *http.Request, c *caller) {
	a.writeServer(w, r, c, r.PathValue("id"), http.StatusOK)
}

// serverAdmin: the server, if the caller runs it (owner or admin).
func (a *API) serverAdmin(w http.ResponseWriter, r *http.Request, c *caller, id string) (*store.Server, bool) {
	s, ok := a.serverFor(w, r, c, id)
	if !ok {
		return nil, false
	}
	if s.Role != "owner" && s.Role != "admin" {
		forbidden(w, "adminsOnly", "Only the server's admins can do that.")
		return nil, false
	}
	return s, true
}

func (a *API) publishServer(ctx context.Context, serverID string) {
	if ids, err := a.st.ServerMemberIDs(ctx, serverID); err == nil {
		a.hub.Publish(ctx, live.Event{To: ids, Type: "server", ServerID: serverID})
	}
}

func (a *API) updateServer(w http.ResponseWriter, r *http.Request, c *caller) {
	s, ok := a.serverAdmin(w, r, c, r.PathValue("id"))
	if !ok {
		return
	}
	var in serverIn
	if !readJSON(w, r, &in) || !in.check(w) {
		return
	}
	if err := a.st.UpdateServer(r.Context(), s.ID, in.Name, in.Description, in.Open, in.Approval); err != nil {
		serverError(w, r, err)
		return
	}
	a.publishServer(r.Context(), s.ID)
	a.writeServer(w, r, c, s.ID, http.StatusOK)
}

func (a *API) deleteServer(w http.ResponseWriter, r *http.Request, c *caller) {
	s, ok := a.serverFor(w, r, c, r.PathValue("id"))
	if !ok {
		return
	}
	if s.Role != "owner" {
		forbidden(w, "ownerDeletes", "Only the server's owner can delete it.")
		return
	}
	ids, _ := a.st.ServerMemberIDs(r.Context(), s.ID)
	if err := a.st.DeleteServer(r.Context(), s.ID); err != nil {
		serverError(w, r, err)
		return
	}
	a.hub.Publish(r.Context(), live.Event{To: ids, Type: "server", ServerID: s.ID})
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) joinServer(w http.ResponseWriter, r *http.Request, c *caller) {
	s, ok := a.serverFor(w, r, c, r.PathValue("id"))
	if !ok {
		return
	}
	switch {
	case s.Role != "":
	case s.Approval:
		// Asks to join; its owner and admins say yes or no.
		if err := a.st.RequestToJoin(r.Context(), s.ID, c.user.ID); err != nil {
			serverError(w, r, err)
			return
		}
		a.publishToAdmins(r.Context(), s.ID)
	default:
		if err := a.st.JoinServer(r.Context(), s.ID, []string{c.user.ID}); err != nil {
			serverError(w, r, err)
			return
		}
		a.publishServer(r.Context(), s.ID)
	}
	a.writeServer(w, r, c, s.ID, http.StatusOK)
}

// publishToAdmins: its owner and admins see the number waiting change.
func (a *API) publishToAdmins(ctx context.Context, serverID string) {
	if ids, err := a.st.ServerAdminIDs(ctx, serverID); err == nil {
		a.hub.Publish(ctx, live.Event{To: ids, Type: "server", ServerID: serverID})
	}
}

// DELETE /api/servers/{id}/join: no longer waiting to join.
func (a *API) withdrawJoinRequest(w http.ResponseWriter, r *http.Request, c *caller) {
	s, ok := a.serverFor(w, r, c, r.PathValue("id"))
	if !ok {
		return
	}
	if had, err := a.st.DropJoinRequest(r.Context(), s.ID, c.user.ID); err != nil {
		serverError(w, r, err)
		return
	} else if had {
		a.publishToAdmins(r.Context(), s.ID)
	}
	a.writeServer(w, r, c, s.ID, http.StatusOK)
}

// GET /api/servers/{id}/requests: who's waiting (owner and admins).
func (a *API) joinRequests(w http.ResponseWriter, r *http.Request, c *caller) {
	s, ok := a.serverAdmin(w, r, c, r.PathValue("id"))
	if !ok {
		return
	}
	users, err := a.st.JoinRequests(r.Context(), s.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	for i := range users {
		users[i].ShowEmailTo(c.user, c.org.Personal)
	}
	writeJSON(w, http.StatusOK, users)
}

// POST /api/servers/{id}/requests/{user} {approve}: in, or not.
func (a *API) answerJoinRequest(w http.ResponseWriter, r *http.Request, c *caller) {
	s, ok := a.serverAdmin(w, r, c, r.PathValue("id"))
	if !ok {
		return
	}
	var in struct {
		Approve bool `json:"approve"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	user := r.PathValue("user")
	var had bool
	var err error
	if in.Approve {
		had, err = a.st.ApproveJoinRequest(r.Context(), s.ID, user)
	} else {
		had, err = a.st.DropJoinRequest(r.Context(), s.ID, user)
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	if !had {
		storeError(w, r, store.ErrNotFound)
		return
	}
	if in.Approve {
		a.publishServer(r.Context(), s.ID) // members, them included
	} else {
		a.publishToAdmins(r.Context(), s.ID)
		a.hub.Publish(r.Context(), live.Event{To: []string{user}, Type: "server", ServerID: s.ID})
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) leaveServer(w http.ResponseWriter, r *http.Request, c *caller) {
	s, ok := a.serverFor(w, r, c, r.PathValue("id"))
	if !ok {
		return
	}
	if s.Role == "owner" {
		invalid(w, "ownerLeaving", "You own this server: delete it instead, or make someone else its owner.")
		return
	}
	if err := a.st.LeaveServer(r.Context(), s.ID, c.user.ID); err != nil {
		serverError(w, r, err)
		return
	}
	a.publishServer(r.Context(), s.ID)
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) serverMembers(w http.ResponseWriter, r *http.Request, c *caller) {
	s, ok := a.serverFor(w, r, c, r.PathValue("id"))
	if !ok {
		return
	}
	users, roles, err := a.st.ServerMembers(r.Context(), s.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	type member struct {
		store.User
		Role string `json:"role"`
	}
	out := make([]member, len(users))
	for i := range users {
		out[i] = member{users[i], roles[i]}
	}
	writeJSON(w, http.StatusOK, out)
}

// addServerMembers: admins add people from the server's organisation.
func (a *API) addServerMembers(w http.ResponseWriter, r *http.Request, c *caller) {
	s, ok := a.serverAdmin(w, r, c, r.PathValue("id"))
	if !ok {
		return
	}
	var in struct {
		UserIDs []string `json:"userIds"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ids := uniqueIDs(in.UserIDs, c.user.ID)
	for _, id := range ids {
		u, err := a.st.User(r.Context(), id)
		if err != nil || u.OrganisationID != s.OrganisationID {
			problem(w, http.StatusForbidden, "no_permission", "sameOrganisation", "You can only add people from "+c.org.Name+".", map[string]any{"organisation": c.org.Name})
			return
		}
	}
	if err := a.st.JoinServer(r.Context(), s.ID, ids); err != nil {
		serverError(w, r, err)
		return
	}
	a.publishServer(r.Context(), s.ID)
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) setServerRole(w http.ResponseWriter, r *http.Request, c *caller) {
	s, ok := a.serverFor(w, r, c, r.PathValue("id"))
	if !ok {
		return
	}
	if s.Role != "owner" {
		forbidden(w, "ownerChoosesAdmins", "Only the server's owner can choose its admins.")
		return
	}
	var in struct {
		Role string `json:"role"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Role != "admin" && in.Role != "member" {
		invalid(w, "chooseRole", "Choose admin or member.")
		return
	}
	if err := a.st.SetServerRole(r.Context(), s.ID, r.PathValue("user"), in.Role); err != nil {
		serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) removeServerMember(w http.ResponseWriter, r *http.Request, c *caller) {
	s, ok := a.serverAdmin(w, r, c, r.PathValue("id"))
	if !ok {
		return
	}
	if err := a.st.LeaveServer(r.Context(), s.ID, r.PathValue("user")); err != nil {
		serverError(w, r, err)
		return
	}
	a.publishServer(r.Context(), s.ID)
	w.WriteHeader(http.StatusNoContent)
}

func channelName(w http.ResponseWriter, r *http.Request) (string, bool) {
	var in struct {
		Name string `json:"name"`
	}
	if !readJSON(w, r, &in) {
		return "", false
	}
	name := strings.ToLower(strings.Join(strings.Fields(in.Name), "-"))
	if name == "" || utf8.RuneCountInString(name) > 60 {
		invalid(w, "channelName", "Give the channel a name (up to 60 characters).")
		return "", false
	}
	return name, true
}

func (a *API) createChannel(w http.ResponseWriter, r *http.Request, c *caller) {
	s, ok := a.serverAdmin(w, r, c, r.PathValue("id"))
	if !ok {
		return
	}
	name, ok := channelName(w, r)
	if !ok {
		return
	}
	ch, err := a.st.CreateChannel(r.Context(), s.ID, name)
	if err != nil {
		serverError(w, r, err)
		return
	}
	a.publishServer(r.Context(), s.ID)
	writeJSON(w, http.StatusCreated, ch)
}

// channelFor: the channel, and its server, if the caller is in the server.
func (a *API) channelFor(w http.ResponseWriter, r *http.Request, c *caller) (*store.Channel, *store.Server, bool) {
	ch, err := a.st.Channel(r.Context(), r.PathValue("id"))
	if err != nil {
		storeError(w, r, err)
		return nil, nil, false
	}
	s, ok := a.serverFor(w, r, c, ch.ServerID)
	if !ok {
		return nil, nil, false
	}
	if s.Role == "" {
		forbidden(w, "joinFirst", "Join the server to see its channels.")
		return nil, nil, false
	}
	return ch, s, true
}

func (a *API) renameChannel(w http.ResponseWriter, r *http.Request, c *caller) {
	ch, s, ok := a.channelFor(w, r, c)
	if !ok {
		return
	}
	if s.Role == "member" {
		forbidden(w, "adminsOnly", "Only the server's admins can do that.")
		return
	}
	name, ok := channelName(w, r)
	if !ok {
		return
	}
	if err := a.st.RenameChannel(r.Context(), ch.ID, name); err != nil {
		serverError(w, r, err)
		return
	}
	a.publishServer(r.Context(), s.ID)
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) deleteChannel(w http.ResponseWriter, r *http.Request, c *caller) {
	ch, s, ok := a.channelFor(w, r, c)
	if !ok {
		return
	}
	if s.Role == "member" {
		forbidden(w, "adminsOnly", "Only the server's admins can do that.")
		return
	}
	if len(s.Channels) <= 1 {
		invalid(w, "lastChannel", "A server needs at least one channel.")
		return
	}
	if err := a.st.DeleteChannel(r.Context(), ch.ID); err != nil {
		serverError(w, r, err)
		return
	}
	a.publishServer(r.Context(), s.ID)
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) channelMessages(w http.ResponseWriter, r *http.Request, c *caller) {
	ch, _, ok := a.channelFor(w, r, c)
	if !ok {
		return
	}
	ms, err := a.st.ChannelMessages(r.Context(), ch.ID, before(r), limit(r, 50, 100))
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, a.linkMessages(r.Context(), c.user.ID, ms))
}

func (a *API) sendChannelMessage(w http.ResponseWriter, r *http.Request, c *caller) {
	ch, s, ok := a.channelFor(w, r, c)
	if !ok {
		return
	}
	body, att, replyTo, ok := a.readMessage(w, r, c)
	if !ok {
		return
	}
	levels, err := a.st.ServerNotifyLevels(r.Context(), s.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	// Anyone in the server can be @mentioned there (others as anywhere else).
	m, err := a.st.AddMessage(r.Context(), nil, &ch.ID, c.user.ID, body, att, a.mentionsIn(r.Context(), c, body, levels), replyTo)
	if err != nil {
		serverError(w, r, err)
		return
	}
	ids := make([]string, 0, len(levels))
	for id := range levels {
		ids = append(ids, id)
	}
	a.hub.Publish(r.Context(), live.Event{To: ids, Type: "message", ServerID: s.ID, ChannelID: ch.ID, MessageID: m.ID})
	// Who's told, by what they've chosen for the server: those it mentions
	// and whoever it replies to (unless they chose nothing), and everyone
	// else who chose every message.
	heard := func(id string) bool { l, ok := levels[id]; return ok && l != "none" && id != c.user.ID }
	snippet, kind := preview(m)
	where, url, tag := s.Name+" #"+ch.Name, "/servers/"+s.ID+"/"+ch.ID, "channel-"+ch.ID
	var mentioned []string
	for _, id := range m.MentionIDs {
		if heard(id) {
			mentioned = append(mentioned, id)
		}
	}
	a.notifyMentions(c, mentioned, where, englishText(snippet, kind), url, tag)
	told := slices.Clone(mentioned)
	if m.ReplyTo != nil && m.ReplyTo.AuthorID != "" && !slices.Contains(told, m.ReplyTo.AuthorID) && heard(m.ReplyTo.AuthorID) {
		a.notifyReply(r.Context(), c, m, m.ReplyTo.AuthorID, where, url, tag)
		told = append(told, m.ReplyTo.AuthorID)
	}
	var everything []string
	for id, l := range levels {
		if l == "all" && heard(id) && !slices.Contains(told, id) {
			everything = append(everything, id)
		}
	}
	a.notifyChannel(r.Context(), c, m, everything, where, url, tag)
	writeJSON(w, http.StatusCreated, a.linkMessage(r.Context(), c.user.ID, m))
}

// ── Typing ──────────────────────────────────────────────────────────────

// The app calls these every few seconds while someone's writing a message;
// the others in the chat or channel see "… is typing" until a few seconds
// after the last one (or their message arrives).

func (a *API) chatTyping(w http.ResponseWriter, r *http.Request, c *caller) {
	id, ok := a.inChat(w, r, c)
	if !ok {
		return
	}
	if ids, err := a.st.ChatMemberIDs(r.Context(), id); err == nil {
		a.hub.Publish(r.Context(), live.Event{To: others(ids, c.user.ID), Type: "typing", ChatID: id, UserID: c.user.ID, UserName: c.user.Name})
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) channelTyping(w http.ResponseWriter, r *http.Request, c *caller) {
	ch, s, ok := a.channelFor(w, r, c)
	if !ok {
		return
	}
	if ids, err := a.st.ServerMemberIDs(r.Context(), s.ID); err == nil {
		a.hub.Publish(r.Context(), live.Event{To: others(ids, c.user.ID), Type: "typing", ServerID: s.ID, ChannelID: ch.ID, UserID: c.user.ID, UserName: c.user.Name})
	}
	w.WriteHeader(http.StatusNoContent)
}

// others: ids without me.
func others(ids []string, me string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id != me {
			out = append(out, id)
		}
	}
	return out
}

// ── One message ─────────────────────────────────────────────────────────

// messageFor: a message the caller may see, whether they may delete it (theirs,
// or they run its server), and who to tell when it changes.
func (a *API) messageFor(w http.ResponseWriter, r *http.Request, c *caller) (*store.Message, bool, live.Event, bool) {
	m, err := a.st.MessageByID(r.Context(), r.PathValue("id"))
	if err != nil {
		storeError(w, r, err)
		return nil, false, live.Event{}, false
	}
	mine := m.Author != nil && m.Author.ID == c.user.ID
	e := live.Event{Type: "message", MessageID: m.ID}
	switch {
	case m.ChatID != nil:
		ok, err := a.st.InChat(r.Context(), *m.ChatID, c.user.ID)
		if err != nil || !ok {
			storeError(w, r, errors.Join(err, store.ErrNotFound))
			return nil, false, e, false
		}
		e.ChatID = *m.ChatID
		e.To, _ = a.st.ChatMemberIDs(r.Context(), *m.ChatID)
		return m, mine, e, true
	default:
		ch, err := a.st.Channel(r.Context(), *m.ChannelID)
		if err != nil {
			storeError(w, r, err)
			return nil, false, e, false
		}
		role, err := a.st.ServerRole(r.Context(), ch.ServerID, c.user.ID)
		if err != nil || role == "" {
			storeError(w, r, errors.Join(err, store.ErrNotFound))
			return nil, false, e, false
		}
		e.ServerID, e.ChannelID = ch.ServerID, ch.ID
		e.To, _ = a.st.ServerMemberIDs(r.Context(), ch.ServerID)
		return m, mine || role == "owner" || role == "admin", e, true
	}
}

func (a *API) message(w http.ResponseWriter, r *http.Request, c *caller) {
	m, _, _, ok := a.messageFor(w, r, c)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, a.linkMessage(r.Context(), c.user.ID, m))
}

func (a *API) editMessage(w http.ResponseWriter, r *http.Request, c *caller) {
	m, _, e, ok := a.messageFor(w, r, c)
	if !ok {
		return
	}
	// Their organisation decides who can edit, and for how long (Keston
	// Admin → Apps → Keston Social).
	if m.Author == nil || m.Author.ID != c.user.ID {
		forbidden(w, "editOwn", "You can only edit your own messages.")
		return
	}
	if !c.user.Abilities.Edit {
		forbidden(w, "editNotAllowed", "Your organisation doesn't let you edit messages.")
		return
	}
	if !c.user.Abilities.CanEditNow(m.CreatedAt, time.Now()) {
		forbidden(w, "editTooLate", "It's too late to edit this message.")
		return
	}
	var in messageIn
	if !readJSON(w, r, &in) {
		return
	}
	body := strings.TrimSpace(in.Body)
	if utf8.RuneCountInString(body) > 4000 {
		invalid(w, "messageTooLong", "Messages can be up to 4,000 characters.")
		return
	}
	if err := a.st.EditMessage(r.Context(), m.ID, c.user.ID, body, a.mentionsIn(r.Context(), c, body, a.membersOf(r.Context(), m.ChatID, m.ChannelID))); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			forbidden(w, "editOwn", "You can only edit your own messages.")
			return
		}
		serverError(w, r, err)
		return
	}
	a.hub.Publish(r.Context(), e)
	a.message(w, r, c)
}

func (a *API) deleteMessage(w http.ResponseWriter, r *http.Request, c *caller) {
	m, canDelete, e, ok := a.messageFor(w, r, c)
	if !ok {
		return
	}
	if !canDelete {
		forbidden(w, "deleteOwnMessages", "You can only delete your own messages.")
		return
	}
	if err := a.st.DeleteMessage(r.Context(), m.ID); err != nil {
		serverError(w, r, err)
		return
	}
	a.hub.Publish(r.Context(), e)
	w.WriteHeader(http.StatusNoContent)
}
