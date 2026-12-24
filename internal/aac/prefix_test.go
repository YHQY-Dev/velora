package aac

import (
	"encoding/binary"
	"testing"
)

func TestEscapedMagnitudes(t *testing.T) {
	for offset := 0; offset < 8; offset++ {
		for ones := 0; ones <= 9; ones++ {
			width := 4 + ones
			for _, suffix := range []int{0, 1, (1 << width) - 1} {
				var data [4]byte
				value := ((1<<ones)-1)<<(1+width) | suffix
				end := offset + ones + 1 + width
				binary.BigEndian.PutUint32(data[:], uint32(value)<<(32-end))
				for n := 1; n <= 4; n++ {
					b := bits{data: data[:n], pos: offset}
					v := [2]int16{-16, 7}
					b.escapes(v[:])
					invalid := ones > 8 || end > 8*n
					if b.bad != invalid || !invalid && (b.pos != end || int(v[0]) != -(1<<width|suffix) || v[1] != 7) {
						t.Fatalf("offset %d unary %d bytes %d: %+v %v", offset, ones, n, b, v)
					}
				}
			}
		}
	}
}

func TestSpectralPrefixes(t *testing.T) {
	for book := 1; book <= 11; book++ {
		size := 2
		if book <= 4 {
			size = 4
		}
		for key := 0; key < 1<<prefixBits; key++ {
			for offset := 0; offset < 8; offset++ {
				var data [4]byte
				binary.BigEndian.PutUint32(data[:], (uint32(key)<<(32-prefixBits)|0x55555)>>offset)
				fast := bits{data: data[:], pos: offset}
				slow := fast
				var got, want [4]int16
				fast.vectors(book, got[:size])
				slow.vectorSlow(book, want[:size])
				if fast.pos != slow.pos || fast.bad != slow.bad || got != want {
					t.Fatalf("book %d prefix %d offset %d: %v vs %v", book, key, offset, got, want)
				}
			}
		}
	}
}
