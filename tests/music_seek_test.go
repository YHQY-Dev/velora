package tests

import (
	"bytes"
	"io"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
)

// Use synthetic noise only. An odd read followed by a backwards seek into
// the same frame must neither seek the input nor regenerate any PCM.
func TestMusicFrameReuse(t *testing.T) {
	for _, tc := range []struct{ enc, ext string }{{"flac", "flac"}, {"libmp3lame", "mp3"}} {
		t.Run(tc.ext, func(t *testing.T) {
			f := scanFile(t, tc.enc, tc.ext)
			data, err := io.ReadAll(f)
			if err != nil {
				t.Fatal(err)
			}
			// Use a non-seekable reference, bypassing the file read-ahead path.
			ref, err := v.Open(struct{ io.Reader }{bytes.NewReader(data)})
			if err != nil {
				t.Fatal(err)
			}
			want, err := io.ReadAll(ref)
			if err != nil {
				t.Fatal(err)
			}
			width := ref.Format().BitsPerSample / 8
			s := &countFile{Reader: bytes.NewReader(data)}
			d, err := v.Open(s)
			if err != nil {
				t.Fatal(err)
			}
			var odd [13]byte
			if _, err = io.ReadFull(d, odd[:]); err != nil {
				t.Fatal(err)
			}
			s.ops = 0
			for _, at := range []int{1, 0, 2} {
				if e := v.SeekFrame(d, int64(at)); e != nil {
					t.Fatal(e)
				}
				if _, err = io.ReadFull(d, odd[:]); err != nil || !bytes.Equal(odd[:], want[at*width:at*width+len(odd)]) || s.ops != 0 {
					t.Fatal(at, s.ops, err)
				}
			}
			// Force direct FLAC output, overwrite caller memory, then revisit
			// that frame. Stale data from the earlier buffered frame must not leak.
			large := make([]byte, 65536)
			consumed := 2*width + len(odd)
			for i := 0; i < 2; i++ {
				n, e := d.Read(large)
				if e != nil || n == 0 || !bytes.Equal(large[:n], want[consumed:consumed+n]) {
					t.Fatal(i, n, e)
				}
				consumed += n
			}
			for i := range large {
				large[i] = 0
			}
			for _, at := range []int{consumed/width - 1, 35*48000 + 7, 5, 17*48000 + 1, 3} {
				if err = v.SeekFrame(d, int64(at)); err != nil {
					t.Fatal(err)
				}
				if _, err = io.ReadFull(d, large); err != nil || !bytes.Equal(large, want[at*width:at*width+len(large)]) {
					t.Fatal(at, err)
				}
			}
		})
	}
}

type countFile struct {
	*bytes.Reader
	ops int
}

func (s *countFile) Read(p []byte) (int, error)         { s.ops++; return s.Reader.Read(p) }
func (s *countFile) Seek(n int64, w int) (int64, error) { s.ops++; return s.Reader.Seek(n, w) }
