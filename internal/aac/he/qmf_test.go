package he

import (
	"math"
	"testing"
)

func TestSynthesisModulation(t *testing.T) {
	var c sbrChannel
	var x [sbrSlots][64]complex128
	for k := range x[0] {
		x[sbrSlots-1][k] = complex(math.Cos(float64(k)), math.Sin(float64(k)*.7))
	}
	c.synthesis(&x, make([]float64, 2048))
	for n, got := range c.synV[:128] {
		var want float64
		for k, z := range x[sbrSlots-1] {
			a := math.Pi / 128 * (float64(k) + .5) * (2*float64(n) - 255)
			want += (real(z)*math.Cos(a) - imag(z)*math.Sin(a)) / 64
		}
		if math.Abs(got-want) > 1e-13 {
			t.Fatalf("n=%d: %.16g != %.16g", n, got, want)
		}
	}
}
func BenchmarkSynthesis(b *testing.B) {
	var c sbrChannel
	var x [sbrSlots][64]complex128
	var dst [2048]float64
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.synthesis(&x, dst[:])
	}
}
