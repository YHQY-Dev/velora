package compare

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/YHQY-Dev/velora/v2"
)

func checkFloat(t *testing.T, data, pcm []byte, channels int) {
	t.Helper()
	d, err := velora.OpenMP3Float32(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	s := d.(velora.SeekableFloatDecoder)
	var buf [773]float32
	var samples []float32
	for {
		n, e := d.Read(buf[:])
		samples = append(samples, buf[:n]...)
		if e == io.EOF {
			break
		}
		if n == 0 || e != nil {
			t.Fatal(n, e)
		}
	}
	if len(samples)*2 != len(pcm) || d.Info().Channels != channels {
		t.Fatal("float format or length mismatch")
	}
	for i, v := range samples {
		value := math.Min(32767, math.Max(-32768, float64(v)*32768))
		want := int16(binary.LittleEndian.Uint16(pcm[2*i:]))
		if !(math.Abs(value-float64(want)) <= .502) {
			t.Fatalf("float sample %d: %g vs %d", i, v, want)
		}
	}
	for _, at := range []int{733, 0, len(samples)/channels - 1} {
		if err := s.SeekFrame(int64(at)); err != nil {
			t.Fatal(err)
		}
		n, e := s.Read(buf[:])
		if n == 0 || e != nil {
			t.Fatal(n, e)
		}
		for k, v := range buf[:n] {
			if v != samples[at*channels+k] {
				t.Fatalf("float seek %d", at)
			}
		}
	}
}

// Opt-in differential test. A real file (not stdout) lets the encoder
// finalize the frame count and delay/padding fields before decoding.
func TestFFmpeg(t *testing.T) {
	exe := os.Getenv("FFMPEG")
	if exe == "" {
		t.Skip("set FFMPEG to a binary with libmp3lame and mp3float")
	}
	sources := []string{"sine=frequency=837", "anoisesrc=seed=223:amplitude=0.3", "aevalsrc=sin(t*1234)*0.3|sin(t*2345)*0.2", "aevalsrc=sin(t*1234)*0.3|sin(t*1234)*0.3"}
	path := filepath.Join(t.TempDir(), "probe.mp3")
	for _, rate := range []int{8000, 11025, 12000, 16000, 22050, 24000, 32000, 44100, 48000} {
		for i, source := range sources {
			for _, opt := range [][2]string{{"-b:a", "64k"}, {"-q:a", "3"}} {
				t.Run(fmt.Sprintf("%d/source%d/%s", rate, i, opt[1]), func(t *testing.T) {
					cmd := exec.Command(exe, "-v", "error", "-f", "lavfi", "-i", source, "-ar", strconv.Itoa(rate), "-t", "1.4", "-c:a", "libmp3lame", opt[0], opt[1], "-y", path)
					if out, err := cmd.CombinedOutput(); err != nil {
						t.Fatalf("encode: %v: %s", err, out)
					}
					want, err := exec.Command(exe, "-v", "error", "-c:a", "mp3float", "-i", path, "-f", "s16le", "-").Output()
					if err != nil {
						t.Fatal(err)
					}
					data, err := os.ReadFile(path)
					if err != nil {
						t.Fatal(err)
					}
					d, err := velora.OpenMP3(bytes.NewReader(data))
					if err != nil {
						t.Fatal(err)
					}
					got, err := io.ReadAll(d)
					if err != nil || len(got) != len(want) || len(got) == 0 {
						t.Fatalf("got %d want %d: %v", len(got), len(want), err)
					}
					for j := 0; j < len(got); j += 2 {
						sample := func(p []byte) int { return int(int16(binary.LittleEndian.Uint16(p[j:]))) }
						if delta := sample(got) - sample(want); delta > 1 || delta < -1 {
							t.Fatalf("sample %d delta %d", j/2, delta)
						}
					}
					checkFloat(t, data, got, d.Format().Channels)
					s := d.(velora.SeekableDecoder)
					stride := 2 * d.Format().Channels
					for _, frame := range []int{len(got)/stride - 1, 0, 733, len(got) / stride / 2} {
						if err := s.SeekFrame(int64(frame)); err != nil {
							t.Fatal(err)
						}
						tail, err := io.ReadAll(s)
						if err != nil || !bytes.Equal(tail, got[frame*stride:]) {
							t.Fatalf("seek %d: %v", frame, err)
						}
					}
				})
			}
		}
	}
}
