package opus

import (
	"math"
	"testing"
)

// Independent count by splitting off the first coordinate. Retain the
// full rectangular grid only in tests, including saturated entries.
var counts = func() (v [177][129]uint32) {
	for n := range v {
		v[n][0] = 1
		if n == 0 {
			continue
		}
		for k := 1; k <= 128; k++ {
			value := uint64(v[n-1][k]) + uint64(v[n][k-1]) + uint64(v[n-1][k-1])
			if value > math.MaxUint32 {
				value = math.MaxUint32
			}
			v[n][k] = uint32(value)
		}
	}
	return
}()

func TestTwoPulseRanks(t *testing.T) {
	for _, n := range []int{8, 9, 16, 31, 64, 120, 176} {
		var got [176]float64
		for rank := 0; rank < 2*n*n; rank++ {
			unrank(got[:n], 2, uint32(rank))
			left, idx := 2, uint32(rank)
			for j, x := range got[:n] {
				m := n - j
				row := shells[m]
				sign := 1
				if idx >= row[left+1] {
					idx -= row[left+1]
					sign = -1
				}
				tail := left
				for row[tail] > idx {
					tail--
				}
				idx -= row[tail]
				if x != float64(sign*(left-tail)) {
					t.Fatal(n, rank, j, x)
				}
				left = tail
			}
		}
	}
}

func TestPulseCosts(t *testing.T) {
	for i, off := range cacheIndex50 {
		if off < 0 {
			continue
		}
		row := cacheBits50[off:]
		for bits := -1; bits <= 258; bits++ {
			for left := -1; left <= 258; left++ {
				want, prev := 0, 0
				for q := 1; q <= row[0]; q++ {
					cost := row[q] + 1
					if cost > left || prev+cost >= 2*bits {
						break
					}
					want, prev = q, cost
				}
				if got := pulseRows[i].selectQ(bits, left); got != want || int(pulseRows[i].cost[got]) != prev {
					t.Fatal(i, bits, left, got, want)
				}
			}
		}
	}
}

func TestShellSizes(t *testing.T) {
	for n := 1; n < len(counts); n++ {
		row := shells[n]
		for k, want := range counts[n] {
			if want != math.MaxUint32 && (k+1 >= len(row) || row[k]+row[k+1] != want) {
				t.Fatalf("n=%d k=%d expected %d", n, k, want)
			}
		}
	}
}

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
