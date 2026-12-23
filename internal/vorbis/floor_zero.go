package vorbis

import "math"

// Vorbis I §6: floor 0 describes a filter by line spectral pairs.
type floorZero struct {
	order, rate, bands, width, offset int
	indices                           []int
}

func (f *floorZero) parse(b *cursor, books []book) error {
	f.order = b.read(8)
	f.rate = b.read(16)
	f.bands = b.read(16)
	f.width = b.read(6)
	f.offset = b.read(8)
	if f.order == 0 || f.rate == 0 || f.bands == 0 {
		return ErrInvalid
	}
	f.indices = make([]int, b.read(4)+1)
	for i := range f.indices {
		k := b.read(8)
		if k >= len(books) || len(books[k].values) == 0 || b.bad {
			return ErrInvalid
		}
		f.indices[i] = k
	}
	return nil
}
func bark(hz float64) float64 {
	return 13.1*math.Atan(.00074*hz) + 2.24*math.Atan(1.85e-8*hz*hz) + .0001*hz
}
func (f *floorZero) curve(b *cursor, books []book, out []float64) bool {
	width := f.width
	if width > 31 {
		width = 31
	}
	amp := uint64(b.read(width))
	if f.width > width {
		amp |= uint64(uint32(b.read(f.width-width))) << width
	}
	if amp == 0 {
		return false
	}
	selector := b.read(ilog(len(f.indices)))
	if selector >= len(f.indices) {
		b.bad = true
		return false
	}
	c := &books[f.indices[selector]]
	var lsp [255]float64
	last := 0.
	for i := 0; i < f.order; {
		j := c.symbol(b)
		if b.bad {
			return false
		}
		var v float64
		for _, x := range c.values[j*c.dim:][:c.dim] {
			v = last + x
			lsp[i] = 2 * math.Cos(v)
			i++
			if i == f.order {
				break
			}
		}
		last = v
	}
	gain := float64(amp) * float64(f.offset) / float64(uint64(1)<<f.width-1)
	nyquist := float64(f.rate) / 2
	scale := float64(f.bands) / bark(nyquist)
	prev := -1
	value := 0.
	for i := range out {
		k := int(bark(nyquist*float64(i)/float64(len(out))) * scale)
		if k >= f.bands {
			k = f.bands - 1
		}
		if k != prev {
			w := 2 * math.Cos(math.Pi*float64(k)/float64(f.bands))
			p, q := .5, .5
			for j := 0; j < f.order; j++ {
				if j%2 == 0 {
					q *= w - lsp[j]
				} else {
					p *= w - lsp[j]
				}
			}
			p *= p
			q *= q
			if f.order%2 != 0 {
				p *= 4 - w*w
			} else {
				p *= 2 - w
				q *= 2 + w
			}
			value = math.Exp((gain/math.Sqrt(p+q) - float64(f.offset)) * math.Ln10 / 20)
			if math.IsNaN(value) || math.IsInf(value, 0) {
				b.bad = true
				return false
			}
			prev = k
		}
		out[i] = value
	}
	return true
}
