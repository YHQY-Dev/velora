// SPDX-License-Identifier: MPL-2.0
// Adapted from tak-rs 0.1.0; see NOTICE.
package tak

func (b *bits) unary(limit int) int {
	n := 0
	for n < limit && b.get(1) == 0 {
		n++
	}
	return n
}
func (b *bits) residual(v []int32, rate int) error {
	length := ((rate + 2047) / 2048) * 4
	switch {
	case rate < 11025:
		length *= 8
	case rate < 22050:
		length *= 4
	case rate < 44100:
		length *= 2
	}
	count := 1
	if b.get(1) != 0 {
		count = (len(v) + length/2) / length
		if count < 2 || count > 128 {
			return invalid
		}
	}
	var modes [128]int
	modes[0] = b.get(6)
	for i := 1; i < count; i++ {
		d := b.unary(6)
		switch d {
		case 1:
			d = -1
		case 2:
			d = 1
		case 6:
			modes[i] = b.get(6)
			continue
		case 3, 4, 5:
			d--
			if b.get(1) != 0 {
				d = -d
			}
		}
		modes[i] = modes[i-1] + d
	}
	for i, mode := range modes[:count] {
		if mode < 0 || mode > 50 {
			return invalid
		}
		n := length
		if i == count-1 {
			n = len(v)
		}
		p := v[:n]
		v = v[n:]
		if mode == 0 {
			for j := range p {
				p[j] = 0
			}
			continue
		}
		var width, short, group int
		if mode < 5 {
			width = [5]int{0, 1, 2, 3, 3}[mode]
			short = [5]int{0, 1, 3, 5, 3}[mode]
			group = [5]int{0, 1, 1, 2, 3}[mode]
		} else {
			k := (mode - 5) / 2
			width = k + 4
			short, group = 11<<k, 4<<k
			if mode%2 == 0 {
				short, group = 6<<k, 6<<k
			}
		}
		base := 1 << width
		for j := range p {
			x := int64(b.get(width))
			if x >= int64(short) && b.get(1) != 0 {
				if x >= int64(base-group) {
					q := b.unary(9)
					if q == 9 {
						w := b.get(3)
						if w == 7 {
							w += b.get(5)
						}
						if w > 29 {
							return invalid
						}
						if w > 0 {
							q += 1 + b.get(w)
						}
					}
					x += int64(q) * int64(group)
				}
				x += int64(base - short)
				if x > 0xffffffff {
					return invalid
				}
			}
			p[j] = int32(x>>1) ^ -int32(x&1)
		}
	}
	return b.err
}
