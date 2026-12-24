package tests

import (
	"bytes"
	"errors"
	"io"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
)

// Supplying only the signature simulates a range transport failing after detection.
type failAfter struct {
	data []byte
	at   int64
	err  error
}

func (r failAfter) ReadAt(p []byte, off int64) (int, error) {
	if off >= r.at {
		return 0, r.err
	}
	n := copy(p, r.data[off:r.at])
	if n < len(p) {
		return n, r.err
	}
	return n, nil
}
func TestBroadcastInputErrors(t *testing.T) {
	failure := errors.New("range transport unavailable")
	check := func(e error) {
		t.Helper()
		if !errors.Is(e, failure) || !v.IsInputError(e) || errors.Is(e, v.ErrCorrupt) {
			t.Fatal(e)
		}
	}
	for _, magic := range []string{"\x30\x26\xb2\x75abcd", "\x0b\x77\x00\x00\x10\x40ab"} {
		r := failAfter{[]byte(magic), 8, failure}
		_, e := v.Probe(r, 256)
		check(e)
		_, e = v.Open(io.NewSectionReader(r, 0, 256))
		check(e)
	}
}
func TestASFTruncatedData(t *testing.T) {
	for _, c := range matrix {
		if c.name != "WMA2" {
			continue
		}
		_, p := c.input(t)
		_, e := v.Open(bytes.NewReader(p[:len(p)/2]))
		if !errors.Is(e, v.ErrTruncated) {
			t.Fatal(e)
		}
		r := failAfter{p, int64(len(p) / 2), io.ErrClosedPipe}
		d, e := v.Open(io.NewSectionReader(r, 0, int64(len(p))))
		if e != nil {
			t.Fatal(e)
		}
		_, e = io.Copy(io.Discard, d)
		if !errors.Is(e, io.ErrClosedPipe) || !v.IsInputError(e) {
			t.Fatal(e)
		}
	}
}
