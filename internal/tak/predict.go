// SPDX-License-Identifier: MPL-2.0
// Adapted from tak-rs 0.1.0; see NOTICE.
package tak

func integrate(x []int32, n int) {
	for ; n > 0; n-- {
		for i := n; i < len(x); i++ {
			x[i] += x[i-1]
		}
	}
}
func predict(x, t []int32, shift, frac int) int32 {
	sum := int32(1) << (frac - 1)
	for i, a := range t {
		sum += int32(int16(x[i]>>shift)) * a
	}
	sum >>= frac
	if sum < -8192 {
		sum = -8192
	} else if sum > 8191 {
		sum = 8191
	}
	return sum << shift
}
func (b *bits) coefficients(t []int32) (int, error) {
	precision := 5 + b.get(1)
	reduction := 0
	if b.get(1) != 0 {
		reduction = 1 + b.get(3)
		if reduction > 7 {
			return 0, invalid
		}
	}
	width := precision + 1
	base := width
	for i := range t {
		if i == 4 {
			base -= b.get(1)
		}
		if i >= 4 && i%4 == 0 {
			width = base - b.get(2)
		}
		var k int32
		if i < 2 {
			k = b.signed(10)
		} else {
			k = b.signed(width) << (9 - precision)
		}
		for j := 0; j < (i+1)/2; j++ {
			l, r := t[j], t[i-1-j]
			t[j] = l + ((r*k + 256) >> 9)
			t[i-1-j] = r + ((l*k + 256) >> 9)
		}
		t[i] = k << 6
	}
	for i, v := range t {
		t[i] = -((v + (16 << reduction)) >> (5 + reduction))
	}
	for i := 0; i < len(t)/2; i++ {
		j := len(t) - 1 - i
		t[i], t[j] = t[j], t[i]
	}
	return 10 - reduction, b.err
}
func (b *bits) subframes(v []int32, rate int) error {
	n := b.get(3) + 1
	var ends [8]int
	for i := 0; i < n-1; i++ {
		ends[i] = b.get(6) * ((rate + 2047) / 2048) * 8
	}
	ends[n-1] = len(v)
	start, prev := 0, 0
	for _, end := range ends[:n] {
		if end <= start || end > len(v) {
			return invalid
		}
		if b.get(1) == 0 {
			if e := b.residual(v[start:end], rate); e != nil {
				return e
			}
		} else {
			order := [16]int{4, 8, 12, 16, 24, 32, 48, 64, 80, 96, 128, 160, 192, 224, 256, 0}[b.get(4)]
			if order == 0 {
				return invalid
			}
			first := start
			if start != 0 && b.get(1) != 0 {
				if prev < order {
					return invalid
				}
			} else {
				first += order
				if first >= end {
					return invalid
				}
				warm := b.get(2)
				if warm > 2 {
					return invalid
				}
				if e := b.residual(v[start:first], rate); e != nil {
					return e
				}
				integrate(v[start:first], warm)
			}
			shift := b.shift()
			var taps [256]int32
			t := taps[:order]
			frac, e := b.coefficients(t)
			if e != nil {
				return e
			}
			if e = b.residual(v[first:end], rate); e != nil {
				return e
			}
			for i := first; i < end; i++ {
				v[i] = predict(v[i-order:i], t, shift, frac) - v[i]
			}
		}
		prev = end - start
		start = end
	}
	return b.err
}
func (b *bits) pair(x, y []int32) error {
	mode := b.get(3)
	if mode < 4 {
		for i := range x {
			switch mode {
			case 1:
				y[i] += x[i]
			case 2:
				x[i] = y[i] - x[i]
			case 3:
				x[i] -= y[i] >> 1
				y[i] += x[i]
			}
		}
		return b.err
	}
	if mode&1 != 0 {
		x, y = y, x
	}
	shift := b.shift()
	if mode < 6 {
		weight := b.signed(10)
		for i, v := range x {
			y[i] = ((int32(int16(v>>shift))*weight+128)>>8)<<shift - y[i]
		}
		return b.err
	}
	n := 8 << b.get(1)
	if len(x) < n {
		return invalid
	}
	pre, post := b.get(1), b.get(1)
	var taps [16]int32
	for j := 0; j < n; j += 4 {
		width := 14 - b.get(3)
		for i := j; i < j+4; i++ {
			taps[i] = b.signed(width)
		}
	}
	m := n / 2
	for i := range y {
		if i < m || i+m > len(x) {
			if i < m && pre == 1 || i >= m && post == 1 {
				y[i] += x[i]
			}
		} else {
			y[i] = predict(x[i-m:i+m], taps[:n], shift, 10) - y[i]
		}
	}
	return b.err
}
