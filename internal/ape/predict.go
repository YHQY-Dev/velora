package ape

func sign(v int32) int32 {
	// Negative inputs already contribute -1, including MinInt32.
	return v>>31 | int32(uint32(-v)>>31)
}

type adaptive struct {
	coeff, hist, change []int16
	index               int
	shift               uint
	avg                 int64
}

func (f *adaptive) init(n int, shift uint) {
	f.shift = shift
	f.coeff = make([]int16, n)
	f.hist = make([]int16, n*2)
	f.change = make([]int16, n*2)
}
func (f *adaptive) filter(err int32) int32 {
	var dot int32
	d := int16(sign(err))
	i, n := f.index, len(f.coeff)
	hist, change := f.hist[i:i+n], f.change[i:i+n]
	// Each filter order is a multiple of four.
	for j := 0; j < n; j += 4 {
		w, h, c := f.coeff[j:j+4], hist[j:j+4], change[j:j+4]
		dot += int32(w[0])*int32(h[0]) + int32(w[1])*int32(h[1]) +
			int32(w[2])*int32(h[2]) + int32(w[3])*int32(h[3])
		w[0] += d * c[0]
		w[1] += d * c[1]
		w[2] += d * c[2]
		w[3] += d * c[3]
	}
	y := err + ((dot + (1 << (f.shift - 1))) >> f.shift)
	mag := int64(y)
	if mag < 0 {
		mag = -mag
	}
	step := 4
	if mag > 3*f.avg {
		step = 32
	} else if mag > f.avg*4/3 {
		step = 16
	} else {
		step = 8
	}
	f.avg += (mag - f.avg) / 16
	v := y
	if v > 32767 {
		v = 32767
	} else if v < -32768 {
		v = -32768
	}
	for _, age := range [...]int{1, 2, 8} {
		// All filter orders are at least 16, so one wrap suffices.
		j := i - age
		if j < 0 {
			j += n
		}
		f.change[j] >>= 1
		f.change[j+n] = f.change[j]
	}
	f.hist[i] = int16(v)
	f.hist[i+n] = int16(v)
	f.change[i] = int16(sign(y)) * int16(step)
	f.change[i+n] = f.change[i]
	f.index = i + 1
	if f.index == n {
		f.index = 0
	}
	return y
}

type predictor struct {
	a                [4]int32
	b                [5]int32
	u                [4]int32
	v                [5]int32
	last, cross, pcm int32
	layers           []adaptive
}

func (p *predictor) init(level int) {
	p.a = [4]int32{360, 317, -109, 98}
	var config [][2]int
	switch level {
	case 2000:
		config = [][2]int{{16, 11}}
	case 3000:
		config = [][2]int{{64, 11}}
	case 4000:
		config = [][2]int{{32, 10}, {256, 13}}
	case 5000:
		config = [][2]int{{16, 11}, {256, 13}, {1280, 15}}
	}
	p.layers = make([]adaptive, len(config))
	for i, c := range config {
		p.layers[i].init(c[0], uint(c[1]))
	}
}
func delta(v []int32, x int32) { copy(v[2:], v[1:]); v[1] = x - v[0]; v[0] = x }
func estimate(w, x []int32, d int32) int32 {
	sum := int32(0)
	for i, a := range w {
		sum += a * x[i]
		w[i] += d * sign(x[i])
	}
	return sum
}
func (p *predictor) run(x, other int32) int32 {
	for j := range p.layers {
		x = p.layers[j].filter(x)
	}
	delta(p.u[:], p.last)
	delta(p.v[:], other-((31*p.cross)>>5))
	p.cross = other
	d := sign(x)
	a, b := estimate(p.a[:], p.u[:], d), estimate(p.b[:], p.v[:], d)
	p.last = x + ((a + (b >> 1)) >> 10)
	p.pcm = p.last + ((31 * p.pcm) >> 5)
	return p.pcm
}
