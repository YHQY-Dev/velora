//go:build (!amd64 && !arm64) || purego

package layer3

func renderLong(_ *[576]float64, _ *[32][18]float64, _ *[18][32]float64, _, _ int) bool { return false }
