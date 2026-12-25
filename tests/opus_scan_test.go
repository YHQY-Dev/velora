package tests

import (
	"bytes"
	"io"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
)

func TestOpusDenseHistory(t *testing.T) {
	raw := matrixFF(t, "-f", "lavfi", "-i", "anoisesrc=seed=361:r=48000:d=96", "-c:a", "libopus", "-f", "ogg", "-")
	want, err := io.ReadAll(matrixOpen(t, raw))
	if err != nil {
		t.Fatal(err)
	}
	for _, budget := range []int{1, 24 << 20} {
		m := &measuredCursor{ReadSeeker: bytes.NewReader(raw)}
		d, err := v.Open(m, v.WithSeekPolicy(v.SeekFast), v.WithIndexBudget(budget))
		if err != nil {
			t.Fatal(err)
		}
		for j, sec := range []int{95, 81, 13, 56, 3, 72, 71, 0} {
			m.read = 0
			pos := sec*48000 + 81
			if err := v.SeekFrame(d, int64(pos)); err != nil {
				t.Fatal(err)
			}
			var p [793]byte
			if _, err := io.ReadFull(d, p[:]); err != nil || !bytes.Equal(p[:], want[pos*2:pos*2+len(p)]) {
				t.Fatal(budget, sec, err)
			}
			if j == 1 && (budget == 1) != (m.read > int64(len(raw)/2)) {
				t.Fatal(budget, m.read)
			}
		}
	}
}

// Include index construction and delivery of the first sample after seeking.
func BenchmarkOpusScan(b *testing.B) {
	raw := matrixFF(b, "-f", "lavfi", "-i", "anoisesrc=seed=361:r=48000:d=60", "-c:a", "libopus", "-f", "ogg", "-")
	var p [2]byte
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d, err := v.Open(bytes.NewReader(raw), v.WithSeekPolicy(v.SeekFast))
		if err != nil {
			b.Fatal(err)
		}
		if err := v.SeekFrame(d, 59*48000+3); err != nil {
			b.Fatal(err)
		}
		if _, err := io.ReadFull(d, p[:]); err != nil {
			b.Fatal(err)
		}
	}
}
