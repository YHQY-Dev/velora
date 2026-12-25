package flac

import (
	"encoding/binary"
	"fmt"
	"testing"
)

func TestStereoDepthEdges(t *testing.T) {
	for _, depth := range []int{16, 24, 32} {
		max := int64(1)<<(depth-1) - 1
		for _, layout := range []int{1, 8, 9, 10} {
			for n := 1; n <= 33; n++ {
				r := Reader{Depth: depth, Channels: 2, samples: make([]int64, n*2)}
				dst := make([]byte, n*depth/4+1)
				dst[len(dst)-1] = 93
				for i := 0; i < n; i++ {
					a, b := max, -max-1
					if i%2 == 1 {
						a, b = b, a
					}
					switch layout {
					case 8:
						b = a - b
					case 9:
						a = a - b
					case 10:
						a, b = (a+b)>>1, a-b
					}
					r.samples[i], r.samples[n+i] = a, b
				}
				if err := r.pack(dst[:len(dst)-1], n, layout); err != nil || dst[len(dst)-1] != 93 {
					t.Fatal(depth, layout, n, err)
				}
				for i := 0; i < 2*n; i++ {
					var v [8]byte
					copy(v[:], dst[i*depth/8:(i+1)*depth/8])
					want := max
					if i%4 == 1 || i%4 == 2 {
						want++
					}
					if int64(binary.LittleEndian.Uint64(v[:])) != want {
						t.Fatal(depth, layout, n, i)
					}
				}
			}
		}
	}
}
func BenchmarkPackStereo(b *testing.B) {
	for _, depth := range []int{24, 32} {
		b.Run(fmt.Sprint(depth), func(b *testing.B) {
			const n = 4096
			r := Reader{Depth: depth, Channels: 2, samples: make([]int64, 2*n)}
			dst := make([]byte, n*depth/4)
			for i := range r.samples {
				r.samples[i] = int64(i*13 - 50000)
			}
			b.SetBytes(int64(len(dst)))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := r.pack(dst, n, 1); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
