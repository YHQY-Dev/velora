package ogg

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"
)

func TestContinuation(t *testing.T) {
	page := func(seq uint32, flags byte, lace []byte, data []byte) []byte {
		p := make([]byte, 27)
		copy(p, "OggS")
		p[5] = flags
		binary.LittleEndian.PutUint32(p[18:], seq)
		p[26] = byte(len(lace))
		p = append(p, lace...)
		p = append(p, data...)
		binary.LittleEndian.PutUint32(p[22:], checksum(0, p))
		return p
	}
	body := bytes.Repeat([]byte{3}, 255)
	first := page(0, 2, []byte{255}, body)
	for _, flags := range []byte{5, 4} {
		r := New(bytes.NewReader(append(first, page(1, flags, []byte{0, 1}, []byte{12})...)))
		p, e := r.Next()
		if flags == 4 {
			if e != ErrInvalid {
				t.Fatal(e)
			}
			continue
		}
		if e != nil || p.Granule != -1 || !bytes.Equal(p.Data, body) {
			t.Fatal(p, e)
		}
		p, e = r.Next()
		if e != nil || !p.EOS || len(p.Data) != 1 || p.Data[0] != 12 {
			t.Fatal(p, e)
		}
		if _, e = r.Next(); e != io.EOF {
			t.Fatal(e)
		}
	}
}
