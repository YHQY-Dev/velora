package wv

import "encoding/binary"

var le = binary.LittleEndian

type filter struct {
	lag, step int
	weight    [2]int32
	hist      [2][8]int32
}

func (f *filter) apply(ch int, src, x int32) int32 {
	w := f.weight[ch]
	y := x + int32((int64(src)*int64(w)+512)>>10)
	if src != 0 && x != 0 {
		step := int32(f.step)
		if src^x < 0 {
			step = -step
		}
		w += step
		if f.lag < 0 {
			if w > 1024 {
				w = 1024
			}
			if w < -1024 {
				w = -1024
			}
		}
		f.weight[ch] = w
	}
	return y
}
func (f *filter) run(x *[2]int32, i, channels int) {
	if f.lag < 0 {
		a, b := 0, 1
		if f.lag == -2 {
			a, b = b, a
		}
		x[a] = f.apply(a, f.hist[a][0], x[a])
		ref := x[a]
		if f.lag == -3 {
			ref = f.hist[b][0]
		}
		x[b] = f.apply(b, ref, x[b])
		f.hist[a][0], f.hist[b][0] = x[b], x[a]
		return
	}
	for c := 0; c < channels; c++ {
		h := &f.hist[c]
		var src int32
		if f.lag >= 17 {
			src = 2*h[0] - h[1]
			if f.lag == 18 {
				src = (3*h[0] - h[1]) >> 1
			}
			h[1] = h[0]
			x[c] = f.apply(c, src, x[c])
			h[0] = x[c]
		} else {
			x[c] = f.apply(c, h[(i-f.lag)&7], x[c])
			h[i&7] = x[c]
		}
	}
}
func (s *block) setup(terms, weights, seeds, stats []byte) error {
	ch := s.channels
	if len(terms) > 16 || len(weights) > ch*len(terms) || len(weights)%ch != 0 || len(stats) != 6*ch {
		return invalid
	}
	s.count = len(terms)
	for j, v := range terms {
		f := &s.filters[len(terms)-1-j]
		f.lag = int(v&31) - 5
		f.step = int(v >> 5)
		if f.lag == 0 || f.lag < -3 || f.lag < 0 && ch == 1 || f.lag > 8 && f.lag != 17 && f.lag != 18 {
			return invalid
		}
		if len(weights) > 0 {
			for c := 0; c < ch; c++ {
				w := int32(int8(weights[c])) * 8
				if w > 0 {
					w += (w + 64) >> 7
				}
				f.weight[c] = w
			}
			weights = weights[ch:]
		}
		if len(seeds) == 0 {
			continue
		}
		n := f.lag
		if n >= 17 {
			n = 2
		} else if n < 0 {
			n = 1
		}
		if len(seeds) < 2*ch*n {
			return invalid
		}
		for k := 0; k < n*ch; k++ {
			a, b := k%ch, k/ch
			if f.lag >= 17 {
				a, b = k/n, k%n
			}
			if f.lag >= 1 && f.lag <= 8 {
				b = (b - f.lag) & 7
			}
			f.hist[a][b] = expand(le.Uint16(seeds))
			seeds = seeds[2:]
		}
	}
	if len(seeds) != 0 {
		return invalid
	}
	for i := 0; i < ch*3; i++ {
		s.levels[i/3][i%3] = uint32(expand(le.Uint16(stats[2*i:])))
	}
	return nil
}
