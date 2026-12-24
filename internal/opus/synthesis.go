package opus

import (
	"github.com/YHQY-Dev/velora/v2/internal/mdct"
	"math"
)

var window = func() (w [120]float64) {
	for j := range w {
		v := math.Sin(math.Pi * (float64(j) + .5) / 240)
		w[j] = math.Sin(math.Pi * .5 * v * v)
	}
	return
}()

var pitchTaps = [3][3]float64{{.306640625, .217041015625, .129638671875}, {.4638671875, .26806640625, 0}, {.7998046875, .10009765625, 0}}

func (f comb) apply(x []float64, i int) float64 {
	if f.gain == 0 {
		return 0
	}
	k := i - f.period
	t := &pitchTaps[f.tap]
	return f.gain * (t[0]*x[k] + t[1]*(x[k-1]+x[k+1]) + t[2]*(x[k-2]+x[k+2]))
}
func (s *transform) synthesize(l *layout, c int, x, y []float64) {
	lm := l.lm
	if l.short {
		lm = 0
	}
	n := 120 << lm
	blocks := len(x) / n
	if s.plans[lm] == nil {
		s.plans = mdct.CELTPlans()
	}
	var in [120]float64
	var work [1920]float64
	var data [1984]float64
	plain := s.current.gain == 0 && s.prev.gain == 0 && l.filter.gain == 0
	// With no pitch taps, synthesize straight into the surviving history.
	// A recursive filter instead needs the entire old delay line.
	dstFrame := data[1024 : 1024+len(x)]
	past := s.past[c][:]
	if plain {
		copy(past, past[len(x):])
		dstFrame = past[len(past)-len(x):]
	} else {
		copy(data[:1024], past)
	}
	for j := 0; j < blocks; j++ {
		bins := x
		if blocks > 1 {
			for i := range in {
				in[i] = x[i*blocks+j]
			}
			bins = in[:]
		}
		s.plans[lm].Inverse(bins, work[:n*2])
		z := work[(n-120)/2:]
		dst := dstFrame[j*n : (j+1)*n]
		mdct.OverlapTail(z, z[n:], s.overlap[c][:], window[:], window[:], dst[:120], 1)
		copy(dst[120:], z[120:n])
	}
	memory := s.memory[c]
	// A disabled pitch filter needs neither delay-line lookups nor
	// crossfade evaluation.
	if plain && y == nil {
		for _, v := range dstFrame {
			memory = v + .850006103515625*memory
		}
	} else if plain {
		for j, v := range dstFrame[:len(y)] {
			memory = v + .850006103515625*memory
			y[j] += memory
		}
	} else {
		// Pitch filtering is recursive, even for discarded output.
		var scratch [960]float64
		if y == nil {
			y = scratch[:len(x)]
		}
		// The two 120-sample crossfades precede a constant filter.
		end := len(y)
		if end > 240 {
			end = 240
		}
		for j := range y[:end] {
			i := 1024 + j
			a, b := s.current, l.filter
			if j < 120 {
				a, b = s.prev, s.current
			}
			v := b.apply(data[:], i)
			w := window[j%120]
			v = w*w*v + (1-w*w)*a.apply(data[:], i)
			data[i] += v
			memory = data[i] + .850006103515625*memory
			y[j] += memory
		}
		// The constant portion uses one tap set and a fixed delay. Read
		// filtered history in place: later samples depend on earlier ones.
		f := l.filter
		if f.gain == 0 {
			for j := end; j < len(y); j++ {
				memory = data[1024+j] + .850006103515625*memory
				y[j] += memory
			}
		} else {
			t := pitchTaps[f.tap]
			history := data[1024+end-f.period-2 : 1024+len(y)-f.period+2]
			for j := end; j < len(y); j++ {
				x := history[j-end:][:5]
				i := 1024 + j
				data[i] += f.gain * (t[0]*x[2] + t[1]*(x[1]+x[3]) + t[2]*(x[0]+x[4]))
				memory = data[i] + .850006103515625*memory
				y[j] += memory
			}
		}
	}
	s.memory[c] = memory
	if !plain {
		copy(past, data[len(x):])
	}
}

// RFC 6716 §4.3.5: inject low-level noise only into empty short
// transforms, then restore the unit energy of the whole band.
func (s *transform) repair(l *layout, x *[2][960]float64) {
	blocks := 1 << l.lm
	for i := l.start; i < l.end; i++ {
		b := l.bands[i]
		depth := float64((1+b.bits)/b.width) / 8
		for c := 0; c < l.ch; c++ {
			z := x[c][eband5ms[i]*blocks : eband5ms[i+1]*blocks]
			p, q := s.history[0][c][i], s.history[1][c][i]
			if l.ch == 1 {
				p = math.Max(p, s.history[0][1][i])
				q = math.Max(q, s.history[1][1][i])
			}
			level := 2 * math.Exp2(math.Min(p, q)-s.energy[c][i])
			if l.lm == 3 {
				level *= math.Sqrt2
			}
			g := math.Min(.5*math.Exp2(-depth), level) / math.Sqrt(float64(len(z)))
			changed := false
			for j := 0; j < blocks; j++ {
				if l.active[c][i]&(1<<j) == 0 {
					changed = true
					for k := j; k < len(z); k += blocks {
						l.seed = 1664525*l.seed + 1013904223
						z[k] = g * float64(2*int(l.seed>>15&1)-1)
					}
				}
			}
			if changed {
				normalize(z, 1)
			}
		}
	}
}
func (s *transform) decode(r *Range, config, ch, n, render int, out *[2][2880]float64) {
	l := layout{ch: ch, r: r, seed: s.seed}
	if config >= 16 {
		l.lm = config & 3
		l.end = [4]int{13, 17, 19, 21}[(config-16)/4]
	} else {
		l.lm = 2 + (config & 1)
		l.start = 17
		l.end = 19 + 2*((config>>1)&1)
	}
	silence := r.Tell() >= len(r.data)*8 || r.Tell() == 1 && r.Bit(15)
	var x [2][960]float64
	if ch == 1 {
		for i, v := range s.energy[1] {
			s.energy[0][i] = math.Max(s.energy[0][i], v)
		}
	}
	if !silence {
		l.coarse(s)
		l.allocate()
		l.refine(s, false)
		l.shapes(&x)
		repair := l.anti && r.Raw(1) != 0
		l.refine(s, true)
		if repair {
			s.repair(&l, &x)
		}
	}
	for c := 0; c < ch; c++ {
		for i := 0; i < 21; i++ {
			if silence || i < l.start || i >= l.end {
				s.energy[c][i] = -28
				continue
			}
			g := math.Exp2(math.Min(32, s.energy[c][i]+emeans[i]))
			for k := eband5ms[i] << l.lm; k < eband5ms[i+1]<<l.lm; k++ {
				x[c][k] *= g
			}
		}
		var dst []float64
		if out != nil {
			dst = out[c][:n]
		}
		s.synthesize(&l, c, x[c][:n], dst)
	}
	if ch == 1 {
		// A mono spectrum can follow a stereo packet. Synthesize it with
		// each output's own overlap, pitch and de-emphasis histories.
		if render == 2 {
			var dst []float64
			if out != nil {
				dst = out[1][:n]
			}
			s.synthesize(&l, 1, x[0][:n], dst)
		}
		s.energy[1] = s.energy[0]
	}
	if !l.short {
		s.history[1], s.history[0] = s.history[0], s.energy
	} else {
		for c := range s.energy {
			for i, e := range s.energy[c] {
				s.history[0][c][i] = math.Min(e, s.history[0][c][i])
			}
		}
	}
	// Uncoded bands reset the coarse predictor to zero. The two log
	// histories used for anti-collapse instead start at the noise floor.
	for c := range s.energy {
		for i := range s.energy[c] {
			if i < l.start || i >= l.end {
				s.energy[c][i] = 0
				s.history[0][c][i], s.history[1][c][i] = -28, -28
			}
		}
	}
	s.prev, s.current = s.current, l.filter
	if l.lm != 0 {
		s.prev = s.current
	}
	s.seed = r.span
}
