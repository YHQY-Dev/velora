package opus

// All-pass poles (Q16 magnitudes) and fractional-delay half filters
// (Q15) from RFC 6716 Appendix A, resampler_rom; see COPYING.
var poles = [2][3]int64{{1746, 14986, 39083}, {6854, 25769, 55542}}
var phases = [12][4]int64{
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
	var buf [672]int16
	copy(buf[:], s.history[c][:])
	state := &s.allpass[c]
	for i, v := range x {
		for branch, coeff := range poles {
			u := int64(v) << 10
			for j, a := range coeff {
				z := &state[branch][j]
				delta := (u - *z) * a >> 16
				u, *z = *z+delta, u+delta
			}
			buf[32+2*i+branch] = int16(clip(float64((u + 512) >> 10)))
		}
	}
	copy(s.history[c][:], buf[len(x)*2:])
	for i := range y {
		t := i * (24 / factor)
		j := 24 - 2*delay + t/12
		p := t % 12
		var v int64
		for k, a := range phases[p] {
			v += a*int64(buf[j+k]) + phases[11-p][k]*int64(buf[j+7-k])
		}
		y[i] = clip(float64((v + 16384) >> 15))
	}
}
