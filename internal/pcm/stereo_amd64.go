//go:build !purego

package pcm

import "golang.org/x/sys/cpu"

// Shared by the integer dispatcher and floatPairs in float_amd64.s.
var hasAVX2 = cpu.X86.HasAVX2

func wide16() bool { return hasAVX2 }

//go:noescape
func interleave(dst *byte, left, right *float64, n int, gain float64, even bool)
func accelerate(dst []byte, left, right []float64, gain float64, even bool) int {
	n := len(left) &^ 3
	if n == 0 || !hasAVX2 {
		return 0
	}
	interleave(&dst[0], &left[0], &right[0], n, gain, even)
	return n
}
