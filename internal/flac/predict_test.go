package flac

import (
	"encoding/binary"
	"math/rand"
	"reflect"
	"testing"
)

func TestRestore(t *testing.T) {
	rng := rand.New(rand.NewSource(99))
	for order := 0; order <= 32; order++ {
		for _, width := range []int{8, 16, 24, 32, 33} {
			limit := int64(1) << (width - 1)
			coeff := make([]int64, order)
			for i := range coeff {
				coeff[i] = rng.Int63n(32768) - 16384
			}
			for _, shift := range []uint{0, 9, 15} {
				want := make([]int64, order+89)
				for i := range want {
					want[i] = rng.Int63n(2*limit) - limit
				}
				// Generate residuals backwards from known samples, independently
				// of the kernel's accumulation order and coefficient layout.
				residual := func(i int, v int64) int64 {
					var sum int64
					for j, c := range coeff {
						sum += c * want[i-j-1]
					}
					return v - (sum >> shift)
				}
				for _, bad := range []int64{0, limit, -limit - 1} {
					got := append([]int64(nil), want...)
					for i := order; i < len(got); i++ {
						got[i] = residual(i, want[i])
					}
					if bad != 0 {
						got[order+3] = residual(order+3, bad)
					}
					err := restore(got, coeff, shift, width)
					if bad == 0 && (err != nil || !reflect.DeepEqual(got, want)) || bad != 0 && err != ErrInvalid {
						t.Fatalf("order=%d width=%d shift=%d bad=%d err=%v", order, width, shift, bad, err)
					}
				}
			}
		}
	}
}

func TestStereoLayouts(t *testing.T) {
	rng := rand.New(rand.NewSource(60))
	for _, depth := range []int{16, 24} {
		limit := int64(1) << (depth - 1)
		for _, layout := range []int{8, 9, 10} {
			for n := 1; n <= 41; n++ {
				r := Reader{Depth: depth, Channels: 2, samples: make([]int64, n*2), pcm: make([]byte, n*depth/4)}
				var want []byte
				for i := 0; i < n; i++ {
					l, h := rng.Int63n(2*limit)-limit, rng.Int63n(2*limit)-limit
					if i == 0 {
						l, h = -limit, limit-1
					}
					switch layout {
					case 8:
						r.samples[i], r.samples[n+i] = l, l-h
					case 9:
						r.samples[i], r.samples[n+i] = l-h, h
					case 10:
						r.samples[i], r.samples[n+i] = (l+h)>>1, l-h
					}
					for _, v := range []int64{l, h} {
						var b [4]byte
						binary.LittleEndian.PutUint32(b[:], uint32(v))
						want = append(want, b[:depth/8]...)
					}
				}
				if err := r.interleave(n, layout); err != nil || !reflect.DeepEqual(r.pcm, want) {
					t.Fatalf("depth=%d layout=%d n=%d err=%v", depth, layout, n, err)
				}
				r.samples[0], r.samples[n] = limit-1, -2
				if layout == 9 {
					r.samples[0], r.samples[n] = 2, limit-1
				}
				if r.interleave(n, layout) != ErrInvalid {
					t.Fatal("decorrelation overflow", layout, n)
				}
			}
		}
	}
}
