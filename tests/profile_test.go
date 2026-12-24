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

// Check the public, floating-point path independently of integer PCM comparisons.
// Read across unit boundaries, then restore an unaligned sample-frame position.
func checkProfile(t *testing.T, data []byte, codec v.Codec) {
	t.Helper()
	m, e := v.Probe(bytes.NewReader(data), int64(len(data)))
	if e != nil || len(m.Tracks) != 1 || m.Tracks[0].Codec != codec || !m.Tracks[0].Supported {
		t.Fatal(m, e)
	}
	d, e := v.OpenFloat32(bytes.NewReader(data), v.WithIndexBudget(1))
	if e != nil {
		t.Fatal(e)
	}
	s := d.Info()
	if s.Codec != codec || s.Channels < 1 || s.SampleRate < 1 {
		t.Fatal(s)
	}
	read := func(p []float32) {
		for len(p) > 0 {
			n, e := d.Read(p)
			if n == 0 || e != nil && !(n == len(p) && e == io.EOF) {
				t.Fatal(n, e)
			}
			p = p[n:]
		}
	}
	pos := 4095 * s.Channels
	want := make([]float32, pos+257)
	read(want)
	if e := d.(v.SeekableFloatDecoder).SeekFrame(4095); e != nil {
		t.Fatal(e)
	}
	got := make([]float32, 257)
	read(got)
	for i, x := range got {
		if x != want[pos+i] || math.IsInf(float64(x), 0) {
			t.Fatal(codec, i, x, want[pos+i])
		}
	}
}

// Check the default FFmpeg dither sequence as well as channel energy.
// Compare native floats: on quiet low-pass LFE, a single S16 rounding
// step can dominate the signal error. Check S16 separately in LSB units.
func TestDolbyNoise(t *testing.T) {
	for _, c := range []v.Codec{v.CodecAC3, v.CodecEAC3} {
		t.Run(string(c), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "noise."+string(c))
			matrixFF(t, "-f", "lavfi", "-i", "anoisesrc=amplitude=0.1:seed=23:d=0.6:s=48000", "-af", "pan=5.1(side)|FL=c0|FR=0.4*c0|FC=0.2*c0|LFE=0.1*c0|SL=0.5*c0|SR=0.7*c0", "-c:a", string(c), "-b:a", "448k", path)
			p, e := os.ReadFile(path)
			if e != nil {
				t.Fatal(e)
			}
			checkProfile(t, p, c)
			d, e := v.OpenFloat32(bytes.NewReader(p))
			if e != nil {
				t.Fatal(e)
			}
			var got []float32
			var buf [4096]float32
			for {
				n, err := d.Read(buf[:])
				got = append(got, buf[:n]...)
				if err == io.EOF {
					break
				}
				if err != nil || n == 0 {
					t.Fatal(n, err)
				}
			}
			want := matrixFF(t, "-i", path, "-f", "f32le", "-")
			pcm, e := io.ReadAll(matrixOpen(t, p))
			ref := matrixFF(t, "-i", path, "-f", "s16le", "-")
			if e != nil || len(got)*4 != len(want) || len(got)*2 != len(pcm) || len(pcm) != len(ref) || len(got)%6 != 0 {
				t.Fatal(len(got), len(want), len(pcm), len(ref), e)
			}
			for ch := 0; ch < 6; ch++ {
				var a, b, diff, quant float64
				for i := ch; i < len(got); i += 6 {
					delta := float64(int16(binary.LittleEndian.Uint16(pcm[2*i:]))) - float64(int16(binary.LittleEndian.Uint16(ref[2*i:])))
					quant += delta * delta
					x, y := float64(got[i]), float64(math.Float32frombits(binary.LittleEndian.Uint32(want[4*i:])))
					a += x * x
					b += y * y
					diff += (x - y) * (x - y)
				}
				db := 10 * math.Log10(a/b)
				rms := math.Sqrt(quant / float64(len(got)/6))
				t.Logf("channel %d: %.3f dB, float SNR %.2f dB, S16 RMS %.3f LSB", ch, db, 10*math.Log10(b/diff), rms)
				if !(math.Abs(db) < 0.1 && 10*math.Log10(b/diff) > 40 && rms <= 1) {
					t.Error(ch, db)
				}
			}
		})
	}
}

func TestDolbySurround(t *testing.T) {
	for _, c := range []v.Codec{v.CodecAC3, v.CodecEAC3} {
		t.Run(string(c), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "surround."+string(c))
			matrixFF(t, "-f", "lavfi", "-i", "aevalsrc=0.2*sin(1234*t+130*t*t)|0.2*sin(3500*t)|0.2*sin(2357*t)|0.2*sin(301*t)|0.2*sin(5555*t)|0.2*sin(7888*t):c=5.1(side):d=0.6:s=48000", "-c:a", string(c), "-b:a", "448k", path)
			p, e := os.ReadFile(path)
			if e != nil {
				t.Fatal(e)
			}
			checkProfile(t, p, c)
			d := matrixOpen(t, p)
			if d.Info().Channels != 6 || !d.Info().Layout.Valid(6) {
				t.Fatal(d.Info())
			}
			got, e := io.ReadAll(d)
			want := matrixFF(t, "-i", path, "-f", "s16le", "-")
			if e != nil || len(got) != len(want) {
				t.Fatal(len(got), len(want), e)
			}
			for ch := 0; ch < 6; ch++ {
				var power, noise float64
				for i := 2 * ch; i < len(got); i += 12 {
					x := float64(int16(binary.LittleEndian.Uint16(want[i:])))
					err := x - float64(int16(binary.LittleEndian.Uint16(got[i:])))
					power += x * x
					noise += err * err
				}
				if !(power > noise*1e5) {
					t.Error(ch, 10*math.Log10(power/noise))
				}
			}
		})
	}
}
