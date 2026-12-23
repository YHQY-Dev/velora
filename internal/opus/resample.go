package opus

// All-pass poles (Q16 magnitudes) and fractional-delay half filters
// (Q15) from RFC 6716 Appendix A, resampler_rom; see COPYING.
var poles = [2][3]float64{{1746, 14986, 39083}, {6854, 25769, 55542}}
var phases = [12][4]float64{
	{189, -600, 617, 30567}, {117, -159, -1070, 29704}, {52, 221, -2392, 28276},
	{-4, 529, -3350, 26341}, {-48, 758, -3956, 23973}, {-80, 905, -4235, 21254},
	{-99, 972, -4222, 18278}, {-107, 967, -3957, 15143}, {-103, 896, -3487, 11950},
	{-91, 773, -2865, 8798}, {-71, 611, -2143, 5784}, {-46, 425, -1375, 2996},
}

// The two branches of the half-band interpolator each cascade three
// sections H(z)=(a+z^-1)/(1+a*z^-1). A second polyphase interpolation
// maps this doubled rate to the 48 kHz clock, preserving history across
// packet boundaries. All supported ratios are integral in twelfths.
func (s *speech) upsample(c int, x, y []float64) {
	factor := 48 / s.rate
	delay := [7]int{3: 7, 4: 4, 6: 0}[factor]
	var buf [672]float64
	copy(buf[:], s.history[c][:])
	state := &s.allpass[c]
	for i, v := range x {
		for branch, coeff := range poles {
			u := v
			for j, a := range coeff {
				a /= 65536
				z := &state[branch][j]
				w := *z + a*u
				*z = u - a*w
				u = w
			}
			buf[32+2*i+branch] = u
		}
	}
	copy(s.history[c][:], buf[len(x)*2:])
	for i := range y {
		t := i * (24 / factor)
		j := 24 - 2*delay + t/12
		p := t % 12
		v := 0.
		for k, a := range phases[p] {
			v += a*buf[j+k] + phases[11-p][k]*buf[j+7-k]
		}
		y[i] = v / 32768
	}
}
