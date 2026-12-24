//go:build (amd64 || arm64) && !purego

package mdct

import (
	"math/rand"
	"testing"
)

// Verify each group and lane, including the last pair of the last group.
func TestStageLanes(t *testing.T) {
	if !accelerated {
		t.Skip("scalar backend")
	}
	rng := rand.New(rand.NewSource(73))
	value := func() complex128 { return complex(rng.Float64()-.5, rng.Float64()-.5) }
	for h := 4; h <= 1024; h *= 2 {
		roots := make([]complex128, h)
		for i := range roots {
			roots[i] = value()
		}
		for _, groups := range []int{1, 3, 15} {
			m := groups * 2 * h
			buf := make([]complex128, m+2)
			for i := range buf {
				buf[i] = value()
			}
			want := append([]complex128(nil), buf...)
			for base := 1; base <= m; base += 2 * h {
				for i, r := range roots {
					a, b := buf[base+i], buf[base+i+h]
					// Force separate rounding even on FMA-capable CPUs.
					re := float64(real(b)*real(r)) - float64(imag(b)*imag(r))
					im := float64(real(b)*imag(r)) + float64(imag(b)*real(r))
					p := complex(re, im)
					want[base+i], want[base+i+h] = a+p, a-p
				}
			}
			stage(&buf[1], &roots[0], h, m)
			for i, v := range buf {
				if v != want[i] {
					t.Fatalf("span=%d groups=%d lane=%d got %v want %v", h, groups, i, v, want[i])
				}
			}
		}
	}
}
