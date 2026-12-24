package tests

import (
	"bytes"
	"io"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
)

// Deliberately hide Seek and ReaderAt. Include probing and prefix replay in
// the startup cost; count source reads, not reads served from the replay.
func streamStartup(t testing.TB, data []byte) ([]byte, int, int, int) {
	src := &fragmented{src: bytes.NewReader(data)}
	_, replay, err := v.ProbeStream(src)
	if err != nil {
		t.Fatal(err)
	}
	probeBytes := len(data) - src.src.Len()
	d, err := v.Open(replay)
	if err != nil {
		t.Fatal(err)
	}
	f := d.Format()
	first := make([]byte, f.Channels*f.BitsPerSample/8)
	if _, err := io.ReadFull(d, first); err != nil {
		t.Fatal(err)
	}
	return first, probeBytes, len(data) - src.src.Len(), src.step
}

func BenchmarkStreamStartup(b *testing.B) {
	for _, c := range matrix {
		if requiresExtent(c.name) {
			continue
		}
		b.Run(c.name, func(b *testing.B) {
			_, data := c.input(b)
			var probe, first, calls int
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, probe, first, calls = streamStartup(b, data)
			}
			b.ReportMetric(float64(probe), "probe-B/op")
			b.ReportMetric(float64(first), "first-B/op")
			b.ReportMetric(float64(calls), "reads/op")
		})
	}
}
