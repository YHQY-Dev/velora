package layer3

import (
	"encoding/binary"
	"math"
)

var alias [8][2]float64
var rotation [2][8]float64
var window [4][36]float64
var shortDCT [6][6]float64
var scale18 [18]float64
var cosine18 [18][9]float64
var folded [9][16]float64
var even, odd [16][16]float64
var synthesisWindow [16][32]float64

func init() {
	for i, c := range []float64{-.6, -.535, -.33, -.185, -.095, -.041, -.0142, -.0037} {
		s := 1 / math.Sqrt(1+c*c)
		alias[i] = [2]float64{s, c * s}
		rotation[0][i], rotation[1][i] = s, c*s
	}
	for block := range window {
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
			window[block][i] = w
		}
	}
	for k := range shortDCT {
		for j := range shortDCT[k] {
			shortDCT[k][j] = math.Cos(math.Pi / 24 * float64((2*j+1)*(2*k+1)))
		}
	}
	for j := range scale18 {
		scale18[j] = .5 / math.Cos(math.Pi/72*float64(2*j+1))
		for i := range cosine18[j] {
			cosine18[j][i] = math.Cos(math.Pi / 36 * float64((2*i+1)*j))
		}
	}
	for j := range folded {
		for k := 0; k < 8; k++ {
			folded[j][k] = cosine18[2*k][j]
			folded[j][8+k] = cosine18[2*k+1][j]
		}
	}
	for i := range even {
		for k := range even[i] {
			a := math.Pi / 64 * float64(2*i+1)
			even[i][k] = math.Cos(a * float64(2*k))
			odd[i][k] = math.Cos(a * float64(2*k+1))
		}
	}
	prepareMatrix()
	for i, v := range weights {
		synthesisWindow[i/32][i%32] = float64(v) * .5
	}
}

func dot9(a, b *[9]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] + a[3]*b[3] + a[4]*b[4] + a[5]*b[5] + a[6]*b[6] + a[7]*b[7] + a[8]*b[8]
}

// Reduce the 36-point IMDCT to a DCT-IV of length 18. After scaling,
// adjacent DCT-II coefficients sum to one DCT-IV coefficient. Folding
// input pairs around the midpoint halves each even/odd dot product.
func longCoefficients(in []float64, y *[19]float64) {
	var sum, diff [9]float64
	for i := range sum {
		a, b := in[i]*scale18[i], in[17-i]*scale18[17-i]
		sum[i], diff[i] = a+b, a-b
	}
	dct16(&sum, &diff, y)
	y[16] = dot9(&sum, &cosine18[16])
	y[17] = dot9(&diff, &cosine18[17])
}
func inverse18(in []float64, block int, wave *[36]float64) {
	var y [19]float64
	longCoefficients(in, &y)
	for i := 0; i < 9; i++ {
		a, b := y[i]+y[i+1], y[9+i]+y[10+i]
		w := &window[block]
		wave[i] = b * w[i]
		wave[17-i] = -b * w[17-i]
		wave[26-i] = -a * w[26-i]
		wave[27+i] = -a * w[27+i]
	}
}
func inverse6(in []float64, wave *[36]float64) {
	for w := 0; w < 3; w++ {
		var d [6]float64
		for i := range d {
			for j := range d {
				d[i] += in[3*j+w] * shortDCT[i][j]
			}
		}
		off := 6 + w*6
		for i := 0; i < 3; i++ {
			wave[off+i] += d[i+3] * window[2][i]
			wave[off+5-i] -= d[i+3] * window[2][5-i]
			wave[off+8-i] -= d[i] * window[2][8-i]
			wave[off+9+i] -= d[i] * window[2][9+i]
		}
	}
}

type filter struct {
	overlap [32][18]float64
	history [16][64]float64
	head    int
	active  int    // previous granule's overlap extent
	_       [2]int // preserve 32-byte spacing between channel histories on amd64
}

func scalarDCT(a, b *[9]float64, y *[19]float64) {
	for i := 0; i < 16; i += 2 {
		y[i] = dot9(a, &cosine18[i])
		y[i+1] = dot9(b, &cosine18[i+1])
	}
}

func scalarAlias(x *[576]float64, n int) {
	for s := 1; s <= n; s++ {
		for i, c := range alias {
			u, v := s*18-i-1, s*18+i
			x[u], x[v] = x[u]*c[0]-x[v]*c[1], x[v]*c[0]+x[u]*c[1]
		}
	}
}

func (f *filter) render(p part, x *[576]float64) {
	long := 32
	if p.block == 2 {
		long = 0
		if p.mixed {
			long = p.split[0] / 18
		}
	}
	last := p.lines
	n := (p.lines + 7) / 18
	if n >= long {
		n = long - 1
	}
	if n > 0 {
		antiAlias(x, n)
		if tail := 18*n + 8; tail > last {
			last = tail
		}
	}
	for last > 0 && x[last-1] == 0 {
		last--
	}
	var slots [18][32]float64
	bands := (last + 17) / 18
	extent := bands
	if f.active > extent {
		extent = f.active
	}
	f.active = bands
	start := 0
	if p.block != 2 && bands > 0 && renderLong(x, &f.overlap, &slots, p.block, bands) {
		start = bands
	}
	for s := start; s < extent; s++ {
		var wave [36]float64
		if s*18 < last {
			block := p.block
			if block == 2 && s < long {
				block = 0
			}
			in := x[s*18 : s*18+18]
			if block == 2 {
				inverse6(in, &wave)
			} else {
				longWave((*[18]float64)(in), block, &wave)
			}
		}
		sign := float64(1 - 2*(s&1))
		prev := &f.overlap[s]
		for i := 0; i < 18; i += 2 {
			slots[i][s] = wave[i] + prev[i]
			slots[i+1][s] = (wave[i+1] + prev[i+1]) * sign
		}
		copy(prev[:], wave[18:])
	}
	f.synthesize(&slots, x, extent)
}

func (f *filter) synthesize(slots *[18][32]float64, x *[576]float64, extent int) {
	if synthesizeFast(slots, &f.history, f.head, x, extent) {
		f.head = (f.head - len(slots)) & 15
		return
	}
	for t := range slots {
		f.head = (f.head + 15) & 15
		splitModulate(&slots[t], &f.history[f.head])
		accumulate(&f.history, f.head, (*[32]float64)(x[32*t:]))
	}
}

func scalarFloat(x *[2][576]float64, channels int, dst []float32) {
	for i, v := range x[0] {
		dst[i*channels] = float32(v / 32768)
		if channels == 2 {
			dst[2*i+1] = float32(x[1][i] / 32768)
		}
	}
}

func scalarPack(x *[2][576]float64, channels int, dst []byte) {
	for c := 0; c < channels; c++ {
		for k, v := range x[c] {
			// Integer conversion truncates after applying a signed half step.
			v += math.Copysign(.5, v)
			if v > 32767 {
				v = 32767
			} else if v < -32768 {
				v = -32768
			}
			binary.LittleEndian.PutUint16(dst[2*(k*channels+c):], uint16(int16(v)))
		}
	}
}

// DCT-II symmetry: indices 16..79 consist of the upper half, a zero,
// and two signed reflections. Only 32 distinct coefficients are needed.
func splitModulate(in *[32]float64, out *[64]float64) {
	var a, b, u, v [16]float64
	for i := range a {
		a[i], b[i] = in[i]+in[31-i], in[i]-in[31-i]
	}
	matrix(&even, &a, &u)
	matrix(&odd, &b, &v)
	for i := 0; i < 8; i++ {
		out[2*i], out[2*i+1] = u[8+i], v[8+i]
	}
	out[16] = 0
	for i := 0; i < 16; i++ {
		out[48-2*i], out[47-2*i] = -u[i], -v[i]
	}
	for i := 1; i < 16; i++ {
		out[48+i] = out[48-i]
	}
}
func scalarMatrix(m *[16][16]float64, x, y *[16]float64) {
	for k := 0; k < 16; k += 4 {
		a, b, c, d := 0., 0., 0., 0.
		for i, v := range x {
			a += m[i][k] * v
			b += m[i][k+1] * v
			c += m[i][k+2] * v
			d += m[i][k+3] * v
		}
		y[k], y[k+1], y[k+2], y[k+3] = a, b, c, d
	}
}
func scalarWindow(h *[16][64]float64, head int, y *[32]float64) {
	for k := range y {
		v := 0.
		for j := 0; j < 16; j++ {
			v += synthesisWindow[j][k] * h[(head+j)&15][32*(j&1)+k]
		}
		y[k] = v
	}
}
