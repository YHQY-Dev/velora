//go:build !amd64 || purego

package layer3

func midSide(x *[2][576]float64) bool { return false }

func longWave(x *[18]float64, block int, w *[36]float64) { inverse18(x[:], block, w) }

func modulate(in *[32]float64, out *[64]float64, active int) { splitModulate(in, out) }
