package layer3

import (
	"math"
	"math/rand"
	"testing"
)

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

func TestLongBands(t *testing.T) {
	rng := rand.New(rand.NewSource(23))
	for _, l := range append(layout[:], lowBands[:]...) {
		for lines := 0; lines <= 576; lines += 2 {
			p := part{lines: lines, pre: lines >> 1 & 1, scale: 2 + 2*(lines>>2&1), gain: rng.Intn(256) - 210}
			var sf [22]int
			var x [576]float64
			for i := range sf {
				sf[i] = rng.Intn(32)
			}
			for i := range x {
				x[i] = rng.NormFloat64()
			}
			want := x
			for i, s := range sf {
				if l.long[i] >= lines {
					break
				}
				g := gainTable[402+p.gain-p.scale*(s+p.pre*pre[i])]
				for j := l.long[i]; j < l.long[i+1]; j++ {
					want[j] *= g
				}
			}
			if !scaleLong(&p, &l.long, &sf, &x) {
				t.Skip("no vector scaling")
			}
			if x != want {
				t.Fatalf("band layout %v lines %d", l.long, lines)
			}
		}
	}
}

func TestLongOverlap(t *testing.T) {
	rng := rand.New(rand.NewSource(8))
	var input [576]float64
	var prev [32][18]float64
	for i := range input {
		input[i] = rng.NormFloat64()
	}
	for s := range prev {
		for i := range prev[s] {
			prev[s][i] = rng.NormFloat64()
		}
	}
	for _, block := range []int{0, 1, 3} {
		for bands := 1; bands <= 32; bands++ {
			got := prev
			var slots [18][32]float64
			if !renderLong(&input, &got, &slots, block, bands) {
				t.Skip("no fused long block kernel")
			}
			for s := range prev {
				var wave [36]float64
				if s < bands {
					inverse18(input[18*s:18*s+18], block, &wave)
				}
				for i := range prev[s] {
					v, next := 0., prev[s][i]
					if s < bands {
						v, next = prev[s][i]+wave[i], wave[18+i]
						if s&i&1 != 0 {
							v = -v
						}
					}
					if math.Abs(slots[i][s]-v) > 1e-11 || math.Abs(got[s][i]-next) > 1e-11 {
						t.Fatalf("block %d bands %d band %d slot %d", block, bands, s, i)
					}
				}
			}
		}
	}
}
