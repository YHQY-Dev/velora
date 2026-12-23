package opus

import "math/bits"

// SILK gains are positive Q16 values. Normalize to [2^30,2^31) before
// estimating a reciprocal from the leading 15 bits. One correction step
// retains the fixed-point rounding used by the predictor (RFC 6716 §4.2.7).
func gainRatio(previous, current int64) int64 {
	pa, pb := 31-bits.Len64(uint64(previous)), 31-bits.Len64(uint64(current))
	a, b := previous<<pa, current<<pb
	inv := ((1 << 29) - 1) / (b >> 16)
	q := a * inv >> 16
	rem := a - ((b * q >> 32) << 3)
	q += rem * inv >> 16
	if shift := 13 + pa - pb; shift >= 0 {
		return q >> shift
	}
	return q << (pb - pa - 13)
}

// inverseGain converts a Q16 gain to the Q31 scale of the LTP residual.
func inverseGain(gain int64) int64 {
	shift := 31 - bits.Len64(uint64(gain))
	b := gain << shift
	inv := ((1 << 29) - 1) / (b >> 16)
	err := 1<<29 - (b * inv >> 16)
	return ((inv << 16) + (err * inv >> 13)) >> (14 - shift)
}
