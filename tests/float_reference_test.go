package tests

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
)

func supportsFloatReference(s v.StreamInfo) bool {
	switch s.Codec {
	case v.CodecAC3, v.CodecEAC3, v.CodecWMA, v.CodecMP3, v.CodecAAC, v.CodecOpus:
		return true
	case v.CodecVorbis:
		return s.Channels <= 2 // Vorbis channel order differs from WAVE.
	}
	return false
}

// Compare native output on the presentation timeline. Do not resample,
// normalize, search for a matching offset or silently trim a longer stream.
func compareFloatFile(t *testing.T, ff, path string, minimum float64) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	d, err := v.OpenFloat32(f, v.WithSeekPolicy(v.SeekDisabled))
	if err != nil {
		t.Fatal(path, err)
	}
	channels := d.Info().Channels
	exact := d.Info().Codec == v.CodecFLAC
	cmd := exec.Command(ff, "-nostdin", "-v", "error", "-xerror", "-i", path, "-map", "0:a:0", "-f", "f32le", "-")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	ref, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		ref.Close()
		if err := cmd.Wait(); err != nil {
			t.Error(path, err, stderr.String())
		}
	}()
	energy, noise := make([]float64, channels), make([]float64, channels)
	var samples int64
	var got [4096]float32
	var raw [4 * len(got)]byte
	ch := 0
	for {
		n, err := d.Read(got[:])
		if err != nil && err != io.EOF {
			t.Fatal(path, samples, err)
		}
		if n == 0 && err == nil {
			t.Fatal(path, io.ErrNoProgress)
		}
		if _, e := io.ReadFull(ref, raw[:4*n]); e != nil {
			t.Fatal(path, "short FFmpeg output at sample", samples, e)
		}
		for i, x := range got[:n] {
			y := float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[4*i:])))
			if exact && float64(x) != y {
				t.Fatal("lossless float mismatch at sample", samples+int64(i))
			}
			delta := float64(x) - y
			energy[ch] += y * y
			noise[ch] += delta * delta
			ch++
			if ch == channels {
				ch = 0
			}
		}
		samples += int64(n)
		if err == io.EOF {
			break
		}
	}
	if n, err := ref.Read(raw[:1]); n != 0 || err != io.EOF || samples == 0 || ch != 0 {
		t.Fatal(path, "float length mismatch", samples, n, err)
	}
	for i, power := range energy {
		if noise[i] == 0 && !math.IsInf(power, 0) {
			continue
		}
		snr := 10 * math.Log10(power/noise[i])
		rms := math.Sqrt(noise[i] / float64(samples/int64(channels)))
		t.Logf("%s channel %d: %.2f dB, RMS %.3g", d.Info().Codec, i, snr, rms)
		// For silent channels relative error is undefined. Bound absolute
		// roundoff instead; non-finite output always fails.
		if !(snr >= minimum || rms <= 1e-7) || math.IsInf(power, 0) {
			t.Error(path, "float reference mismatch", i, snr, rms)
		}
	}
}

func TestSurroundReferenceSeek(t *testing.T) {
	for _, profile := range []struct{ codec, ext, layout string }{
		{"ac3", "ac3", "5.1(side)"}, {"eac3", "eac3", "5.1(side)"}, {"libopus", "opus", "5.1"},
	} {
		t.Run(profile.codec, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "surround."+profile.ext)
			matrixFF(t, "-f", "lavfi", "-i", "anoisesrc=amplitude=0.15:seed=45:d=3.1:s=48000", "-af", "pan="+profile.layout+"|c0=c0|c1=0.5*c0|c2=0.2*c0|c3=0.1*c0|c4=0.6*c0|c5=0.8*c0", "-c:a", profile.codec, "-b:a", "448k", path)
			compareFloatFile(t, os.Getenv("FFMPEG"), path, 40)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			d := matrixOpen(t, data)
			if d.Info().Channels != 6 {
				t.Fatal(d.Info())
			}
			want, err := io.ReadAll(d)
			if err != nil {
				t.Fatal(err)
			}
			randomSeeks(t, data, want)
		})
	}
}

func TestFloatReferenceMatrix(t *testing.T) {
	for _, c := range matrix {
		if c.lossless {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			path, _ := c.input(t)
			compareFloatFile(t, os.Getenv("FFMPEG"), path, 60)
		})
	}
}
