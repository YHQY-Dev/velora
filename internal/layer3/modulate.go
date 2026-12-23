//go:build !amd64 || purego

package layer3

func modulate(in *[32]float64, out *[64]float64) { splitModulate(in, out) }
