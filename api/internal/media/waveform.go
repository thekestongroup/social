package media

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
)

// WaveformBars: how many levels a waveform has.
const WaveformBars = 48

// The loudness a waveform shows, in dBFS: quieter than floor is an empty
// bar, ceiling or louder a full one. Levels aren't scaled to the loudest
// part, so a dead or distant microphone shows as nearly flat, and silence
// left at the end shows where the talking stopped.
const (
	waveformFloor   = -55.0
	waveformCeiling = -8.0
	waveformRate    = 8000
)

// Waveform reads a recording with ffmpeg and returns WaveformBars levels from
// 0 to 1 (each part's loudness), and its length in seconds. The file is
// written to a temporary file first: some formats (MP4/M4A) can't be read
// from a pipe.
func Waveform(ctx context.Context, ffmpeg string, r io.Reader) ([]float32, float64, error) {
	f, err := os.CreateTemp("", "waveform-*")
	if err != nil {
		return nil, 0, err
	}
	defer os.Remove(f.Name())
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return nil, 0, err
	}
	f.Close()

	cmd := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-loglevel", "error", "-nostdin",
		"-i", f.Name(), "-vn", "-ac", "1", "-ar", "8000", "-f", "s16le", "pipe:1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, 0, err
	}
	if err := cmd.Start(); err != nil {
		return nil, 0, err
	}
	// Energy in 50 ms slices, put into bars at the end (the length isn't
	// known until it's all read).
	const slice = waveformRate / 20
	var energies []float64
	var sum float64
	var n, total int
	br := bufio.NewReaderSize(out, 64<<10)
	var buf [2]byte
	for {
		if _, err := io.ReadFull(br, buf[:]); err != nil {
			break
		}
		v := float64(int16(binary.LittleEndian.Uint16(buf[:]))) / 32768
		sum += v * v
		n++
		total++
		if n == slice {
			energies = append(energies, sum/float64(n))
			sum, n = 0, 0
		}
	}
	if n > 0 {
		energies = append(energies, sum/float64(n))
	}
	if err := cmd.Wait(); err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, errors.New("no audio")
	}
	return bars(energies), float64(total) / waveformRate, nil
}

// bars: the slices' energies, WaveformBars of them averaged together, as
// levels from 0 to 1.
func bars(energies []float64) []float32 {
	out := make([]float32, WaveformBars)
	for i := range out {
		a := i * len(energies) / WaveformBars
		b := max((i+1)*len(energies)/WaveformBars, a+1)
		if a >= len(energies) {
			// Shorter than one slice per bar: repeat the last.
			out[i] = out[max(i-1, 0)]
			continue
		}
		var e float64
		for _, x := range energies[a:min(b, len(energies))] {
			e += x
		}
		e /= float64(min(b, len(energies)) - a)
		db := 10 * math.Log10(max(e, 1e-12))
		level := (db - waveformFloor) / (waveformCeiling - waveformFloor)
		out[i] = float32(math.Round(min(max(level, 0), 1)*100) / 100)
	}
	return out
}
