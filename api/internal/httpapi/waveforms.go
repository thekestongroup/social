package httpapi

import (
	"context"
	"io"
	"log/slog"
	"os/exec"
	"sync"
	"time"

	"github.com/thekestongroup/social/api/internal/media"
	"github.com/thekestongroup/social/api/internal/store"
)

// ── Voice message waveforms ─────────────────────────────────────────────

// Each voice message's waveform (media.Waveform), made when it's uploaded,
// or the first time an older one's shown. Needs ffmpeg (in the app's image;
// without it, locally, they're left out).

var (
	waveformsMaking sync.Map // media ID → struct{}: being made
	waveformSlots   = make(chan struct{}, 2)
	ffmpegPath      = sync.OnceValue(func() string {
		p, _ := exec.LookPath("ffmpeg")
		return p
	})
)

// makeWaveform: in the background, once at a time per file, a few at a time.
func (a *API) makeWaveform(m *store.Media) {
	ffmpeg := ffmpegPath()
	if ffmpeg == "" || m.Kind != "voice" {
		return
	}
	if _, busy := waveformsMaking.LoadOrStore(m.ID, struct{}{}); busy {
		return
	}
	go func() {
		defer waveformsMaking.Delete(m.ID)
		waveformSlots <- struct{}{}
		defer func() { <-waveformSlots }()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		body, err := a.files.Get(ctx, m.ID, nil)
		if err != nil {
			// Not there (yet): try again another time.
			slog.Warn("waveform", "media", m.ID, "error", err)
			return
		}
		levels, seconds, err := media.Waveform(ctx, ffmpeg, io.LimitReader(body, uploadLimits["voice"]+1))
		body.Close()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Info("waveform", "media", m.ID, "error", err)
		}
		if err := a.st.SetWaveform(ctx, m.ID, levels, seconds); err != nil {
			slog.Warn("waveform", "media", m.ID, "error", err)
		}
	}()
}
