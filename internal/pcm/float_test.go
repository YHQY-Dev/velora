package pcm

import (
	"encoding/binary"
	"math"
	"runtime"
	"testing"
)

func TestFloatStereo(t *testing.T) {
	var x, y [1031]float64
	for i := range x {
		x[i] = math.Sin(float64(i)) * 12345
		y[i] = math.Cos(float64(i)) * 54321
	}
	x[0] = math.Copysign(0, -1)
	y[1] = math.Inf(1)
	for _, n := range []int{0, 1, 2, 3, 4, 5, 7, 8, 9, 12, 15, 16, 1024, 1031} {
		dst := make([]byte, n*8+2)
		dst[n*8+1] = 71
		FloatStereo(dst[1:], x[:n], y[:n], .000037)
		for i := 0; i < n; i++ {
			for ch, v := range []float64{x[i], y[i]} {
				if binary.LittleEndian.Uint32(dst[1+i*8+4*ch:]) != math.Float32bits(float32(v*.000037)) {
					t.Fatal(n, i, ch)
				}
			}
		}
		if dst[n*8+1] != 71 {
			t.Fatal("overrun")
		}
	}
}
func BenchmarkFloatStereo(b *testing.B) {
	var x, y [1024]float64
	var dst [8192]byte
	for i := range x {
		x[i], y[i] = math.Sin(float64(i))*32767, math.Cos(float64(i))*32767
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		FloatStereo(dst[:], x[:], y[:], 1./32768)
		// The pure-Go path can inline, so keep every output observable.
		runtime.KeepAlive(dst[:])
	}
}
