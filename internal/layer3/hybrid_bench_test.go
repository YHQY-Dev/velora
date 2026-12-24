package layer3

import "testing"

func BenchmarkLongHybrid(b *testing.B) {
	var x [576]float64
	var prev [32][18]float64
	var slots [18][32]float64
	for i := range x {
		x[i] = float64(i%23 - 11)
	}
	if !renderLong(&x, &prev, &slots, 0, 32) {
		b.Skip("no native long block kernel")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		renderLong(&x, &prev, &slots, 0, 32)
	}
}
