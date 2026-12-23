//go:build !purego

package layer3

import (
	"math"

	"golang.org/x/sys/cpu"
)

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

//go:noescape
func longFMA(x *[18]float64, m *[18][18]float64, w, y *[36]float64)

func longWave(x *[18]float64, block int, w *[36]float64) {
	if cpu.X86.HasAVX2 && fused {
		longFMA(x, &dctIV, &window[block], w)
	} else {
		inverse18(x[:], block, w)
	}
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

//go:noescape
func modulateAVX2(in *[32]float64, out *[64]float64, e, o *[16][16]float64, active int)

//go:noescape
func windowAVX2(h *[16][64]float64, head int, y *[32]float64, w *[16][32]float64)

func matrix(m *[16][16]float64, x, y *[16]float64) { scalarMatrix(m, x, y) }
func modulate(in *[32]float64, out *[64]float64, active int) {
	if cpu.X86.HasAVX2 {
		modulateAVX2(in, out, &even, &odd, active)
	} else {
		splitModulate(in, out)
	}
}
func accumulate(h *[16][64]float64, head int, y *[32]float64) {
	if cpu.X86.HasAVX2 {
		windowAVX2(h, head, y, &synthesisWindow)
	} else {
		scalarWindow(h, head, y)
	}
}
