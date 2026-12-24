//go:build !purego

package layer3

import (
	"math"

	"golang.org/x/sys/cpu"
)

//go:noescape
func scaleAVX2(x *[576]float64, bands *[23]int, sf *[22]int, gain, scale, emphasis, lines int)

func scaleLong(p *part, bands *[23]int, sf *[22]int, x *[576]float64) bool {
	if !cpu.X86.HasAVX2 {
		return false
	}
	if p.lines > 0 {
		scaleAVX2(x, bands, sf, 402+p.gain, p.scale, p.pre, p.lines)
	}
	return true
}

//go:noescape
func stereoAVX2(x *[2][576]float64, gain float64)

func midSide(x *[2][576]float64) bool {
	if !cpu.X86.HasAVX2 {
		return false
	}
	stereoAVX2(x, 1/math.Sqrt2)
	return true
}

// FMA is a separate capability even when AVX2 is available.
var fused = cpu.X86.HasFMA

//go:noescape
func aliasAVX2(x *[576]float64, n int, m *[2][8]float64)

func antiAlias(x *[576]float64, n int) {
	if cpu.X86.HasAVX2 {
		aliasAVX2(x, n, &rotation)
	} else {
		scalarAlias(x, n)
	}
}

// Pack each half of DCT-IV as eight coefficients plus one endpoint.
var dctIV = func() (m [18][18]float64) {
	for j := range m {
		for k, i := range [...]int{0, 1, 2, 3, 4, 5, 6, 7, 9, 10, 11, 12, 13, 14, 15, 16, 8, 17} {
			m[j][k] = math.Cos(math.Pi / 72 * float64((2*j+1)*(2*i+1)))
		}
	}
	return m
}()

//go:noescape
func hybridFMA(x *[576]float64, prev *[32][18]float64, slots *[18][32]float64, w *[36]float64, bands int)

func renderLong(x *[576]float64, prev *[32][18]float64, slots *[18][32]float64, block, bands int) bool {
	if !cpu.X86.HasAVX2 || !fused {
		return false
	}
	hybridFMA(x, prev, slots, &window[block], bands)
	return true
}

func longWave(x *[18]float64, block int, w *[36]float64) {
	inverse18(x[:], block, w)
}

//go:noescape
func floatAVX2(x *[2][576]float64, channels int, dst *float32)

func packFloat(x *[2][576]float64, channels int, dst []float32) {
	if cpu.X86.HasAVX2 {
		floatAVX2(x, channels, &dst[0])
	} else {
		scalarFloat(x, channels, dst)
	}
}

//go:noescape
func packAVX2(x *[2][576]float64, channels int, dst *byte)

//go:noescape
func foldedAVX2(a, b *[9]float64, y *[19]float64, m *[9][16]float64)

func pack(x *[2][576]float64, channels int, dst []byte) {
	if cpu.X86.HasAVX2 {
		packAVX2(x, channels, &dst[0])
	} else {
		scalarPack(x, channels, dst)
	}
}
func dct16(a, b *[9]float64, y *[19]float64) {
	if cpu.X86.HasAVX2 {
		foldedAVX2(a, b, y, &folded)
	} else {
		scalarDCT(a, b, y)
	}
}

// Arrange each group as 0,2,1,3. Unpacking the even and odd
// accumulators then produces consecutive outputs within each AVX lane.
var columns [2][16][16]float64

// The 16-point even transform has another mirror symmetry. Separate
// even and odd output indices for a second butterfly in the dense path.
var butterfly [8][16]float64

func prepareMatrix() {
	for i := range even {
		for j := range even[i] {
			k := j&^3 | (j&1)<<1 | (j&2)>>1
			columns[0][i][j] = even[i][k]
			columns[1][i][j] = odd[i][k]
			if i < 8 {
				butterfly[i][j] = even[i][j/8*8+j%4*2+j/4%2]
			}
		}
	}
}

//go:noescape
func synthesizeAVX2(in *[18][32]float64, h *[16][64]float64, head int, y *[576]float64, active int)

func synthesizeFast(in *[18][32]float64, h *[16][64]float64, head int, y *[576]float64, active int) bool {
	if !cpu.X86.HasAVX2 {
		return false
	}
	synthesizeAVX2(in, h, head, y, active)
	return true
}
func matrix(m *[16][16]float64, x, y *[16]float64)            { scalarMatrix(m, x, y) }
func accumulate(h *[16][64]float64, head int, y *[32]float64) { scalarWindow(h, head, y) }
