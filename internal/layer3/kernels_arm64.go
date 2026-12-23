//go:build !purego

package layer3

//go:noescape
func matrix(m *[16][16]float64, x, y *[16]float64)

//go:noescape
func windowNEON(h *[16][64]float64, head int, y *[32]float64, w *[16][32]float64)

func accumulate(h *[16][64]float64, head int, y *[32]float64) {
	windowNEON(h, head, y, &synthesisWindow)
}
