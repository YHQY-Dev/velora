package compare

import (
	"bytes"
	"github.com/YHQY-Dev/velora/v2"
	gen "github.com/gen2brain/mp3"
	tph "github.com/tphakala/go-mp3"
	"io"
	"os"
	"testing"
)

type stream struct{ io.Reader }

func BenchmarkDecode(b *testing.B) {
	path := os.Getenv("MP3_FILE")
	if path == "" {
		b.Skip("set MP3_FILE to an MP3 without Xing/Info or trailing tags")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		b.Fatal(err)
	}
	var buf [2304]float32
	var raw [4608]byte
	tests := []struct {
		name string
		run  func() (int, error)
	}{
		{"Velora_S16", func() (int, error) {
			d, e := velora.OpenMP3(stream{bytes.NewReader(data)})
			if e != nil {
				return 0, e
			}
			n := 0
			for {
				m, e := d.Read(raw[:])
				n += m
				if e != nil {
					return n / 2, e
				}
			}
		}},
		{"Velora_F32", func() (int, error) {
			d, e := velora.OpenMP3Float32(stream{bytes.NewReader(data)})
			if e != nil {
				return 0, e
			}
			n := 0
			for {
				m, e := d.Read(buf[:])
				n += m
				if e != nil {
					return n, e
				}
			}
		}},
		{"gen2brain_F32", func() (int, error) {
			d, e := gen.NewReader(stream{bytes.NewReader(data)})
			if e != nil {
				return 0, e
			}
			n := 0
			for {
				m, e := d.Read(buf[:])
				n += m
				if e != nil {
					return n, e
				}
			}
		}},
		{"tphakala_F32", func() (int, error) {
			d := tph.NewDecoder()
			n := 0
			for p := data; len(p) > 0; {
				m, h, e := d.DecodeFrame(p, buf[:])
				if e != nil {
					return n, e
				}
				if h.FrameBytes <= 0 {
					return n, io.ErrNoProgress
				}
				p = p[h.FrameBytes:]
				n += m * h.Channels
			}
			return n, io.EOF
		}},
	}
	want, e := tests[0].run()
	if want == 0 || e != io.EOF {
		b.Fatalf("reference samples=%d: %v", want, e)
	}
	for _, tc := range tests {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				n, e := tc.run()
				if n != want || e != io.EOF {
					b.Fatalf("samples=%d want=%d: %v", n, want, e)
				}
			}
		})
	}
}
