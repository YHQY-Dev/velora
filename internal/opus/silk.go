package opus

import "math"

type voice struct {
	gain, lag     int
	voiced, ready bool
	lsf           frequencies
	past          [320]float64 // saturated PCM for rewhitening and stereo
	lpc           [16]int64    // normalized Q14 predictor history
	lastGain      int64
}
type speech struct {
	v       [2]voice
	weight  [2]float64
	midOnly bool
	rate    int
	history [2][32]int16
	allpass [2][2][3]int64
	stereo  bool
	side    int64
}

func clip(x float64) float64 { return math.Min(32767, math.Max(-32768, x)) }
func (r *Range) weights() (w [2]float64) {
	n := r.icdf(stereoPredJointIcdf)
	for i, b := range [2]int{n / 5, n % 5} {
		k := 3*b + r.icdf(uniform3Icdf)
		u := r.icdf(uniform5Icdf)
		a := stereoPredQuantQ13
		w[i] = float64(a[k]+((a[k+1]-a[k])*6554>>16)*(2*u+1)) / 8192
	}
	w[0] -= w[1]
	return
}
func (v *voice) gains(r *Range, kind, n int, independent bool) (g [4]float64) {
	for j := 0; j < n; j++ {
		if j == 0 && independent {
			x := 8*r.icdf(gainIcdf[8*(kind/2):]) + r.icdf(uniform8Icdf)
			v.gain = max(v.gain-16, x)
		} else {
			x := r.icdf(deltaGainIcdf)
			v.gain = clamp(max(2*x-16, v.gain+x-4), 0, 63)
		}
		log := (0x1d1c71 * v.gain >> 16) + 2090
		m := log & 127
		g[j] = math.Ldexp(1+float64(m+(-174*m*(128-m)>>16))/128, (log>>7)-16)
	}
	return
}

type pitch struct {
	lag   [4]int
	taps  [4][]int
	scale float64
}

func (v *voice) pitch(r *Range, rate, n int, independent, scale bool) (p pitch) {
	delta := 0
	if v.voiced && !independent {
		delta = r.icdf(pitchDeltaIcdf)
	}
	if delta == 0 {
		low := uniform8Icdf
		if rate == 8 {
			low = uniform4Icdf
		} else if rate == 12 {
			low = uniform6Icdf
		}
		v.lag = 2*rate + r.icdf(pitchLagIcdf)*(rate/2) + r.icdf(low)
	} else {
		v.lag += delta - 9
	}
	model, contour := pitchContourIcdf, cbLagsStage3
	if rate == 8 {
		model, contour = pitchContourNbIcdf, cbLagsStage2
	}
	if n == 2 {
		model, contour = pitchContour10MsIcdf, cbLagsStage310Ms
		if rate == 8 {
			model, contour = pitchContour10MsNbIcdf, cbLagsStage210Ms
		}
	}
	col := r.icdf(model)
	period := r.icdf(ltpPerIndexIcdf)
	pdf := [3][]int{ltpGainIcdf0, ltpGainIcdf1, ltpGainIcdf2}[period]
	coeff := [3][]int{ltpGainVq0, ltpGainVq1, ltpGainVq2}[period]
	for j := 0; j < n; j++ {
		p.lag[j] = clamp(v.lag+contour[j*len(model)+col], 2*rate, 18*rate)
		i := 5 * r.icdf(pdf)
		p.taps[j] = coeff[i : i+5]
	}
	k := 0
	if scale {
		k = r.icdf(ltpscaleIcdf)
	}
	p.scale = float64(ltpscalesTableQ14[k]) / 16384
	return
}
func (v *voice) frame(r *Range, rate, n int, active, independent, scale bool, out []float64) {
	kind := 0
	if active {
		kind = 2 + r.icdf(typeOffsetVadIcdf)
	} else {
		kind = r.icdf(typeOffsetNoVadIcdf)
	}
	voiced := kind >= 4
	g := v.gains(r, kind, n, independent)
	d := 10
	if rate == 16 {
		d = 16
	}
	lsf := r.frequencies(rate == 16, voiced)
	mix := 4
	if n == 4 {
		mix = r.icdf(nlsfInterpolationFactorIcdf)
	}
	if !v.ready {
		mix = 4
	}
	var p pitch
	if voiced {
		p = v.pitch(r, rate, n, independent, scale)
	}
	v.voiced = voiced
	r.excitation(out, kind)
	var signal [336]int64
	var residual [640]int64
	copy(signal[:], v.lpc[:])
	pcm := func(i int) float64 {
		if i < 320 {
			return v.past[i]
		}
		return out[i-320]
	}
	var a [16]float64
	for sub := 0; sub < n; sub++ {
		j := 320 + sub*rate*5
		rewhiten := sub == 0 || sub == 2 && mix < 4
		if rewhiten {
			f := lsf
			if sub == 0 && mix < 4 {
				for i, x := range v.lsf {
					f[i] = x + ((lsf[i] - x) * mix >> 2)
				}
			}
			a = f.predictor(d)
		}
		gain := int64(g[sub] * 65536)
		if v.lastGain != 0 && v.lastGain != gain {
			adj := gainRatio(v.lastGain, gain)
			for i := j - 304 - d; i < j-304; i++ {
				signal[i] = signal[i] * adj >> 16
			}
			// Between rewhitening points, scale the complete pitch history,
			// including residuals from the previous frame. Rounding a fresh
			// LPC analysis here changes the samples fed back into the LTP.
			if voiced && !rewhiten {
				for i := j - p.lag[sub] - 2; i < j; i++ {
					residual[i] = residual[i] * adj >> 16
				}
			}
		}
		v.lastGain = gain
		if voiced && rewhiten {
			inv := inverseGain(gain)
			if sub == 0 {
				inv = (inv * int64(p.scale*16384) >> 16) << 2
			}
			for i := j - p.lag[sub] - 2; i < j; i++ {
				x := pcm(i)
				for k, c := range a[:d] {
					x -= c * pcm(i-1-k)
				}
				residual[i] = int64(math.Floor(clip(x)+.5)) * inv >> 16
			}
		}
		// RFC 6716 §4.2.7.9. Preserve truncation per tap, not per sum:
		// even small rounding errors feed back through both predictors.
		var coeff [16]int64
		for k, c := range a[:d] {
			coeff[k] = int64(c * 4096)
		}
		for i := j; i < j+rate*5; i++ {
			x := int64(out[i-320] * 16384)
			if voiced {
				ltp := int64(2)
				for k, c := range p.taps[sub] {
					ltp += residual[i-p.lag[sub]+2-k] * int64(c) >> 9
				}
				x += ltp << 1
				residual[i] = x << 1
			}
			idx := i - 320 + 16
			pred := int64(d / 2)
			for k, c := range coeff[:d] {
				pred += c * signal[idx-1-k] >> 16
			}
			x += pred << 4
			if x > math.MaxInt32 {
				x = math.MaxInt32
			} else if x < math.MinInt32 {
				x = math.MinInt32
			}
			signal[idx] = x
			out[i-320] = clip(float64((x*gain + (1 << 29)) >> 30))
		}
	}
	v.lsf, v.ready = lsf, true
	copy(v.lpc[:], signal[len(out):])
	copy(v.past[:], v.past[len(out):])
	copy(v.past[320-len(out):], out)
}
func (s *speech) decode(r *Range, rate, ch, samples int, out *[2][2880]float64) {
	if s.rate != rate {
		*s = speech{rate: rate}
	}
	if ch == 2 && !s.stereo {
		s.history[1], s.allpass[1] = s.history[0], s.allpass[0]
		s.side = 0
		s.weight = [2]float64{}
	}
	s.stereo = ch == 2
	frames := max(1, samples/960)
	sub := samples / frames / 240
	size := rate * 5 * sub
	var vad [2][3]bool
	var fec [2]int
	for c := 0; c < ch; c++ {
		for j := 0; j < frames; j++ {
			vad[c][j] = r.Bit(1)
		}
		fec[c] = flag(r.Bit(1))
	}
	for c := 0; c < ch; c++ {
		if fec[c] != 0 && frames > 1 {
			pdf := lbrrFlags2Icdf
			if frames == 3 {
				pdf = lbrrFlags3Icdf
			}
			fec[c] += r.icdf(pdf)
		}
	}
	var tmp [2][320]float64
	var skip [2]voice
	for j := 0; j < frames; j++ {
		for c := 0; c < ch; c++ {
			if fec[c]>>j&1 == 0 {
				continue
			}
			if ch == 2 && c == 0 {
				r.weights()
				if fec[1]>>j&1 == 0 {
					r.icdf(stereoOnlyCodeMidIcdf)
				}
			}
			ind := j == 0 || fec[c]>>(j-1)&1 == 0
			skip[c].frame(r, rate, sub, true, ind, ind, tmp[c][:size])
		}
	}
	for j := 0; j < frames; j++ {
		var w [2]float64
		only := ch == 1
		if ch == 2 {
			w = r.weights()
			only = !vad[1][j] && r.icdf(stereoOnlyCodeMidIcdf) != 0
		}
		m0, m1 := int64(s.v[0].past[318]), int64(s.v[0].past[319])
		s.v[0].frame(r, rate, sub, vad[0][j], j == 0, j == 0, tmp[0][:size])
		if !only {
			if s.midOnly {
				s.v[1] = voice{}
			}
			s.v[1].frame(r, rate, sub, vad[1][j], j == 0 || s.midOnly, j == 0, tmp[1][:size])
		} else {
			tmp[1] = [320]float64{}
		}
		// Interpolate the Q13 predictors over 8 ms. Side history is
		// independent of the side decoder, which can be suspended.
		a, b := int64(s.weight[0]*8192), int64(s.weight[1]*8192)
		span := rate * 8
		den := int64(65536 / span)
		da := ((int64(w[0]*8192)-a)*den + 32768) >> 16
		db := ((int64(w[1]*8192)-b)*den + 32768) >> 16
		for i, x := range tmp[0][:size] {
			if i < span {
				a += da
				b += db
			} else {
				a, b = int64(w[0]*8192), int64(w[1]*8192)
			}
			side := int64(0)
			if ch == 2 {
				side = s.side + (((m0+2*m1+int64(x))*a>>7)+(m1*b>>5)+128)>>8
			}
			m0, m1, s.side = m1, int64(x), int64(tmp[1][i])
			tmp[0][i], tmp[1][i] = clip(float64(m0+side)), clip(float64(m0-side))
		}
		s.midOnly, s.weight = only, w
		for c := 0; c < ch; c++ {
			s.upsample(c, tmp[c][:size], out[c][j*samples/frames:(j+1)*samples/frames])
		}
	}
}
