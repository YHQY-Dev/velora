package layer3

import (
	"bytes"
	"io"
	"testing"
)

type stalled struct{ calls int }

func (s *stalled) Read([]byte) (int, error) {
	s.calls++
	if s.calls > 100 {
		return 0, io.ErrClosedPipe
	}
	return 0, nil
}

func TestPipeLifetime(t *testing.T) {
	var packet [417]byte
	copy(packet[:], []byte{0xff, 0xfb, 0x90, 0})
	for _, mode := range []byte{0, 0xc0} {
		packet[3] = mode
		for _, terminal := range []error{io.EOF, io.ErrNoProgress} {
			var tail stalled
			var src io.Reader = bytes.NewReader(packet[:])
			var copyErr error // io.Copy converts clean EOF to nil.
			if terminal != io.EOF {
				src = io.MultiReader(src, &tail)
				copyErr = terminal
			}
			r, err := Open(src)
			if err != nil {
				t.Fatal(err)
			}
			var buf [1]byte
			if n, err := r.Read(buf[:]); n != 1 || err != nil || r.workspace == nil {
				t.Fatal(n, err)
			}
			if !bytes.Equal(r.ready, make([]byte, len(r.ready))) {
				t.Fatal("nonzero PCM from a silent frame")
			}
			r.filters[0].history[0][1] = 1
			if n, err := io.Copy(io.Discard, r); n != int64(2304*r.Channels-1) || err != copyErr {
				t.Fatal(n, err)
			}
			if r.workspace != nil || r.filters != nil || r.ready != nil || r.pcm != nil {
				t.Fatal("terminal reader retained workspace")
			}
			if n, err := r.Read(buf[:]); n != 0 || err != terminal {
				t.Fatal(n, err)
			}
		}
	}
}

func TestShortForwardSeek(t *testing.T) {
	var packet [417]byte
	copy(packet[:], []byte{0xff, 0xfb, 0x90, 0})
	src := bytes.NewReader(bytes.Repeat(packet[:], 4))
	r, err := Open(src)
	if err != nil {
		t.Fatal(err)
	}
	s := &countSeek{Reader: src}
	r.EnableSeek(s, 417)
	var buf [9]byte
	if _, err := io.ReadFull(r, buf[:]); err != nil {
		t.Fatal(err)
	}
	for _, pos := range []int64{1153, 2304, 3456, 3457} {
		if err := r.SeekFrame(pos); err != nil || s.seeks != 0 {
			t.Fatal(pos, s.seeks, err)
		}
		if got := r.position - int64(len(r.ready)/4); got != pos {
			t.Fatal(got, pos)
		}
	}
}

type countSeek struct {
	*bytes.Reader
	seeks int
}

func (s *countSeek) Seek(off int64, whence int) (int64, error) {
	s.seeks++
	return s.Reader.Seek(off, whence)
}
