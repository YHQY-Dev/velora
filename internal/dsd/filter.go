package dsd

import "math"

// 200-bit, linear-phase Blackman FIR. A table folds eight bipolar samples
// into each lookup, with a centre aligned to the middle of the output byte.
const taps = 25

var weights = coefficients()

func coefficients() (table [taps][256]int32) {
	const length = taps * 8
	var h [length]float64
	sum := 0.0
	for i := range h {
		x := float64(i) - (length-1)*0.5
		a := 2 * math.Pi * float64(i) / (length - 1)
		h[i] = math.Sin(2*math.Pi*0.045*x) / (math.Pi * x) * (0.42 - 0.5*math.Cos(a) + 0.08*math.Cos(2*a))
		sum += h[i]
	}
	for j := range table {
		for b := range table[j] {
			v := 0.0
			for k := 0; k < 8; k++ {
				v += float64(2*(b>>(7-k)&1)-1) * h[j*8+k]
			}
			table[j][b] = int32(math.Round(v / sum * (1 << 27)))
		}
	}
	return
}
func filter(h *[taps]byte) int32 {
	// Four independent sums for the first 24 byte taps, then the tail.
	var a, b, c, d int32
	for j := 0; j < taps-1; j += 4 {
		a += weights[j][h[j]]
		b += weights[j+1][h[j+1]]
		c += weights[j+2][h[j+2]]
		d += weights[j+3][h[j+3]]
	}
	v := a + b + c + d + weights[taps-1][h[taps-1]]
	v = (v + 8) >> 4
	if v > 8388607 {
		return 8388607
	}
	if v < -8388608 {
		return -8388608
	}
	return v
}
