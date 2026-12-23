package opus

// SILK shell coding is a depth-first partition of an integer pulse count
// among sixteen samples. The count model depends on the partition size.
func (r *Range) shell(dst []int, sum, level int) {
	if sum == 0 {
		return
	}
	if level < 0 {
		dst[0] = sum
		return
	}
	table := [4][]int{shellCodeTable0, shellCodeTable1, shellCodeTable2, shellCodeTable3}[level]
	left := r.icdf(table[shellCodeTableOffsets[sum]:])
	half := len(dst) / 2
	r.shell(dst[:half], left, level-1)
	r.shell(dst[half:], sum-left, level-1)
}
func (r *Range) excitation(out []float64, kind int) {
	seed := uint32(r.icdf(uniform4Icdf))
	level := r.icdf(rateLevelsIcdf[9*(kind>>2):])
	blocks := (len(out) + 15) / 16
	var sums, extra [20]int
	var pulse [320]int
	for i := 0; i < blocks; i++ {
		v := r.icdf(pulsesPerBlockIcdf[18*level:])
		for v == 17 {
			extra[i]++
			v = r.icdf(pulsesPerBlockIcdf[162+flag(extra[i] == 10):])
		}
		sums[i] = v
	}
	for i := 0; i < blocks; i++ {
		r.shell(pulse[16*i:16*i+16], sums[i], 3)
	}
	for i := 0; i < blocks*16; i++ {
		for j := 0; j < extra[i/16]; j++ {
			pulse[i] = 2*pulse[i] + r.icdf(lsbIcdf)
		}
	}
	offset := [6]int{25, 60, 25, 60, 8, 25}[kind]
	for i, v := range pulse[:16*blocks] {
		if v != 0 {
			p := signIcdf[7*kind+min(sums[i/16], 6)]
			if r.icdf([]int{p, 0}) == 0 {
				v = -v
			}
		}
		x := v*256 - 20*sign(v) + offset
		seed = 196314165*seed + 907633515
		if seed>>31 != 0 {
			x = -x
		}
		seed += uint32(v)
		if i < len(out) {
			out[i] = float64(x) / 256
		}
	}
}
