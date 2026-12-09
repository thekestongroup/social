package worker

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/thekestongroup/social/api/internal/media"
)

func TestScaled(t *testing.T) {
	for _, c := range []struct{ w, h, short, ww, wh int }{
		{1920, 1080, 720, 1280, 720},
		{1080, 1920, 720, 720, 1280},
		{640, 360, 360, 640, 360},
		{1000, 563, 480, 852, 480},
	} {
		if w, h := scaled(c.w, c.h, c.short); w != c.ww || h != c.wh {
			t.Errorf("scaled(%d, %d, %d) = %d×%d, want %d×%d", c.w, c.h, c.short, w, h, c.ww, c.wh)
		}
	}
}

// TestMake turns small test videos into ladders (needs ffmpeg).
func TestMake(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg isn't installed")
	}
	dir := t.TempDir()
	files, err := media.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	w, err := New(nil, files)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, c := range []struct {
		name  string
		args  []string
		w, h  int
		rungs string
		audio bool
	}{
		{"landscape", []string{"-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30:duration=5", "-f", "lavfi", "-i", "sine=duration=5"}, 1280, 720, "720,480,360", true},
		// A phone video: stored sideways, marked to turn (shown 360×640), no sound.
		{"portrait", []string{"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=30:duration=3", "-metadata:s:v", "rotate=90", "-display_rotation", "90"}, 360, 640, "360", false},
		{"tiny", []string{"-f", "lavfi", "-i", "testsrc2=size=320x240:rate=15:duration=2"}, 320, 240, "240", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := filepath.Join(dir, c.name)
			args := []string{"-hide_banner", "-loglevel", "error", "-y"}
			if c.name == "portrait" {
				// -display_rotation goes before the input it applies to.
				args = append(args, "-f", "lavfi", "-i", "testsrc2=size=640x360:rate=30:duration=3", "-c:v", "libx264", "-f", "mp4", src+".tmp.mp4")
				if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, out)
				}
				args = []string{"-hide_banner", "-loglevel", "error", "-y", "-display_rotation", "90", "-i", src + ".tmp.mp4", "-c", "copy", "-f", "mp4", src}
			} else {
				args = append(args, c.args...)
				args = append(args, "-c:v", "libx264", "-f", "mp4", src)
			}
			if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			res, err := w.Make(ctx, c.name)
			if err != nil {
				t.Fatal(err)
			}
			if res.Width != c.w || res.Height != c.h {
				t.Errorf("size %d×%d, want %d×%d", res.Width, res.Height, c.w, c.h)
			}
			var got []string
			for _, r := range res.Rungs {
				got = append(got, itoa(r))
			}
			if strings.Join(got, ",") != c.rungs {
				t.Errorf("rungs %v, want %s", got, c.rungs)
			}
			m, err := files.Get(ctx, c.name+"/hls/master.m3u8", nil)
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(m)
			m.Close()
			if strings.Contains(string(b), "mp4a") != c.audio {
				t.Errorf("master (audio %v):\n%s", c.audio, b)
			}
			for _, r := range got {
				for _, f := range []string{"index.m3u8", "init.mp4", "part00000.m4s"} {
					if _, err := os.Stat(filepath.Join(dir, c.name+".files", "hls", "v"+r, f)); err != nil {
						t.Error(err)
					}
				}
			}
			if _, err := os.Stat(filepath.Join(dir, c.name+".files", "poster.jpg")); err != nil {
				t.Error(err)
			}
			t.Logf("%s: %d bytes\n%s", c.name, res.Size, b)
		})
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func TestMaxRate(t *testing.T) {
	big := &probed{width: 3840, height: 2160, bitrate: 45_000_000}
	if got := maxRate(Ladder[0], big); got != Ladder[0].MaxRate {
		t.Errorf("4K phone video, 1080p: %d", got)
	}
	small := &probed{width: 1080, height: 1920, bitrate: 3_000_000}
	if got := maxRate(Ladder[0], small); got != 3_000_000 {
		t.Errorf("already small, 1080p: %d", got)
	}
	if got := maxRate(Ladder[1], small); got >= 2_000_000 || got <= 1_000_000 {
		t.Errorf("already small, 720p: %d", got)
	}
	if got := maxRate(Ladder[3], &probed{width: 640, height: 360}); got != Ladder[3].MaxRate {
		t.Errorf("unknown bitrate: %d", got)
	}
}
