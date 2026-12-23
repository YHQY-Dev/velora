package opus

import "testing"

// Verify the direct low-dimensional formulas at every rank, including
// the transition between positive and negative first coordinates.
func TestShellRanks(t *testing.T) {
	for n := 1; n <= 3; n++ {
		for k := 1; k <= 128; k++ {
			for rank := uint32(0); rank < counts[n][k]; rank++ {
				got := [3]float64{999, 999, 999}
				unrank(got[:n], k, rank)
				left, index := k, rank
				for i := 0; i < n; i++ {
					dim := n - i
					border := (counts[dim][left] + counts[dim-1][left]) / 2
					sign := 1
					if index >= border {
						sign = -1
						index -= border
					}
					tail := 0
					for tail < left && index >= counts[dim-1][tail] {
						index -= counts[dim-1][tail]
						tail++
					}
					if got[i] != float64(sign*(left-tail)) {
						t.Fatalf("n=%d k=%d rank=%d coordinate=%d: %v", n, k, rank, i, got)
					}
					left = tail
				}
			}
		}
	}
}
