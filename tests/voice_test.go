package tests

import (
	"bytes"
	"encoding/binary"
	"errors"
	v "github.com/YHQY-Dev/velora/v2"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestVoiceReference(t *testing.T) {
	for _, tc := range []struct {
		enc, ext string
		codec    v.Codec
	}{{"pcm_alaw", "wav", v.CodecALaw}, {"pcm_mulaw", "wav", v.CodecMuLaw}, {"pcm_alaw", "au", v.CodecALaw}, {"pcm_mulaw", "au", v.CodecMuLaw}, {"adpcm_ima_wav", "wav", v.CodecIMA}, {"adpcm_ms", "wav", v.CodecMSADPCM}} {
		for _, ch := range []string{"1", "2"} {
			t.Run(tc.enc+"/"+tc.ext+ch, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "voice."+tc.ext)
				matrixFF(t, "-f", "lavfi", "-i", "anoisesrc=seed=383:r=16000:d=1.45", "-af", "pan=stereo|c0=c0|c1=-0.33*c0", "-ac", ch, "-c:a", tc.enc, path)
				raw, e := os.ReadFile(path)
				if e != nil {
					t.Fatal(e)
				}
				want := matrixFF(t, "-i", path, "-f", "s16le", "-")
				d := matrixOpen(t, raw)
				if d.Info().Codec != tc.codec || d.Format().BitsPerSample != 16 {
					t.Fatal(d.Info())
				}
				// Some FFmpeg versions decode the padded tail even when the
				// muxer wrote the original sample count in the fact chunk.
				if tc.codec == v.CodecIMA || tc.codec == v.CodecMSADPCM {
					i := bytes.Index(raw, []byte("fact"))
					if i < 0 {
						t.Fatal("missing fact")
					}
					frames := int(binary.LittleEndian.Uint32(raw[i+8:]))
					if frames < 23200 || frames > len(want)/(2*d.Format().Channels) {
						t.Fatal(frames)
					}
					want = want[:frames*2*d.Format().Channels]
					if tc.codec == v.CodecIMA {
						want = imaReference(t, raw, want, d.Format().Channels)
					}
				}
				got, e := io.ReadAll(d)
				if e != nil || !bytes.Equal(got, want) {
					t.Fatal(len(got), len(want), e)
				}
				m, r, e := v.ProbeStream(&fragmented{src: bytes.NewReader(raw)})
				if e != nil || m.Tracks[0].Codec != tc.codec {
					t.Fatal(m, e)
				}
				d, e = v.Open(r)
				if e != nil {
					t.Fatal(e)
				}
				got, e = io.ReadAll(d)
				if e != nil || !bytes.Equal(got, want) {
					t.Fatal(e, len(got))
				}
				randomSeeks(t, raw, want)
				fd, err := v.OpenFloat32(bytes.NewReader(raw))
				if err != nil {
					t.Fatal(err)
				}
				for _, at := range []int64{3073, 1, 0} {
					if err := v.SeekFrame(fd, at); err != nil {
						t.Fatal(err)
					}
					var f [39]float32
					n, err := fd.Read(f[:])
					if n == 0 || err != nil {
						t.Fatal(n, err)
					}
					for j, x := range f[:n] {
						offset := 2 * (int(at)*d.Format().Channels + j)
						if x != float32(int16(binary.LittleEndian.Uint16(want[offset:])))/32768 {
							t.Fatal(at, j, x)
						}
					}
				}
			})
		}
	}
}
func TestLawCodes(t *testing.T) {
	for _, tc := range []struct {
		enc  uint32
		want []int16
	}{{1, []int16{-32124, 0, 32124, 0}}, {27, []int16{-5504, -848, 5504, 848}}} {
		h := livePCMHeader("AU")
		binary.BigEndian.PutUint32(h[12:], tc.enc)
		d := matrixOpen(t, append(h, 0, 127, 128, 255))
		var b [2]byte
		for _, x := range tc.want {
			for i := range b {
				if n, e := d.Read(b[i : i+1]); n != 1 || e != nil {
					t.Fatal(n, e)
				}
			}
			if int16(binary.LittleEndian.Uint16(b[:])) != x {
				t.Fatal(tc.enc, x, b)
			}
		}
	}
}
func TestMSBlocks(t *testing.T) {
	// One custom predictor (1/2,0), a full mono block then a short block.
	h := []byte("RIFF\x40\x00\x00\x00WAVEfmt \x1a\x00\x00\x00\x02\x00\x01\x00\x40\x1f\x00\x00\xe0\x2e\x00\x00\x09\x00\x04\x00\x08\x00\x06\x00\x01\x00\x80\x00\x00\x00data\x11\x00\x00\x00")
	raw := append(h, 0, 16, 0, 253, 255, 42, 0, 0x1f, 0, 0, 16, 0, 4, 0, 6, 0, 0x10, 0)
	d := matrixOpen(t, raw)
	want := []int16{42, -3, 15, -9, -4, -2, 6, 4, 18, 9}
	for _, pos := range []int{0, 9, 6, 5, 10} {
		if e := v.SeekFrame(d, int64(pos)); e != nil {
			t.Fatal(e)
		}
		p, e := io.ReadAll(d)
		if e != nil || len(p) != 2*(len(want)-pos) {
			t.Fatal(pos, len(p), e)
		}
		for j, x := range want[pos:] {
			if int16(binary.LittleEndian.Uint16(p[2*j:])) != x {
				t.Fatal(pos, j, p)
			}
		}
	}
	raw[len(h)] = 1
	if _, e := io.ReadAll(matrixOpen(t, raw)); !errors.Is(e, v.ErrCorrupt) {
		t.Fatal(e)
	}
	for _, off := range []int{36, 38, 40} {
		bad := bytes.Clone(raw)
		bad[off] = 0
		if _, e := v.Open(bytes.NewReader(bad)); !errors.Is(e, v.ErrCorrupt) {
			t.Fatal(off, e)
		}
	}
}

func TestIMABlocks(t *testing.T) {
	h := []byte("RIFF\x38\x00\x00\x00WAVEfmt \x14\x00\x00\x00\x11\x00\x01\x00\x40\x1f\x00\x00\xc7\x1b\x00\x00\x08\x00\x04\x00\x02\x00\x09\x00data\x10\x00\x00\x00")
	raw := append(h, make([]byte, 16)...)
	raw[56] = 42
	d := matrixOpen(t, raw)
	if e := v.SeekFrame(d, 9); e != nil {
		t.Fatal(e)
	}
	got, e := io.ReadAll(d)
	if e != nil || len(got) != 18 || got[0] != 42 {
		t.Fatal(got, e)
	}
	for n := 48; n < 64; n++ {
		if _, e := io.ReadAll(matrixOpen(t, raw[:n])); !errors.Is(e, io.ErrUnexpectedEOF) {
			t.Fatal(n, e)
		}
	}
	raw[50] = 89
	if _, e := io.ReadAll(matrixOpen(t, raw)); !errors.Is(e, v.ErrCorrupt) {
		t.Fatal(e)
	}
}
