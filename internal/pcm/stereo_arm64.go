//go:build !purego

package pcm

func wide16() bool { return true }

//go:noescape
func interleave(dst *byte, left, right *float64, n int, gain float64, even bool)

func accelerate(dst []byte, left, right []float64, gain float64, even bool) int {
	n := len(left) &^ 3
	if n > 0 {
		interleave(&dst[0], &left[0], &right[0], n, gain, even)
	}
	return n
}
