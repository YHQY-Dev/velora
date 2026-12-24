package tests

import (
	"bytes"
	"github.com/YHQY-Dev/velora/v2"
	"io"
	"testing"
)

// Model an immutable remote resource, not an HTTP client. Count all logical
// range bytes even when they would be served by a player-side page cache.
type rangeCounter struct {
	src   *bytes.Reader
	bytes int64
	calls int
}

func (r *rangeCounter) ReadAt(p []byte, off int64) (int, error) {
	n, e := r.src.ReadAt(p, off)
	r.calls++
	r.bytes += int64(n)
	return n, e
}
func TestRangeScrub(t *testing.T) {
	for _, c := range matrix {
		t.Run(c.name, func(t *testing.T) {
			_, data := c.input(t)
			want, e := io.ReadAll(matrixOpen(t, data))
			if e != nil {
				t.Fatal(e)
			}
			r := &rangeCounter{src: bytes.NewReader(data)}
			d, e := velora.Open(io.NewSectionReader(r, 0, int64(len(data))), velora.WithSeekPolicy(velora.SeekFast), velora.WithIndexBudget(4<<20))
			if e != nil {
				t.Fatal(e)
			}
			width := d.Format().Channels * d.Format().BitsPerSample / 8
			var got [1021]byte
			for _, pct := range []int{96, 23, 94, 57, 96, 21, 1, 87, 85, 87} {
				frame := (len(want) - len(got)) / width * pct / 100
				if e := velora.SeekFrame(d, int64(frame)); e != nil {
					t.Fatal(frame, e)
				}
				if _, e := io.ReadFull(d, got[:]); e != nil || !bytes.Equal(got[:], want[frame*width:frame*width+len(got)]) {
					t.Fatal(frame, e)
				}
			}
			t.Logf("%d calls, %.2fx encoded size", r.calls, float64(r.bytes)/float64(len(data)))
			if (c.name == "AC3" || c.name == "EAC3") && r.calls > 128 {
				t.Fatal("unbatched syncframe reads", r.calls)
			}
			switch c.name {
			case "AC3", "EAC3", "WMA1", "WMA2":
				if r.bytes > int64(len(data))*4 {
					t.Fatal("missing indexed replay", r.bytes)
				}
			}
			randomSeeks(t, data, want)
			if r.bytes > int64(len(data))*12 {
				t.Fatal("unexpected repeated full scans")
			}
		})
	}
}
