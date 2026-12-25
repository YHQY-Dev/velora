package tests

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	v "github.com/YHQY-Dev/velora/v2"
)

type measuredCursor struct {
	io.ReadSeeker
	read int64
}

func (m *measuredCursor) Read(p []byte) (int, error) {
	n, e := m.ReadSeeker.Read(p)
	m.read += int64(n)
	return n, e
}

func TestVorbisSkipIndex(t *testing.T) {
	raw := matrixFF(t, "-f", "lavfi", "-i", "anoisesrc=seed=35:r=48000:d=18", "-c:a", "libvorbis", "-f", "ogg", "-")
	want, err := io.ReadAll(matrixOpen(t, raw))
	if err != nil {
		t.Fatal(err)
	}
	m := &measuredCursor{ReadSeeker: bytes.NewReader(raw)}
	d, err := v.Open(m)
	if err != nil {
		t.Fatal(err)
	}
	for _, sec := range []int{17, 14, 7, 3, 12} {
		m.read = 0
		pos := sec*48000 + 3
		if err := v.SeekFrame(d, int64(pos)); err != nil {
			t.Fatal(err)
		}
		var p [777]byte
		if _, err := io.ReadFull(d, p[:]); err != nil || !bytes.Equal(p[:], want[pos*2:pos*2+len(p)]) {
			t.Fatal(sec, err)
		}
		if sec == 14 && m.read > int64(len(raw)/3) {
			t.Fatal("replayed prefix", m.read)
		}
	}
}

type countAt struct {
	io.ReaderAt
	meter *measuredCursor
}

func (c countAt) ReadAt(p []byte, at int64) (int, error) {
	n, err := c.ReaderAt.ReadAt(p, at)
	c.meter.read += int64(n)
	return n, err
}

// Opt in: 100 deterministic scrubs after one late cold seek. Times include
// delivery of the first sample, not file generation or decoder construction.
func TestSeekLatency(t *testing.T) {
	seconds, ok := map[string][]int{"short": {18}, "full": {1800, 3600, 10800}}[os.Getenv("VELORA_LATENCY")]
	if !ok {
		t.Skip("set VELORA_LATENCY=short or full")
	}
	for _, duration := range seconds {
		for _, tc := range []struct{ encoder, ext string }{{"libmp3lame", "mp3"}, {"aac", "adts"}, {"libopus", "opus"}, {"libvorbis", "ogg"}} {
			t.Run(fmt.Sprintf("%s/%ds", tc.encoder, duration), func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "seek.bin")
				matrixFF(t, "-f", "lavfi", "-i", fmt.Sprintf("anoisesrc=seed=361:r=48000:d=%d", duration), "-c:a", tc.encoder, "-f", tc.ext, path)
				f, err := os.Open(path)
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				m := &measuredCursor{ReadSeeker: f}
				opts := []v.Option{v.WithSeekPolicy(v.SeekFast)}
				if tc.encoder == "libopus" && os.Getenv("VELORA_OPUS_DENSE") == "1" {
					opts = append(opts, v.WithIndexBudget(24<<20))
				}
				d, err := v.Open(m, opts...)
				if err != nil {
					t.Fatal(err)
				}
				var reference v.Decoder
				var windows [100][1023]byte
				if tc.encoder == "libopus" && os.Getenv("VELORA_OPUS_CACHE") == "1" {
					reference = d
					info, err := f.Stat()
					if err != nil {
						t.Fatal(err)
					}
					start := time.Now()
					index, err := v.BuildOpusIndex(f, info.Size(), 24<<20)
					if err != nil {
						t.Fatal(err)
					}
					t.Logf("build %v, cache %d B", time.Since(start), len(index))
					start = time.Now()
					d, err = v.OpenIndexedOpus(countAt{f, m}, info.Size(), index)
					if err != nil {
						t.Fatal(err)
					}
					t.Logf("verified reopen %v", time.Since(start))
				}
				var latency, reads [100]int64
				buf := make([]byte, d.Format().Channels*d.Format().BitsPerSample/8)
				for i := -1; i < 100; i++ {
					percent := (i * 37) % 100
					if i < 0 {
						percent = 99
					}
					target := int64(duration) * 48000 * int64(percent) / 100
					m.read = 0
					start := time.Now()
					if err := v.SeekFrame(d, target); err != nil {
						t.Fatal(i, err)
					}
					if _, err := io.ReadFull(d, buf); err != nil {
						t.Fatal(i, err)
					}
					elapsed := time.Since(start)
					if i < 0 {
						t.Logf("cold %v %d B", elapsed, m.read)
						continue
					}
					latency[i] = elapsed.Nanoseconds()
					reads[i] = m.read
					if reference != nil {
						copy(windows[percent][:], buf)
						if _, err := io.ReadFull(d, windows[percent][len(buf):]); err != nil {
							t.Fatal(err)
						}
					}
				}
				if reference != nil {
					// Independent forward-only pass, outside the timed region.
					var pos int64
					for percent, got := range windows {
						at := int64(duration) * 48000 * int64(percent) / 100 * int64(len(buf))
						if _, err := io.CopyN(io.Discard, reference, at-pos); err != nil {
							t.Fatal(err)
						}
						var want [1023]byte
						if _, err := io.ReadFull(reference, want[:]); err != nil || got != want {
							t.Fatal(percent, err)
						}
						pos = at + int64(len(want))
					}
				}
				sort.Slice(latency[:], func(i, j int) bool { return latency[i] < latency[j] })
				sort.Slice(reads[:], func(i, j int) bool { return reads[i] < reads[j] })
				for _, p := range []int{50, 95, 99} {
					t.Logf("P%d %v, input P%d %d B", p, time.Duration(latency[p-1]), p, reads[p-1])
				}
			})
		}
	}
}
