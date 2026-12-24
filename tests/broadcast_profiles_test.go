package tests

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
)

// Cross the WMA transform-size thresholds and exercise mono synthesis,
// including non-48 kHz ASF packet durations. Compare the whole decoded file.
func TestWMAMono(t *testing.T) {
	for _, codec := range []string{"wmav1", "wmav2"} {
		for _, rate := range []string{"16000", "22050", "44100"} {
			t.Run(codec+"/"+rate, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "mono.wma")
				matrixFF(t, "-f", "lavfi", "-i", "aevalsrc=0.22*sin(1300*t+317*t*t):d=1.6:s="+rate, "-c:a", codec, "-b:a", "64k", path)
				p, e := os.ReadFile(path)
				if e != nil {
					t.Fatal(e)
				}
				checkProfile(t, p, v.CodecWMA)
				d := matrixOpen(t, p)
				got, e := io.ReadAll(d)
				if e != nil {
					t.Fatal(e)
				}
				want := matrixFF(t, "-i", path, "-f", "s16le", "-")
				if len(got) != len(want) || d.Format().Channels != 1 {
					t.Fatal(len(got), len(want), d.Format())
				}
				var power, diff float64
				for i := 0; i < len(got); i += 2 {
					x := float64(int16(binary.LittleEndian.Uint16(want[i:])))
					y := float64(int16(binary.LittleEndian.Uint16(got[i:])))
					power += x * x
					diff += (x - y) * (x - y)
				}
				snr := 10 * math.Log10(power/diff)
				t.Logf("%.2f dB", snr)
				if !(snr > 50) {
					t.Fatal("low SNR")
				}
				randomSeeks(t, p, got)
			})
		}
	}
}

func TestWMABitrates(t *testing.T) {
	for _, rate := range []string{"64k", "96k", "128k", "192k"} {
		t.Run(rate, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "stereo.wma")
			matrixFF(t, "-f", "lavfi", "-i", "aevalsrc=0.2*sin(1735*t+183*t*t)|0.17*sin(5100*t+137*t*t):s=44100:d=3.2", "-c:a", "wmav2", "-b:a", rate, path)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			pcm, err := io.ReadAll(matrixOpen(t, data))
			if err != nil {
				t.Fatal(err)
			}
			randomSeeks(t, data, pcm)
			compareFloatFile(t, os.Getenv("FFMPEG"), path, 40)
		})
	}
}

func TestBroadcastFloatRewind(t *testing.T) {
	for _, c := range matrix {
		switch c.name {
		case "AC3", "EAC3", "WMA1", "WMA2":
		default:
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			_, p := c.input(t)
			d, e := v.OpenFloat32(bytes.NewReader(p), v.WithSeekPolicy(v.SeekFast))
			if e != nil {
				t.Fatal(e)
			}
			var buf [513]float32
			var want []float32
			for {
				n, e := d.Read(buf[:])
				want = append(want, buf[:n]...)
				if e == io.EOF {
					break
				}
				if e != nil || n == 0 {
					t.Fatal(n, e)
				}
			}
			for _, frame := range []int64{91893, 12481, 42271, 0, 71317} {
				if e := v.SeekFrame(d, frame); e != nil {
					t.Fatal(e)
				}
				n, e := d.Read(buf[:])
				if e != nil || n == 0 {
					t.Fatal(n, e)
				}
				for i, x := range buf[:n] {
					if x != want[int(frame)*d.Info().Channels+i] {
						t.Fatal("float seek", frame, i)
					}
				}
			}
		})
	}
}
