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
		// With one pulse the positive axes precede the negative axes
		// in reverse order. The two-dimensional shell has four edges.
		if k <= 1 {
			tail := x[j:]
			for i := range tail {
				tail[i] = 0
			}
			if k == 1 {
				if int(idx) < n {
					x[j+int(idx)] = 1
				} else {
					x[j+2*n-1-int(idx)] = -1
				}
			}
			return
		}
		if n == 2 {
			sign := 1
			if idx >= uint32(2*k+1) {
				idx -= uint32(2*k + 1)
				sign = -1
			}
			tail := int(idx+1) / 2
			x[j] = float64(sign * (k - tail))
			if idx&1 == 0 {
				tail = -tail
			}
			x[j+1] = float64(tail)
			return
		}
		row := &counts[n-1]
		a := row[k]
		p := (counts[n][k]-a)/2 + a
		s := 1
		if idx >= p {
			s = -1
			idx -= p
		}
		p -= a
		old := k
		// For three dimensions V(2,k)=4k. Invert the cumulative
		// shell size instead of walking as many as 128 pulse counts.
		if n == 3 && idx > 0 {
			k = (1 + int(math.Sqrt(float64(2*idx-1)))) / 2
			p = uint32(1 + 2*k*(k-1))
		} else {
			for p > idx && k > 0 {
				k--
				p -= row[k]
			}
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
	// Costs and their adjacent midpoints are both monotonic.
	q, hi := 0, cache[0]+1
	for q+1 < hi {
		i := (q + hi) / 2
		prev := 0
		if i > 1 {
			prev = cache[i-1] + 1
		}
		next := cache[i] + 1
		if prev+next >= bits*2 || next > l.remaining {
			hi = i
		} else {
			q = i
		}
	}
	cost := 0
	if q > 0 {
		cost = cache[q] + 1
	}
	l.remaining -= cost
	if q == 0 {
		// Side partitions have no folding or noise fill. Advancing the
		// random generator here would also corrupt the following bands.
		if gain == 0 || l.side {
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
	if stride == 1 {
		for i := 1; i < len(x); i += 2 {
			a, b := x[i-1], x[i]
			x[i-1], x[i] = (a+b)*(math.Sqrt2/2), (a-b)*(math.Sqrt2/2)
		}
		return
	}
	for i := 0; i+stride < len(x); i += stride * 2 {
		for j := i; j < i+stride; j++ {
			a, b := x[j], x[j+stride]
			x[j], x[j+stride] = (a+b)*(math.Sqrt2/2), (a-b)*(math.Sqrt2/2)
		}
	}
}
func permute(x []float64, blocks int, long, inverse bool) {
	if blocks <= 1 {
		return
	}
	var tmp [176]float64
	if blocks == len(x) && !long {
		return
	}
	copy(tmp[:], x)
	n := len(x) / blocks
	for col := 0; col < blocks; col++ {
		k := col
		if long {
			k = orderyTable[blocks-2+k]
		}
		j := k * n
		if inverse {
			for i := col; i < len(x); i += blocks {
				x[j] = tmp[i]
				j++
			}
		} else {
			for i := col; i < len(x); i += blocks {
				x[i] = tmp[j]
				j++
			}
		}
	}
}
