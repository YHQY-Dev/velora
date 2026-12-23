//go:build !purego

package layer3

import "golang.org/x/sys/cpu"

//go:noescape
func matrixAVX2(m *[16][16]float64, x, y *[16]float64)

//go:noescape
func windowAVX2(h *[16][64]float64, head int, y *[32]float64, w *[16][32]float64)

func matrix(m *[16][16]float64, x, y *[16]float64) {
	if cpu.X86.HasAVX2 {
		matrixAVX2(m, x, y)
	} else {
		scalarMatrix(m, x, y)
	}
}
func accumulate(h *[16][64]float64, head int, y *[32]float64) {
	if cpu.X86.HasAVX2 {
		windowAVX2(h, head, y, &synthesisWindow)
	} else {
		scalarWindow(h, head, y)
	}
}
