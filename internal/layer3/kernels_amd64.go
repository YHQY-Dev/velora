//go:build !purego

package layer3

import "golang.org/x/sys/cpu"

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
func modulateAVX2(in *[32]float64, out *[64]float64, e, o *[16][16]float64)

//go:noescape
func windowAVX2(h *[16][64]float64, head int, y *[32]float64, w *[16][32]float64)

func matrix(m *[16][16]float64, x, y *[16]float64) { scalarMatrix(m, x, y) }
func modulate(in *[32]float64, out *[64]float64) {
	if cpu.X86.HasAVX2 {
		modulateAVX2(in, out, &even, &odd)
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
