package layer3

import (
	"bytes"
	"math"
	"math/rand"
	"testing"
)

func TestPack(t *testing.T) {
	var x [2][576]float64
	r := rand.New(rand.NewSource(122))
	for c := range x {
		for i := range x[c] {
			x[c][i] = r.NormFloat64() * 40000
		}
		copy(x[c][:], []float64{0, .5, -.5, 1.5, -1.5, 32767.5, -32768.5, 1e14, -1e14, math.SmallestNonzeroFloat64})
	}
	for _, n := range []int{1, 2} {
		var got, want [2308]byte
		pack(&x, n, got[1:])
		scalarPack(&x, n, want[1:])
		if got != want {
			t.Fatalf("channels %d", n)
		}
	}
}

func TestQuadRuns(t *testing.T) {
	r := rand.New(rand.NewSource(43))
	for table := range quads {
		for n := 0; n < 3000; n++ {
			var data [128]byte
			r.Read(data[:])
			if n%7 == 0 {
				for i := range data {
					data[i] = 255
				}
			}
			a := cursor{data: data[:], pos: n % 8, end: 8 + r.Intn(1017)}
			b := a
			var got, want [576]float64
			i := 2 * r.Intn(289)
			end := decodeQuads(&a, table, &got, i)
			for ; i <= 572 && b.pos < b.end; i += 4 {
				q := quads[table][b.peek()>>22]
				if b.pos+q.bits > b.end {
					break
				}
				b.pos += q.bits
				copy(want[i:], q.v[:])
			}
			if got != want || a.pos != b.pos || end != i {
				t.Fatalf("table %d trial %d", table, n)
			}
		}
	}
}

func TestQuadSigns(t *testing.T) {
	for table := range quads {
		for i, q := range quads[table] {
			b := cursor{data: []byte{byte(i >> 2), byte(i << 6)}, end: 10}
			v := 0
			if table == 0 {
				v = quad.tree.read(&b)
			} else {
				v = 15 - b.take(4)
			}
			for k, got := range q.v {
				if want := b.value(v>>(3-k)&1, 0); got != want {
					t.Fatalf("table %d prefix %d lane %d: %g want %g", table, i, k, got, want)
				}
			}
			if b.bad || b.pos != q.bits {
				t.Fatalf("table %d prefix %d", table, i)
			}
		}
	}
}

func TestBatch(t *testing.T) {
	r := rand.New(rand.NewSource(10))
	for _, book := range []int{1, 2, 3, 5, 6, 7, 8, 9, 10, 11, 12, 13, 15, 16, 24} {
		for n := 0; n < 200; n++ {
			var buf [64]byte
			r.Read(buf[:])
			a := cursor{data: buf[:], pos: n % 8, end: 8 + n*2}
			b := a
			var got, want [64]float64
			w := 0
			if book >= 16 {
				w = extension[n%16]
			}
			pairs[book].batch(&a, w, got[:])
			for i := 0; i < len(want) && !b.bad; i += 2 {
				v := pairs[book].tree.read(&b)
				want[i] = b.value(v>>4, w)
				want[i+1] = b.value(v&15, w)
			}
			if a.bad != b.bad || a.pos != b.pos || got != want {
				t.Fatalf("book %d trial %d", book, n)
			}
		}
	}
}
func FuzzFrame(f *testing.F) {
	for _, h := range [][]byte{{255, 251, 144, 192}, {255, 243, 144, 112}, {255, 227, 152, 0}} {
		f.Add(h, make([]byte, 40))
	}
	f.Fuzz(func(t *testing.T, h, payload []byte) {
		if len(h) < 4 {
			return
		}
		var packet [1441]byte
		copy(packet[:4], h)
		packet[0] = 255
		packet[1] = packet[1]&25 | 0xe2
		copy(packet[4:], payload)
		r, e := Open(bytes.NewReader(packet[:]))
		if e != nil {
			return
		}
		var tmp [4608]byte
		r.Read(tmp[:])
	})
}
