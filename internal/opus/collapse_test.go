package opus

import "testing"

func TestCollapseUsesCodedMask(t *testing.T) {
	// After rotation, a coded sub-block can be numerically silent and a
	// collapsed one can contain energy. Only the latter consumes noise.
	l := layout{lm: 2, ch: 1, end: 1}
	l.bands[0].width = 4
	l.active[0][0] = 0b1101
	var x [2][960]float64
	x[0][1], x[0][2] = 1, 1
	var s transform
	s.repair(&l, &x)
	if l.seed != 1013904223 || x[0][0] != 0 || x[0][3] != 0 || x[0][1] == 0 || x[0][1] == x[0][2] {
		t.Fatal(l.seed, x[0][:4])
	}
}
