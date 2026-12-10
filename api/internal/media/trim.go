package media

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
)

// Trim cuts a recording (a voice message) down to from–to seconds, keeping
// its format and sound as they are (nothing's encoded again, so it's quick
// and loses nothing; the cut lands on the nearest audio frame, a few
// hundredths of a second). ext is the file's type, e.g. ".webm" or ".m4a".
func Trim(ctx context.Context, ffmpeg string, r io.Reader, ext string, from, to float64) ([]byte, error) {
	if to <= from {
		return nil, fmt.Errorf("trim: nothing left (%g to %g)", from, to)
	}
	dir, err := os.MkdirTemp("", "trim-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	in := filepath.Join(dir, "in"+ext)
	out := filepath.Join(dir, "out"+ext)
	f, err := os.Create(in)
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	sec := func(s float64) string { return strconv.FormatFloat(s, 'f', 3, 64) }
	cmd := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-loglevel", "error", "-nostdin",
		"-ss", sec(from), "-i", in, "-t", sec(to-from), "-vn", "-c", "copy", "-y", out)
	if msg, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("trim: %w: %s", err, msg)
	}
	return os.ReadFile(out)
}

// AudioExt is the file ending ffmpeg needs for a recording's type.
func AudioExt(contentType string) string {
	switch contentType {
	case "audio/ogg":
		return ".ogg"
	case "audio/mp4", "audio/x-m4a", "audio/aac":
		return ".m4a"
	case "audio/mpeg":
		return ".mp3"
	default:
		return ".webm"
	}
}
