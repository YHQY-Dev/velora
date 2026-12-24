package aac

import "math"

type prediction struct {
	start, count, step, order int
	taps                      [13]float64
}

func (c *channel) tns(b *bits) {
	windows, bits := 1, 2
	if c.seq == EightShort {
		windows, bits = 8, 1
	}
	for w := 0; w < windows; w++ {
		n := b.read(bits)
		if n == 0 {
			continue
		}
		precision := 3 + b.read(1)
		top := len(c.bands) - 1
		for j := 0; j < n; j++ {
			bottom := top - b.read(2*bits+2)
			if bottom < 0 {
				bottom = 0
			}
			order := b.read(2*bits + 1)
			if order > 12 || windows == 8 && order > 7 {
				b.bad = true
				return
			}
			if order != 0 {
				p := &c.filters[w][j]
				p.order = order
				p.step = 1
				hi, lo := top, bottom
				if hi > c.limit {
					hi = c.limit
				}
				if lo > c.limit {
					lo = c.limit
				}
				p.count = c.bands[hi] - c.bands[lo]
				p.start = w*128 + c.bands[lo]
				if b.read(1) != 0 {
					p.step = -1
					p.start += p.count - 1
				}
				width := precision - b.read(1)
				for m := 1; m <= order; m++ {
					v := b.read(width)
					den := 1<<precision - 1
					if v >= 1<<(width-1) {
						v -= 1 << width
						den += 2
					}
					r := math.Sin(math.Pi * float64(v) / float64(den))
					old := p.taps
					for i := 1; i < m; i++ {
						p.taps[i] += r * old[m-i]
					}
					p.taps[m] = r
				}
			}
			top = bottom
		}
	}
}
func (c *channel) predict() {
	for w := range c.filters {
		for j := range c.filters[w] {
			p := &c.filters[w][j]
			i := p.start
			for k := 0; k < p.count; k++ {
				v := c.spec[i]
				for m := 1; m <= p.order && m <= k; m++ {
					v -= p.taps[m] * c.spec[i-m*p.step]
				}
				c.spec[i] = v
				i += p.step
			}
		}
	}
}

type mask [8][52]bool

func stereo(a, b *channel, ms *mask) {
	base := 0
	for g := 0; g < a.groups; g++ {
		for w := 0; w < a.lengths[g]; w++ {
			for k := 0; k < a.max; k++ {
				l, r := a.info[g*15+k], b.info[g*15+k]
				lo, hi := base+a.bands[k], base+a.bands[k+1]
				switch {
				case r.book >= 14:
					scale := r.gain
					if (r.book == 14) != ms[g][k] {
						scale = -scale
					}
					for i := lo; i < hi; i++ {
						b.spec[i] = a.spec[i] * scale
					}
				case ms[g][k] && l.book == 13 && r.book == 13:
					for i := lo; i < hi; i++ {
						b.spec[i] = a.spec[i] * (r.gain / l.gain)
					}
				case ms[g][k] && l.book < 13 && r.book < 13:
					for i := lo; i < hi; i++ {
						x, y := a.spec[i], b.spec[i]
						a.spec[i], b.spec[i] = x+y, x-y
					}
				}
			}
			base += 128
		}
	}
}
