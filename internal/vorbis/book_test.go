package vorbis

import "testing"

// Two one-bit entries and a type-2 vector lookup. Reuse the parser scratch
// for a sparse book after a dense one, including a fractional fallback.
func TestBookStorage(t *testing.T) {
	var storage bookStorage
	parse := func(sparse bool, exponent int) *book {
		var data [32]byte
		pos := 0
		put := func(value, width int) {
			for i := 0; i < width; i++ {
				data[pos/8] |= byte(value>>i&1) << (pos % 8)
				pos++
			}
		}
		put(0x564342, 24)
		put(1, 16)
		put(2, 24)
		put(0, 1)
		if sparse {
			put(1, 1)
			put(0, 1)
			put(1, 1)
		} else {
			put(0, 1)
			put(0, 5)
		}
		put(0, 5)
		put(2, 4)
		put(0, 32)
		put(exponent<<21|1, 32)
		put(1, 4)
		put(0, 1)
		put(1, 2)
		put(3, 2)
		var c book
		budget := 4
		if !c.parse(&cursor{data: data[:]}, &budget, &storage) || budget != 0 {
			t.Fatal("invalid test book")
		}
		return &c
	}
	a := parse(false, 788)
	b := parse(true, 787)
	c := parse(false, 804)
	if a.integers == nil || a.value(1) != 3 || b.integers != nil || b.value(1) != 1.5 || c.value(1) != 196608 {
		t.Fatal("lookup precision")
	}
	if a.symbol(&cursor{data: []byte{0, 0}}) != 0 || b.symbol(&cursor{data: []byte{0, 0}}) != 1 {
		t.Fatal("stale code length or overwritten tree")
	}
}
