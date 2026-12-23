//go:build purego || (!amd64 && !arm64)

package layer3

func matrix(m *[16][16]float64, x, y *[16]float64)            { scalarMatrix(m, x, y) }
func accumulate(h *[16][64]float64, head int, y *[32]float64) { scalarWindow(h, head, y) }
