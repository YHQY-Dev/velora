//go:build (amd64 || arm64) && !purego

package pcm

//go:noescape
func floatPairs(dst *byte, left, right *float64, n int, gain float64)

func accelerateFloat(dst []byte, left, right []float64, gain float64) int {
	n := len(left) &^ 3
	if n > 0 {
		floatPairs(&dst[0], &left[0], &right[0], n, gain)
	}
	return n
}
