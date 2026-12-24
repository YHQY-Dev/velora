//go:build !purego

package mdct

//go:noescape
func window(w, overlap, left, right, out *float64, n int, scale float64, tail *float64)
