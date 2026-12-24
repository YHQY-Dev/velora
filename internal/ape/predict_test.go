package ape

import (
	"math"
	"math/rand"
	"testing"
)

func TestSign(t *testing.T) {
	for x, want := range map[int32]int32{math.MinInt32: -1, -1: -1, 0: 0, 1: 1, math.MaxInt32: 1} {
		if got := sign(x); got != want {
			t.Fatalf("sign(%d) = %d, want %d", x, got, want)
		}
	}
}

// Exercise every order across wrap boundaries with nonzero histories, including
// products and coefficient updates that overflow their fixed-width sums.
func TestAdaptiveWindow(t *testing.T) {
	rng := rand.New(rand.NewSource(22))
	for level := 2000; level <= 5000; level += 1000 {
		var p predictor
		p.init(level)
		for k := range p.layers {
			f := &p.layers[k]
			n := len(f.coeff)
			for j := range f.coeff {
				f.coeff[j] = int16(rng.Uint32())
				f.hist[j] = int16(rng.Uint32())
				f.hist[j+n] = f.hist[j]
				f.change[j] = int16(rng.Uint32())
				f.change[j+n] = f.change[j]
			}
			coeff := append([]int16(nil), f.coeff...)
			for step := 0; step < 2*n+1; step++ {
				x := int32(rng.Uint32())
				var dot int32
				for j, w := range coeff {
					pos := (step + j) % n
					dot += int32(w) * int32(f.hist[pos])
					coeff[j] += int16(sign(x)) * f.change[pos]
				}
				want := x + ((dot + (1 << (f.shift - 1))) >> f.shift)
				if got := f.filter(x); got != want || f.index != (step+1)%n {
					t.Fatalf("level %d order %d step %d: got %d index %d, want %d", level, n, step, got, f.index, want)
				}
			}
		}
	}
}
