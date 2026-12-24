//go:build (amd64 || arm64) && !purego

package pcm

//go:noescape
func unpack24(dst *float32, src *byte, n int)
func normalize24(dst []float32, src []byte) int {
	n := len(dst) &^ 7
	if n > 0 && wide16() {
		unpack24(&dst[0], &src[0], n)
		return n
	}
	return 0
}

//go:noescape
func unpack16(dst *float32, src *byte, n int)
func normalize16(dst []float32, src []byte) int {
	n := len(dst) &^ 7
	if n > 0 && wide16() {
		unpack16(&dst[0], &src[0], n)
		return n
	}
	return 0
}

//go:noescape
func floatPairs(dst *byte, left, right *float64, n int, gain float64)

func accelerateFloat(dst []byte, left, right []float64, gain float64) int {
	n := len(left) &^ 3
	if n > 0 {
		floatPairs(&dst[0], &left[0], &right[0], n, gain)
	}
	return n
}
