package aac

import "testing"

func TestNoiseJump(t *testing.T) {
	var c channel
	c.groups, c.max = 2, 3
	c.lengths[0], c.lengths[1] = 3, 5
	c.bands = []int{0, 4, 16, 128}
	for mask := 0; mask < 64; mask++ {
		for g := 0; g < 2; g++ {
			for k := 0; k < 3; k++ {
				c.info[g*15+k].book = 13 * ((mask >> (3*g + k)) & 1)
			}
		}
		got, want := uint32(0x1f2e3d4c), uint32(0x1f2e3d4c)
		c.advanceNoise(&got)
		c.reconstruct(&want, &[1024]int16{})
		if got != want {
			t.Fatalf("mask %d: %x != %x", mask, got, want)
		}
	}
}
