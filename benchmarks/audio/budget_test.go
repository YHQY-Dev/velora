//go:build linux || windows || darwin

package audio

import (
	"bytes"
	"runtime"
	"testing"

	"github.com/YHQY-Dev/velora/v2"
)

// Broad guard rails complement the five-pair comparison. MemStats covers
// the entire process; leave room for runtime, toolchain and encoder noise.
func checkBudget(t *testing.T, name string, m metrics) {
	limits := map[string]struct{ allocs, bytes float64 }{
		"WAVE":   {12, 4096},
		"FLAC":   {24, 48 << 10},
		"MP3":    {12, 56 << 10},
		"Vorbis": {75, 512 << 10},
		"AAC":    {24, 160 << 10},
		"Opus":   {36, 224 << 10},
	}
	limit := limits[name]
	if m["full_allocs"] > limit.allocs || m["full_bytes"] > limit.bytes {
		t.Errorf("%s: %.0f allocations (budget %.0f), %.0f bytes (budget %.0f)", name, m["full_allocs"], limit.allocs, m["full_bytes"], limit.bytes)
	}
}

// Replay the same seekable stream for thirty passes, without reopening.
// A full pass before sampling ensures the index has already been built.
func (m metrics) longPlay(t *testing.T, data, buf []byte, total int) {
	d := open(t, bytes.NewReader(data)).(velora.SeekableDecoder)
	drain(t, d, buf, false)
	runtime.GC()
	runtime.GC()
	base := snapshot()
	for i := 0; i < 30; i++ {
		if err := d.SeekFrame(0); err != nil {
			t.Fatal(err)
		}
		if n := drain(t, d, buf, false); n != total {
			t.Fatalf("replay %d: got %d bytes, want %d", i, n, total)
		}
	}
	runtime.GC()
	runtime.GC()
	end := snapshot()
	runtime.KeepAlive(d)
	change := int64(end.HeapAlloc) - int64(base.HeapAlloc)
	m["replay30_live_delta_bytes"] = float64(change)
	m.phase("replay30", base, end)
	if change > 256<<10 {
		t.Errorf("retained heap grew %d bytes", change)
	}
}
