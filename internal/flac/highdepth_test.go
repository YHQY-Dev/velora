package flac

import (
	"bufio"
	"bytes"
	"fmt"
	"math/rand"
	"testing"
)

// Exercise both sides of the overlapping 8+4 byte window, with all
// initial offsets and enough output space for one or two groups. Only
// committed samples belong to the caller; guard the destination ends.
func TestHighRiceWindows(t *testing.T) {
	rng := rand.New(rand.NewSource(91))
	var data [32]byte
	for k := 17; k <= 24; k++ {
		for size := 8; size <= len(data); size++ {
			rng.Read(data[:])
			for start := 0; start < 8; start++ {
				for count := 4; count <= 9; count++ {
					var dst [11]int64
					dst[0], dst[count+1] = 111, 222
					end, n := riceSpan(data[:size:size], dst[1:count+1:count+1], k, start)
					if n < 0 || n > count || dst[0] != 111 || dst[count+1] != 222 {
						t.Fatal("output bounds", k, size, start, count, n)
					}
					if n == 0 {
						continue
					}
					if end > size*8 {
						t.Fatal("input bounds", size, end)
					}
					ref := bitReader{src: bufio.NewReader(bytes.NewReader(data[:size]))}
					ref.take(start)
					for j := 1; j <= n; j++ {
						v := ref.unary(0xffffffff>>k)<<k | ref.take(k)
						if ref.err != nil || dst[j] != int64(v>>1)^-int64(v&1) {
							t.Fatal(k, size, start, count, j, ref.err)
						}
					}
					if end != int(ref.consumed)*8-ref.left {
						t.Fatal("wrong cursor", k, size, start, count, end)
					}
				}
			}
		}
	}
}

func BenchmarkLPC24(b *testing.B) {
	for _, order := range []int{8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 20, 24, 25, 28, 30, 32} {
		b.Run(fmt.Sprint(order), func(b *testing.B) {
			var out, src [4096]int64
			var coeff [32]int64
			for i := range coeff {
				coeff[i] = int64(i%7-3) * 13
			}
			for i := range src {
				src[i] = int64(i%271-135) * 23041
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				out = src
				if err := restore(out[:], coeff[:order], 12, 24); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkRice24(b *testing.B) {
	for _, k := range []int{12, 15, 16, 17, 20, 23} {
		b.Run(fmt.Sprint(k), func(b *testing.B) {
			data := make([]byte, 16384)
			rand.New(rand.NewSource(51)).Read(data)
			var out [4096]int64
			var src bytes.Reader
			r := bufio.NewReaderSize(&src, len(data))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				src.Reset(data)
				r.Reset(&src)
				r.Peek(1)
				bits := bitReader{src: r}
				if err := bits.rice(out[:], k); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
