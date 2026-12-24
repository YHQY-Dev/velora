package flac

import (
	"math/rand"
	"reflect"
	"testing"
)

// A dot product is an independent oracle for the difference integrator.
func TestFixedDifferences(t *testing.T) {
	rng := rand.New(rand.NewSource(73))
	for order, taps := range [][]int64{nil, {1}, {2, -1}, {3, -3, 1}, {4, -6, 4, -1}} {
		for _, width := range []int{1, 8, 16, 24, 32, 33} {
			limit := int64(1) << (width - 1)
			want := make([]int64, order+257)
			for i := range want {
				want[i] = rng.Int63n(2*limit) - limit
			}
			for _, bad := range []int64{0, -limit - 1, limit} {
				got := append([]int64(nil), want...)
				if bad != 0 {
					got[len(got)-1] = bad
				}
				for i := order; i < len(got); i++ {
					for j, c := range taps {
						got[i] -= c * want[i-1-j]
					}
				}
				err := restoreFixed(got, order, width)
				if bad == 0 && (err != nil || !reflect.DeepEqual(got, want)) || bad != 0 && err != ErrInvalid {
					t.Fatalf("order=%d width=%d bad=%d err=%v", order, width, bad, err)
				}
			}
		}
	}
}
