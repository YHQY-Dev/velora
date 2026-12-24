package tests

import (
	"crypto/sha256"
	v "github.com/YHQY-Dev/velora/v2"
	"io"
	"runtime"
	"sync"
	"testing"
)

// Independent instances share only immutable tables. Keep the readers live
// through both GCs; measuring after dropping them would mask retained state.
func TestParallelDecoders(t *testing.T) {
	for _, c := range matrix {
		switch c.name {
		case "WMA2", "EAC3", "Opus", "Vorbis", "ADTS", "FLAC", "ALAC", "WavPack":
		default:
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			_, p := c.input(t)
			const workers = 4
			var decoders [workers]v.Decoder
			var hashes [workers][32]byte
			for i := range decoders {
				decoders[i] = matrixOpen(t, p)
			}
			run := func(passes int) {
				var wg sync.WaitGroup
				for i, d := range decoders {
					wg.Add(1)
					go func(i int, d v.Decoder) {
						defer wg.Done()
						var buf [8192]byte
						for j := 0; j < passes; j++ {
							if e := v.SeekFrame(d, 0); e != nil {
								t.Error(e)
								return
							}
							h := sha256.New()
							if n, e := io.CopyBuffer(h, d, buf[:]); e != nil || n == 0 {
								t.Error(n, e)
								return
							}
							var digest [32]byte
							copy(digest[:], h.Sum(nil))
							if hashes[i] != [32]byte{} && digest != hashes[i] {
								t.Error("PCM changed on rewind")
							}
							hashes[i] = digest
						}
					}(i, d)
				}
				wg.Wait()
				for i, x := range hashes {
					if x != hashes[0] {
						t.Fatalf("decoder %d diverged", i)
					}
				}
			}
			run(1)
			var before, after runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&before)
			run(3)
			runtime.GC()
			runtime.ReadMemStats(&after)
			runtime.KeepAlive(decoders)
			delta := int64(after.HeapAlloc) - int64(before.HeapAlloc)
			t.Logf("four live decoders: retained heap delta %d B", delta)
			if delta > 8<<20 {
				t.Fatal("unexpected retained growth")
			}
		})
	}
}
