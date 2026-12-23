package opus

import "testing"

func TestRange(t *testing.T) {
	// Equiprobable bits reproduce the input MSB first, even across refills.
	data := []byte{0xa6, 0x35, 0xc1, 0x94, 0xe8, 0x42, 0xdd, 0xb7}
	r := NewRange(data)
	if r.Tell() != 1 {
		t.Fatal(r)
	}
	for i := 0; i < 40; i++ {
		want := data[i/8]>>(7-i%8)&1 != 0
		var got bool
		switch i % 3 {
		case 0:
			got = r.Bit(1)
		case 1:
			got = r.Uniform(2) != 0
		case 2:
			got = r.Symbol([]uint16{128, 256}) == 1
		}
		if got != want || r.Tell() != i+2 {
			t.Fatal(i, r)
		}
	}
	if r.Raw(3) != 7 || r.Raw(10) != 0x3b6 || r.Invalid() {
		t.Fatal(r)
	}
}
func TestRangeSkew(t *testing.T) {
	for v := 0; v < 256; v++ {
		r := NewRange([]byte{byte(v), 0, 0, 0})
		s := r
		want := v >= 224
		if r.Bit(3) != want || s.Symbol([]uint16{0, 7, 8}) != 1+v/224 || r.span != s.span || r.value != s.value {
			t.Fatal(v, r, s)
		}
	}
	r := NewRange([]byte{0xff, 0xff, 0xff, 0xff})
	if r.Uniform(257) != 256 || !r.Invalid() {
		t.Fatal(r)
	}
}
