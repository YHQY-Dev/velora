package layer3

import "testing"

// Exercise every first-level prefix, including the two-pair plans, at
// varying byte offsets. Alternate all-zero/all-one continuation bits to
// cover both ends of the escape range and guard both sides of the output.
func TestPairPrefixes(t *testing.T) {
	for book := 1; book < 32; book++ {
		if book == 4 || book == 14 {
			continue
		}
		id, w := book, 0
		if book >= 16 {
			id = book & 24
			w = extension[book-16]
		}
		for prefix := 0; prefix < 2048; prefix++ {
			for tail := 0; tail < 2; tail++ {
				offset := (prefix + book + tail) & 7
				var data [32]byte
				for j := range data {
					data[j] = byte(-tail)
				}
				for j := 0; j < 11; j++ {
					k := j + offset
					bit := byte(128 >> (k & 7))
					if prefix>>(10-j)&1 == 0 {
						data[k/8] &= ^bit
					} else {
						data[k/8] |= bit
					}
				}
				a := cursor{data: data[:], pos: offset, end: 8 * len(data)}
				b := a
				var got, want [12]float64
				got[0], got[11] = 123, 456
				want = got
				pairs[id].batch(&a, w, got[1:11])
				for k := 1; k < 11; k += 2 {
					v := pairs[id].tree.read(&b)
					want[k], want[k+1] = b.value(v>>4, w), b.value(v&15, w)
				}
				if a.bad || b.bad || a.pos != b.pos || got != want {
					t.Fatalf("book %d prefix %d tail %d: %v at %d want %v at %d", book, prefix, tail, got, a.pos, want, b.pos)
				}
			}
		}
	}
}

func FuzzPairBatch(f *testing.F) {
	for _, book := range []byte{1, 13, 16, 23, 24, 31} {
		f.Add(book, byte(7), byte(1), byte(30), make([]byte, 64))
	}
	f.Fuzz(func(t *testing.T, book, offset, trim, count byte, data []byte) {
		id, w := int(book&31), 0
		if id == 0 || id == 4 || id == 14 || len(data) < 2 || len(data) > 1024 {
			return
		}
		if id >= 16 {
			w = extension[id-16]
			id &= 24
		}
		a := cursor{data: data, pos: int(offset & 7), end: 8*len(data) - int(trim&7)}
		b := a
		n := 2 * (1 + int(count))
		var got, want [514]float64
		got[0], got[n+1] = 123, 456
		want = got
		pairs[id].batch(&a, w, got[1:n+1])
		for k := 1; k <= n && !b.bad; k += 2 {
			v := pairs[id].tree.read(&b)
			want[k], want[k+1] = b.value(v>>4, w), b.value(v&15, w)
		}
		if got != want || a.bad != b.bad || a.pos != b.pos {
			t.Fatalf("book %d pos %d/%d invalid %v/%v", book&31, a.pos, b.pos, a.bad, b.bad)
		}
	})
}
