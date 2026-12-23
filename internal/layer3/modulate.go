//go:build !amd64 || purego

package layer3

func midSide(x *[2][576]float64) bool { return false }

func longWave(x *[18]float64, block int, w *[36]float64) { inverse18(x[:], block, w) }

func synthesizeFast(_ *[18][32]float64, _ *[16][64]float64, _ int, _ *[576]float64, _ int) bool {
	return false
}
func scaleLong(_ *part, _ *[23]int, _ *[22]int, _ *[576]float64) bool                   { return false }
func renderLong(_ *[576]float64, _ *[32][18]float64, _ *[18][32]float64, _, _ int) bool { return false }
