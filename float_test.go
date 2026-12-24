package velora_test

import (
	"bytes"
	"encoding/binary"
	v "github.com/YHQY-Dev/velora/v2"
	"io"
	"math"
	"os"
	"os/exec"
	"testing"
	"testing/iotest"
)

func TestFloatPrecision(t *testing.T) {
	for _, w := range []int{1, 2, 3, 4} {
		p := make([]byte, 2*w)
		p[w-1] = 128
		p[w] = 1
		if w == 1 {
			p[0] = 0
			p[1] = 129
		}
		d, e := v.OpenFloat32(iotest.OneByteReader(bytes.NewReader(waveFile(1, w*8, p))))
		if e != nil {
			t.Fatal(e)
		}
		for _, want := range []float32{-1, 1 / float32(uint64(1)<<(8*w-1))} {
			var b [3]float32
			n, e := d.Read(b[:])
			if e != nil || n != 1 || b[0] != want {
				t.Fatal(w, n, e, b)
			}
		}
	}
}
func TestFloatFiles(t *testing.T) {
	ff := os.Getenv("FFMPEG")
	if ff == "" {
		t.Skip("set FFMPEG")
	}
	for _, tc := range []struct {
		codec, ext string
		c          v.Codec
	}{{"pcm_s24be", "aiff", v.CodecPCM}, {"pcm_s24le", "wav", v.CodecPCM}, {"flac", "flac", v.CodecFLAC}, {"libmp3lame", "mp3", v.CodecMP3}, {"libvorbis", "ogg", v.CodecVorbis}, {"libopus", "opus", v.CodecOpus}, {"aac", "aac", v.CodecAAC}, {"aac", "m4a", v.CodecAAC}, {"alac", "m4a", v.CodecALAC}} {
		t.Run(tc.ext, func(t *testing.T) {
			path := t.TempDir() + "/x." + tc.ext
			if b, e := exec.Command(ff, "-v", "error", "-f", "lavfi", "-i", "aevalsrc=0.27*sin(1024*t*t+99*t)|0.4*cos(600*t):s=48000:d=2.6", "-c:a", tc.codec, path).CombinedOutput(); e != nil {
				t.Fatal(e, string(b))
			}
			src, _ := os.ReadFile(path)
			a, e := v.Open(bytes.NewReader(src))
			if e != nil {
				t.Fatal(e)
			}
			pcm, e := io.ReadAll(a)
			if e != nil {
				t.Fatal(e)
			}
			var samples []float32
			for _, policy := range []v.SeekPolicy{v.SeekFast, v.SeekLowMemory, v.SeekBalanced, v.SeekDisabled} {
				d, e := v.OpenFloat32(bytes.NewReader(src), v.WithSeekPolicy(policy))
				if e != nil {
					t.Fatal(e)
				}
				if d.Info() != a.Info() || d.Info().Codec != tc.c {
					t.Fatal(d.Info(), a.Info())
				}
				var buf [701]float32
				var got []float32
				for {
					n, e := d.Read(buf[:])
					got = append(got, buf[:n]...)
					if e == io.EOF {
						break
					}
					if e != nil || n == 0 {
						t.Fatal(e)
					}
				}
				if len(got)*a.Format().BitsPerSample/8 != len(pcm) {
					t.Fatal(len(got), len(pcm))
				}
				if samples == nil {
					samples = got
					fractional := false
					for i, x := range got {
						if math.IsNaN(float64(x)) || math.Abs(float64(x)) > 1 {
							t.Fatal(i, x)
						}
						if tc.c != v.CodecPCM && tc.c != v.CodecFLAC && tc.c != v.CodecALAC {
							v16 := int16(binary.LittleEndian.Uint16(pcm[i*2:]))
							diff := math.Abs(float64(x)*32768 - float64(v16))
							if diff > 0.501 {
								t.Fatal(i, x, v16)
							}
							fractional = fractional || diff > .01
						}
					}
					if !fractional && d.Info().BitsPerSample == 0 {
						t.Fatal("already quantized")
					}
				}
				if policy == v.SeekDisabled {
					if v.SeekFrame(d, 0) != v.ErrNotSeekable {
						t.Fatal("seek")
					}
					continue
				}
				for _, frame := range []int{106667, 0, 60123, 13} {
					if e := v.SeekFrame(d, int64(frame)); e != nil {
						t.Fatal(e)
					}
					n, e := d.Read(buf[:])
					if n == 0 || e != nil {
						t.Fatal(n, e)
					}
					for i, x := range buf[:n] {
						if x != samples[2*frame+i] {
							t.Fatal(policy, frame, i, x, samples[2*frame+i])
						}
					}
				}
			}
		})
	}
}
