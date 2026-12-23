package opus

import (
	"math/bits"
	"sort"
)

type frequencies [16]int

func (r *Range) frequencies(wide, voiced bool) (f frequencies) {
	d, step, base, first, sel, second, pred, gap := 10, 11796, nlsfCb1NbMbQ8, nlsfCb1IcdfNbMb, nlsfCb2SelectNbMb, nlsfCb2IcdfNbMb, nlsfPredNbMbQ8, nlsfDeltaMinNbMbQ15
	if wide {
		d, step, base, first, sel, second, pred, gap = 16, 9830, nlsfCb1WbQ8, nlsfCb1IcdfWb, nlsfCb2SelectWb, nlsfCb2IcdfWb, nlsfPredWbQ8, nlsfDeltaMinWbQ15
	}
	row := r.icdf(first[32*flag(voiced):])
	base = base[row*d:]
	var delta, weight [16]int
	for i := 0; i < d; i++ {
		tag := sel[(row*d+i)/2] >> (4 * (i % 2)) & 15
		v := r.icdf(second[9*(tag>>1):]) - 4
		if v == 4 || v == -4 {
			v += sign(v) * r.icdf(nlsfExtIcdf)
		}
		delta[i] = ((v*1024 - 102*sign(v)) * step) >> 16
		if i < d-1 {
			weight[i] = pred[i+(d-1)*(tag&1)]
		}
	}
	// Weighted residuals are predicted backwards in frequency (RFC 6716 4.2.7.5).
	next, res := 256, 0
	for i := d - 1; i >= 0; i-- {
		v := base[i]
		prev := 0
		if i != 0 {
			prev = base[i-1]
		}
		w := (1024/(v-prev) + 1024/(next-v)) << 16
		n := bits.Len(uint(w))
		m := w >> (n - 8) & 127
		y := 46214
		if n&1 != 0 {
			y = 32768
		}
		y >>= (32 - n) / 2
		y += 213 * m * y >> 16
		res = delta[i] + (weight[i] * res >> 8)
		f[i] = clamp(v*128+res*16384/y, 0, 32767)
		next = v
	}
	stabilize(f[:d], gap)
	return
}
func stabilize(f, gap []int) {
	d := len(f)
	for pass := 0; pass < 20; pass++ {
		worst, k, prev := 0, 0, 0
		for j, g := range gap {
			v := 32768
			if j < d {
				v = f[j]
			}
			if x := v - prev - g; x < worst {
				worst, k = x, j
			}
			prev = v
		}
		switch {
		case worst >= 0:
			return
		case k == 0:
			f[0] = gap[0]
		case k == d:
			f[d-1] = 32768 - gap[d]
		default:
			half := gap[k] / 2
			lo, hi := half, 32768-gap[k]+half
			for _, g := range gap[:k] {
				lo += g
			}
			for _, g := range gap[k+1:] {
				hi -= g
			}
			f[k-1] = clamp((f[k-1]+f[k]+1)/2, lo, hi) - half
			f[k] = f[k-1] + gap[k]
		}
	}
	sort.Ints(f)
	prev := 0
	for i, v := range f {
		prev = max(v, prev+gap[i])
		f[i] = prev
	}
	prev = 32768
	for i := d - 1; i >= 0; i-- {
		prev = min(f[i], prev-gap[i+1])
		f[i] = prev
	}
}

// Form the even and odd symmetric polynomial products in Q16. The two
// halves combine with factors (1+z^-1) and (1-z^-1), respectively.
func (f frequencies) predictor(d int) (a [16]float64) {
	order := ordering10
	if d == 16 {
		order = ordering16
	}
	var roots [16]int64
	for j, k := range order {
		v := f[j]
		i := v >> 8
		t := lsfcostabFixQ12
		roots[k] = int64((256*t[i] + (t[i+1]-t[i])*(v&255) + 8) >> 4)
	}
	var p [2][17]int64
	p[0][0], p[1][0] = 65536, 65536
	for k, x := range roots[:d] {
		v := &p[k&1]
		for j := 2 * (k/2 + 1); j >= 1; j-- {
			v[j] -= (x*v[j-1] + 32768) >> 16
			if j >= 2 {
				v[j] += v[j-2]
			}
		}
	}
	var coeff [16]int64
	for i := range coeff[:d] {
		coeff[i] = p[1][i] - p[1][i+1] - p[0][i] - p[0][i+1]
	}
	// RFC 6716 §4.2.7.5: reduce the bandwidth until the Q12
	// coefficients fit and the all-pole filter has bounded gain.
	expand := func(scale int64) {
		w := scale
		for i, v := range coeff[:d] {
			coeff[i] = v * w >> 16
			w = (scale*w + 32768) >> 16
		}
	}
	for pass := 0; pass < 10; pass++ {
		var peak, index int64
		for i, x := range coeff[:d] {
			if x < 0 {
				x = -x
			}
			if x > peak {
				peak, index = x, int64(i+1)
			}
		}
		peak = (peak + 16) >> 5
		if peak <= 32767 {
			break
		}
		if peak > 163838 {
			peak = 163838
		}
		expand(65470 - ((peak-32767)<<14)/(peak*index>>2))
	}
	for pass := 0; pass <= 16; pass++ {
		for i, x := range coeff[:d] {
			a[i] = float64(clamp(int((x+16)>>5), -32768, 32767)) / 4096
		}
		if stable(a, d) {
			return
		}
		expand(65536 - (2 << pass))
	}
	return [16]float64{}
}

// Schur step-down recursion; reject poles on or outside the unit circle.
func stable(a [16]float64, d int) bool {
	// The decision to widen the bandwidth must be made on the rounded
	// coefficients. Use the specified Q24 recurrence (RFC 6716 §4.2.7.5.8).
	var row [16]int64
	var dc int64
	for i, v := range a[:d] {
		row[i] = int64(v * (1 << 24))
		dc += row[i]
	}
	if dc > 1<<24 {
		return false
	}
	gain := int64(1 << 30)
	for k := d - 1; k >= 0; k-- {
		if row[k] < -16773022 || row[k] > 16773022 {
			return false
		}
		rc := -row[k] << 7
		den := 1<<30 - (rc * rc >> 32)
		gain = (gain * den >> 32) << 2
		if gain < 107374 {
			return false
		}
		shift := bits.Len64(uint64(den))
		inv := ((1 << 29) - 1) / (den >> (shift - 15))
		err := 1<<29 - ((den << (31 - shift)) * inv >> 16)
		scale := (inv << 16) + (err * inv >> 13)
		prev := row
		for j := 0; j < k; j++ {
			v := prev[j] - ((prev[k-1-j]*rc + (1 << 30)) >> 31)
			if v > 1<<31-1 || v < -1<<31 {
				return false
			}
			row[j] = (v*scale + 1<<(shift-1)) >> shift
		}
	}
	return true
}
