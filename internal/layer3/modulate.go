//go:build !amd64 || purego

package layer3

func antiAlias(x *[576]float64, n int)                   { scalarAlias(x, n) }
func longWave(x *[18]float64, block int, w *[36]float64) { inverse18(x[:], block, w) }

func modulate(in *[32]float64, out *[64]float64, active int) { splitModulate(in, out) }
