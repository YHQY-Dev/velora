package aac

import (
	"encoding/binary"
	"testing"
)

func TestCodeSpace(t *testing.T) {
	for id, book := range trees {
		var code uint32
		seen := make([]bool, len(book))
		for _, entry := range book {
			n, v := entry>>9, int(entry&511)
			if seen[v] {
				t.Fatal(id, v)
			}
			seen[v] = true
			var p [4]byte
			binary.BigEndian.PutUint32(p[:], code)
			b := bits{data: p[:]}
			if got := b.symbol(id); got != v || b.pos != int(n) || b.bad {
				t.Fatal(id, v, got, b.pos)
			}
			code += 1 << (32 - n)
		}
		if code != 0 {
			t.Fatal(id, code)
		}
	}
}

// SCE tag 0, global gain 0, ONLY_LONG, max_sfb 0, no tools, ID_END.
var silent = []byte{0, 0, 0, 7}

func TestSilentBlock(t *testing.T) {
	d, _ := New(44100, 1)
	var dst [2048]byte
	for i := 0; i < len(silent); i++ {
		if d.Decode(silent[:i], dst[:]) == nil {
			t.Fatal(i)
		}
	}
	if err := d.Decode(silent, dst[:]); err != nil || dst != [2048]byte{} {
		t.Fatal(err)
	}
}
func FuzzAccessUnit(f *testing.F) {
	f.Add(silent)
	f.Add([]byte{0x21, 0x10, 0x04, 0x60, 0x8c, 0x1c})
	f.Fuzz(func(t *testing.T, p []byte) {
		if len(p) > 8192 {
			return
		}
		var dst [4096]byte
		d, _ := New(48000, 2)
		_ = d.Decode(p, dst[:])
	})
}
