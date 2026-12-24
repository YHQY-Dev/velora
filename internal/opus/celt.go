package opus

import (
	"github.com/YHQY-Dev/velora/v2/internal/mdct"
	"math"
)

type comb struct {
	period, tap int
	gain        float64
}
type transform struct {
	energy        [2][21]float64
	history       [2][2][21]float64
	overlap       [2][120]float64
	memory        [2]float64
	past          [2][1024]float64
	prev, current comb
	plans         [4]*mdct.Plan
	seed          uint32
}
type band struct{ width, tf, cap, boost, trim, threshold, bits, fine, priority int }
type layout struct {
	r                                            *Range
	ch, lm, start, end, coded, intensity, spread int
	short, anti, dual                            bool
	active                                       [2][21]int
	balance                                      int
	bands                                        [21]band
	filter                                       comb
	remaining                                    int
	seed                                         uint32
}

func (r *Range) laplace(zero, decay int) int {
	pos, unit := r.rank(32768)
	v := int(pos)
	if v < zero {
		r.update(0, uint32(zero), 32768, unit)
		return 0
	}
	lo := zero
	freq := ((32768 - 32 - zero) * (16384 - decay) >> 15) + 1
	for k := 1; ; k++ {
		if freq == 1 {
			k += (v - lo) / 2
			lo += (v - lo) &^ 1
		}
		if v < lo+2*freq {
			if v >= lo+freq {
				lo += freq
			} else {
				k = -k
			}
			r.update(uint32(lo), uint32(min(lo+freq, 32768)), 32768, unit)
			return k
		}
		lo += 2 * freq
		freq = ((freq - 1) * decay >> 14) + 1
	}
}
func (l *layout) coarse(s *transform) {
	r := l.r
	budget := len(r.data) * 8
	lm := l.lm
	if l.start == 0 && r.Tell()+16 <= budget && r.Bit(1) {
		oct := r.Uniform(6)
		l.filter.period = 15 + 16*((1<<oct)-1) + int(r.Raw(4+uint(oct)))
		l.filter.gain = float64(r.Raw(3)+1) * 3 / 32
		if r.Tell()+2 <= budget {
			l.filter.tap = r.model(tapsetIcdf, 4)
		}
	}
	l.short = lm > 0 && r.Tell()+3 <= budget && r.Bit(3)
	intra := r.Tell()+3 <= budget && r.Bit(3)
	alpha, beta := predCoef[lm], betaCoef[lm]
	if intra {
		alpha, beta = 0, 4915
	}
	var acc [2]float64
	for i := l.start; i < l.end; i++ {
		for c := 0; c < l.ch; c++ {
			left := budget - r.Tell()
			q := -1
			switch {
			case left >= 15:
				k := 42*(2*lm+flag(intra)) + 2*min(i, 20)
				q = r.laplace(eProbModel[k]<<7, eProbModel[k+1]<<6)
			case left >= 2:
				q = [3]int{0, -1, 1}[r.model(smallEnergyIcdf, 4)]
			case left == 1:
				q = -flag(r.Bit(1))
			}
			s.energy[c][i] = math.Max(-9, s.energy[c][i])*float64(alpha)/32768 + acc[c] + float64(q)
			acc[c] += float64(q*(32768-beta)) / 32768
		}
	}
	logp := 4 - 2*flag(l.short)
	reserve := lm > 0 && r.Tell()+logp+1 <= budget
	v, changed := 0, 0
	for i := l.start; i < l.end; i++ {
		if r.Tell()+logp+flag(reserve) <= budget && r.Bit(uint(logp)) {
			v ^= 1
		}
		changed |= v
		l.bands[i].tf = v
		logp = 5 - flag(l.short)
	}
	p := 8*lm + 4*flag(l.short)
	if reserve && tfSelectTable[p+changed] != tfSelectTable[p+2+changed] && r.Bit(1) {
		p += 2
	}
	for i := l.start; i < l.end; i++ {
		l.bands[i].tf = tfSelectTable[p+l.bands[i].tf]
	}
	l.spread = 2
	if r.Tell()+4 <= budget {
		l.spread = r.model(spreadIcdf, 32)
	}
}
func (l *layout) refine(s *transform, final bool) {
	r := l.r
	for priority := 0; priority <= flag(final); priority++ {
		for i := l.start; i < l.end; i++ {
			b := l.bands[i]
			if final && (b.priority != priority || b.fine >= 8 || r.Tell()+l.ch > 8*len(r.data)) {
				continue
			}
			if !final && b.fine == 0 {
				continue
			}
			for c := 0; c < l.ch; c++ {
				if final {
					s.energy[c][i] += math.Ldexp(float64(r.Raw(1))-.5, -b.fine-1)
				} else {
					s.energy[c][i] += math.Ldexp(float64(r.Raw(uint(b.fine)))+.5, -b.fine) - .5
				}
			}
		}
	}
}
