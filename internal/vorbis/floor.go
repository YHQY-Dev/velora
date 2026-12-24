package vorbis

import (
	"math"
)

type class struct {
	dim, sub, master int
	books            [8]int
}
type floor struct {
	zero                *floorZero
	groups              []int
	classes             [16]class
	mult                int
	x, low, high, order []int
}

func (f *floor) parse(b *cursor, books []book) error {
	kind := b.read(16)
	if kind == 0 {
		f.zero = new(floorZero)
		return f.zero.parse(b, books)
	}
	if kind != 1 {
		return ErrInvalid
	}
	f.groups = make([]int, b.read(5))
	max := -1
	for i := range f.groups {
		g := b.read(4)
		f.groups[i] = g
		if g > max {
			max = g
		}
	}
	for i := 0; i <= max; i++ {
		c := &f.classes[i]
		c.dim = b.read(3) + 1
		c.sub = b.read(2)
		if c.sub != 0 {
			c.master = b.read(8)
			if c.master >= len(books) {
				return ErrInvalid
			}
		}
		for j := 0; j < 1<<c.sub; j++ {
			c.books[j] = b.read(8) - 1
			if c.books[j] >= len(books) {
				return ErrInvalid
			}
		}
	}
	f.mult = b.read(2) + 1
	width := b.read(4)
	n := 2
	for _, g := range f.groups {
		n += f.classes[g].dim
	}
	if n > 65 {
		return ErrInvalid
	}
	points := make([]int, 4*n)
	f.x, f.low, f.high, f.order = points[:2:n], points[n:n+2:2*n], points[2*n:2*n+2:3*n], points[3*n:]
	f.x[1], f.high[0], f.high[1] = 1<<width, 1, 1
	for _, g := range f.groups {
		for i := 0; i < f.classes[g].dim; i++ {
			x := b.read(width)
			lo, hi := 0, 1
			for j, u := range f.x {
				if u == x {
					return ErrInvalid
				}
				if u < x && u > f.x[lo] {
					lo = j
				}
				if u > x && u < f.x[hi] {
					hi = j
				}
			}
			f.x = append(f.x, x)
			f.low = append(f.low, lo)
			f.high = append(f.high, hi)
		}
	}
	if b.bad || len(f.x) > 65 {
		return ErrInvalid
	}
	for i, x := range f.x {
		j := i
		for j > 0 && f.x[f.order[j-1]] > x {
			f.order[j] = f.order[j-1]
			j--
		}
		f.order[j] = i
	}
	return nil
}

var amplitude = func() (v [256]float64) {
	for i := range v {
		v[i] = math.Exp(float64(i-255) * .11512925 * 140 / 256)
	}
	return
}()

func (f *floor) curve(b *cursor, books []book, out []float64) bool {
	if f.zero != nil {
		return f.zero.curve(b, books, out)
	}
	if !b.flag() {
		return false
	}
	limit := [4]int{256, 128, 86, 64}[f.mult-1]
	width := ilog(limit - 1)
	var y [65]int
	var active [65]bool
	y[0], y[1] = b.read(width), b.read(width)
	active[0], active[1] = true, true
	at := 2
	for _, g := range f.groups {
		c := &f.classes[g]
		selector := 0
		if c.sub != 0 {
			selector = books[c.master].symbol(b)
		}
		for j := 0; j < c.dim; j++ {
			k := c.books[selector&((1<<c.sub)-1)]
			selector >>= c.sub
			if k >= 0 {
				y[at] = books[k].symbol(b)
			}
			at++
		}
	}
	for i, x := range f.x {
		if i >= 2 {
			l, h := f.low[i], f.high[i]
			pred := y[l] + (y[h]-y[l])*(x-f.x[l])/(f.x[h]-f.x[l])
			v := y[i]
			low, high := pred, limit-pred
			room := low * 2
			if high < low {
				room = high * 2
			}
			if v != 0 {
				active[l], active[h], active[i] = true, true, true
			}
			switch {
			case v >= room && high > low:
				y[i] = pred + v - low
			case v >= room:
				y[i] = pred - v + high - 1
			case v&1 != 0:
				y[i] = pred - (v+1)/2
			default:
				y[i] = pred + v/2
			}
		}
		if y[i] < 0 || y[i] >= limit {
			b.bad = true
			return false
		}
	}
	// Render only active posts. Integer division truncates toward the start
	// of each line, equivalent to the specification's error accumulator.
	prev := 0
	for _, i := range f.order[1:] {
		if !active[i] {
			continue
		}
		lo, hi := f.x[prev], f.x[i]
		a, d := y[prev]*f.mult, (y[i]-y[prev])*f.mult
		span := hi - lo
		if hi > len(out) {
			hi = len(out)
		}
		if lo >= hi {
			break
		}
		line := out[lo:hi]
		if d == 0 {
			v := amplitude[a]
			for j := range line {
				line[j] = v
			}
			prev = i
			continue
		}
		step, rem := d/span, d%span
		sign := 1
		if rem < 0 {
			rem, sign = -rem, -1
		}
		err := 0
		for j := range line {
			line[j] = amplitude[a]
			a += step
			err += rem
			if err >= span {
				a += sign
				err -= span
			}
		}
		prev = i
	}
	for j := f.x[prev]; j < len(out); j++ {
		out[j] = amplitude[y[prev]*f.mult]
	}
	return !b.bad
}
