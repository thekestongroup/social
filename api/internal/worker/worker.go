// Package worker processes uploaded videos the way YouTube and TikTok do:
// each is turned into a ladder of sizes (1080p down to 360p, never bigger
// than it was uploaded) in H.264 and AAC, cut into four-second parts and
// streamed with HLS, so the player picks the size the connection and
// screen can take, and switches as they change. A poster picture is made
// too. The original is then removed: the ladder is usually a fraction of
// its size. Until it's done, the original plays.
//
// Work is taken from the database (media with status "processing"), so any
// number of workers can run, in "serve" or as "keston-social worker".
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/thekestongroup/social/api/internal/media"
	"github.com/thekestongroup/social/api/internal/store"
)

// Rung is one size of the ladder: its short side (so a vertical Short's
// 1080 is 1080×1920), and the most it may use a second.
type Rung struct {
	Short   int
	MaxRate int // video, bits a second
	Audio   int // bits a second
	CRF     int // x264 quality (lower: better, bigger)
}

// Ladder: the sizes made, biggest first. Caps near YouTube's H.264 and
// TikTok's 1080p. x264 "slow" at these CRFs scores within half a VMAF
// point of "veryfast" at 23–27 (no visible difference) and is about 30%
// smaller.
var Ladder = []Rung{
	{1080, 3_500_000, 128_000, 27},
	{720, 2_000_000, 128_000, 27},
	{480, 1_000_000, 96_000, 28},
	{360, 600_000, 96_000, 29},
}

// MaxDuration: anything longer is cut off here (uploads say how long they
// are, and longer ones are refused, so this is only a backstop).
const MaxDuration = time.Hour

type Worker struct {
	Store  *store.Store
	Files  media.Storage
	FFmpeg string
	Probe  string
	// x264's speed: "slow" by default (smaller than "veryfast" at the same
	// quality, for about 4× the time).
	Preset string
	// Live, if set: a video's done (processed, or given up on and playing as
	// uploaded), so whatever it's in is live. Tells its author.
	Live func(ctx context.Context, mediaID string)
}

// New: a worker, if ffmpeg and ffprobe are installed.
func New(st *store.Store, files media.Storage) (*Worker, error) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, err
	}
	probe, err := exec.LookPath("ffprobe")
	if err != nil {
		return nil, err
	}
	preset := os.Getenv("KESTON_SOCIAL_X264_PRESET")
	if preset == "" {
		preset = "slow"
	}
	return &Worker{Store: st, Files: files, FFmpeg: ff, Probe: probe, Preset: preset}, nil
}

// Run processes videos until ctx ends, one at a time, and removes uploads
// abandoned for a day.
func (w *Worker) Run(ctx context.Context) {
	slog.Info("video worker running", "preset", w.Preset)
	sweep := time.NewTicker(time.Hour)
	defer sweep.Stop()
	w.sweep(ctx)
	for {
		m, err := w.Store.TakeMedia(ctx)
		if err != nil {
			slog.Error("worker: take", "error", err)
		}
		if m != nil {
			w.process(ctx, m)
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-sweep.C:
			w.sweep(ctx)
		case <-time.After(5 * time.Second):
		}
	}
}

// RunUntilEmpty processes videos until there are none left waiting (or ctx
// ends), after removing abandoned uploads: for a job that's started when
// there's work, and stops (so costs nothing) when there isn't.
func (w *Worker) RunUntilEmpty(ctx context.Context) {
	slog.Info("video worker running until there's nothing left", "preset", w.Preset)
	w.sweep(ctx)
	for ctx.Err() == nil {
		m, err := w.Store.TakeMedia(ctx)
		if err != nil {
			slog.Error("worker: take", "error", err)
			return
		}
		if m == nil {
			slog.Info("video worker: nothing left to process")
			return
		}
		w.process(ctx, m)
	}
}

func (w *Worker) sweep(ctx context.Context) {
	gone, err := w.Store.AbandonedUploads(ctx)
	if err != nil {
		slog.Error("worker: abandoned uploads", "error", err)
	} else {
		for id, n := range gone {
			_ = w.Files.DropParts(ctx, id, n)
		}
		if len(gone) > 0 {
			slog.Info("worker: removed abandoned uploads", "count", len(gone))
		}
	}

	orphans, err := w.Store.OrphanedMedia(ctx, 200)
	if err != nil {
		slog.Error("worker: orphaned media", "error", err)
		return
	}
	for _, m := range orphans {
		_ = w.Files.Delete(ctx, m.ID)
		if m.Poster {
			_ = w.Files.Delete(ctx, m.ID+"/poster.jpg")
		}
		for _, width := range media.Widths {
			_ = w.Files.Delete(ctx, fmt.Sprintf("%s/w%d.webp", m.ID, width))
		}
	}
	if len(orphans) > 0 {
		slog.Info("worker: removed orphaned media", "count", len(orphans))
	}
}

func (w *Worker) process(ctx context.Context, m *store.Media) {
	start := time.Now()
	log := slog.With("media", m.ID, "attempt", m.Attempts)
	if m.Kind != "video" || !m.Original {
		// Nothing to do (only videos are processed, once).
		_ = w.Store.Unprocessed(ctx, m.ID)
		return
	}
	// An hour's video can take hours on a few CPUs. Keep hold of it while
	// working (the hold lasts an hour; it's renewed every 10 minutes).
	job, cancel := context.WithTimeout(ctx, 8*time.Hour)
	defer cancel()
	go func() {
		t := time.NewTicker(10 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-job.Done():
				return
			case <-t.C:
				if err := w.Store.StillProcessing(job, m.ID); err != nil {
					log.Warn("worker: keep hold", "error", err)
				}
			}
		}
	}()
	res, err := w.Make(job, m.ID)
	if err != nil && ctx.Err() != nil {
		// Stopped (a new version's starting): give it back for the next worker.
		log.Info("worker: stopped part-way; handed back")
		if err := w.Store.HandBack(context.WithoutCancel(ctx), m.ID); err != nil {
			log.Error("worker: hand back", "error", err)
		}
		return
	}
	if err != nil {
		log.Error("worker: processing failed", "error", err)
		if err := w.Store.ProcessingFailed(context.WithoutCancel(ctx), m.ID); err != nil {
			log.Error("worker: mark failed", "error", err)
		}
		// Given up on: it plays as it was uploaded, so it's live now.
		if now, err := w.Store.Media(context.WithoutCancel(ctx), m.ID); err == nil && now.Status == "failed" && w.Live != nil {
			w.Live(context.WithoutCancel(ctx), m.ID)
		}
		return
	}
	if err := w.Store.Processed(ctx, m.ID, res.Width, res.Height, float32(res.Duration), res.Size); err != nil {
		log.Error("worker: mark processed", "error", err)
		return
	}
	if w.Live != nil {
		w.Live(context.WithoutCancel(ctx), m.ID)
	}
	if err := w.Files.Delete(ctx, m.ID); err != nil {
		log.Warn("worker: remove original", "error", err)
	}
	log.Info("worker: video processed", "took", time.Since(start).Round(time.Second).String(),
		"was", m.Size, "now", res.Size, "rungs", res.Rungs)
}

// Result: what Make made.
type Result struct {
	Width, Height int // as shown (turned the way it's meant to be)
	Duration      float64
	Size          int64 // all of the ladder and poster, in bytes
	Rungs         []int
}

// Make turns the video kept at key into its ladder and poster, kept at
// <key>/hls/… and <key>/poster.jpg.
func (w *Worker) Make(ctx context.Context, key string) (*Result, error) {
	src, err := w.Files.Source(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("source: %w", err)
	}
	info, err := w.probe(ctx, src)
	if err != nil {
		return nil, fmt.Errorf("probe: %w", err)
	}
	tmp, err := os.MkdirTemp("", "video-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	res := &Result{Width: info.width, Height: info.height, Duration: math.Min(info.duration, MaxDuration.Seconds())}
	short := min(info.width, info.height)
	var rungs []Rung
	for _, r := range Ladder {
		if r.Short <= short {
			rungs = append(rungs, r)
		}
	}
	if len(rungs) == 0 { // smaller than 360p: one size, as it is
		r := Ladder[len(Ladder)-1]
		r.Short = max(2, short&^1)
		rungs = []Rung{r}
	}

	master := "#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-INDEPENDENT-SEGMENTS\n"
	for _, r := range rungs {
		name := "v" + strconv.Itoa(r.Short)
		dir := filepath.Join(tmp, name)
		if err := os.Mkdir(dir, 0o755); err != nil {
			return nil, err
		}
		if err := w.encode(ctx, src, dir, r, info); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		n, err := w.keep(ctx, dir, key+"/hls/"+name)
		if err != nil {
			return nil, fmt.Errorf("%s: keep: %w", name, err)
		}
		os.RemoveAll(dir) // a rung at a time: little disk needed
		res.Size += n
		res.Rungs = append(res.Rungs, r.Short)
		width, height := scaled(info.width, info.height, r.Short)
		codecs := "avc1.64002a"
		bandwidth := maxRate(r, info)
		if info.audio {
			codecs += ",mp4a.40.2"
			bandwidth += r.Audio
		}
		average := bandwidth
		if res.Duration > 0 {
			average = int(float64(n*8) / res.Duration)
		}
		master += fmt.Sprintf("#EXT-X-STREAM-INF:BANDWIDTH=%d,AVERAGE-BANDWIDTH=%d,RESOLUTION=%dx%d,CODECS=\"%s\"\n%s/index.m3u8\n",
			max(bandwidth, average), average, width, height, codecs, name)
	}
	if err := w.Files.Put(ctx, key+"/hls/master.m3u8", "application/vnd.apple.mpegurl", strings.NewReader(master)); err != nil {
		return nil, err
	}
	res.Size += int64(len(master))

	poster := filepath.Join(tmp, "poster.jpg")
	at := math.Min(1, res.Duration/3)
	if err := w.run(ctx, "-ss", strconv.FormatFloat(at, 'f', 2, 64), "-i", src, "-frames:v", "1",
		"-vf", "scale='min(iw,1280)':'min(ih,1280)':force_original_aspect_ratio=decrease", "-q:v", "4", poster); err != nil {
		return nil, fmt.Errorf("poster: %w", err)
	}
	n, err := w.keepFile(ctx, poster, key+"/poster.jpg", "image/jpeg")
	if err != nil {
		return nil, fmt.Errorf("poster: keep: %w", err)
	}
	res.Size += n
	return res, nil
}

// encode makes one rung in dir: index.m3u8, init.mp4 and the parts.
func (w *Worker) encode(ctx context.Context, src, dir string, r Rung, info *probed) error {
	scale := fmt.Sprintf("scale=-2:%d", r.Short)
	if info.width < info.height {
		scale = fmt.Sprintf("scale=%d:-2", r.Short)
	}
	args := []string{"-i", src, "-t", strconv.Itoa(int(MaxDuration.Seconds())),
		"-map", "0:v:0", "-map", "0:a:0?",
		"-vf", scale + ",format=yuv420p", "-fpsmax", "60",
		// As many threads as the container has CPUs (more only uses memory).
		"-threads", strconv.Itoa(max(1, runtime.NumCPU())),
		"-c:v", "libx264", "-preset", w.Preset, "-profile:v", "high", "-level:v", "4.2",
		"-crf", strconv.Itoa(r.CRF), "-maxrate", strconv.Itoa(maxRate(r, info)), "-bufsize", strconv.Itoa(maxRate(r, info) * 2),
		// Key frames every 4 seconds at the same times in every rung, so the
		// player can switch between them at any part.
		"-force_key_frames", "expr:gte(t,n_forced*4)", "-sc_threshold", "0",
		"-c:a", "aac", "-b:a", strconv.Itoa(r.Audio), "-ac", "2",
		"-f", "hls", "-hls_time", "4", "-hls_playlist_type", "vod",
		"-hls_segment_type", "fmp4", "-hls_fmp4_init_filename", "init.mp4",
		"-hls_segment_filename", filepath.Join(dir, "part%05d.m4s"),
		filepath.Join(dir, "index.m3u8")}
	return w.run(ctx, args...)
}

func (w *Worker) run(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, w.FFmpeg, append([]string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if len(msg) > 2000 {
			msg = msg[len(msg)-2000:]
		}
		return fmt.Errorf("%w: %s", err, msg)
	}
	return nil
}

// keep stores every file in dir under prefix; how many bytes.
func (w *Worker) keep(ctx context.Context, dir, prefix string) (int64, error) {
	var total int64
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		ct := "video/iso.segment"
		switch filepath.Ext(p) {
		case ".m3u8":
			ct = "application/vnd.apple.mpegurl"
		case ".mp4":
			ct = "video/mp4"
		}
		n, err := w.keepFile(ctx, p, prefix+"/"+filepath.ToSlash(rel), ct)
		total += n
		return err
	})
	return total, err
}

func (w *Worker) keepFile(ctx context.Context, name, key, ct string) (int64, error) {
	f, err := os.Open(name)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	return st.Size(), w.Files.Put(ctx, key, ct, f)
}

// scaled: the size a rung comes out at (even numbers, the short side short).
func scaled(width, height, short int) (int, int) {
	even := func(f float64) int { return max(2, int(math.Round(f/2))*2) }
	if width >= height {
		return even(float64(width) * float64(short) / float64(height)), short
	}
	return short, even(float64(height) * float64(short) / float64(width))
}

type probed struct {
	width, height int // as shown
	duration      float64
	audio         bool
	bitrate       int // the video's, bits a second (0: not known)
}

// maxRate: the most rung r may use a second. Never more than the upload
// itself had (scaled to the rung's size), so an upload that's already
// small (a phone's own compressed video, a download) isn't made bigger.
func maxRate(r Rung, info *probed) int {
	rate := r.MaxRate
	if info.bitrate > 0 {
		short := float64(min(info.width, info.height))
		scale := math.Pow(math.Min(1, float64(r.Short)/short), 1.5)
		rate = min(rate, max(200_000, int(float64(info.bitrate)*scale)))
	}
	return rate
}

// probe reads a video's size (turned the way it's shown), length, and
// whether it has sound.
func (w *Worker) probe(ctx context.Context, src string) (*probed, error) {
	out, err := exec.CommandContext(ctx, w.Probe, "-v", "error", "-show_entries",
		"stream=codec_type,width,height,bit_rate:stream_side_data=rotation:stream_tags=rotate:format=duration,bit_rate",
		"-of", "json", src).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, err
	}
	var v struct {
		Streams []struct {
			Type     string            `json:"codec_type"`
			BitRate  string            `json:"bit_rate"`
			Width    int               `json:"width"`
			Height   int               `json:"height"`
			Tags     map[string]string `json:"tags"`
			SideData []struct {
				Rotation float64 `json:"rotation"`
			} `json:"side_data_list"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
			BitRate  string `json:"bit_rate"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return nil, err
	}
	p := &probed{}
	p.duration, _ = strconv.ParseFloat(v.Format.Duration, 64)
	for _, s := range v.Streams {
		switch s.Type {
		case "video":
			if p.width > 0 {
				continue
			}
			p.width, p.height = s.Width, s.Height
			p.bitrate, _ = strconv.Atoi(s.BitRate)
			rot, _ := strconv.ParseFloat(s.Tags["rotate"], 64)
			for _, sd := range s.SideData {
				if sd.Rotation != 0 {
					rot = sd.Rotation
				}
			}
			if r := int(math.Abs(rot)) % 180; r == 90 {
				p.width, p.height = p.height, p.width
			}
		case "audio":
			p.audio = true
		}
	}
	if p.width <= 0 || p.height <= 0 {
		return nil, errors.New("no video in it")
	}
	if p.bitrate == 0 { // some files only say the whole file's
		if all, _ := strconv.Atoi(v.Format.BitRate); all > 0 {
			p.bitrate = max(0, all-128_000)
		}
	}
	return p, nil
}
