package scan

import (
	"bytes"
	"io"
	"testing"
)

func TestLogicalOffset(t *testing.T) {
	raw := bytes.Repeat([]byte("0123456789"), 2000)
	src := bytes.NewReader(raw)
	src.Seek(4, 0)
	c := New(io.MultiReader(bytes.NewReader(raw[:4]), src), src)
	var p [7]byte
	if _, e := io.ReadFull(c, p[:]); e != nil || string(p[:]) != "0123456" {
		t.Fatal(e, p)
	}
	c.Enable()
	if _, e := io.ReadFull(c, p[:]); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		if pos, e := c.Seek(0, io.SeekCurrent); e != nil || pos != 14 {
			t.Fatal(pos, e)
		}
	}
	if pos, e := c.Seek(-3, io.SeekCurrent); e != nil || pos != 11 {
		t.Fatal(pos, e)
	}
	if _, e := io.ReadFull(c, p[:]); e != nil || string(p[:]) != "1234567" {
		t.Fatal(e, p)
	}
	if _, e := c.Seek(-1, io.SeekEnd); e != nil {
		t.Fatal(e)
	}
	if _, e := io.ReadFull(c, p[:]); e != io.ErrUnexpectedEOF {
		t.Fatal(e)
	}
	if _, e := c.Seek(0, io.SeekStart); e != nil {
		t.Fatal(e)
	}
	if _, e := io.ReadFull(c, p[:]); e != nil || string(p[:]) != "0123456" {
		t.Fatal(e, p)
	}
}
