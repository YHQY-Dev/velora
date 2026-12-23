package opus

import (
	"math"
	"testing"
)

func TestAdjacentRotations(t *testing.T) {
	for n := 1; n <= 176; n++ {
		want := make([]float64, n)
		for i := range want {
			want[i] = float64(i*i - 17)
		}
		got := append([]float64(nil), want...)
		c, s := 0.8, -0.6
		step := func(i int) { a, b := want[i], want[i+1]; want[i], want[i+1] = a*c+b*s, b*c-a*s }
		for i := 0; i < n-1; i++ {
			step(i)
		}
		for i := n - 3; i >= 0; i-- {
			step(i)
		}
		rotate(got, 1, c, s)
		for i := range got {
			// ARM64 may contract different products in the two loops. Bound
			// cancellation error relative to the largest input, not the output.
			if !(math.Abs(got[i]-want[i]) <= 64*0x1p-52*float64(n*n+17)) {
				t.Fatalf("length %d at %d: %g != %g", n, i, got[i], want[i])
			}
		}
	}
}
