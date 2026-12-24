//go:build !purego

package mdct

const vectorFinish = true

// rotate pairs the forward even and reversed odd samples in-place in FFT order.
// m is the complex length, even and nonzero.
//
//go:noescape
func rotate(work, twist *complex128, in *float64, order *int, m int)

// finish rotates pairs from opposite ends and writes all four quadrants.
// m is the complex length and must be divisible by four.
//
//go:noescape
func finish(work, twist *complex128, out *float64, m int)
