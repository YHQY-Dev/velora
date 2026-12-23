//go:build purego || (!amd64 && !arm64)

package layer3

func antiAlias(x *[576]float64, n int) { scalarAlias(x, n) }

func packFloat(x *[2][576]float64, channels int, dst []float32) { scalarFloat(x, channels, dst) }

func pack(x *[2][576]float64, channels int, dst []byte) { scalarPack(x, channels, dst) }
func dct16(a, b *[9]float64, y *[19]float64)            { scalarDCT(a, b, y) }

func matrix(m *[16][16]float64, x, y *[16]float64)            { scalarMatrix(m, x, y) }
func accumulate(h *[16][64]float64, head int, y *[32]float64) { scalarWindow(h, head, y) }
