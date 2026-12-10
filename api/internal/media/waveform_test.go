package media

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestWaveform(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg")
	}
	// 2 s of a loud tone, then 2 s of silence, as M4A (not readable from a pipe).
	file := filepath.Join(t.TempDir(), "voice.m4a")
	if out, err := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=2",
		"-f", "lavfi", "-i", "anullsrc=r=44100:cl=mono:d=2",
		"-filter_complex", "[0][1]concat=n=2:v=0:a=1", "-c:a", "aac", file).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	out, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	levels, seconds, err := Waveform(context.Background(), ffmpeg, bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if len(levels) != WaveformBars {
		t.Fatalf("%d bars", len(levels))
	}
	if seconds < 3.8 || seconds > 4.3 {
		t.Errorf("length %v", seconds)
	}
	if levels[5] < 0.6 || levels[WaveformBars-5] > 0.05 {
		t.Errorf("loud then silent: %v", levels)
	}
}

func TestBarsShort(t *testing.T) {
	b := bars([]float64{0.1, 0.1})
	if len(b) != WaveformBars || b[WaveformBars-1] == 0 {
		t.Fatalf("%v", b)
	}
}
