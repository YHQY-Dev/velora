package flac

// The side channel can be 33 bits. Check each predicted value before it
// participates in further predictions, keeping the accumulator within int64.
func fits(v int64, width int) bool {
	limit := int64(1) << (width - 1)
	return v >= -limit && v < limit
}

func (b *bitReader) subframe(out []int64, width int) error {
	tag := b.take(8)
	if b.err != nil {
		return b.err
	}
	if tag&128 != 0 {
		return ErrInvalid
	}
	wasted := 0
	if tag&1 != 0 {
		wasted = 1 + int(b.unary(uint64(width-1)))
		if b.err != nil {
			return b.err
		}
		width -= wasted
		if width < 1 {
			return ErrInvalid
		}
	}
	kind := int(tag >> 1)
	switch {
	case kind == 0:
		v := b.signed(width)
		for i := range out {
			out[i] = v
		}
	case kind == 1:
		for i := range out {
			out[i] = b.signed(width)
		}
	case kind >= 8 && kind <= 12 || kind >= 32:
		if err := b.predict(out, width, kind); err != nil {
			return err
		}
	default:
		return ErrInvalid
	}
	if b.err != nil {
		return b.err
	}
	if wasted != 0 {
		for i := range out {
			out[i] <<= wasted
		}
	}
	return nil
}

func (b *bitReader) predict(out []int64, width, kind int) error {
	order := kind - 8
	if kind >= 32 {
		order = kind - 31
	}
	if order >= len(out) {
		return ErrInvalid
	}
	for i := 0; i < order; i++ {
		out[i] = b.signed(width)
	}
	var coeff [32]int64
	var shift int64
	if kind >= 32 {
		precision := int(b.take(4)) + 1
		shift = b.signed(5)
		if b.err != nil {
			return b.err
		}
		if precision == 16 || shift < 0 {
			return ErrInvalid
		}
		for i := 0; i < order; i++ {
			coeff[i] = b.signed(precision)
		}
	}
	if err := b.residuals(out, order); err != nil {
		return err
	}
	if kind < 32 {
		return restoreFixed(out, order, width)
	}
	return restore(out, coeff[:order], uint(shift), width)
}

// Fixed predictors encode successive differences. Integrate them directly
// rather than multiplying every sample by a row of Pascal's triangle.
func restoreFixed(out []int64, order, width int) error {
	if order == 0 {
		for _, v := range out {
			if !fits(v, width) {
				return ErrInvalid
			}
		}
		return nil
	}
	a := out[order-1]
	var b, c, d int64
	if order >= 2 {
		b = a - out[order-2]
	}
	if order >= 3 {
		c = b - (out[order-2] - out[order-3])
	}
	if order == 4 {
		d = c - (out[2] - 2*out[1] + out[0])
	}
	for i := order; i < len(out); i++ {
		v := out[i]
		switch order {
		case 4:
			d += v
			v = d
			fallthrough
		case 3:
			c += v
			v = c
			fallthrough
		case 2:
			b += v
			v = b
		}
		a += v
		if !fits(a, width) {
			return ErrInvalid
		}
		out[i] = a
	}
	return nil
}

func restoreScalar(out, coeff []int64, shift uint, width int) error {
	order := len(coeff)
	if order <= 4 {
		var c [4]int64
		copy(c[:], coeff)
		var a, b, d, e int64
		for _, v := range out[:order] {
			a, b, d, e = v, a, b, d
		}
		limit := int64(1) << (width - 1)
		for i := order; i < len(out); i++ {
			// Sum older taps first to shorten the dependency on the last sample.
			v := out[i] + ((e*c[3] + d*c[2] + b*c[1] + a*c[0]) >> shift)
			if uint64(v+limit) >= uint64(limit*2) {
				return ErrInvalid
			}
			out[i] = v
			a, b, d, e = v, a, b, d
		}
		return nil
	}
	for i := order; i < len(out); i++ {
		var sum int64
		j := 0
		for ; j+4 <= order; j += 4 {
			v := out[i-j-4 : i-j]
			c := coeff[j : j+4]
			sum += c[0]*v[3] + c[1]*v[2] + c[2]*v[1] + c[3]*v[0]
		}
		for ; j < order; j++ {
			sum += coeff[j] * out[i-j-1]
		}
		out[i] += sum >> shift
		if !fits(out[i], width) {
			return ErrInvalid
		}
	}
	return nil
}

// The first partition excludes the predictor's warm-up samples. Escape
// partitions contain signed, fixed-width values, including zero-bit runs.
func (b *bitReader) residuals(out []int64, order int) error {
	method := int(b.take(2))
	parts := 1 << b.take(4)
	if b.err != nil {
		return b.err
	}
	span := len(out) / parts
	if method > 1 || span <= order || len(out)%parts != 0 {
		return ErrInvalid
	}
	paramBits := 4 + method
	start := order
	for end := span; end <= len(out); end += span {
		k := int(b.take(paramBits))
		if k == (1<<paramBits)-1 {
			width := int(b.take(5))
			for i := start; i < end; i++ {
				out[i] = b.signed(width)
			}
		} else if err := b.rice(out[start:end], k); err != nil {
			return err
		}
		if b.err != nil {
			return b.err
		}
		start = end
	}
	return nil
}
