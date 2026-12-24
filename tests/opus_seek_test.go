package tests

import (
	"bytes"
	"io"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
)

// With one-second pages the first checkpoint is just before 48,000 frames
// after pre-skip. A warm seek into page two must not fetch page one again.
func TestOpusFirstPageSeek(t *testing.T) {
	_, data := (matrixCase{name: "Opus", encoder: "libopus", ext: "opus"}).input(t)
	want, err := io.ReadAll(matrixOpen(t, data))
	if err != nil {
		t.Fatal(err)
	}
	r := &rangeCounter{src: bytes.NewReader(data)}
	d, err := v.Open(io.NewSectionReader(r, 0, int64(len(data))))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(io.Discard, d); err != nil {
		t.Fatal(err)
	}
	for _, frame := range []int{57601, 48000, 47999, 48000 - int(d.Info().TrimStart)} {
		r.bytes = 0
		if err := v.SeekFrame(d, int64(frame)); err != nil {
			t.Fatal(err)
		}
		var buf [1023]byte
		if _, err := io.ReadFull(d, buf[:]); err != nil || !bytes.Equal(buf[:], want[frame*4:frame*4+len(buf)]) {
			t.Fatal(frame, err)
		}
		if r.bytes > int64(len(data))*2/3 {
			t.Fatal("unexpected prefix replay", frame, r.bytes, len(data))
		}
	}
}
