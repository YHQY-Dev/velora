package wma

import "math"

// fft performs an unscaled forward transform in the decoder's phase scratch.
func fft(x []complex128) []complex128 {
	for i, j := 1, 0; i < len(x); i++ {
		b := len(x) >> 1
		for j&b != 0 {
			j ^= b
			b >>= 1
		}
		j ^= b
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for n := 2; n <= len(x); n *= 2 {
		s, c := math.Sincos(-2 * math.Pi / float64(n))
		step := complex(c, s)
		for off := 0; off < len(x); off += n {
			w := complex(1, 0)
			for j := off; j < off+n/2; j++ {
				a, b := x[j], w*x[j+n/2]
				x[j], x[j+n/2] = a+b, a-b
				w *= step
			}
		}
	}
	return x
}
