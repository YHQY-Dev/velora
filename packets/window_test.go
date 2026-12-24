package packets

import (
	"bytes"
	"io"
	"testing"
)

func TestContiguousUnits(t *testing.T) {
	a := Audio{file: bytes.NewReader([]byte("abcd-efg")), units: []unit{{0, 1}, {1, 1}, {2, 2}, {5, 2}, {7, 2}}}
	take := func(want string) {
		t.Helper()
		p, e := a.Next()
		if e != nil || string(p) != want || cap(p) != len(p) {
			t.Fatal(string(p), e)
		}
	}
	take("a")
	reset := a.Checkpoint()
	take("b")
	if len(a.window) != 2 {
		t.Fatal("not coalesced")
	}
	reset()
	take("b")
	take("cd")
	take("ef")
	if _, e := a.Next(); e != io.ErrUnexpectedEOF {
		t.Fatal(e)
	}
}
