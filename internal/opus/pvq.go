package opus

import "math"

// Number of signed vectors with a fixed L1 norm (RFC 6716 4.3.4.2).
// Saturate unreachable entries; legal codebooks fit in a uint32.
var counts = func() (v [177][129]uint32) {
	for n := range v {
		v[n][0] = 1
		if n == 0 {
			continue
		}
		for k := 1; k <= 128; k++ {
			a := uint64(v[n-1][k]) + uint64(v[n][k-1]) + uint64(v[n-1][k-1])
			if a > math.MaxUint32 {
				a = math.MaxUint32
			}
			v[n][k] = uint32(a)
		}
	}
	return
}()

func unrank(x []float64, k int, idx uint32) {
	for j := range x {
		n := len(x) - j
		a := counts[n-1][k]
		p := uint32((uint64(a) + uint64(counts[n][k])) / 2)
		s := 1
		if idx >= p {
			s = -1
			idx -= p
		}
		p -= a
		old := k
		for p > idx && k > 0 {
			k--
			p -= counts[n-1][k]
		}
		idx -= p
		x[j] = float64(s * (old - k))
	}
}
func normalize(x []float64, gain float64) {
	e := 1e-30
	for _, v := range x {
		e += v * v
	}
	gain /= math.Sqrt(e)
	for i := range x {
		x[i] *= gain
	}
}
func rotate(x []float64, stride int, c, s float64) {
	for i := 0; i < len(x)-stride; i++ {
		a, b := x[i], x[i+stride]
		x[i], x[i+stride] = a*c+b*s, b*c-a*s
	}
	for i := len(x) - 2*stride - 1; i >= 0; i-- {
		a, b := x[i], x[i+stride]
		x[i], x[i+stride] = a*c+b*s, b*c-a*s
	}
}
func spread(x []float64, blocks, k, mode int) {
	if mode == 0 || 2*k >= len(x) {
		return
	}
	n := len(x) / blocks
	g := float64(len(x)) / float64(len(x)+k*[4]int{0, 15, 10, 5}[mode])
	s, c := math.Sincos(math.Pi * .25 * g * g)
	for j := 0; j < blocks; j++ {
		z := x[j*n : j*n+n]
		if n >= 8 {
			stride := 1
			for (stride*stride+stride)*blocks+(blocks>>2) < len(x) {
				stride++
			}
			rotate(z, stride, s, -c)
		}
		rotate(z, 1, c, -s)
	}
}
func (l *layout) leaf(x []float64, bits, blocks int, cache []int, gain float64, low []float64) {
	q := 0
	cost := 0
	for i := 1; i <= cache[0]; i++ {
		next := cache[i] + 1
		if cost+next >= bits*2 || next > l.remaining {
			break
		}
		cost = next
		q = i
	}
	l.remaining -= cost
	if q == 0 {
		// A zero-angle partition is silent, not a noise-filled band.
		// Consuming random values here would desynchronize later bands.
		if gain == 0 {
			return
		}
		for i := range x {
			l.seed = 1664525*l.seed + 1013904223
			x[i] = float64(int32(l.seed) >> 20)
			if len(low) == len(x) {
				x[i] = low[i] + float64(2*int(l.seed>>31)-1)/256
			}
		}
	} else {
		k := q
		if q >= 8 {
			k = (8 + (q & 7)) << ((q >> 3) - 1)
		}
		idx := l.r.Uniform(counts[len(x)][k])
		unrank(x, k, idx)
		spread(x, blocks, k, l.spread)
	}
	normalize(x, gain)
}
func haar(x []float64, stride int) {
	for i := 0; i+stride < len(x); i += stride * 2 {
		for j := i; j < i+stride; j++ {
			a, b := x[j], x[j+stride]
			x[j], x[j+stride] = (a+b)*math.Sqrt2/2, (a-b)*math.Sqrt2/2
		}
	}
}
func permute(x []float64, blocks int, long, inverse bool) {
	if blocks <= 1 {
		return
	}
	var tmp [176]float64
	copy(tmp[:], x)
	n := len(x) / blocks
	for i := range x {
		k := i % blocks
		if long {
			k = orderyTable[blocks-2+k]
		}
		j := k*n + i/blocks
		if inverse {
			x[j] = tmp[i]
		} else {
			x[i] = tmp[j]
		}
	}
}
