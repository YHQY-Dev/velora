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
		for key := 0; key < 1<<prefixBits; key++ {
			for offset := 0; offset < 8; offset++ {
				var data [4]byte
				binary.BigEndian.PutUint32(data[:], (uint32(key)<<(32-prefixBits)|0x55555)>>offset)
				fast := bits{data: data[:], pos: offset}
				slow := fast
				var got, want [4]int
				fast.vectors(book, got[:size])
				slow.vectorSlow(book, want[:size])
				if fast.pos != slow.pos || fast.bad != slow.bad || got != want {
					t.Fatalf("book %d prefix %d offset %d: %v vs %v", book, key, offset, got, want)
				}
			}
		}
	}
}
