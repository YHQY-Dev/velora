//go:build !purego

package mdct

import (
	"math"
	"math/rand"
	"testing"
)

func TestRotateAVX2(t *testing.T) {
	if !accelerated {
		t.Skip("requires AVX2")
	}
	rng := rand.New(rand.NewSource(124))
	for _, n := range []int{4, 8, 16, 32, 64, 128, 256, 512, 1024, 2048, 4096, 120, 240, 480, 960} {
		p := New(n)
		input := make([]float64, n+1)[1:]
		dst := make([]complex128, n/2+2)
		sentinel := complex(1.25, -2.5)
		dst[0], dst[len(dst)-1] = sentinel, sentinel
		for round := 0; round < 3; round++ {
			for i := range input {
				switch round {
				case 0:
					input[i] = rng.NormFloat64()
				case 1:
					input[i] = math.Copysign(0, float64(i%3-1))
				case 2:
					input[i] = math.Ldexp(rng.Float64()-0.5, rng.Intn(1900)-950)
				}
			}
			rotate(&dst[1], &p.twist[0], &input[0], &p.order[0], n/2)
			if dst[0] != sentinel || dst[len(dst)-1] != sentinel {
				t.Fatal("overrun", n)
			}
			for i, j := range p.order {
				want := complex(input[2*i], -input[n-1-2*i]) * p.twist[i]
				got := dst[1+j]
				if math.Float64bits(real(want)) != math.Float64bits(real(got)) || math.Float64bits(imag(want)) != math.Float64bits(imag(got)) {
					t.Fatalf("n=%d round=%d i=%d: got %v want %v", n, round, i, got, want)
				}
			}
		}
	}
}
