package tests

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
)

// Mutate a valid entry and refresh the checksum to exercise parsing and
// restoration rather than spending the fuzz budget on the digest guard.
func FuzzOpusIndex(f *testing.F) {
	head := append([]byte("OpusHead"), 1, 2, 56, 1, 128, 187, 0, 0, 0, 0, 0)
	tags := append([]byte("OpusTags"), make([]byte, 8)...)
	var frames [50][]byte
	for i := range frames {
		frames[i] = []byte{248, 255, 254}
	}
	raw := bytes.Join([][]byte{page(0, 2, 0, head), page(1, 0, 0, tags), page(2, 0, 48000, frames[:]...), page(3, 4, 48900, frames[0])}, nil)
	size := int64(len(raw))
	index, err := v.BuildOpusIndex(bytes.NewReader(raw), size, 24576)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(uint16(0), []byte{})
	f.Add(uint16(1), []byte{255, 255, 255, 255})
	f.Add(uint16(24), []byte{255, 255, 255, 255})
	f.Fuzz(func(t *testing.T, back uint16, p []byte) {
		body := bytes.Clone(index[:len(index)-sha256.Size])
		copy(body[len(body)-1-int(back)%len(body):], p)
		h := sha256.New()
		h.Write(raw)
		h.Write(body)
		d, err := v.OpenIndexedOpus(bytes.NewReader(raw), size, h.Sum(body))
		if err != nil {
			return
		}
		for _, n := range []int64{47688, 0, 48587} {
			if err := d.SeekFrame(n); err == nil {
				var buf [32]byte
				_, _ = d.Read(buf[:])
			}
		}
	})
}

func TestOpusIndex(t *testing.T) {
	for _, channels := range []string{"1", "2"} {
		raw := matrixFF(t, "-f", "lavfi", "-i", "anoisesrc=seed=361:r=48000:d=23", "-ac", channels, "-c:a", "libopus", "-b:a", "128k", "-f", "ogg", "-")
		ref := matrixOpen(t, raw)
		width := ref.Format().Channels * 2
		want, err := io.ReadAll(ref)
		if err != nil {
			t.Fatal(err)
		}
		size := int64(len(raw))
		if _, err := v.BuildOpusIndex(bytes.NewReader(raw), size, 3); !errors.Is(err, v.ErrInvalidOption) {
			t.Fatal(err)
		}
		if _, err := v.BuildOpusIndex(bytes.NewReader(append(raw, raw...)), 2*size, 24<<10); err == nil {
			t.Fatal("chained input")
		}
		for _, limit := range []int{1, 3, 24} {
			idx, err := v.BuildOpusIndex(bytes.NewReader(raw), size, limit*24576)
			if err != nil || len(idx) > limit*24576 {
				t.Fatal(limit, len(idx), err)
			}
			changed := bytes.Clone(raw)
			changed[len(raw)/2] ^= 1
			if _, err := v.OpenIndexedOpus(bytes.NewReader(changed), size, idx); !errors.Is(err, v.ErrOpusIndex) {
				t.Fatal(err)
			}
			for _, bad := range [][]byte{nil, idx[1:], idx[:len(idx)-1], bytes.Clone(idx)} {
				if len(bad) == len(idx) {
					bad[len(bad)/2] ^= 1
				}
				if _, err := v.OpenIndexedOpus(bytes.NewReader(raw), size, bad); !errors.Is(err, v.ErrOpusIndex) {
					t.Fatal(err)
				}
			}
			for worker := 0; worker < 2; worker++ {
				t.Run(fmt.Sprintf("%sch/%d/%d", channels, limit, worker), func(t *testing.T) {
					t.Parallel()
					d, err := v.OpenIndexedOpus(bytes.NewReader(raw), size, idx)
					if err != nil {
						t.Fatal(err)
					}
					for _, at := range []int{22*48000 + 17, 0, 48000 - 312, 8*48000 - 312, 18*48000 + 3, 11 * 48000, 1, len(want) / width, 22 * 48000} {
						if err := d.SeekFrame(int64(at)); err != nil {
							t.Fatal(at, err)
						}
						got, err := io.ReadAll(io.LimitReader(d, 13857))
						if err != nil || !bytes.Equal(got, want[at*width:at*width+len(got)]) || len(got) == 0 && at*width != len(want) {
							t.Fatal(at, len(got), err)
						}
					}
				})
			}
		}
	}
}

func TestMP3ReservoirReplay(t *testing.T) {
	for _, rate := range []string{"16000", "24000", "44100", "48000"} {
		t.Run(rate, func(t *testing.T) {
			raw := matrixFF(t, "-f", "lavfi", "-i", "anoisesrc=seed=714:r="+rate+":d=17", "-ac", "2", "-c:a", "libmp3lame", "-b:a", "32k", "-f", "mp3", "-")
			want, err := io.ReadAll(matrixOpen(t, raw))
			if err != nil {
				t.Fatal(err)
			}
			for _, budget := range []int{48, 13 * 24, 1 << 20} {
				d, err := v.Open(bytes.NewReader(raw), v.WithSeekPolicy(v.SeekFast), v.WithIndexBudget(budget))
				if err != nil {
					t.Fatal(err)
				}
				for i := 0; i < 128; i++ {
					var buf [1009]byte
					at := (len(want) - len(buf)) / 4 * ((i*73 + 97) % 101) / 101
					if err := v.SeekFrame(d, int64(at)); err != nil {
						t.Fatal(budget, at, err)
					}
					if _, err := io.ReadFull(d, buf[:]); err != nil || !bytes.Equal(buf[:], want[at*4:at*4+len(buf)]) {
						t.Fatal(budget, at, err)
					}
				}
			}
		})
	}
}
