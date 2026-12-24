package tests

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
)

// Build headers directly so EOF and truncation checks also run without FFmpeg.
func livePCMHeader(kind string) []byte {
	be := binary.BigEndian
	if kind == "AU" {
		h := make([]byte, 24)
		copy(h, ".snd")
		be.PutUint32(h[4:], 24)
		be.PutUint32(h[8:], math.MaxUint32)
		be.PutUint32(h[12:], 4)
		be.PutUint32(h[16:], 48000)
		be.PutUint32(h[20:], 2)
		return h
	}
	h := make([]byte, 68)
	copy(h, "caff\x00\x01\x00\x00desc")
	be.PutUint64(h[12:], 32)
	be.PutUint64(h[20:], math.Float64bits(48000))
	copy(h[28:], "lpcm")
	if kind == "CAF-LE" {
		be.PutUint32(h[32:], 2)
	}
	be.PutUint32(h[36:], 6)
	be.PutUint32(h[40:], 1)
	be.PutUint32(h[44:], 2)
	be.PutUint32(h[48:], 24)
	copy(h[52:], "data")
	be.PutUint64(h[56:], math.MaxUint64)
	return h
}

func TestLivePCM(t *testing.T) {
	for _, kind := range []string{"AU", "CAF-BE", "CAF-LE"} {
		t.Run(kind, func(t *testing.T) {
			h := livePCMHeader(kind)
			pcm := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
			want := []byte{3, 2, 1, 6, 5, 4, 9, 8, 7, 12, 11, 10}
			if kind == "CAF-LE" {
				want = pcm
			}
			for n := 0; n <= len(pcm); n++ {
				data := append(h, pcm[:n]...)
				src := &fragmented{src: bytes.NewReader(data)}
				m, replay, err := v.ProbeStream(src)
				if err != nil || len(m.Tracks) != 1 || m.Tracks[0].FramesKnown || src.src.Len() != n {
					t.Fatal(n, m, err, src.src.Len())
				}
				d, err := v.Open(replay)
				if err != nil || d.Info().TotalFrames != -1 {
					t.Fatal(n, err)
				}
				var got []byte
				var one [1]byte
				for err == nil {
					var k int
					k, err = d.Read(one[:])
					got = append(got, one[:k]...)
					if k == 0 && err == nil {
						t.Fatal(io.ErrNoProgress)
					}
				}
				if !bytes.Equal(got, want[:n/3*3]) || n%6 == 0 && err != io.EOF || n%6 != 0 && !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatal(n, got, err)
				}
			}
			d, err := v.Open(bytes.NewReader(append(h, pcm...)))
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := d.(v.SeekableDecoder); ok {
				t.Fatal("unbounded payload advertised seeking")
			}
			got, err := io.ReadAll(d)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatal(got, err)
			}
		})
	}
}

func TestCAFInvalidLiveSize(t *testing.T) {
	for _, tag := range []string{"data", "free"} {
		h := livePCMHeader("CAF-BE")
		copy(h[52:], tag)
		if tag == "data" {
			binary.BigEndian.PutUint64(h[56:], math.MaxUint64-1)
		}
		if _, err := v.Open(bytes.NewReader(h)); !errors.Is(err, v.ErrCorrupt) {
			t.Fatal(tag, err)
		}
	}
}
