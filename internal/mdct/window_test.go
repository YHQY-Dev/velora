package mdct

import "testing"

func TestOverlap(t *testing.T) {
	for _, n := range []int{0, 1, 4, 128, 1024, 4096} {
		w, prev := make([]float64, 2*n), make([]float64, n)
		a, b, out := make([]float64, n), make([]float64, n), make([]float64, n)
		for i := range prev {
			w[i] = float64(i - 17)
			w[n+i] = float64(i + 4)
			prev[i] = float64(i - 2)
			a[i] = float64(i + 1)
			b[i] = float64(3*i + 1)
		}
		for _, scale := range []float64{1, 1. / 1024} {
			old := append([]float64(nil), prev...)
			Overlap(w, prev, a, b, out, scale)
			for i := range out {
				if out[i] != old[i]+w[i]*(a[i]*scale) || prev[i] != w[n+i]*(b[n-1-i]*scale) {
					t.Fatal(n, i, out[i], prev[i])
				}
			}
		}
	}
}

func BenchmarkOverlap(b *testing.B) {
	var w [2048]float64
	var prev, left, right, out [1024]float64
	for i := 0; i < b.N; i++ {
		Overlap(w[:], prev[:], left[:], right[:], out[:], 1./1024)
	}
}
