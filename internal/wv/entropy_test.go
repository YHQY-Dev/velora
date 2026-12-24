package wv

import "testing"

func TestLSBWindow(t *testing.T) {
	data := []byte{0x82, 0x70, 0xa3, 0xff, 0xff, 0xff, 0xff, 0x81, 0x71, 0x11, 0xf1, 0xab, 0xcd, 0xef, 0x07, 0x94, 0xff}
	end := len(data) * 8
	bit := func(i int) uint32 { return uint32(data[i>>3] >> uint(i&7) & 1) }
	for start := 0; start <= end; start++ {
		for n := 0; n <= 32; n++ {
			b := bitstream{data: data, pos: start}
			x := b.read(n)
			if start+n > end {
				if !b.bad || b.pos != start {
					t.Fatal("truncated", start, n)
				}
				continue
			}
			var want uint32
			for j := 0; j < n; j++ {
				want |= bit(start+j) << j
			}
			if b.bad || x != want || b.pos != start+n {
				t.Fatal(start, n, x, want)
			}
		}
		for _, limit := range []int{16, 31} {
			b := bitstream{data: data, pos: start}
			got := b.unary(limit)
			i := start
			for i < end && i-start <= limit && bit(i) != 0 {
				i++
			}
			bad := i == end || i-start > limit
			if b.bad != bad || !bad && (got != i-start || b.pos != i+1) {
				t.Fatal(start, limit, got, b.pos, b.bad)
			}
		}
	}
}
