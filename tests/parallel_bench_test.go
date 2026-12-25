package tests

import (
	"bytes"
	"io"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
)

// Run with -cpu=1,4,8. Each worker owns its cursor and decoder; the encoded
// source is immutable. Report aggregate output throughput, not per-worker speed.
func BenchmarkParallelDecode(b *testing.B) {
	for _, tc := range []struct{ name, codec, format string }{{"MP3", "libmp3lame", "mp3"}, {"FLAC24", "flac", "flac"}, {"Opus", "libopus", "ogg"}} {
		b.Run(tc.name, func(b *testing.B) {
			args := []string{"-f", "lavfi", "-i", "anoisesrc=seed=947:r=48000:d=5", "-ac", "2", "-c:a", tc.codec}
			if tc.name == "FLAC24" {
				args = append(args, "-sample_fmt", "s32", "-bits_per_raw_sample", "24")
			}
			raw := matrixFF(b, append(args, "-f", tc.format, "-")...)
			first := matrixOpen(b, raw)
			if tc.name == "FLAC24" && first.Format().BitsPerSample != 24 {
				b.Fatal(first.Format())
			}
			size, err := io.Copy(io.Discard, first)
			if err != nil {
				b.Fatal(err)
			}
			b.SetBytes(size)
			b.ReportAllocs()
			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					d, err := v.Open(bytes.NewReader(raw))
					if err != nil {
						b.Error(err)
						return
					}
					if n, err := io.Copy(io.Discard, d); err != nil || n != size {
						b.Error(n, err)
						return
					}
				}
			})
		})
	}
}
