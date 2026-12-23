package opus

import "testing"

func TestAdjacentRotations(t *testing.T) {
	for n := 1; n <= 176; n++ {
		want := make([]float64, n)
		for i := range want {
			want[i] = float64(i*i - 17)
		}
		got := append([]float64(nil), want...)
		c, s := 0.8, -0.6
		step := func(i int) { a, b := want[i], want[i+1]; want[i], want[i+1] = a*c+b*s, b*c-a*s }
		for i := 0; i < n-1; i++ {
			step(i)
		}
		for i := n - 3; i >= 0; i-- {
			step(i)
		}
		rotate(got, 1, c, s)
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("length %d at %d: %g != %g", n, i, got[i], want[i])
			}
		}
	}
}
