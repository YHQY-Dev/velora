package layer3

import (
	"encoding/binary"
	"math"
)

// ISO/IEC 11172-3, synthesis filterbank. Fold each window into the
// corresponding inverse transform, leaving only dot products at run time.
var transform [4][36][18]float64
var modulation [64][32]float64
var alias [8][2]float64

func init() {
	for i, c := range []float64{-.6, -.535, -.33, -.185, -.095, -.041, -.0142, -.0037} {
		s := 1 / math.Sqrt(1+c*c)
		alias[i] = [2]float64{s, c * s}
	}
	for block := range transform {
		n := 36
		if block == 2 {
			n = 12
		}
		for i := 0; i < n; i++ {
			a := float64(i) + .5
			w := math.Sin(math.Pi * a / float64(n))
			switch {
			case block == 1 && i >= 30, block == 3 && i < 6:
				w = 0
			case block == 1 && i >= 24:
				w = math.Sin(math.Pi * (a - 18) / 12)
			case block == 3 && i < 12:
				w = math.Sin(math.Pi * (a - 6) / 12)
			case block == 1 && i >= 18, block == 3 && i < 18:
				w = 1
			}
			for j := 0; j < n/2; j++ {
				transform[block][i][j] = w * math.Cos(math.Pi/float64(2*n)*float64((2*i+1+n/2)*(2*j+1)))
			}
		}
	}
	for i := range modulation {
		for j := range modulation[i] {
			modulation[i][j] = math.Cos(math.Pi / 64 * float64((i+16)*(2*j+1)))
		}
	}
}

type filter struct {
	overlap [32][18]float64
	history [16][64]float64
	head    int
}

func (f *filter) render(p part, x *[576]float64, dst []byte, stride int) {
	long := 32
	if p.block == 2 {
		long = 0
		if p.mixed {
			long = 2
		}
	}
	for s := 1; s < long; s++ {
		for i, c := range alias {
			u, v := s*18-i-1, s*18+i
			x[u], x[v] = x[u]*c[0]-x[v]*c[1], x[v]*c[0]+x[u]*c[1]
		}
	}
	var slots [18][32]float64
	for s := range f.overlap {
		var wave [36]float64
		block := p.block
		if block == 2 && s < long {
			block = 0
		}
		in := x[s*18 : s*18+18]
		if block == 2 {
			for w := 0; w < 3; w++ {
				for i := 0; i < 12; i++ {
					for j := 0; j < 6; j++ {
						wave[6+w*6+i] += in[3*j+w] * transform[2][i][j]
					}
				}
			}
		} else {
			for i := range wave {
				for j, v := range in {
					wave[i] += v * transform[block][i][j]
				}
			}
		}
		for i := range slots {
			v := wave[i] + f.overlap[s][i]
			if s&i&1 != 0 {
				v = -v
			}
			slots[i][s] = v
			f.overlap[s][i] = wave[i+18]
		}
	}
	for t := range slots {
		f.head = (f.head + 15) & 15
		for i := range modulation {
			v := 0.
			for j, a := range slots[t] {
				v += modulation[i][j] * a
			}
			f.history[f.head][i] = v
		}
		for k := 0; k < 32; k++ {
			v := 0.
			for j := 0; j < 16; j++ {
				v += float64(weights[32*j+k]) * f.history[(f.head+j)&15][32*(j&1)+k]
			}
			v = math.Round(v / 2)
			if v > 32767 {
				v = 32767
			} else if v < -32768 {
				v = -32768
			}
			binary.LittleEndian.PutUint16(dst[(32*t+k)*stride:], uint16(int16(v)))
		}
	}
}
