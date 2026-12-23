package aac

import (
	"math"
	"testing"
)

func TestWindows(t *testing.T) {
	for _, w := range []window{long, short} {
		for _, a := range w.rise {
			for i, v := range a {
				u := a[len(a)-1-i]
				if math.Abs(u*u+v*v-1) > 1e-13 || v <= 0 || i > 0 && v <= a[i-1] {
					t.Fatal(len(a), i, v)
				}
			}
		}
	}
}

// Check an impulse in each window against the cosine definition without
// relying on FFT, including short-to-long overlap across frame boundaries.
func TestTransitions(t *testing.T) {
	f := &Filter{synthesis: &synthesis{}}
	f.synthesis.init()
	var prev [1024]float64
	last := 0
	for step, seq := range []Sequence{OnlyLong, LongStart, EightShort, EightShort, LongStop, OnlyLong} {
		shape := (step + 1) % 2
		var in, out [1024]float64
		var ref [2048]float64
		size, count, offset := 1024, 1, 0
		if seq == EightShort {
			size, count, offset = 128, 8, 448
		}
		for k := 0; k < count; k++ {
			band := 7*k + step
			in[k*size+band] = float64(size)
			l, r := long.rise[last], long.rise[shape]
			switch seq {
			case LongStart:
				r = short.rise[shape]
			case LongStop:
				l = short.rise[last]
			case EightShort:
				l, r = short.rise[last], short.rise[shape]
				if k > 0 {
					l = r
				}
			}
			for i := 0; i < size*2; i++ {
				v := math.Cos(math.Pi / float64(size) * (float64(i) + .5 + float64(size)/2) * (float64(band) + .5))
				j, a := i, l
				if i >= size {
					j, a = 2*size-1-i, r
				}
				j -= (size - len(a)) / 2
				if j < 0 {
					continue
				}
				if j < len(a) {
					v *= a[j]
				}
				ref[offset+k*size+i] += v
			}
		}
		if !f.Render(&in, seq, shape, &out) {
			t.Fatal(seq)
		}
		for i, v := range out {
			if math.Abs(v-prev[i]-ref[i]) > 1e-12 {
				t.Fatal(step, i, v, prev[i]+ref[i])
			}
		}
		copy(prev[:], ref[1024:])
		last = shape
	}
}
