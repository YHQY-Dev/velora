package pce

import "testing"

// ADTS PCE headers, excluding the optional encoder comment. Preserve the
// distinction between pair-first and center-first programs without FFmpeg.
func TestProgramOrder(t *testing.T) {
	for _, tc := range []struct {
		header string
		want   int
	}{
		{"\xa0\x99\x00\x00\x04\x00", PairFirst | 3},
		{"\xa0\x99\x00\x80\x04\x00\x10", PairFirst | 4},
		{"\xa0\x99\x00\x80\x04\x01\x10", PairFirst | 5},
		{"\xa0\x99\x08\x80\x04\x00\x18\x80", PairFirst | 6},
		{"\xa0\x99\x09\x00\x04\x00\x18\xc8", PairFirst | 7},
		{"\xa0\x99\x00\xa0\x00\x21\x10", 6},
		{"\xa0\x99\x01\x20\x00\x21\x28\x80", BackFirst},
	} {
		data := []byte(tc.header + "\x00")
		c, f, end := Parse(data, 3)
		if c != tc.want || f != 3 || end != len(data) {
			t.Fatalf("%x: got %d,%d,%d", data, c, f, end)
		}
		for i := 0; i < len(data); i++ {
			if c, _, _ := Parse(data[:i], 3); c != 0 {
				t.Fatalf("accepted truncated PCE %x", data[:i])
			}
		}
	}
}
