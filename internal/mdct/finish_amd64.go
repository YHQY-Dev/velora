//go:build !purego

package mdct

const vectorFinish = true

// finish rotates pairs from opposite ends and writes all four quadrants.
// m is the complex length and must be divisible by four.
//
//go:noescape
func finish(work, twist *complex128, out *float64, m int)
