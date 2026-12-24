package mdct

import (
	"math"
	"math/rand"
	"strconv"
	"testing"
)

// Include both power-of-two and CELT mixed-radix transforms. Plan
// construction and the shared twiddle cache are outside the hot loop.
func BenchmarkInverse(b *testing.B) {
	for _, n := range []int{120, 128, 480, 960, 1024, 2048} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			p := New(n)
			in, out := make([]float64, n), make([]float64, 2*n)
			for i := range in {
				in[i] = math.Sin(float64(i) * 0.037)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				p.Inverse(in, out)
			}
		})
	}
}

func TestSharedBasisPrivateWork(t *testing.T) {
	for _, n := range []int{32, 64, 128, 256, 512, 1024, 2048, 4096, 120, 240, 480, 960} {
		n := n
		t.Run("concurrent", func(t *testing.T) {
			t.Parallel()
			a, b := New(n), New(n)
			if a.basis != b.basis || &a.work[0] == &b.work[0] || len(a.twist) != n/2 {
				t.Fatalf("invalid sharing for n=%d", n)
			}
		})
	}
}

func TestDefinition(t *testing.T) {
	r := rand.New(rand.NewSource(8))
	for _, n := range []int{32, 64, 128, 256, 512, 1024, 2048, 4096, 120, 240, 480, 960} {
		plan := New(n)
		x, y := make([]float64, n), make([]float64, 2*n)
		for rep := 0; rep < 2; rep++ {
			for i := range x {
				x[i] = r.Float64() - .5
			}
			plan.Inverse(x, y)
			for i := 0; i < 2*n; i += 1 + n/53 {
				want := 0.
				for k, v := range x {
					want += v * math.Cos(math.Pi/float64(n)*(float64(i)+.5+float64(n)/2)*(float64(k)+.5))
				}
				if math.Abs(want-y[i]) > 1e-9 {
					t.Fatal(n, i, y[i], want)
				}
			}
		}
	}
}
