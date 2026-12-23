package vorbis

import (
	"math"
	"testing"
)

func TestFloorZero(t *testing.T) {
	// One LSP at pi/2 yields p+q=1 over the entire Bark scale.
	f := floorZero{order: 1, rate: 44100, bands: 32, width: 2, offset: 60, indices: []int{0}}
	books := []book{{dim: 1, values: []float64{math.Pi / 2}, nodes: [][2]int32{{-1, -1}}}}
	var out [64]float64
	for i := 0; i < 4; i++ {
		b := &cursor{data: []byte{byte(i)}}
		if f.curve(b, books, out[:]) != (i != 0) || b.bad {
			t.Fatal(i)
		}
		if i > 0 {
			for _, v := range out {
				if math.Abs(v-math.Pow10(i-3)) > 1e-12 {
					t.Fatal(v)
				}
			}
		}
	}
}
