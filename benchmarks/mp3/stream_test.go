package compare

import (
	"bytes"
	"io"
	"os"
	"testing"

	"github.com/YHQY-Dev/velora/v2"
)

// Compiled as a single test file against each checkout, including before
// the benchmark existed. Keep this independent of peer decoder modules.
func BenchmarkStream(b *testing.B) {
	for _, name := range []string{"Stereo", "Mono"} {
		b.Run(name, func(b *testing.B) {
			codec := os.Getenv("BENCH_CODEC")
			if codec == "" {
				codec = "MP3"
			}
			path := os.Getenv(codec + "_" + name)
			if path == "" {
				b.Skip("no CI input")
			}
			data, e := os.ReadFile(path)
			if e != nil {
				b.Fatal(e)
			}
			var buf [4608]byte
			type pipe struct{ io.Reader }
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				src := pipe{bytes.NewReader(data)}
				var d velora.Decoder
				if codec == "Vorbis" || codec == "AAC" || codec == "Opus" {
					d, e = velora.Open(src)
				} else if codec == "FLAC" {
					d, e = velora.OpenFLAC(src)
				} else {
					d, e = velora.OpenMP3(src)
				}
				if e != nil {
					b.Fatal(e)
				}
				total := 0
				for {
					n, e := d.Read(buf[:])
					total += n
					if e == io.EOF {
						break
					}
					if e != nil || n == 0 {
						b.Fatalf("read: %d %v", n, e)
					}
				}
				if total == 0 {
					b.Fatal("empty output")
				}
				b.ReportMetric(float64(total), "PCM-bytes/op")
			}
		})
	}
}
