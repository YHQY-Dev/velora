package opus

import (
	"math"
	"testing"
)

func FuzzFrame(f *testing.F) {
	for i := 0; i < 32; i++ {
		f.Add(byte(i<<3|4), []byte{0x42, 0x81, 0x32, 0x51, 0x91, 0x2b, 0xff})
	}
	f.Fuzz(func(t *testing.T, toc byte, p []byte) {
		if len(p) > 1275 {
			return
		}
		cfg := int(toc >> 3)
		n := [4]int{480, 960, 1920, 2880}[cfg&3]
		if cfg >= 16 {
			n = 120 << (cfg & 3)
		} else if cfg >= 12 {
			n = 480 << (cfg & 1)
		}
		var d Decoder
		var out [2][2880]float64
		ch := 1 + int(toc>>2&1)
		if d.frame(p, cfg, ch, n, &out) == nil {
			for _, y := range out[:ch] {
				for _, x := range y[:n] {
					if math.IsNaN(x) || math.IsInf(x, 0) {
						t.Fatal("non-finite PCM")
					}
				}
			}
		}
	})
}

func TestPyramid(t *testing.T) {
	for n := 1; n <= 6; n++ {
		for k := 1; k <= 6; k++ {
			seen := map[[6]float64]bool{}
			for i := uint32(0); i < counts[n][k]; i++ {
				var v [6]float64
				unrank(v[:n], k, i)
				sum := 0
				for _, x := range v {
					sum += int(math.Abs(x))
				}
				if sum != k || seen[v] {
					t.Fatal(n, k, i, v)
				}
				seen[v] = true
			}
		}
	}
}
