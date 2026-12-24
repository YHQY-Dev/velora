package tests

import (
	"bytes"
	"io"
	"math/rand"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
)

// Compare independent, non-monotonic seeks with a sequential decode, including
// odd-sized reads and the exact end. 704 bytes forces Dolby to compact after
// two points, and 1 byte exercises the no-index path.
func randomSeeks(t *testing.T, data, want []byte) {
	t.Helper()
	for _, budget := range []int{1, 704} {
		d, e := v.Open(bytes.NewReader(data), v.WithSeekPolicy(v.SeekFast), v.WithIndexBudget(budget))
		if e != nil {
			t.Fatal(e)
		}
		width := d.Format().Channels * d.Format().BitsPerSample / 8
		total := len(want) / width
		if total < 1 {
			t.Fatal("missing PCM")
		}
		rng := rand.New(rand.NewSource(61))
		var got [777]byte
		frames := []int{total - 1, 0, total / 2}
		for j := 0; j < 8; j++ {
			frames = append(frames, rng.Intn(total))
		}
		if e := v.SeekFrame(d, int64(total)); e != nil {
			t.Fatal("seek end", budget, total, e)
		}
		if n, e := d.Read(got[:]); n != 0 || e != io.EOF {
			t.Fatal("read end", budget, n, e)
		}
		for _, f := range frames {
			if e := v.SeekFrame(d, int64(f)); e != nil {
				t.Fatal(budget, f, e)
			}
			p := want[f*width:]
			if len(p) > len(got) {
				p = p[:len(got)]
			}
			if _, e := io.ReadFull(d, got[:len(p)]); e != nil || !bytes.Equal(got[:len(p)], p) {
				t.Fatal("scrub", budget, f, e)
			}
		}
	}
}
