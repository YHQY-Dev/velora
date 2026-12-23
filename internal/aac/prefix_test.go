package aac

import (
	"encoding/binary"
	"testing"
)

func TestSpectralPrefixes(t *testing.T) {
	for book := 1; book <= 11; book++ {
		size := 2
		if book <= 4 {
			size = 4
		}
		for key := 0; key < 2048; key++ {
			for offset := 0; offset < 8; offset++ {
				var data [4]byte
				binary.BigEndian.PutUint32(data[:], (uint32(key)<<21|0x155555)>>offset)
				fast := bits{data: data[:], pos: offset}
				slow := fast
				var got, want [4]int
				fast.vector(book, got[:size])
				slow.vectorSlow(book, want[:size])
				if fast.pos != slow.pos || fast.bad != slow.bad || got != want {
					t.Fatalf("book %d prefix %d offset %d: %v vs %v", book, key, offset, got, want)
				}
			}
		}
	}
}
