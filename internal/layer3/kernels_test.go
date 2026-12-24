package layer3

import (
	"math"
	"math/rand"
	"testing"
)

func TestMatrixRows(t *testing.T) {
	for _, m := range []*[16][16]float64{&even, &odd} {
		for i := range m {
			var x, got [16]float64
			x[i] = 1
			matrix(m, &x, &got)
			for k, v := range got {
				if math.Abs(v-m[i][k]) > 1e-13 {
					t.Fatalf("row %d column %d: %g want %g", i, k, v, m[i][k])
				}
			}
		}
	}
}

func TestKernels(t *testing.T) {
	rng := rand.New(rand.NewSource(87))
	var h [16][64]float64
	for i := range h {
		for j := range h[i] {
			h[i][j] = rng.NormFloat64()
		}
	}
	for head := range h {
		var got, want [32]float64
		accumulate(&h, head, &got)
		scalarWindow(&h, head, &want)
		for j := range got {
			if math.Abs(got[j]-want[j]) > 1e-9 {
				t.Fatalf("window %d/%d", head, j)
			}
		}
	}
	for n := 0; n < 64; n++ {
		var x [32]float64
		for i := range x {
			x[i] = rng.NormFloat64()
		}
		var slots [18][32]float64
		active := n % 33
		for i := active; i < 32; i++ {
			x[i] = 0
		}
		for i := range slots {
			slots[i] = x
			for j := 0; j < active; j++ {
				slots[i][j] *= float64(i+1) / 18
			}
		}
		f := filter{history: h, head: n & 15}
		var pcm [576]float64
		f.synthesize(&slots, &pcm, active)
		ref, head := h, n&15
		for i := range slots {
			head = (head - 1) & 15
			splitModulate(&slots[i], &ref[head])
			var want [32]float64
			scalarWindow(&ref, head, &want)
			for j, v := range want {
				if math.Abs(pcm[i*32+j]-v) > 1e-8 {
					t.Fatalf("active %d slot %d sample %d", active, i, j)
				}
			}
		}
		if f.head != head {
			t.Fatalf("head %d want %d", f.head, head)
		}
		for i, v := range f.history[head] {
			want := 0.
			for j, a := range x {
				want += a * math.Cos(math.Pi/64*float64((i+16)*(2*j+1)))
			}
			if math.Abs(v-want) > 1e-11 {
				t.Fatalf("modulation %d: %g vs %g", i, v, want)
			}
		}
	}
}
func TestInverse(t *testing.T) {
	for block := 0; block < 4; block++ {
		for line := 0; line < 18; line++ {
			var x [18]float64
			x[line] = 1
			var got [36]float64
			n, start, j := 36, 0, line
			if block == 2 {
				inverse6(x[:], &got)
				n, start, j = 12, 6+6*(line%3), line/3
			} else {
				longWave(&x, block, &got)
			}
			for i, v := range got {
				k := i - start
				want := 0.
				if k >= 0 && k < n {
					want = window[block][k] * math.Cos(math.Pi/float64(2*n)*float64((2*k+1+n/2)*(2*j+1)))
				}
				if math.Abs(v-want) > 1e-12 {
					t.Fatalf("block %d line %d index %d: %g != %g", block, line, i, v, want)
				}
			}
		}
	}
}
func TestHybrid(t *testing.T) {
	r := rand.New(rand.NewSource(53))
	for n := 1; n < 32; n++ {
		var x [576]float64
		for i := range x {
			x[i] = r.NormFloat64()
		}
		y := x
		antiAlias(&x, n)
		scalarAlias(&y, n)
		for i, v := range x {
			if math.Abs(v-y[i]) > 1e-13 {
				t.Fatalf("rotation %d/%d", n, i)
			}
		}
		for _, c := range []int{1, 2} {
			planes := [2][576]float64{x, y}
			var a, b [1152]float32
			packFloat(&planes, c, a[:])
			scalarFloat(&planes, c, b[:])
			if a != b {
				t.Fatalf("float channels %d", c)
			}
		}
	}
}

func TestPrefix(t *testing.T) {
	for i := -1; i < len(pairs); i++ {
		table := &quad
		if i >= 0 {
			table = &pairs[i]
		}
		if len(table.tree) == 0 {
			continue
		}
		for prefix := 0; prefix < 512; prefix++ {
			for n := 1; n <= 20; n++ {
				data := []byte{0, byte(prefix >> 1), byte(prefix<<7) | 63, 128}
				a := cursor{data: data, pos: 8, end: 8 + n}
				b := a
				v, w := table.read(&a), table.tree.read(&b)
				if v != w || a.pos != b.pos || a.bad != b.bad {
					t.Fatalf("table %d prefix %d length %d", i, prefix, n)
				}
			}
		}
	}
}
func TestLowRateFactors(t *testing.T) {
	for v := 0; v < 512; v++ {
		for _, is := range []bool{false, true} {
			for shape := 0; shape < 3; shape++ {
				kind, w := lengths(v, is)
				count, bits := 0, 0
				for i, n := range partitions[kind][shape] {
					count += n
					bits += w[i] * n
				}
				if count != [3]int{21, 36, 33}[shape] {
					t.Fatal(count)
				}
				p := part{compress: v, mixed: shape == 2}
				if shape > 0 {
					p.block = 2
				}
				b := cursor{data: make([]byte, 64), end: bits}
				var f factors
				f.read(&b, &p, 0, true, is)
				if b.bad || b.pos != bits {
					t.Fatal(v, is, shape)
				}
			}
		}
	}
}

// ISO/IEC 13818-3 reserves the all-ones value for each partition's
// scalefactor width, even when that value is a valid ratio at other widths.
func TestIntensityReservedPosition(t *testing.T) {
	p := part{compress: 216} // first partition: three bits
	var f factors
	b := cursor{data: []byte{0xe0, 0, 0}, end: 21}
	f.read(&b, &p, 0, true, true)
	if b.bad || f.long[0] != 7 || f.limit[0] != 7 {
		t.Fatal(f)
	}
	for _, mode := range []int{1, 3} {
		var x [2][576]float64
		x[0][0] = 1
		stereo(&x, p, &lowBands[0], &f, mode, true)
		a, b := 1., 0.
		if mode == 3 {
			a, b = 1/math.Sqrt2, 1/math.Sqrt2
		}
		if math.Abs(x[0][0]-a) > 1e-15 || math.Abs(x[1][0]-b) > 1e-15 {
			t.Fatalf("mode %d: %g %g", mode, x[0][0], x[1][0])
		}
	}
}

// The same position may be reserved in one partition but valid in another.
func TestIntensityPartitionWidth(t *testing.T) {
	for _, width := range []int{1, 2, 3, 4, 5} {
		for _, scale := range []int{0, 1} {
			for _, mode := range []int{1, 3} {
				limit := (1 << width) - 1
				for _, pos := range []int{limit - 1, limit} {
					var sf factors
					sf.long[0], sf.limit[0] = pos, limit
					var x [2][576]float64
					x[0][0] = 1
					stereo(&x, part{compress: scale}, &lowBands[0], &sf, mode, true)
					a, b := 1., 0.
					if pos == limit-1 {
						b = math.Pow(2, -float64(pos*(scale+1))/8)
					} else if mode == 3 {
						a, b = 1/math.Sqrt2, 1/math.Sqrt2
					}
					if math.Abs(x[0][0]-a) > 1e-14 || math.Abs(x[1][0]-b) > 1e-14 {
						t.Fatalf("width %d pos %d scale %d mode %d: %g %g", width, pos, scale, mode, x[0][0], x[1][0])
					}
				}
			}
		}
	}
}

func TestIntensityWindows(t *testing.T) {
	var x [2][576]float64
	var sf factors
	for i := range sf.max {
		sf.max[i] = [3]int{7, 7, 7}
		sf.short[i] = [3]int{0, 3, 6}
	}
	for i := range x[0] {
		x[0][i] = 1
	}
	x[1][30] = .5
	stereo(&x, part{block: 2}, &layout[0], &sf, 1, false)
	if x[1][0] != 0 || x[1][30] != .5 || x[1][48] != 1 || math.Abs(x[0][1]-.5) > 1e-9 || x[1][2] != 0 {
		t.Fatal("intensity boundary shared between windows")
	}
}
