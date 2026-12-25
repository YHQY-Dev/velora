package opus

import (
	"math"
	"math/bits"
)

var orderyTable = []int{1, 0, 3, 0, 2, 1, 7, 0, 4, 3, 6, 1, 5, 2, 15, 0, 8, 7, 12, 3, 11, 4, 14, 1, 9, 6, 13, 2, 10, 5}

func mul(a, b int) int { return (a*b + 16384) >> 15 }
func cosine(x int) int {
	if x == 0 {
		return 32767
	}
	if x == 16384 {
		return 0
	}
	u := (x*x + 4096) >> 13
	return 32768 - u + mul(u, -7651+mul(u, 8277+mul(-626, u)))
}
func logRatio(a, b int) int {
	f := func(x int) int {
		k := bits.Len(uint(x))
		v := x << (15 - k)
		return k*2048 + mul(v, 7932+mul(v, -2597))
	}
	return f(a) - f(b)
}
func (r *Range) angle(q int, stereo, uniform bool) int {
	if uniform && !stereo {
		return int(r.Uniform(uint32(q + 1)))
	}
	half := q / 2
	total := (half + 1) * (half + 1)
	if stereo {
		total = (half+1)*3 + half
	}
	rank, unit := r.rank(uint32(total))
	// Stereo uses two constant densities. For a triangular distribution,
	// mirror the second half and invert the cumulative triangular number.
	v := int(rank)
	j, lo, width := 0, 0, 1
	if stereo {
		split := 3 * (half + 1)
		if v < split {
			j = v / 3
			lo = 3 * j
			width = 3
		} else {
			j = half + 1 + v - split
			lo = v
		}
	} else {
		mirror := v >= (half+1)*(half+2)/2
		if mirror {
			v = total - 1 - v
		}
		j = (int(math.Sqrt(float64(8*v+1))) - 1) / 2
		lo, width = j*(j+1)/2, j+1
		if mirror {
			j, lo = q-j, total-lo-width
		}
	}
	r.update(uint32(lo), uint32(lo+width), uint32(total), unit)
	return j
}
func (l *layout) split(i, n, lm, budget, blocks int, stereo bool) (angle, delta, cost int, invert bool) {
	log := logn400[i] + lm*8
	offset := (log >> 1) - 4
	denom := 2*n - 1
	if stereo && n == 2 {
		offset = (log >> 1) - 16
		denom--
	}
	qb := min(64, min((budget+offset*denom)/denom, budget-log-32))
	q := 1
	if qb >= 4 {
		q = ([8]int{16384, 17866, 19483, 21247, 23170, 25267, 27554, 30048}[qb&7]>>(14-(qb>>3)) + 1) &^ 1
	}
	if stereo && i >= l.intensity {
		q = 1
	}
	r := l.r
	before := r.frac()
	if q > 1 {
		angle = r.angle(q, stereo && n > 2, blocks > 1 || stereo && n <= 2) * 16384 / q
	} else if stereo && budget > 16 && l.remaining > 16 {
		invert = r.Bit(2)
	}
	cost = r.frac() - before
	l.remaining -= cost
	switch angle {
	case 0:
		delta = -16384
	case 16384:
		delta = 16384
	default:
		delta = mul((n-1)<<7, logRatio(cosine(16384-angle), cosine(angle)))
	}
	return
}
func (l *layout) single(x []float64) {
	x[0] = 1
	if l.remaining >= 8 {
		l.remaining -= 8
		if l.r.Raw(1) != 0 {
			x[0] = -1
		}
	}
}

// Each bit in fill permits folding into one time block. Return the blocks
// actually populated, before rotations and channel mixing can obscure them.
func (l *layout) partition(i, lm, budget, blocks int, x, low []float64, gain float64, fill int) int {
	n := len(x)
	cache := cacheBits50[cacheIndex50[(lm+1)*21+i]:]
	if n <= 2 || lm < 0 || budget <= cache[cache[0]]+12 {
		return l.leaf(x, budget, blocks, pulseRows[(lm+1)*21+i], gain, low, fill)
	}
	n /= 2
	angle, delta, cost, _ := l.split(i, n, lm-1, budget, blocks, false)
	budget -= cost

	if blocks > 1 && angle > 0 && angle < 16384 {
		if angle > 8192 {
			delta -= delta >> (5 - lm)
		} else {
			delta = min(0, delta+(n*8>>(6-lm)))
		}
	}
	a := clamp((budget-delta)/2, 0, budget)
	b := budget - a
	before := l.remaining
	left, right := x[:n], x[n:]
	var lo, hi []float64
	if len(low) >= 2*n {
		lo, hi = low[:n], low[n:]
	}
	leftShift, rightShift := 0, blocks/2
	leftMask, rightMask := fill, fill>>rightShift
	blocks = (blocks + 1) / 2
	u, v := gain*float64(cosine(angle))/32768, gain*float64(cosine(16384-angle))/32768
	if b > a {
		a, b = b, a
		left, right = right, left
		lo, hi = hi, lo
		u, v = v, u
		leftMask, rightMask = rightMask, leftMask
		leftShift, rightShift = rightShift, leftShift
	}
	cm := l.partition(i, lm-1, a, blocks, left, lo, u, leftMask) << leftShift
	if v != 0 {
		b += max(0, a-(before-l.remaining)-24)
	}
	return cm | l.partition(i, lm-1, b, blocks, right, hi, v, rightMask)<<rightShift
}
func (l *layout) mono(i, budget int, x, low []float64, fill int) int {
	if len(x) == 1 {
		l.single(x)
		return 1
	}
	blocks := 1
	if l.short {
		blocks = 1 << l.lm
	}
	tf := l.bands[i].tf
	merge := max(0, tf)
	for j := 0; j < merge; j++ {
		mask := 0
		for k := 0; k < blocks/2; k++ {
			if fill&(3<<(2*k)) != 0 {
				mask |= 1 << k
			}
		}
		fill = mask
		blocks >>= 1
	}
	extra := 0
	for tf < 0 && len(x)/blocks%2 == 0 {
		fill |= fill << blocks
		blocks *= 2
		extra++
		tf++
	}
	if len(low) == len(x) && (extra != 0 || merge != 0 || blocks > 1) {
		var buf [176]float64
		copy(buf[:], low)
		low = buf[:len(x)]
		for j := 0; j < merge; j++ {
			haar(low, 1<<j)
		}
		for j := extra; j > 0; j-- {
			haar(low, blocks>>j)
		}
		if blocks > 1 {
			permute(low, blocks<<merge, !l.short, true)
		}
	}
	cm := l.partition(i, l.lm, budget, blocks, x, low, 1, fill)
	// Fully recombined transients have a single frequency-ordered block.
	if blocks > 1 {
		permute(x, blocks<<merge, !l.short, false)
	}
	for ; extra > 0; extra-- {
		blocks /= 2
		cm = (cm | cm>>blocks) & ((1 << blocks) - 1)
		haar(x, blocks)
	}
	for j := 0; j < merge; j++ {
		mask := 0
		for k := 0; k < blocks; k++ {
			if cm&(1<<k) != 0 {
				mask |= 3 << (2 * k)
			}
		}
		cm = mask
		blocks *= 2
		haar(x, 1<<j)
	}
	return cm
}

func (l *layout) stereo(i, budget int, x, y, low, folded []float64, fill int) int {
	cm := 0
	n := len(x)
	if n == 1 {
		l.single(x)
		l.single(y)
		folded[0] = x[0]
		return 1
	}
	blocks := 1
	if l.short {
		blocks = 1 << l.lm
	}
	angle, delta, cost, invert := l.split(i, n, l.lm, budget, blocks, true)
	budget -= cost
	v, u := math.Sincos(float64(angle) * math.Pi / 32768)
	if n == 2 {
		mid, side := x, y
		if angle > 8192 {
			mid, side = y, x
		}
		s := 1.
		if angle != 0 && angle != 16384 {
			budget -= 8
			l.remaining -= 8
			if l.r.Raw(1) != 0 {
				s = -1
			}
		}
		cm = l.mono(i, budget, mid, low, fill)
		for k, v := range mid {
			folded[k] = v * math.Sqrt2
		}
		side[0], side[1] = -s*mid[1], s*mid[0]
	} else {
		if angle == 16384 {
			fill = 0
		}
		a := clamp((budget-delta)/2, 0, budget)
		b := budget - a
		before := l.remaining
		if a >= b {
			cm = l.mono(i, a, x, low, fill)
			if angle > 0 {
				b += max(0, a-before+l.remaining-24)
			}
			// A zero-width side has no folding source and must not
			// advance the noise generator for subsequent bands.
			if angle != 0 {
				cm |= l.mono(i, b, y, nil, 0)
			}
		} else {
			cm = l.mono(i, b, y, nil, 0)
			if angle < 16384 {
				a += max(0, b-before+l.remaining-24)
			}
			cm |= l.mono(i, a, x, low, fill)
		}
	}
	// Fold the mid vector before stereo mixing and channel normalization.
	scale := math.Sqrt(float64(n))
	le, re := 1e-30, 1e-30
	for k := range x {
		if n != 2 {
			folded[k] = x[k] * scale
		}
		m, s := x[k]*u, y[k]*v
		a, b := m-s, m+s
		x[k], y[k] = a, b
		le += a * a
		re += b * b
	}
	left, right := 1/math.Sqrt(le), float64(1-2*flag(invert))/math.Sqrt(re)
	for k := range x {
		x[k] *= left
		y[k] *= right
	}
	return cm
}
func (l *layout) shapes(x *[2][960]float64) {
	r := l.r
	total := len(r.data)*64 - 8*flag(l.anti)
	balance := l.balance
	var folded [2][960]float64
	start := eband5ms[l.start] << l.lm
	anchor := start
	update := true
	for i := l.start; i < l.end; i++ {
		before := r.frac()
		l.remaining = total - before - 1
		b := l.bands[i]
		budget := 0
		if i < l.coded {
			budget = clamp(b.bits+balance/min(3, l.coded-i), 0, min(16383, l.remaining+1))
		}
		off := eband5ms[i] << l.lm
		n := b.width
		left, right := x[0][off:off+n], x[1][off:off+n]
		var low [2][]float64
		all := 1
		if l.short {
			all = (1 << (1 << l.lm)) - 1
		}
		fill := [2]int{all, all}
		// RFC 8251 §9: the second hybrid band is wider than the first.
		// Extend the folding source with the tail of the first band.
		second := i == l.start+1
		if second && off-n < start {
			for c := 0; c < l.ch; c++ {
				copy(folded[c][off:start+n], folded[c][2*off-start-n:off])
			}
		}
		if (off-n >= start || second) && (update || anchor == start) {
			anchor = off
		}
		if anchor > start && (l.spread != 3 || l.short || b.tf < 0) {
			a := max(start, anchor-n)
			for c := 0; c < l.ch; c++ {
				low[c] = folded[c][a : a+n]
				fill[c] = 0
				for j := i - 1; j >= l.start && eband5ms[j+1]<<l.lm > a; j-- {
					if eband5ms[j]<<l.lm < a+n {
						fill[c] |= l.active[c][j]
					}
				}
			}
		}
		update = budget > n*8
		if i == l.intensity && l.dual {
			for j := start; j < off; j++ {
				folded[0][j] = (folded[0][j] + folded[1][j]) * .5
			}
			l.dual = false
		}
		if l.ch == 1 {
			l.active[0][i] = l.mono(i, budget, left, low[0], fill[0])
		} else if l.dual {
			l.active[0][i] = l.mono(i, budget/2, left, low[0], fill[0])
			l.active[1][i] = l.mono(i, budget/2, right, low[1], fill[1])
		} else {
			cm := l.stereo(i, budget, left, right, low[0], folded[0][off:off+n], fill[0]|fill[1])
			l.active[0][i], l.active[1][i] = cm, cm
		}
		if l.ch == 1 || l.dual {
			scale := math.Sqrt(float64(n))
			for c := 0; c < l.ch; c++ {
				for j, v := range x[c][off : off+n] {
					folded[c][off+j] = v * scale
				}
			}
		}
		balance += b.bits + before - r.frac()
	}
}
