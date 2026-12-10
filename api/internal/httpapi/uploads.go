package httpapi

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/thekestongroup/social/api/internal/store"
)

// Videos are uploaded in parts, like YouTube does: each part is its own
// request (well under Cloudflare's 100 MB a request), so videos can be big,
// and an upload that drops on a slow connection carries on from the last
// part that arrived. Once all the parts are in, the video is processed
// (see internal/worker), and plays as uploaded until then.
const (
	partSize    = 4 << 20
	maxVideo    = 4 << 30 // 4 GB
	maxVideoMin = 60      // minutes
)

// POST /api/uploads {kind: "video", contentType, size, duration, width,
// height} → {id, partSize, parts}: an upload to send in parts.
func (a *API) startUpload(w http.ResponseWriter, r *http.Request, c *caller) {
	var in struct {
		Kind        string  `json:"kind"`
		ContentType string  `json:"contentType"`
		Size        int64   `json:"size"`
		Duration    float32 `json:"duration"`
		Width       int     `json:"width"`
		Height      int     `json:"height"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ct, _, _ := mime.ParseMediaType(in.ContentType)
	if in.Kind != "video" || !allowedType("video", ct) {
		invalid(w, "fileType", "That type of file isn't supported.")
		return
	}
	if in.Size <= 0 {
		invalid(w, "fileEmpty", "That file is empty.")
		return
	}
	if in.Size > maxVideo {
		problem(w, http.StatusRequestEntityTooLarge, "too_large", "videoTooBig",
			fmt.Sprintf("Videos can be up to %d GB.", maxVideo>>30), map[string]any{"gb": maxVideo >> 30})
		return
	}
	if in.Duration > maxVideoMin*60+5 {
		problem(w, http.StatusRequestEntityTooLarge, "too_long", "videoTooLong",
			fmt.Sprintf("Videos can be up to %d minutes long.", maxVideoMin), map[string]any{"minutes": maxVideoMin})
		return
	}
	m := &store.Media{OwnerID: c.user.ID, Kind: "video", ContentType: ct, Size: in.Size, Status: "uploading",
		Width: sane(in.Width), Height: sane(in.Height)}
	if in.Duration > 0 {
		m.Duration = &in.Duration
	}
	if err := a.st.CreateMedia(r.Context(), m); err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": m.ID, "partSize": partSize, "parts": parts(m.Size), "received": []int{}})
}

// GET /api/uploads/{id} → {id, partSize, parts, received}: which parts have
// arrived, to carry on an upload.
func (a *API) uploadStatus(w http.ResponseWriter, r *http.Request, c *caller) {
	m, ok := a.ownUpload(w, r, c)
	if !ok {
		return
	}
	received, _, err := a.st.Parts(r.Context(), m.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": m.ID, "partSize": partSize, "parts": parts(m.Size), "received": received})
}

// PUT /api/uploads/{id}/parts/{n}: part n (from 0), the file's bytes from
// n × partSize, partSize of them (the last part: the rest).
func (a *API) uploadPart(w http.ResponseWriter, r *http.Request, c *caller) {
	m, ok := a.ownUpload(w, r, c)
	if !ok {
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	count := parts(m.Size)
	if err != nil || n < 0 || n >= count {
		invalid(w, "badRequest", "There's no such part.")
		return
	}
	want := int64(partSize)
	if n == count-1 {
		want = m.Size - int64(n)*partSize
	}
	counted := &countingReader{r: http.MaxBytesReader(w, r.Body, want)}
	if err := a.files.PutPart(r.Context(), m.ID, n, counted); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			invalid(w, "badRequest", "That part is the wrong size.")
			return
		}
		// The phone stopped sending part-way (lost signal, went to sleep):
		// not our fault, and the app sends the part again.
		if errors.Is(err, io.ErrUnexpectedEOF) || r.Context().Err() != nil {
			writeJSON(w, http.StatusRequestTimeout, map[string]string{"error": "incomplete", "message": "The part didn't all arrive. Try again."})
			return
		}
		serverError(w, r, err)
		return
	}
	if counted.n != want {
		invalid(w, "badRequest", "That part is the wrong size.")
		return
	}
	if err := a.st.AddPart(r.Context(), m.ID, n, counted.n); err != nil {
		serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/uploads/{id}/complete → the file, as POST /api/media returns
// it: the parts are joined, and the video goes off to be processed.
func (a *API) completeUpload(w http.ResponseWriter, r *http.Request, c *caller) {
	m, ok := a.ownUpload(w, r, c)
	if !ok {
		return
	}
	received, total, err := a.st.Parts(r.Context(), m.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	if len(received) != parts(m.Size) || total != m.Size {
		problem(w, http.StatusConflict, "incomplete", "uploadIncomplete", "Some of the video hasn't arrived yet.", nil)
		return
	}
	if err := a.files.Assemble(r.Context(), m.ID, m.ContentType, len(received)); err != nil {
		serverError(w, r, err)
		return
	}
	if err := a.st.Uploaded(r.Context(), m.ID); err != nil {
		serverError(w, r, err)
		return
	}
	a.processing()
	writeJSON(w, http.StatusCreated, map[string]any{"id": m.ID, "kind": m.Kind, "contentType": m.ContentType,
		"url": a.signer.URL(m.ID), "width": m.Width, "height": m.Height})
}

// ownUpload: the caller's upload in the path, still in progress.
func (a *API) ownUpload(w http.ResponseWriter, r *http.Request, c *caller) (*store.Media, bool) {
	m, err := a.st.Media(r.Context(), r.PathValue("id"))
	if err != nil || m.OwnerID != c.user.ID {
		problem(w, http.StatusNotFound, "not_found", "nothingHere", "There's nothing here.", nil)
		return nil, false
	}
	if m.Status != "uploading" {
		problem(w, http.StatusConflict, "uploaded", "alreadyUploaded", "That's already uploaded.", nil)
		return nil, false
	}
	return m, true
}

// parts: how many parts a file of size bytes is sent in.
func parts(size int64) int { return int((size + partSize - 1) / partSize) }

// sane: a width or height, or 0 if silly.
func sane(n int) int {
	if n <= 0 || n > 20000 {
		return 0
	}
	return n
}
