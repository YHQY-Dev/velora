package pcm

import (
	"encoding/binary"
	"math"
	"math/rand"
	"testing"
)

func TestStereo(t *testing.T) {
	r := rand.New(rand.NewSource(17))
	left := make([]float64, 4103)
	right := make([]float64, len(left))
	dst := make([]byte, len(left)*4+1)
	for i := range left {
		left[i] = r.NormFloat64() * 24000
		right[i] = float64(i) - 2000.5
	}
	copy(left, []float64{0, math.Nextafter(.5, 0), .5, -.5, -math.Nextafter(.5, 0), 32767.5, -32768.5, math.Inf(1), math.Inf(-1)})
	for _, even := range []bool{true, false} {
		for _, gain := range []float64{1, 32768, .75} {
			dst[len(dst)-1] = 123
			Stereo(dst, left, right, gain, even)
			for c, v := range [][]float64{left, right} {
				for i, x := range v {
					if got, want := binary.LittleEndian.Uint16(dst[i*4+2*c:]), sample(x*gain, even); got != want {
						t.Fatalf("%g even=%v: %d != %d", x*gain, even, got, want)
					}
				}
			}
			if dst[len(dst)-1] != 123 {
				t.Fatal("overrun")
			}
		}
	}
}
