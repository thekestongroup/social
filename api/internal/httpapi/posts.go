package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/thekestongroup/social/api/internal/text"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/thekestongroup/social/api/internal/media"
	"github.com/thekestongroup/social/api/internal/store"
)

// ── Posts: the feed, videos and Shorts ──────────────────────────────────

// linkPosts: links for the attachments, who's mentioned, and reactions (as
// viewer sees them).
func (a *API) linkPosts(ctx context.Context, viewer string, ps []store.Post) []store.Post {
	var ids, postIDs []string
	lists := make([]*json.RawMessage, len(ps))
	for i := range ps {
		lists[i] = &ps[i].Attachments
		ids = append(ids, ps[i].MentionIDs...)
		postIDs = append(postIDs, ps[i].ID)
	}
	a.withLinks(ctx, lists...)
	people := a.people(ctx, ids)
	reactions := a.reactions(ctx, store.OnPosts, postIDs, viewer)
	for i := range ps {
		ps[i].Mentions = pick(people, ps[i].MentionIDs)
		ps[i].Reactions = nonNilReactions(reactions[ps[i].ID])
	}
	return ps
}

func (a *API) linkPost(ctx context.Context, viewer string, p *store.Post) *store.Post {
	return &a.linkPosts(ctx, viewer, []store.Post{*p})[0]
}

// GET /api/posts?kind=post|video|short&following=1&author=<id>&before=<time>
func (a *API) posts(w http.ResponseWriter, r *http.Request, c *caller) {
	q := r.URL.Query()
	kind := q.Get("kind")
	if kind == "" {
		kind = "post"
	}
	if kind != "post" && kind != "video" && kind != "short" {
		invalid(w, "badRequest", "kind is post, video or short.")
		return
	}
	// ?tag=keston: posts with #keston (replies too).
	tag := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(q.Get("tag")), "#"))
	list, err := a.st.Feed(r.Context(), c.viewer(), store.FeedQuery{Kind: kind, Following: q.Get("following") == "1",
		Author: q.Get("author"), Tag: tag, Before: before(r), Limit: limit(r, 20, 50)})
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, a.linkPosts(r.Context(), c.user.ID, list))
}

func (a *API) createPost(w http.ResponseWriter, r *http.Request, c *caller) {
	var in struct {
		Kind        string       `json:"kind"`
		Title       string       `json:"title"`
		Body        string       `json:"body"`
		Attachments []attachment `json:"attachments"`
		Public      bool         `json:"public"`
		ReplyTo     *string      `json:"replyTo"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Kind == "" {
		in.Kind = "post"
	}
	body, title := strings.TrimSpace(in.Body), strings.TrimSpace(in.Title)
	if utf8.RuneCountInString(body) > 2000 {
		invalid(w, "postTooLong", "Posts can be up to 2,000 characters.")
		return
	}
	if utf8.RuneCountInString(title) > 150 {
		invalid(w, "titleTooLong", "Titles can be up to 150 characters.")
		return
	}
	att, err := a.checkAttachments(r.Context(), c.user.ID, in.Attachments)
	if err != nil {
		invalid(w, keyOf(err), err.Error())
		return
	}
	var list []attachment
	_ = json.Unmarshal(att, &list)
	videos := 0
	for _, at := range list {
		if at.Kind == "video" {
			videos++
		}
	}
	switch in.Kind {
	case "post":
		if body == "" && len(list) == 0 {
			invalid(w, "empty", "Write something or attach something.")
			return
		}
	case "video", "short":
		if videos != 1 || len(list) != 1 {
			invalid(w, "oneVideo", "Add one video.")
			return
		}
		if in.Kind == "video" && title == "" {
			invalid(w, "videoTitle", "Give the video a title.")
			return
		}
	default:
		invalid(w, "badRequest", "kind is post, video or short.")
		return
	}

	// Personal accounts' posts are public. An organisation's people post to
	// the organisation, or to everyone if they may.
	public := c.org.Personal || (in.Public && c.user.Abilities.Public)
	if in.ReplyTo != nil {
		parent, err := a.st.Post(r.Context(), c.viewer(), *in.ReplyTo)
		if err != nil {
			storeError(w, r, err)
			return
		}
		if in.Kind != "post" {
			invalid(w, "badRequest", "Replies are posts.")
			return
		}
		// A reply is seen where its post is, as far as the replier may post.
		public = parent.Public && c.user.Abilities.Public
	}
	id, err := a.st.CreatePost(r.Context(), store.NewPost{AuthorID: c.user.ID, OrganisationID: c.org.ID, Kind: in.Kind,
		Title: title, Body: body, Attachments: att, Public: public, ReplyTo: in.ReplyTo,
		Mentions: a.mentions(r.Context(), c, title+"\n"+body), Tags: text.Tags(title + "\n" + body)})
	if err != nil {
		serverError(w, r, err)
		return
	}
	p, err := a.st.Post(r.Context(), c.viewer(), id)
	if err != nil {
		serverError(w, r, err)
		return
	}
	snippet := strings.Join(strings.Fields(strings.TrimSpace(title+" "+body)), " ")
	if r := []rune(snippet); len(r) > 140 {
		snippet = string(r[:139]) + "…"
	}
	a.notifyMentions(c, a.canSeePost(r.Context(), p.MentionIDs, public, c.org.ID), "", snippet, "/posts/"+id, "post-"+id)
	writeJSON(w, http.StatusCreated, a.linkPost(r.Context(), c.user.ID, p))
}

func (a *API) post(w http.ResponseWriter, r *http.Request, c *caller) {
	p, err := a.st.Post(r.Context(), c.viewer(), r.PathValue("id"))
	if err != nil {
		storeError(w, r, err)
		return
	}
	replies, err := a.st.Replies(r.Context(), c.viewer(), p.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"post": a.linkPost(r.Context(), c.user.ID, p), "replies": a.linkPosts(r.Context(), c.user.ID, replies)})
}

func (a *API) editPost(w http.ResponseWriter, r *http.Request, c *caller) {
	p, err := a.st.Post(r.Context(), c.viewer(), r.PathValue("id"))
	if err != nil {
		storeError(w, r, err)
		return
	}
	if p.Author.ID != c.user.ID {
		forbidden(w, "editOwnPosts", "You can only edit your own posts.")
		return
	}
	if !c.user.Abilities.Edit {
		forbidden(w, "editNotAllowedPosts", "Your organisation doesn't let you edit posts.")
		return
	}
	if !c.user.Abilities.CanEditNow(p.CreatedAt, time.Now()) {
		forbidden(w, "editTooLatePost", "It's too late to edit this post.")
		return
	}
	var in struct {
		Title *string `json:"title"`
		Body  string  `json:"body"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	body := strings.TrimSpace(in.Body)
	title := p.Title
	if in.Title != nil {
		title = strings.TrimSpace(*in.Title)
	}
	if utf8.RuneCountInString(body) > 2000 {
		invalid(w, "postTooLong", "Posts can be up to 2,000 characters.")
		return
	}
	if utf8.RuneCountInString(title) > 150 {
		invalid(w, "titleTooLong", "Titles can be up to 150 characters.")
		return
	}
	var list []attachment
	_ = json.Unmarshal(p.Attachments, &list)
	if p.Kind == "post" && body == "" && len(list) == 0 {
		invalid(w, "empty", "Write something or attach something.")
		return
	}
	if p.Kind == "video" && title == "" {
		invalid(w, "videoTitle", "Give the video a title.")
		return
	}
	combined := title + "\n" + body
	if err := a.st.EditPost(r.Context(), p.ID, title, body, a.mentions(r.Context(), c, combined), text.Tags(combined)); err != nil {
		storeError(w, r, err)
		return
	}
	updated, err := a.st.Post(r.Context(), c.viewer(), p.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, a.linkPost(r.Context(), c.user.ID, updated))
}

func (a *API) deletePost(w http.ResponseWriter, r *http.Request, c *caller) {
	author, _, err := a.st.PostAuthor(r.Context(), r.PathValue("id"))
	if err != nil {
		storeError(w, r, err)
		return
	}
	if author != c.user.ID {
		forbidden(w, "deleteOwnPosts", "You can only delete your own posts.")
		return
	}
	if err := a.st.DeletePost(r.Context(), r.PathValue("id")); err != nil {
		serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// PUT /api/posts/{id}/repost {on}: share it with your followers (not your
// own, nor a reply).
func (a *API) repost(w http.ResponseWriter, r *http.Request, c *caller) {
	var in struct {
		On bool `json:"on"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	p, err := a.st.Post(r.Context(), c.viewer(), r.PathValue("id"))
	if err != nil {
		storeError(w, r, err)
		return
	}
	if in.On && (p.Author.ID == c.user.ID || p.ReplyTo != nil) {
		invalid(w, "cantRepost", "You can't repost your own posts or replies.")
		return
	}
	if err := a.st.Repost(r.Context(), p.ID, c.user.ID, in.On); err != nil {
		serverError(w, r, err)
		return
	}
	p, err = a.st.Post(r.Context(), c.viewer(), p.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reposts": p.Reposts, "reposted": p.Reposted, "repostedBy": p.RepostedBy})
}

func (a *API) like(w http.ResponseWriter, r *http.Request, c *caller) {
	var in struct {
		On bool `json:"on"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	p, err := a.st.Post(r.Context(), c.viewer(), r.PathValue("id"))
	if err != nil {
		storeError(w, r, err)
		return
	}
	if err := a.st.Like(r.Context(), p.ID, c.user.ID, in.On); err != nil {
		serverError(w, r, err)
		return
	}
	p, err = a.st.Post(r.Context(), c.viewer(), p.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"likes": p.Likes, "liked": p.Liked})
}

func (a *API) bookmark(w http.ResponseWriter, r *http.Request, c *caller) {
	var in struct {
		On bool `json:"on"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	p, err := a.st.Post(r.Context(), c.viewer(), r.PathValue("id"))
	if err != nil {
		storeError(w, r, err)
		return
	}
	if err := a.st.Bookmark(r.Context(), p.ID, c.user.ID, in.On); err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"bookmarked": in.On})
}

func (a *API) bookmarks(w http.ResponseWriter, r *http.Request, c *caller) {
	list, err := a.st.BookmarkedPosts(r.Context(), c.viewer(), before(r), limit(r, 30, 50))
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, a.linkPosts(r.Context(), c.user.ID, list))
}

// ── Uploads ─────────────────────────────────────────────────────────────

// What may be uploaded, and how big. Requests through Cloudflare are capped
// at 100 MB, so videos are kept under that.
var uploadLimits = map[string]int64{"image": 15 << 20, "voice": 15 << 20, "video": 95 << 20}

func allowedType(kind, ct string) bool {
	switch kind {
	case "image":
		return ct == "image/jpeg" || ct == "image/png" || ct == "image/gif" || ct == "image/webp"
	case "voice":
		return ct == "audio/webm" || ct == "audio/ogg" || ct == "audio/mp4" || ct == "audio/mpeg" || ct == "audio/aac" ||
			ct == "audio/x-m4a" || ct == "video/webm" // some browsers label recorded audio as video/webm
	case "video":
		return ct == "video/mp4" || ct == "video/webm" || ct == "video/quicktime"
	}
	return false
}

// POST /api/media?kind=image|voice|video&duration=<seconds>&width=&height=,
// with the file as the body (its Content-Type the file's). Returns {id, url,
// width, height}. A picture's size is read from the file; a video's is as
// the app measured it.
func (a *API) upload(w http.ResponseWriter, r *http.Request, c *caller) {
	kind := r.URL.Query().Get("kind")
	max, ok := uploadLimits[kind]
	if !ok {
		invalid(w, "badRequest", "kind is image, voice or video.")
		return
	}
	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if !allowedType(kind, ct) {
		invalid(w, "fileType", "That type of file isn't supported.")
		return
	}
	if r.ContentLength > max {
		problem(w, http.StatusRequestEntityTooLarge, "too_large", "fileTooBig", fmt.Sprintf("Files can be up to %d MB.", max>>20), map[string]any{"mb": max >> 20})
		return
	}
	var duration *float32
	if d, err := strconv.ParseFloat(r.URL.Query().Get("duration"), 32); err == nil && d > 0 && d < 24*3600 {
		f := float32(d)
		duration = &f
	}
	// A voice message trimmed before it was sent (&from=&to=, in seconds):
	// cut here, so only what's kept is stored.
	var body io.Reader = http.MaxBytesReader(w, r.Body, max)
	if kind == "voice" {
		from, errFrom := strconv.ParseFloat(r.URL.Query().Get("from"), 64)
		to, errTo := strconv.ParseFloat(r.URL.Query().Get("to"), 64)
		if errFrom == nil && errTo == nil && from >= 0 && to-from >= 0.4 && to < 24*3600 {
			if ffmpeg := ffmpegPath(); ffmpeg != "" {
				ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
				data, err := media.Trim(ctx, ffmpeg, body, media.AudioExt(ct), from, to)
				cancel()
				if err != nil {
					var tooBig *http.MaxBytesError
					if errors.As(err, &tooBig) {
						problem(w, http.StatusRequestEntityTooLarge, "too_large", "fileTooBig", fmt.Sprintf("Files can be up to %d MB.", max>>20), map[string]any{"mb": max >> 20})
						return
					}
					slog.Info("trim", "error", err)
					invalid(w, "trimFailed", "That recording couldn't be trimmed. Try again, or send it as it is.")
					return
				}
				body = bytes.NewReader(data)
			}
		}
	}
	var imgWidth, imgHeight int
	if kind == "image" {
		raw, err := media.ReadAllMax(body, max)
		if err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) || errors.Is(err, media.ErrTooBig) {
				problem(w, http.StatusRequestEntityTooLarge, "too_large", "fileTooBig", fmt.Sprintf("Files can be up to %d MB.", max>>20), map[string]any{"mb": max >> 20})
				return
			}
			serverError(w, r, err)
			return
		}
		if len(raw) == 0 {
			invalid(w, "fileEmpty", "That file is empty.")
			return
		}
		clean, cleanCT, wpx, hpx, err := media.StripImageMetadata(raw)
		if err != nil {
			if errors.Is(err, media.ErrTooBig) {
				problem(w, http.StatusRequestEntityTooLarge, "too_large", "fileTooBig", fmt.Sprintf("Files can be up to %d MB.", max>>20), map[string]any{"mb": max >> 20})
				return
			}
			invalid(w, "fileType", "That type of file isn't supported.")
			return
		}
		ct = cleanCT
		imgWidth, imgHeight = wpx, hpx
		body = bytes.NewReader(clean)
	} else {
		head := make([]byte, 512)
		n, err := io.ReadFull(body, head)
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				problem(w, http.StatusRequestEntityTooLarge, "too_large", "fileTooBig", fmt.Sprintf("Files can be up to %d MB.", max>>20), map[string]any{"mb": max >> 20})
				return
			}
			serverError(w, r, err)
			return
		}
		head = head[:n]
		if n == 0 {
			invalid(w, "fileEmpty", "That file is empty.")
			return
		}
		if !media.SniffNonHTML(head) {
			invalid(w, "fileType", "That type of file isn't supported.")
			return
		}
		body = io.MultiReader(bytes.NewReader(head), body)
	}
	m := &store.Media{OwnerID: c.user.ID, Kind: kind, ContentType: ct, Duration: duration}
	if kind == "video" {
		// Processed after (internal/worker); it plays as it is until then.
		m.Width, m.Height, m.Status = sizeParam(r, "width"), sizeParam(r, "height"), "processing"
	}
	if err := a.st.CreateMedia(r.Context(), m); err != nil {
		serverError(w, r, err)
		return
	}
	counted := &countingReader{r: body}
	if kind == "image" {
		counted.head = make([]byte, 0, media.HeadSize)
	}
	if err := a.files.Put(r.Context(), m.ID, ct, counted); err != nil {
		_ = a.st.DeleteMedia(r.Context(), m.ID)
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			problem(w, http.StatusRequestEntityTooLarge, "too_large", "fileTooBig", fmt.Sprintf("Files can be up to %d MB.", max>>20), map[string]any{"mb": max >> 20})
			return
		}
		serverError(w, r, err)
		return
	}
	if counted.n == 0 {
		_ = a.st.DeleteMedia(r.Context(), m.ID)
		invalid(w, "fileEmpty", "That file is empty.")
		return
	}
	if kind == "image" {
		if imgWidth > 0 && imgHeight > 0 {
			m.Width, m.Height = imgWidth, imgHeight
		} else {
			m.Width, m.Height = media.Dimensions(counted.head)
		}
	}
	if _, err := a.st.DB.Exec(r.Context(), `UPDATE media SET size = $2, width = nullif($3, 0), height = nullif($4, 0) WHERE id = $1`,
		m.ID, counted.n, m.Width, m.Height); err != nil {
		serverError(w, r, err)
		return
	}
	if kind == "image" {
		a.makePlaceholder(m)
	}
	if kind == "voice" {
		a.makeWaveform(m)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": m.ID, "kind": kind, "contentType": ct, "url": a.signer.URL(m.ID),
		"width": m.Width, "height": m.Height})
}

// sizeParam: a width or height in the query, 0 if missing or silly.
func sizeParam(r *http.Request, name string) int {
	n, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil || n <= 0 || n > 20000 {
		return 0
	}
	return n
}

// countingReader counts what's read, and keeps the start of it (up to
// head's capacity) when head is set.
type countingReader struct {
	r    io.Reader
	n    int64
	head []byte
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	if room := cap(c.head) - len(c.head); room > 0 {
		c.head = append(c.head, p[:min(n, room)]...)
	}
	return n, err
}

// GET /media/<id>?e=…&s=…: a file, by its signed link. Supports ranges, so
// videos and voice messages can be skipped through. A picture with &w=<px>
// comes at about that width, as WebP (see media.Resize).
func (a *API) serveMedia(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !a.signer.Valid(id, r.URL.Query()) {
		http.Error(w, "This link has expired. Reload the page.", http.StatusForbidden)
		return
	}
	m, err := a.st.Media(r.Context(), id)
	if err != nil || m.Status == "uploading" {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Content-Disposition", "inline")
	h.Set("Cache-Control", "private, max-age=86400")
	if px, err := strconv.Atoi(r.URL.Query().Get("w")); err == nil && px > 0 && m.Kind == "image" && m.ContentType != "image/gif" {
		if a.serveResized(w, r, m, media.SnapWidth(px)) {
			return
		}
	}
	if !m.Original {
		http.NotFound(w, r)
		return
	}
	h.Set("Content-Type", m.ContentType)
	h.Set("Accept-Ranges", "bytes")

	rng, partial := parseRange(r.Header.Get("Range"), m.Size)
	if partial && rng == nil {
		h.Set("Content-Range", fmt.Sprintf("bytes */%d", m.Size))
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		return
	}
	body, err := a.files.Get(r.Context(), m.ID, rng)
	if err != nil {
		if errors.Is(err, media.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		slog.Error("media", "id", id, "error", err)
		http.Error(w, "Something went wrong.", http.StatusBadGateway)
		return
	}
	defer body.Close()
	if rng != nil {
		h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", rng.Offset, rng.Offset+rng.Length-1, m.Size))
		h.Set("Content-Length", strconv.FormatInt(rng.Length, 10))
		w.WriteHeader(http.StatusPartialContent)
	} else {
		h.Set("Content-Length", strconv.FormatInt(m.Size, 10))
	}
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, body)
	}
}

// resizing: how many pictures are resized at once (each takes memory).
var resizing = make(chan struct{}, 2)

// serveResized sends picture m at width px: made the first time, then kept
// at <id>/w<px>.webp. False (nothing sent) when it can't be resized: the
// original is sent instead.
func (a *API) serveResized(w http.ResponseWriter, r *http.Request, m *store.Media, px int) bool {
	key := fmt.Sprintf("%s/w%d.webp", m.ID, px)
	send := func(b []byte) {
		w.Header().Set("Content-Type", "image/webp")
		w.Header().Set("Content-Length", strconv.Itoa(len(b)))
		if r.Method != http.MethodHead {
			_, _ = w.Write(b)
		}
	}
	if body, err := a.files.Get(r.Context(), key, nil); err == nil {
		defer body.Close()
		w.Header().Set("Content-Type", "image/webp")
		if r.Method != http.MethodHead {
			_, _ = io.Copy(w, body)
		}
		return true
	}
	if m.Width > 0 && m.Height > 0 && m.Width*m.Height > media.MaxPixels {
		return false
	}
	select {
	case resizing <- struct{}{}:
		defer func() { <-resizing }()
	case <-r.Context().Done():
		return true
	}
	body, err := a.files.Get(r.Context(), m.ID, nil)
	if err != nil {
		return false
	}
	orig, err := media.ReadAllMax(body, uploadLimits["image"])
	body.Close()
	if err != nil {
		return false
	}
	out, err := media.Resize(orig, px)
	if err != nil {
		slog.Warn("resize", "id", m.ID, "error", err)
		return false
	}
	if err := a.files.Put(r.Context(), key, "image/webp", bytes.NewReader(out)); err != nil {
		slog.Error("resize: keep", "id", m.ID, "error", err)
	}
	send(out)
	return true
}

// GET /media/<id>/<expiry>.<signature>/<file>: what's made from a video, by
// a link signed in its path (media.Signer.Folder): its HLS stream
// (hls/master.m3u8, and each size's playlist and parts) and poster.jpg.
func (a *API) serveMediaFile(w http.ResponseWriter, r *http.Request) {
	id, file := r.PathValue("id"), r.PathValue("file")
	if !a.signer.ValidToken(id, r.PathValue("token")) {
		http.Error(w, "This link has expired. Reload the page.", http.StatusForbidden)
		return
	}
	ct, ok := madeFile(file)
	if !ok {
		http.NotFound(w, r)
		return
	}
	m, err := a.st.Media(r.Context(), id)
	if err != nil || (strings.HasPrefix(file, "hls/") && !m.Stream) || (file == "poster.jpg" && !m.Poster) {
		http.NotFound(w, r)
		return
	}
	body, err := a.files.Get(r.Context(), id+"/"+file, nil)
	if err != nil {
		if errors.Is(err, media.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		slog.Error("media", "id", id, "file", file, "error", err)
		http.Error(w, "Something went wrong.", http.StatusBadGateway)
		return
	}
	defer body.Close()
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("Cache-Control", "private, max-age=86400")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, body)
	}
}

// madeFile: the type of a file made from a video, if file is one.
func madeFile(file string) (string, bool) {
	if file == "poster.jpg" {
		return "image/jpeg", true
	}
	rest, ok := strings.CutPrefix(file, "hls/")
	if !ok || rest == "" || strings.Contains(rest, "..") {
		return "", false
	}
	for _, c := range rest {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '/' || c == '.' || c == '_' || c == '-') {
			return "", false
		}
	}
	switch path.Ext(rest) {
	case ".m3u8":
		return "application/vnd.apple.mpegurl", true
	case ".m4s":
		return "video/iso.segment", true
	case ".mp4":
		return "video/mp4", true
	}
	return "", false
}

// parseRange reads a single "bytes=a-b" range. partial: a range was asked
// for (rng nil then means it can't be met).
func parseRange(h string, size int64) (rng *media.Range, partial bool) {
	spec, ok := strings.CutPrefix(h, "bytes=")
	if !ok || strings.Contains(spec, ",") {
		return nil, false
	}
	from, to, _ := strings.Cut(spec, "-")
	var start, end int64
	var err error
	switch {
	case from == "": // the last n bytes
		n, err := strconv.ParseInt(to, 10, 64)
		if err != nil || n <= 0 {
			return nil, true
		}
		start, end = max(size-n, 0), size-1
	default:
		if start, err = strconv.ParseInt(from, 10, 64); err != nil {
			return nil, true
		}
		end = size - 1
		if to != "" {
			if end, err = strconv.ParseInt(to, 10, 64); err != nil {
				return nil, true
			}
			end = min(end, size-1)
		}
	}
	if start < 0 || start > end || start >= size {
		return nil, true
	}
	return &media.Range{Offset: start, Length: end - start + 1}, true
}

// ── GIFs (Giphy) ────────────────────────────────────────────────────────

// gif is a GIF from Giphy, as the app picks it. The app searches Giphy
// itself: Giphy requires searches from the browser, not proxied through us.
type gif struct {
	URL     string `json:"url"`
	Preview string `json:"preview"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Title   string `json:"title"`
}

// GET /api/gifs/favourites: the caller's starred GIFs, newest first.
func (a *API) gifFavourites(w http.ResponseWriter, r *http.Request, c *caller) {
	list, err := a.st.GifFavourites(r.Context(), c.user.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	out := make([]gif, 0, len(list))
	for _, g := range list {
		out = append(out, gif{URL: g.URL, Preview: g.Preview, Width: g.Width, Height: g.Height, Title: g.Title})
	}
	writeJSON(w, http.StatusOK, out)
}

// PUT /api/gifs/favourites {gif, on}: stars a GIF, or takes the star off.
func (a *API) favouriteGif(w http.ResponseWriter, r *http.Request, c *caller) {
	var in struct {
		Gif gif  `json:"gif"`
		On  bool `json:"on"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	g := in.Gif
	if !giphyURL(g.URL) || (g.Preview != "" && !giphyURL(g.Preview)) {
		problem(w, http.StatusBadRequest, "invalid", "gifsFromGiphy", "GIFs come from Giphy.", nil)
		return
	}
	if !in.On {
		if err := a.st.UnfavouriteGif(r.Context(), c.user.ID, g.URL); err != nil {
			serverError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	ok, err := a.st.FavouriteGif(r.Context(), c.user.ID, store.GifFavourite{
		URL: g.URL, Preview: g.Preview, Width: g.Width, Height: g.Height, Title: truncate(g.Title, 200),
	})
	if err != nil {
		serverError(w, r, err)
		return
	}
	if !ok {
		problem(w, http.StatusConflict, "too_many", "tooManyFavourites",
			fmt.Sprintf("You can have up to %d favourite GIFs. Take the star off some first.", store.MaxGifFavourites),
			map[string]any{"max": store.MaxGifFavourites})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ── Live events ─────────────────────────────────────────────────────────

// GET /api/events: a stream (Server-Sent Events) of what changes for the
// caller while the app is open. The app reads it with fetch, so it can send
// its token.
func (a *API) events(w http.ResponseWriter, r *http.Request, c *caller) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		serverError(w, r, errors.New("streaming unsupported"))
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	events, cancel := a.hub.Subscribe(c.user.ID)
	defer cancel()
	// Online while it's open (a heartbeat with each ping); offline a little
	// after it closes, unless it's opened again (a new token reconnects).
	a.active(r.Context(), c)
	defer a.inactiveSoon(c)

	// Tokens last 15 minutes: the app reconnects with a fresh one. Ending the
	// stream when the token does makes sure it does.
	expires := time.Until(c.claims.ExpiresAt())
	end := time.NewTimer(max(expires, time.Second))
	defer end.Stop()
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()

	fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-end.C:
			return
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
			a.active(r.Context(), c)
		case e := <-events:
			e.To = nil
			b, _ := json.Marshal(e)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Type, b)
			flusher.Flush()
		}
	}
}
