//go:build (!amd64 && !arm64) || purego

package mdct

func window(w, overlap, left, right, out *float64, n int, scale float64, tail *float64) {
	panic("unreachable")
}
