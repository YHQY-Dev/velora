package layer3

import (
	"bytes"
	"fmt"
	"testing"
)

func BenchmarkSynthesis(b *testing.B) {
	for _, extent := range []int{12, 24, 32} {
		b.Run(fmt.Sprint(extent), func(b *testing.B) {
			var slots [18][32]float64
			var x [576]float64
			var f filter
			for i := range slots {
				for j := 0; j < extent; j++ {
					slots[i][j] = float64(i - j)
				}
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				f.synthesize(&slots, &x, extent)
			}
		})
	}
}

func BenchmarkMP3Setup(b *testing.B) {
	var packet [417]byte
	copy(packet[:], []byte{0xff, 0xfb, 0x90, 0})
	for _, mode := range []string{"Open", "Float", "Index"} {
		b.Run(mode, func(b *testing.B) {
			var src bytes.Reader
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				src.Reset(packet[:])
				open := Open
				if mode == "Float" {
					open = OpenFloat
				}
				r, err := open(&src)
				if err != nil {
					b.Fatal(err)
				}
				r.EnableSeek(&src, 417)
				if mode == "Index" {
					r.saved = 511
					for j := 0; j < 256; j++ {
						r.position = int64(j) * 48 * 1152
						r.record()
					}
				}
			}
		})
	}
}
