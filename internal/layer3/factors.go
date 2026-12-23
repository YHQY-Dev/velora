package layer3

import "math"

// ISO/IEC 13818-3, Table B.2, and the 8 kHz extension.
var lowBands = [4]bands{
	{[23]int{0, 6, 12, 18, 24, 30, 36, 44, 54, 66, 80, 96, 116, 140, 168, 200, 238, 284, 336, 396, 464, 522, 576}, [14]int{0, 4, 8, 12, 18, 24, 32, 42, 56, 74, 100, 132, 174, 192}},
	{[23]int{0, 6, 12, 18, 24, 30, 36, 44, 54, 66, 80, 96, 114, 136, 162, 194, 232, 278, 332, 394, 464, 540, 576}, [14]int{0, 4, 8, 12, 18, 26, 36, 48, 62, 80, 104, 136, 180, 192}},
	{[23]int{0, 6, 12, 18, 24, 30, 36, 44, 54, 66, 80, 96, 116, 140, 168, 200, 238, 284, 336, 396, 464, 522, 576}, [14]int{0, 4, 8, 12, 18, 26, 36, 48, 62, 80, 104, 134, 174, 192}},
	{[23]int{0, 12, 24, 36, 48, 60, 72, 88, 108, 132, 160, 192, 232, 280, 336, 400, 476, 566, 568, 570, 572, 574, 576}, [14]int{0, 8, 16, 24, 36, 52, 72, 96, 124, 160, 162, 164, 166, 192}},
}
var partitions = [6][3][4]int{
	{{6, 5, 5, 5}, {9, 9, 9, 9}, {6, 9, 9, 9}}, {{6, 5, 7, 3}, {9, 9, 12, 6}, {6, 9, 12, 6}}, {{11, 10}, {18, 18}, {15, 18}},
	{{7, 7, 7}, {12, 12, 12}, {6, 15, 12}}, {{6, 6, 6, 3}, {12, 9, 9, 6}, {6, 12, 9, 6}}, {{8, 8, 5}, {15, 12, 9}, {6, 18, 9}},
}

func lengths(v int, intensity bool) (int, [4]int) {
	if intensity {
		v >>= 1
		switch {
		case v < 180:
			return 3, [4]int{v / 36, v / 6 % 6, v % 6}
		case v < 244:
			v -= 180
			return 4, [4]int{v / 16, v / 4 % 4, v % 4}
		default:
			v -= 244
			return 5, [4]int{v / 3, v % 3}
		}
	}
	switch {
	case v < 400:
		return 0, [4]int{v / 80, v / 16 % 5, v / 4 % 4, v % 4}
	case v < 500:
		v -= 400
		return 1, [4]int{v / 20, v / 4 % 5, v % 4}
	default:
		v -= 500
		return 2, [4]int{v / 3, v % 3}
	}
}
func (p part) shape(lsf bool) (int, int) {
	if p.block != 2 {
		return 22, 13
	}
	if !p.mixed {
		return 0, 0
	}
	if lsf {
		return 6, 3
	}
	return 8, 3
}

type factors struct {
	long, limit [22]int
	short, max  [13][3]int
}

func (f *factors) read(b *cursor, p *part, reuse int, lsf, intensity bool) {
	long, start := p.shape(lsf)
	if !lsf {
		w := widths[p.compress]
		group := 0
		for i := 0; i < long && i < 21; i++ {
			if i == 6 || i == 11 || i == 16 {
				group++
			}
			if p.block == 2 || reuse&(8>>group) == 0 {
				f.long[i] = b.take(w[group/2])
			}
			f.limit[i] = 7
		}
		for i := start; i < 12; i++ {
			for j := range f.short[i] {
				f.short[i][j] = b.take(w[i/6])
				f.max[i][j] = 7
			}
		}
		return
	}
	kind, w := lengths(p.compress, intensity)
	if kind == 2 {
		p.pre = 1
	}
	shape := 0
	if start == 0 {
		shape = 1
	} else if start == 3 {
		shape = 2
	}
	i := 0
	for g, count := range partitions[kind][shape] {
		for n := 0; n < count; n++ {
			v, m := b.take(w[g]), 1<<w[g]-1
			if i < long {
				f.long[i], f.limit[i] = v, m
			} else {
				k := i - long
				f.short[start+k/3][k%3], f.max[start+k/3][k%3] = v, m
			}
			i++
		}
	}
}

// Walk from high to low frequencies: each short window has its own
// intensity boundary. Below the boundary, only optional M/S applies.
func stereo(x *[2][576]float64, p part, l *bands, f *factors, mode int, lsf bool) {
	band := func(lo, hi, stride, pos, limit int, active bool) bool {
		if active {
			for j := lo; j < hi; j += stride {
				if x[1][j] != 0 {
					active = false
					break
				}
			}
		}
		if active && pos < limit {
			a, b := 1., 1.
			if lsf {
				v := math.Exp2(-float64((pos+1)/2*(1+p.compress%2)) / 4)
				if pos%2 != 0 {
					a = v
				} else {
					b = v
				}
			} else {
				if pos == 6 {
					b = 0
				} else {
					t := math.Tan(float64(pos) * math.Pi / 12)
					a, b = t/(1+t), 1/(1+t)
				}
			}
			for j := lo; j < hi; j += stride {
				x[0][j], x[1][j] = x[0][j]*a, x[0][j]*b
			}
		} else if mode&2 != 0 {
			for j := lo; j < hi; j += stride {
				m, s := x[0][j], x[1][j]
				x[0][j], x[1][j] = (m+s)/math.Sqrt2, (m-s)/math.Sqrt2
			}
		}
		return active
	}
	if mode&1 == 0 {
		if mode == 2 && !midSide(x) {
			band(0, 576, 1, 0, 0, false)
		}
		return
	}
	long, start := p.shape(lsf)
	all := true
	for c := 0; c < 3; c++ {
		active := true
		for i := 12; i >= start; i-- {
			k := i
			if i == 12 {
				k--
			}
			active = band(3*l.short[i]+c, 3*l.short[i+1], 3, f.short[k][c], f.max[k][c], active)
		}
		all = all && active
	}
	for i := long - 1; i >= 0; i-- {
		k := i
		if i == 21 {
			k--
		}
		all = band(l.long[i], l.long[i+1], 1, f.long[k], f.limit[k], all)
	}
}
