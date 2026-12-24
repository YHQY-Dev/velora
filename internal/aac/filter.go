// Package aac implements AAC-LC spectral synthesis primitives.
package aac

import (
	"math"

	"github.com/YHQY-Dev/velora/v2/internal/mdct"
)

// Sequence is the two-bit window_sequence from individual_channel_stream.
type Sequence uint8

const (
	OnlyLong Sequence = iota
	LongStart
	EightShort
	LongStop
)

type window struct{ rise [2][]float64 }

func makeWindow(n int, alpha float64) window {
	var w window
	sine, kbd := make([]float64, n), make([]float64, n)
	// Integrate the symmetric Kaiser kernel including both endpoints. I0 is
	// evaluated by its positive power series, terminating at double precision.
	sum := 0.
	for i := 0; i <= n; i++ {
		x := 2*float64(i)/float64(n) - 1
		z := math.Pi * alpha / 2
		z *= z * (1 - x*x)
		term, v := 1., 1.
		for k := 1.; term > v*1e-16; k++ {
			term *= z / (k * k)
			v += term
		}
		sum += v
		if i < n {
			kbd[i] = sum
			sine[i] = math.Sin(math.Pi * (float64(i) + .5) / (2 * float64(n)))
		}
	}
	for i := range kbd {
		kbd[i] = math.Sqrt(kbd[i] / sum)
	}
	w.rise = [2][]float64{sine, kbd}
	return w
}

var long = makeWindow(1024, 4)
var short = makeWindow(128, 6)

// Filter owns the transform scratch space and one channel's overlap history.
type Filter struct {
	*synthesis
	prev    int
	overlap [1024]float64
}

// Both channels render serially. Only prev and overlap survive a call.
type synthesis struct {
	large, small *mdct.Plan
	wave         [2048]float64
}

func (s *synthesis) init() {
	plans := mdct.Pair(128, 1024)
	s.small, s.large = plans[0], plans[1]
}

// Render accepts natural-order, dequantized spectra. For EightShort the
// eight 128-bin spectra must already be deinterleaved from window groups.
func (f *Filter) Render(spectrum *[1024]float64, seq Sequence, shape int, out *[1024]float64) bool {
	if shape < 0 || shape > 1 || seq > LongStop {
		return false
	}
	w := &f.wave
	if seq == EightShort {
		// Eight short windows start at sample 448. Reuse their silent
		// prefix for the inverse, then restore silence before overlap-add.
		block := w[:256]
		for j := 256; j < len(w); j++ {
			w[j] = 0
		}
		left := short.rise[f.prev]
		right := short.rise[shape]
		for k := 0; k < 8; k++ {
			at := 448 + 128*k
			f.small.Inverse(spectrum[k*128:k*128+128], block)
			for j := 0; j < 128; j++ {
				w[at+j] += block[j] * left[j] / 128
				w[at+255-j] += block[255-j] * right[j] / 128
			}
			left = right
		}
		for j := range block {
			block[j] = 0
		}
	} else {
		f.large.Inverse(spectrum[:], w[:])
		a, b := long.rise[f.prev], long.rise[shape]
		if seq == OnlyLong {
			mdct.Overlap(w[:], f.overlap[:], a, b, out[:], 1./1024)
			f.prev = shape
			return true
		}
		if seq == LongStart {
			b = short.rise[shape]
		} else if seq == LongStop {
			a = short.rise[f.prev]
		}
		for i := 0; i < 1024; i++ {
			w[i] *= weight(a, i) / 1024
			w[2047-i] *= weight(b, i) / 1024
		}
	}
	for i, v := range f.overlap {
		out[i] = v + w[i]
	}
	copy(f.overlap[:], w[1024:])
	f.prev = shape
	return true
}
func weight(w []float64, i int) float64 {
	j := i - (1024-len(w))/2
	if j < 0 {
		return 0
	}
	if j >= len(w) {
		return 1
	}
	return w[j]
}
