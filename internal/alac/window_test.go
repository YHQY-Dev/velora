package alac

import "testing"

func TestMSBWindow(t *testing.T) {
	p := []byte{0x10, 0x38, 0xbe, 0xa5, 0xff, 0xff, 0x82, 0x0d, 0xf1, 0x45, 0x4a, 0x2b, 0xe9, 0x9a, 0x62, 0x11}
	for start := 0; start <= len(p)*8; start++ {
		for n := 0; n <= 33; n++ {
			b := cursor{p: p, bit: start}
			got := b.get(n)
			if start+n > len(p)*8 {
				if !b.bad || b.bit != start {
					t.Fatal("truncated", start, n)
				}
				continue
			}
			var want int64
			for i := start; i < start+n; i++ {
				want = want*2 + int64(p[i>>3]>>uint(7-i%8)&1)
			}
			if b.bad || got != want || b.bit != start+n {
				t.Fatal(start, n, got, want)
			}
		}
	}
}

func TestRiceWindow(t *testing.T) {
	for shift := 0; shift < 8; shift++ {
		for ones := 0; ones <= 9; ones++ {
			for k := 1; k <= 14; k++ {
				p := [10]byte{0xff, 0xff, 0xa5, 0x87, 0x64, 0x13, 0xb4, 0x0d, 0xff, 0xff}
				stop := shift + ones
				p[stop/8] &^= 1 << uint(7-stop%8)
				b := cursor{p: p[:], bit: shift}
				got := b.rice(k, 33)
				ref := cursor{p: p[:], bit: shift}
				var want int64
				for want < 9 && ref.get(1) != 0 {
					want++
				}
				if want == 9 {
					want = ref.get(33)
				} else if k != 1 {
					v := ref.get(k)
					want = (want << k) - want
					if v < 2 {
						ref.bit--
					} else {
						want += v - 1
					}
				}
				if b.bad || got != want || b.bit != ref.bit {
					t.Fatal(shift, ones, k, got, want, b.bit, ref.bit)
				}
			}
		}
	}
}
