package opus

import "math"

// For a signed L1 shell, U(n,k) is the number of tails of dimension
// n-1 and norm < k. The nonnegative and negative first-coordinate
// regions have sizes U(n,k+1) and U(n,k) respectively (RFC 6716 §4.3.4.2).
// Discard unreachable prefixes beyond the 32-bit range coder limit.
var shells = func() (rows [177][]uint32) {
	// All 176 rows together contain 2171 reachable prefix entries.
	storage := make([]uint32, 2171)
	var prev [130]uint32
	prev[0] = 1
	limit := len(prev)
	for n := 1; n < len(rows); n++ {
		var next [130]uint32
		for k := 1; k < limit; k++ {
			v := uint64(next[k-1]) + uint64(prev[k-1]) + uint64(prev[k])
			if v >= math.MaxUint32 {
				limit = k
				break
			}
			next[k] = uint32(v)
		}
		rows[n] = storage[:limit:limit]
		copy(rows[n], next[:limit])
		storage = storage[limit:]
		prev = next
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
		row := shells[n]
		p := row[k+1]
		// Sparse shells usually start with zero. This interval already
		// identifies the full tail norm, so skip the sign and search.
		if idx >= row[k] && idx < p {
			x[j] = 0
			idx -= row[k]
			continue
		}
		s := 1
		if idx >= p {
			s = -1
			idx -= p
		}
		p = row[k]
		old := k
		// For three dimensions V(2,k)=4k. Invert the cumulative
		// shell size instead of walking as many as 128 pulse counts.
		if n == 3 && idx > 0 {
			k = (1 + int(math.Sqrt(float64(2*idx-1)))) / 2
			p = uint32(1 + 2*k*(k-1))
		} else {
			for p > idx && k > 0 {
				k--
				p = row[k]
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
	// Adjacent rotations share exactly one result. Carry it in a register
	// rather than reloading it from the previous iteration's store.
	if stride == 1 && len(x) > 1 {
		a := x[0]
		for i := 1; i < len(x); i++ {
			b := x[i]
			x[i-1], a = a*c+b*s, b*c-a*s
		}
		x[len(x)-1] = a
		b := x[len(x)-2]
		for i := len(x) - 3; i >= 0; i-- {
			a = x[i]
			x[i+1], b = b*c-a*s, a*c+b*s
		}
		x[0] = b
		return
	}
	for i := 0; i < len(x)-stride; i++ {
		a, b := x[i], x[i+stride]
		x[i], x[i+stride] = a*c+b*s, b*c-a*s
	}
	for i := len(x) - 2*stride - 1; i >= 0; i-- {
		a, b := x[i], x[i+stride]
		x[i], x[i+stride] = a*c+b*s, b*c-a*s
	}
}

// Only reachable shell sizes need rotation coefficients. Share them
// across frames and streams, not a trigonometric call per coded band.
var rotations = func() (table [177][][3]complex128) {
	for n, row := range shells {
		if n < 3 {
			continue
		}
		limit := min(len(row)-1, (n+1)/2)
		table[n] = make([][3]complex128, limit)
		for k := 1; k < limit; k++ {
			for i, f := range [3]int{15, 10, 5} {
				g := float64(n) / float64(n+k*f)
				s, c := math.Sincos(math.Pi * .25 * g * g)
				table[n][k][i] = complex(c, s)
			}
		}
	}
	return
}()

func spread(x []float64, blocks, k, mode int) {
	if mode == 0 || 2*k >= len(x) {
		return
	}
	n := len(x) / blocks
	z := rotations[len(x)][k][mode-1]
	s, c := imag(z), real(z)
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

// A shell must satisfy both the nearest-cost midpoint (ties round
// down) and the hard range-coder budget. Invert the two monotone
// functions once per distinct cache row, not once per decoded band.
type pulseCosts struct {
	nearest, affordable [257]uint8
	cost                [41]uint16
}

var pulseRows = func() (rows [len(cacheIndex50)]*pulseCosts) {
	var shared [len(cacheBits50)]*pulseCosts
	for i, off := range cacheIndex50 {
		if off < 0 {
			continue
		}
		if shared[off] == nil {
			r := new(pulseCosts)
			row := cacheBits50[off:]
			for q := 1; q <= row[0]; q++ {
				c := row[q] + 1
				r.cost[q] = uint16(c)
				for b := (int(r.cost[q-1])+c)/2 + 1; b < len(r.nearest); b++ {
					r.nearest[b] = uint8(q)
				}
				for b := c; b < len(r.affordable); b++ {
					r.affordable[b] = uint8(q)
				}
			}
			shared[off] = r
		}
		rows[i] = shared[off]
	}
	return
}()

func (r *pulseCosts) selectQ(bits, left int) int {
	return min(int(r.nearest[clamp(bits, 0, 256)]), int(r.affordable[clamp(left, 0, 256)]))
}
func (l *layout) leaf(x []float64, bits, blocks int, cache *pulseCosts, gain float64, low []float64, fill int) int {
	q := cache.selectQ(bits, l.remaining)
	l.remaining -= int(cache.cost[q])
	mask := 0
	if q == 0 {
		mask = fill & ((1 << blocks) - 1)
		if gain == 0 || mask == 0 {
			return 0
		}
		if len(low) == 0 {
			mask = (1 << blocks) - 1
		}
		for i := range x {
			l.seed = 1664525*l.seed + 1013904223
			x[i] = float64(int32(l.seed) >> 20)
			if len(low) == len(x) {
				x[i] = low[i] + float64(2*int(l.seed>>15&1)-1)/256
			}
		}
	} else {
		k := q
		if q >= 8 {
			k = (8 + (q & 7)) << ((q >> 3) - 1)
		}
		row := shells[len(x)]
		idx := l.r.Uniform(row[k] + row[k+1])
		unrank(x, k, idx)
		if blocks == 1 {
			mask = 1
		} else {
			width := len(x) / blocks
			for j := 0; j < blocks; j++ {
				for _, v := range x[j*width : (j+1)*width] {
					if v != 0 {
						mask |= 1 << j
						break
					}
				}
			}
		}
		spread(x, blocks, k, l.spread)
	}
	normalize(x, gain)
	return mask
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
	if blocks == len(x) && !long {
		return
	}
	var tmp [176]float64
	copy(tmp[:len(x)], x)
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
