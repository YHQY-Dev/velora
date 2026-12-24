package tests

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// FFmpeg has shipped two IMA rounding rules. Check the entire reference
// against both, but require Velora to match the IMA shift/add rule only.
func imaReference(t *testing.T, wav, ff []byte, channels int) []byte {
	t.Helper()
	le := binary.LittleEndian
	block := int(le.Uint16(wav[32:]))
	data := wav[12:]
	for string(data[:4]) != "data" {
		n := int(le.Uint32(data[4:]))
		data = data[8+n+n%2:]
	}
	data = data[8:]
	steps := [...]int{7, 8, 9, 10, 11, 12, 13, 14, 16, 17, 19, 21, 23, 25, 28, 31, 34, 37, 41, 45, 50, 55, 60, 66, 73, 80, 88, 97, 107, 118, 130, 143, 157, 173, 190, 209, 230, 253, 279, 307, 337, 371, 408, 449, 494, 544, 598, 658, 724, 796, 876, 963, 1060, 1166, 1282, 1411, 1552, 1707, 1878, 2066, 2272, 2499, 2749, 3024, 3327, 3660, 4026, 4428, 4871, 5358, 5894, 6484, 7132, 7845, 8630, 9493, 10442, 11487, 12635, 13899, 15289, 16818, 18500, 20350, 22385, 24623, 27086, 29794, 32767}
	clamp := func(x, lo, hi int) int {
		if x < lo {
			return lo
		}
		if x > hi {
			return hi
		}
		return x
	}
	span := 1 + 2*(block/channels-4)
	spec, legacy := make([]byte, len(ff)), make([]byte, len(ff))
	for c := 0; c < channels; c++ {
		var a, b, index int
		for i, off := 0, 2*c; off < len(ff); i, off = i+1, off+2*channels {
			base := i/span*block + 4*c
			if i%span == 0 {
				a = int(int16(le.Uint16(data[base:])))
				b = a
				index = int(data[base+2])
			} else {
				j := i%span - 1
				code := int(data[base+4*channels*(1+j/8)+j%8/2]>>(4*(j%2))) & 15
				step := steps[index]
				sign := 1 - code/8*2
				mag := code % 8
				delta := step / 8
				for k := 0; k < 3; k++ {
					delta += ((mag >> k) & 1) * (step >> (2 - k))
				}
				a = clamp(a+sign*delta, -32768, 32767)
				b = clamp(b+sign*((2*mag+1)*step/8), -32768, 32767)
				index = clamp(index+[8]int{-1, -1, -1, -1, 2, 4, 6, 8}[mag], 0, 88)
			}
			le.PutUint16(spec[off:], uint16(a))
			le.PutUint16(legacy[off:], uint16(b))
		}
	}
	if !bytes.Equal(ff, spec) && !bytes.Equal(ff, legacy) {
		t.Fatal("unrecognized IMA reference output")
	}
	return spec
}
