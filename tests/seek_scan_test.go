package tests

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
)

var scanInputs = []struct{ enc, ext string }{{"libmp3lame", "mp3"}, {"aac", "adts"}, {"libopus", "opus"}}

func scanFile(t testing.TB, enc, ext string) *os.File {
	path := filepath.Join(t.TempDir(), "scan.bin")
	matrixFF(t, "-f", "lavfi", "-i", "anoisesrc=seed=853:r=48000:d=36", "-c:a", enc, "-f", ext, path)
	f, e := os.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

type scanCount struct {
	io.ReadSeeker
	calls int
}

func (s *scanCount) Read(p []byte) (int, error) { s.calls++; return s.ReadSeeker.Read(p) }
func BenchmarkColdScan(b *testing.B) {
	for _, tc := range scanInputs {
		b.Run(tc.ext, func(b *testing.B) {
			s := &scanCount{ReadSeeker: scanFile(b, tc.enc, tc.ext)}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, e := s.Seek(0, 0); e != nil {
					b.Fatal(e)
				}
				d, e := v.Open(s)
				if e != nil {
					b.Fatal(e)
				}
				if e = v.SeekFrame(d, 35*48000); e != nil {
					b.Fatal(e)
				}
			}
			b.ReportMetric(float64(s.calls)/float64(b.N), "reads/op")
		})
	}
}
func TestScanCursor(t *testing.T) {
	for _, tc := range scanInputs {
		t.Run(tc.ext, func(t *testing.T) {
			f := scanFile(t, tc.enc, tc.ext)
			raw, e := io.ReadAll(f)
			if e != nil {
				t.Fatal(e)
			}
			want, e := io.ReadAll(matrixOpen(t, raw))
			if e != nil {
				t.Fatal(e)
			}
			s := &scanCount{ReadSeeker: bytes.NewReader(raw)}
			d, e := v.Open(s)
			if e != nil {
				t.Fatal(e)
			}
			for _, sec := range []int{35, 13, 33, 34, 5, 0, 18, 2} {
				s.calls = 0
				pos := int64(sec*48000 + 7)
				if e := v.SeekFrame(d, pos); e != nil {
					t.Fatal(e)
				}
				var buf [16131]byte
				if _, e := io.ReadFull(d, buf[:]); e != nil || !bytes.Equal(buf[:], want[pos*2:pos*2+int64(len(buf))]) {
					t.Fatal(sec, e)
				}
				if sec == 35 && tc.ext != "opus" && s.calls > 100 {
					t.Fatal("excess reads", s.calls)
				}
			}
		})
	}
}
