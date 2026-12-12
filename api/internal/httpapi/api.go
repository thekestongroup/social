// Package httpapi is Keston Social's API, at /api (and the files people
// upload, at /media). Every /api call needs a Keston ID access token for the
// "social" app; what someone may see and do depends on their organisation's
// settings (organisations in the store).
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/thekestongroup/id/kit/auth"
	"github.com/thekestongroup/social/api/internal/appsettings"
	"github.com/thekestongroup/social/api/internal/linkpreview"
	"github.com/thekestongroup/social/api/internal/live"
	"github.com/thekestongroup/social/api/internal/media"
	"github.com/thekestongroup/social/api/internal/push"
	"github.com/thekestongroup/social/api/internal/store"
)

type API struct {
	st       *store.Store
	hub      *live.Hub
	files    media.Storage
	signer   media.Signer
	verifier *auth.Verifier
	// Keston ID, for people's names and pictures (its address from here).
	idURL    string
	giphyKey string
	client   *http.Client

	// Called when a video's waiting to be processed (starts the worker job).
	processing func()
	push       *push.Sender
	previewer  *linkpreview.Fetcher

	msgLimit     *rateLimiter
	postLimit    *rateLimiter
	uploadLimit  *rateLimiter
	reactLimit   *rateLimiter
	previewLimit *rateLimiter

	mu   sync.Mutex
	seen map[string]time.Time // when each person's profile was last refreshed
}

type Options struct {
	Store    *store.Store
	Hub      *live.Hub
	Files    media.Storage
	Signer   media.Signer
	Verifier *auth.Verifier
	IDURL    string
	GiphyKey string
	// Processing: called when a video's waiting to be processed. Optional.
	Processing func()
	// Push: sends notifications. Nil: none.
	Push *push.Sender
}

func New(o Options) *API {
	a := &API{st: o.Store, hub: o.Hub, files: o.Files, signer: o.Signer, verifier: o.Verifier,
		idURL: strings.TrimRight(o.IDURL, "/"), giphyKey: o.GiphyKey, client: &http.Client{Timeout: 10 * time.Second},
		seen: map[string]time.Time{}, processing: o.Processing, push: o.Push, previewer: linkpreview.New(),
		msgLimit:     newRateLimiter(60, time.Minute),
		postLimit:    newRateLimiter(20, time.Minute),
		uploadLimit:  newRateLimiter(30, time.Minute),
		reactLimit:   newRateLimiter(60, time.Minute),
		previewLimit: newRateLimiter(60, time.Minute),
	}
	if a.processing == nil {
		a.processing = func() {}
	}
	return a
}

// Handler: the API's routes, under /api, and /media.
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	h := func(pattern string, f func(w http.ResponseWriter, r *http.Request, c *caller)) {
		mux.Handle(pattern, auth.Middleware(a.verifier)(a.withCaller(f)))
	}

	h("GET /api/me", a.me)
	h("GET /api/me/privacy", a.privacy)
	h("PUT /api/me/privacy", a.setPrivacy)
	h("PUT /api/me/preferences", a.setPreferences)
	h("PUT /api/me/notification-prompt", a.setNotificationPrompt)
	h("POST /api/me/presence", a.setPresence)
	h("GET /api/push", a.pushKey)
	h("POST /api/push/subscriptions", a.subscribePush)
	h("DELETE /api/push/subscriptions", a.unsubscribePush)
	h("GET /api/presence", a.presence)
	h("GET /api/nicknames", a.nicknames)
	h("PUT /api/nicknames/{id}", a.setNickname)
	h("GET /api/launcher", a.launcher)
	h("GET /api/people", a.searchPeople)
	h("GET /api/people/{id}", a.person)
	h("PUT /api/people/{id}/follow", a.follow)
	h("PUT /api/people/{id}/block", a.block)
	h("GET /api/blocks", a.blocks)

	h("GET /api/chats", a.chats)
	h("POST /api/chats", a.createChat)
	h("GET /api/chats/{id}", a.chat)
	h("PATCH /api/chats/{id}", a.updateChat)
	h("POST /api/chats/{id}/members", a.addChatMembers)
	h("DELETE /api/chats/{id}/members/me", a.leaveChat)
	h("DELETE /api/chats/{id}/members/{user}", a.removeChatMember)
	h("PUT /api/chats/{id}/members/{user}", a.setChatRole)
	h("GET /api/chats/{id}/messages", a.chatMessages)
	h("POST /api/chats/{id}/messages", a.limitUser(a.msgLimit, a.sendChatMessage))
	h("POST /api/chats/{id}/read", a.readChat)
	h("POST /api/chats/{id}/close", a.closeChat)
	h("DELETE /api/chats/{id}/close", a.closeChat)
	h("PUT /api/chats/{id}/mute", a.muteChat)
	h("DELETE /api/chats/{id}/mute", a.muteChat)
	h("GET /api/notifications", a.notifications)
	h("POST /api/notifications/read", a.readNotifications)
	h("DELETE /api/notifications", a.clearNotifications)
	h("POST /api/chats/{id}/typing", a.chatTyping)

	h("GET /api/servers", a.servers)
	h("GET /api/servers/discover", a.discoverServers)
	h("POST /api/servers", a.createServer)
	h("GET /api/servers/{id}", a.server)
	h("PATCH /api/servers/{id}", a.updateServer)
	h("DELETE /api/servers/{id}", a.deleteServer)
	h("POST /api/servers/{id}/join", a.joinServer)
	h("DELETE /api/servers/{id}/join", a.withdrawJoinRequest)
	h("GET /api/servers/{id}/requests", a.joinRequests)
	h("POST /api/servers/{id}/requests/{user}", a.answerJoinRequest)
	h("POST /api/servers/{id}/leave", a.leaveServer)
	h("GET /api/servers/{id}/members", a.serverMembers)
	h("GET /api/servers/{id}/invites", a.serverInvites)
	h("POST /api/servers/{id}/invites", a.createServerInvite)
	h("DELETE /api/servers/{id}/invites/{code}", a.revokeServerInvite)
	h("GET /api/invites/{code}", a.invitePreview)
	h("POST /api/invites/{code}/join", a.joinByInvite)
	h("PUT /api/servers/{id}/notifications", a.setServerNotify)
	h("POST /api/channels/{id}/read", a.readChannel)
	h("POST /api/servers/{id}/members", a.addServerMembers)
	h("PUT /api/servers/{id}/members/{user}", a.setServerRole)
	h("DELETE /api/servers/{id}/members/{user}", a.removeServerMember)
	h("POST /api/servers/{id}/channels", a.createChannel)
	h("PATCH /api/channels/{id}", a.renameChannel)
	h("DELETE /api/channels/{id}", a.deleteChannel)
	h("GET /api/channels/{id}/messages", a.channelMessages)
	h("POST /api/channels/{id}/messages", a.limitUser(a.msgLimit, a.sendChannelMessage))
	h("POST /api/channels/{id}/typing", a.channelTyping)

	h("GET /api/messages/{id}", a.message)
	h("PATCH /api/messages/{id}", a.editMessage)
	h("DELETE /api/messages/{id}", a.deleteMessage)

	h("GET /api/posts", a.posts)
	h("GET /api/bookmarks", a.bookmarks)
	h("POST /api/posts", a.limitUser(a.postLimit, a.createPost))
	h("GET /api/posts/{id}", a.post)
	h("PATCH /api/posts/{id}", a.editPost)
	h("DELETE /api/posts/{id}", a.deletePost)
	h("PUT /api/posts/{id}/like", a.like)
	h("PUT /api/posts/{id}/repost", a.repost)
	h("PUT /api/posts/{id}/bookmark", a.bookmark)
	h("PUT /api/posts/{id}/reactions/{emoji}", a.limitUser(a.reactLimit, a.reactToPost))
	h("DELETE /api/posts/{id}/reactions/{emoji}", a.reactToPost)
	h("GET /api/me/reactions", a.favouriteReactions)
	h("PUT /api/messages/{id}/reactions/{emoji}", a.limitUser(a.reactLimit, a.reactToMessage))
	h("DELETE /api/messages/{id}/reactions/{emoji}", a.reactToMessage)
	h("PUT /api/messages/{id}/listens/{mediaId}", a.listenToMessage)

	h("POST /api/media", a.limitUser(a.uploadLimit, a.upload))
	h("POST /api/uploads", a.limitUser(a.uploadLimit, a.startUpload))
	h("GET /api/uploads/{id}", a.uploadStatus)
	h("PUT /api/uploads/{id}/parts/{n}", a.uploadPart)
	h("POST /api/uploads/{id}/complete", a.completeUpload)
	h("GET /api/gifs/favourites", a.gifFavourites)
	h("PUT /api/gifs/favourites", a.favouriteGif)
	h("GET /api/link-preview", a.limitUser(a.previewLimit, a.linkPreview))
	h("GET /api/events", a.events)

	mux.HandleFunc("GET /media/{id}", a.serveMedia)
	mux.HandleFunc("GET /media/{id}/{token}/{file...}", a.serveMediaFile)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		problem(w, http.StatusNotFound, "not_found", "nothingHere", "There's nothing here.", nil)
	})
	return mux
}

// ── Who's calling ───────────────────────────────────────────────────────

type caller struct {
	claims *auth.Claims
	user   *store.User
	org    *store.Organisation
}

func (c *caller) viewer() store.Viewer {
	return store.Viewer{UserID: c.user.ID, OrganisationID: c.org.ID, Public: c.user.Abilities.Public}
}

// withCaller loads who's calling, refreshing their name, picture and
// organisation from Keston ID when they're new or it's been a while.
func (a *API) withCaller(f func(w http.ResponseWriter, r *http.Request, c *caller)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims := auth.FromContext(r.Context())
		if claims.Organisation == "" {
			forbidden(w, "kestonAccount", "Sign in with a Keston account to use Keston Social.")
			return
		}
		a.mu.Lock()
		last := a.seen[claims.Subject]
		a.mu.Unlock()
		// Every few minutes: settings changed in Keston Admin apply "within a
		// few minutes". And on every page load (/api/me), so a name or picture
		// just changed in Keston ID shows as soon as Social is reloaded.
		if time.Since(last) > 5*time.Minute || r.URL.Path == "/api/me" {
			if err := a.refreshProfile(r, claims); err != nil {
				// Keston ID is unreachable: carry on with what we have, if anything.
				slog.Warn("refresh profile", "user", claims.Subject, "error", err)
			} else {
				a.mu.Lock()
				now := time.Now()
				a.seen[claims.Subject] = now
				if len(a.seen) > 10000 {
					for id, t := range a.seen {
						if now.Sub(t) > 10*time.Minute {
							delete(a.seen, id)
						}
					}
				}
				a.mu.Unlock()
			}
		}
		u, err := a.st.User(r.Context(), claims.Subject)
		if errors.Is(err, store.ErrNotFound) {
			problem(w, http.StatusServiceUnavailable, "unavailable", "idUnavailable", "We couldn't reach Keston ID. Try again in a moment.", nil)
			return
		}
		if err != nil {
			serverError(w, r, err)
			return
		}
		org, err := a.st.Organisation(r.Context(), u.OrganisationID)
		if err != nil {
			serverError(w, r, err)
			return
		}
		f(w, r, &caller{claims: claims, user: u, org: org})
	})
}

// refreshProfile asks Keston ID who the caller is (with their own token).
func (a *API) refreshProfile(r *http.Request, claims *auth.Claims) error {
	var me struct {
		User struct {
			ID           string `json:"id"`
			Name         string `json:"name"`
			Handle       string `json:"handle"`
			Email        string `json:"email"`
			Organisation string `json:"organisation"`
			Personal     bool   `json:"personal"`
		} `json:"user"`
	}
	if err := a.idGet(r, "/v1/me", &me); err != nil {
		return err
	}
	var info struct {
		Picture string `json:"picture"`
	}
	_ = a.idGet(r, "/userinfo", &info) // a picture is a nice-to-have
	if me.User.ID != claims.Subject {
		return errors.New("keston id: /v1/me is someone else")
	}
	name := me.User.Organisation
	if me.User.Personal {
		name = "Personal"
	}
	changed, err := a.st.SaveProfile(r.Context(), store.Profile{ID: claims.Subject, OrganisationID: claims.Organisation,
		OrganisationName: name, Personal: me.User.Personal, Name: me.User.Name, Handle: me.User.Handle, Email: me.User.Email,
		Picture: info.Picture})
	if err != nil {
		return err
	}
	// A new name or picture: shown straight away to everyone who sees them
	// (and on their own other devices).
	if changed {
		if ids, err := a.st.SeenBy(r.Context(), claims.Subject); err == nil {
			a.hub.Publish(r.Context(), live.Event{To: ids, Type: "profile", UserID: claims.Subject})
		}
	}
	// What they can do, from their organisation's settings (Keston Admin →
	// Apps → Keston Social). If Keston ID won't say, what we had stands.
	var settings appsettings.Resolved
	if err := a.idGet(r, "/v1/me/app-settings", &settings); err != nil {
		slog.Warn("app settings", "user", claims.Subject, "error", err)
		return nil
	}
	return a.st.SaveAbilities(r.Context(), claims.Subject, settings.Apply())
}

func (a *API) idGet(r *http.Request, path string, out any) error {
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, a.idURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", r.Header.Get("Authorization"))
	req.Header.Set("Accept", "application/json")
	forwardClient(req, r)
	res, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New("keston id: " + path + ": " + res.Status)
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// forwardClient passes on who's asking, so Keston ID applies its rules
// (an app allowed only from the office, say) to them rather than to this
// server. Over the environment's internal network Keston ID trusts these
// headers from Cloudflare (which always sets CF-Connecting-IP) and the
// ingress; over the public address Cloudflare would overwrite them.
func forwardClient(out, in *http.Request) {
	for _, h := range []string{"CF-Connecting-IP", "X-Forwarded-For"} {
		if v := in.Header.Get(h); v != "" {
			out.Header.Set(h, v)
		}
	}
}

// syncColleagues adds the people in the caller's organisation that match q
// from Keston ID's directory, so they can be found (and messaged) before
// they've opened Keston Social. Best effort: if Keston ID won't say (a
// guest, say), the search has whoever Social already knows.
func (a *API) syncColleagues(r *http.Request, c *caller, q string) {
	var page struct {
		People []struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Email  string `json:"email"`
			Handle string `json:"handle"`
			Avatar string `json:"avatar"`
		} `json:"people"`
	}
	if err := a.idGet(r, "/v1/me/directory?"+url.Values{"q": {q}, "limit": {"50"}}.Encode(), &page); err != nil {
		slog.WarnContext(r.Context(), "directory", "err", err)
		return
	}
	people := make([]store.Colleague, 0, len(page.People))
	for _, p := range page.People {
		people = append(people, store.Colleague{ID: p.ID, Name: p.Name, Handle: p.Handle, Email: p.Email, Picture: p.Avatar})
	}
	if err := a.st.SaveColleagues(r.Context(), c.org.ID, people); err != nil {
		slog.ErrorContext(r.Context(), "save colleagues", "err", err)
	}
}

// ── Me, my organisation, people ─────────────────────────────────────────

func (a *API) me(w http.ResponseWriter, r *http.Request, c *caller) {
	// GIF search: the app calls Giphy itself (Giphy requires searches from
	// the browser), with this key, rated for everyone at work and PG-13 for
	// personal accounts. Giphy's web keys are public by design.
	var giphy map[string]string
	if a.giphyKey != "" {
		rating := "g"
		if c.org.Personal {
			rating = "pg-13"
		}
		giphy = map[string]string{"key": a.giphyKey, "rating": rating}
	}
	// Your own address is yours to see (the account menu shows it), whatever
	// your organisation shows colleagues.
	self := *c.user
	self.ShownEmail = self.Email
	noPrompt, err := a.st.NoNotificationPrompt(r.Context(), c.user.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	prefs, err := a.st.Preferences(r.Context(), c.user.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"giphy": giphy,
		// They said "No, don't ask me again" to turning notifications on.
		"noNotificationPrompt": noPrompt,
		// Their own choices for how the app works (PUT /api/me/preferences).
		"preferences":  prefs,
		"user":         &self,
		"organisation": c.org,
		// What they can do here, from their organisation's settings (Keston
		// Admin → Apps → Keston Social). editWindow: seconds after sending
		// a message it can be edited; 0 is any time.
		"can": map[string]any{
			"outside":    c.user.Abilities.Outside,
			"public":     c.user.Abilities.Public,
			"edit":       c.user.Abilities.Edit,
			"editWindow": c.user.Abilities.EditWindowSeconds(),
			"gifs":       a.giphyKey != "",
			// The emoji they may react with, or null for any.
			"reactions": c.user.Abilities.Reactions(),
		},
	})
}

// launcher: the Keston apps the caller can use, from Keston ID (for the app
// launcher in the header).
func (a *API) launcher(w http.ResponseWriter, r *http.Request, c *caller) {
	var apps json.RawMessage
	if err := a.idGet(r, "/v1/me/launcher", &apps); err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, apps)
}

func (a *API) searchPeople(w http.ResponseWriter, r *http.Request, c *caller) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if !c.org.Personal {
		a.syncColleagues(r, c, q)
	}
	var nicknameIDs []string
	if trimmed := strings.TrimPrefix(strings.ToLower(q), "@"); trimmed != "" {
		var nicks []struct {
			UserID   string `json:"userId"`
			Nickname string `json:"nickname"`
		}
		if err := a.idGet(r, "/v1/me/nicknames", &nicks); err == nil {
			for _, n := range nicks {
				if strings.Contains(strings.ToLower(n.Nickname), trimmed) {
					nicknameIDs = append(nicknameIDs, n.UserID)
				}
			}
		}
	}
	people, err := a.st.SearchPeople(r.Context(), c.user, q, nicknameIDs, 50)
	if err != nil {
		serverError(w, r, err)
		return
	}
	// ?mentionable=1: only people the caller may @mention (with a username).
	if r.URL.Query().Get("mentionable") == "1" {
		keep := people[:0]
		for i := range people {
			if ok, err := a.st.MayMention(r.Context(), c.user, &people[i]); err == nil && ok && people[i].Handle != "" {
				keep = append(keep, people[i])
			}
		}
		people = keep
	}
	for i := range people {
		people[i].ShowEmailTo(c.user, c.org.Personal)
	}
	writeJSON(w, http.StatusOK, people)
}

// visibleUser: someone the caller may see (their organisation, or anyone
// reachable from outside if both sides allow it, or anyone whose public
// posts they can see).
func (a *API) visibleUser(r *http.Request, c *caller, id string) (*store.User, bool, error) {
	u, err := a.st.User(r.Context(), id)
	if err != nil {
		return nil, false, err
	}
	if blockedByThem, err := a.st.BlockedBy(r.Context(), id, c.user.ID); err != nil {
		return nil, false, err
	} else if blockedByThem {
		return nil, false, store.ErrNotFound
	}
	if u.OrganisationID == c.org.ID {
		return u, true, nil
	}
	canContact := store.CanContact(c.user, u)
	if !canContact && !(c.user.Abilities.Public && u.Abilities.Public) {
		return nil, false, store.ErrNotFound
	}
	return u, canContact, nil
}

func (a *API) person(w http.ResponseWriter, r *http.Request, c *caller) {
	u, canMessage, err := a.visibleUser(r, c, r.PathValue("id"))
	if err != nil {
		storeError(w, r, err)
		return
	}
	blocked, err := a.st.BlockedBy(r.Context(), c.user.ID, u.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	counts, err := a.st.FollowCounts(r.Context(), c.user.ID, u.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	u.ShowEmailTo(c.user, c.org.Personal)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":       u,
		"follows":    counts,
		"canMessage": canMessage && !blocked && u.ID != c.user.ID,
		"blocked":    blocked,
	})
}

func (a *API) follow(w http.ResponseWriter, r *http.Request, c *caller) {
	var in struct {
		On bool `json:"on"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	u, _, err := a.visibleUser(r, c, r.PathValue("id"))
	if err != nil {
		storeError(w, r, err)
		return
	}
	if u.ID == c.user.ID {
		problem(w, http.StatusBadRequest, "invalid", "followYourself", "You can't follow yourself.", nil)
		return
	}
	if in.On {
		if blocked, err := a.st.BlockedBy(r.Context(), c.user.ID, u.ID); err != nil {
			serverError(w, r, err)
			return
		} else if blocked {
			forbidden(w, "blocked", "You've blocked this person.")
			return
		}
	}
	if err := a.st.Follow(r.Context(), c.user.ID, u.ID, in.On); err != nil {
		serverError(w, r, err)
		return
	}
	counts, _ := a.st.FollowCounts(r.Context(), c.user.ID, u.ID)
	writeJSON(w, http.StatusOK, counts)
}

// ── Helpers ─────────────────────────────────────────────────────────────

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
		problem(w, http.StatusBadRequest, "invalid", "badRequest", "That request wasn't valid JSON.", nil)
		return false
	}
	return true
}

func serverError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	slog.Error("server error", "path", r.URL.Path, "error", err)
	problem(w, http.StatusInternalServerError, "server_error", "generic", "Something went wrong. Try again.", nil)
}

// storeError: not found and not allowed look the same, so nothing is given
// away about things the caller can't see.
func storeError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, store.ErrNotFound) || errors.Is(err, store.ErrForbidden) {
		problem(w, http.StatusNotFound, "not_found", "notFound", "That isn't here, or you can't see it.", nil)
		return
	}
	serverError(w, r, err)
}

// problem: an error for the web app to show. key names its words there
// (errors.<key> in src/locales), with values for any {placeholders};
// message is the English, for anything else that reads it.
func problem(w http.ResponseWriter, status int, code, key, message string, values map[string]any) {
	writeJSON(w, status, struct {
		Code    string         `json:"error"`
		Message string         `json:"message"`
		Key     string         `json:"key"`
		Values  map[string]any `json:"values,omitempty"`
	}{code, message, key, values})
}

func invalid(w http.ResponseWriter, key, message string) {
	problem(w, http.StatusBadRequest, "invalid", key, message, nil)
}

func forbidden(w http.ResponseWriter, key, message string) {
	problem(w, http.StatusForbidden, "no_permission", key, message, nil)
}

// keyed: an error with its words' key (see problem).
type keyed struct{ key, message string }

func (k keyed) Error() string { return k.message }

func keyOf(err error) string {
	var k keyed
	if errors.As(err, &k) {
		return k.key
	}
	return "generic"
}

// before: ?before=<RFC 3339 time>, for paging back.
func before(r *http.Request) *time.Time {
	if t, err := time.Parse(time.RFC3339Nano, r.URL.Query().Get("before")); err == nil {
		return &t
	}
	return nil
}

func limit(r *http.Request, def, max int) int {
	n, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || n <= 0 {
		return def
	}
	return min(n, max)
}

// PUT /api/me/notification-prompt {ask: false}: "No, don't ask me again" to
// turning notifications on, on every device ({ask: true} undoes it).
func (a *API) setNotificationPrompt(w http.ResponseWriter, r *http.Request, c *caller) {
	var in struct {
		Ask bool `json:"ask"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := a.st.SetNoNotificationPrompt(r.Context(), c.user.ID, !in.Ask); err != nil {
		serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
