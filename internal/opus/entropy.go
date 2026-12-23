package opus

import "math/bits"

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func clamp(x, lo, hi int) int { return max(lo, min(x, hi)) }
func sign(x int) int {
	if x < 0 {
		return -1
	}
	if x > 0 {
		return 1
	}
	return 0
}
func flag(x bool) int {
	if x {
		return 1
	}
	return 0
}
func (r *Range) icdf(a []int) int { return r.model(a, 256) }
func (r *Range) model(a []int, total int) int {
	rank, unit := r.rank(uint32(total))
	lo := 0
	for i, v := range a {
		hi := total - v
		if int(rank) < hi {
			r.update(uint32(lo), uint32(hi), uint32(total), unit)
			return i
		}
		lo = hi
	}
	r.bad = true
	return 0
}
func (r *Range) frac() int {
	n := bits.Len32(r.span)
	x := r.span >> (n - 16)
	v := r.Tell() * 8
	for i := 2; i >= 0; i-- {
		x = x * x >> 15
		carry := x >> 16
		v -= int(carry) << i
		x >>= carry
	}
	return v
}
func (r *Range) FinalRange() uint32 { return r.span }
