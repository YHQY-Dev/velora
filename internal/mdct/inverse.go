// Package mdct provides an unnormalized inverse modified cosine transform.
package mdct

import (
	"math"
	"math/bits"
	"math/cmplx"
	"sync"
)

// Accelerated identifies the arithmetic path for persisted decoder history.
func Accelerated() bool { return accelerated }

// Plan owns its scratch space. Use one per stream and block size.
type Plan struct {
	*basis
	work []complex128
}

type basis struct {
	roots, twist []complex128
	order        []int
	phase        [][4]complex128
	triple       [][2]complex128
}

// Cache only the finite set of legal codec sizes. Streams never share work.
var bases [17]struct {
	once sync.Once
	b    *basis
}

// New accepts powers of two from 4 through 4096 and CELT sizes 120, 240, 480, 960.
func New(n int) *Plan {
	b := coefficients(n)
	return &Plan{basis: b, work: make([]complex128, n/2)}
}

// Pair shares scratch between mutually exclusive short and long windows.
func Pair(short, long int) [2]*Plan {
	work := make([]complex128, long/2)
	pair := [2]Plan{{coefficients(short), work[:short/2]}, {coefficients(long), work}}
	return [2]*Plan{&pair[0], &pair[1]}
}

// CELTPlans share scratch within a single serial CELT synthesis path.
func CELTPlans() (plans [4]*Plan) {
	work := make([]complex128, 480)
	var storage [4]Plan
	for i := range plans {
		n := 120 << i
		storage[i] = Plan{basis: coefficients(n), work: work[:n/2]}
		plans[i] = &storage[i]
	}
	return
}

func coefficients(n int) *basis {
	var i int
	switch n {
	case 120, 240, 480, 960:
		i = 13 + bits.TrailingZeros(uint(n/120))
	default:
		if n < 4 || n > 4096 || n&(n-1) != 0 {
			panic("invalid transform size")
		}
		i = bits.TrailingZeros(uint(n))
	}
	entry := &bases[i]
	entry.once.Do(func() { entry.b = newBasis(n) })
	return entry.b
}

func newBasis(n int) *basis {
	m := n / 2
	p := &basis{twist: make([]complex128, m), order: make([]int, m)}
	span := m
	if m%15 == 0 {
		span = m / 15
		// Store the factors in butterfly order. This also removes
		// strided phase indexing from both mixed-radix passes.
		root := func(i int) complex128 { return cmplx.Rect(1, 2*math.Pi*float64(i)/float64(m)) }
		p.phase = make([][4]complex128, 3*span)
		for i := range p.phase {
			p.phase[i] = [4]complex128{root(i), root(2 * i), root(3 * i), root(4 * i)}
		}
		p.triple = make([][2]complex128, span)
		for i := range p.triple {
			p.triple[i] = [2]complex128{root(5 * i), root(10 * i)}
		}
	}
	for j := 0; j < m; j++ {
		block := 0
		if p.phase != nil {
			block = j%5*3 + j%15/5
		}
		p.order[j] = block*span + int(bits.Reverse(uint(j/(m/span)))>>(bits.UintSize-bits.Len(uint(span-1))))
		p.twist[j] = cmplx.Rect(1, math.Pi/float64(n)*(float64(j)+.125))
	}
	p.roots = make([]complex128, span)
	// Contiguous stage roots avoid strided loads in the butterfly loop.
	for h := 1; h < span; h *= 2 {
		for j := 0; j < h; j++ {
			p.roots[h+j] = cmplx.Rect(1, math.Pi*float64(j)/float64(h))
		}
	}
	return p
}

// CELT sizes leave factors of three and five after radix two. Rotate
// each input once and share symmetric sums between conjugate roots.
// Pure imaginary factors in the CELT butterflies only swap and scale
// components. Avoid a general complex multiplication by (0 + ki).
func imaginaryScale(x complex128, k float64) complex128 { return complex(-imag(x)*k, real(x)*k) }

func (p *Plan) combine(h int) {
	w := p.work
	for base := 0; base < len(w); base += 3 * h {
		a0, b0, c0 := w[base:base+h], w[base+h:base+2*h], w[base+2*h:base+3*h]
		for i := range a0 {
			r := &p.triple[i]
			a, b, c := a0[i], b0[i]*r[0], c0[i]*r[1]
			sum := b + c
			u, v := a-.5*sum, imaginaryScale(b-c, .8660254037844386)
			a0[i], b0[i], c0[i] = a+sum, u+v, u-v
		}
	}
	h *= 3
	a0, b0, c0, d0, e0 := w[:h], w[h:2*h], w[2*h:3*h], w[3*h:4*h], w[4*h:5*h]
	for i := range a0 {
		r := &p.phase[i]
		a, b, c, d, e := a0[i], b0[i]*r[0], c0[i]*r[1], d0[i]*r[2], e0[i]*r[3]
		s, t := b+e, c+d
		u, v := b-e, c-d
		const c1, c2 = .30901699437494745, -.80901699437494745
		const s1, s2 = .9510565162951535, .5877852522924731
		x, y := a+c1*s+c2*t, a+c2*s+c1*t
		z, q := imaginaryScale(u, s1)+imaginaryScale(v, s2), imaginaryScale(u, s2)-imaginaryScale(v, s1)
		a0[i], b0[i], c0[i], d0[i], e0[i] = a+s+t, x+z, y+q, y-q, x-z
	}
}

func (p *Plan) Inverse(in, out []float64) {
	// Pair even and reversed odd inputs. The real and imaginary parts of
	// the rotated FFT give the even and reversed odd DCT-IV coefficients.
	w := p.work
	m := len(w)
	n := 2 * m
	if vectorFinish && accelerated && m%2 == 0 && len(in) >= n {
		rotate(&w[0], &p.twist[0], &in[0], &p.order[0], m)
	} else {
		for i, j := range p.order {
			w[j] = complex(in[2*i], -in[n-1-2*i]) * p.twist[i]
		}
	}
	span := m
	if p.phase != nil {
		span /= 15
	}
	// Fuse the first two stages while each group is still in registers.
	// Use the same rounded root as the general butterfly.
	if span == 2 {
		w[0], w[1] = w[0]+w[1], w[0]-w[1]
	} else {
		root := p.roots[3]
		for i := 0; i < m; i += 4 {
			a, b, c, d := w[i], w[i+1], w[i+2], w[i+3]
			x, y, u, v := a+b, a-b, c+d, (c-d)*root
			w[i], w[i+1], w[i+2], w[i+3] = x+u, y+v, x-u, y-v
		}
	}
	for h := 4; h < span; h *= 2 {
		roots := p.roots[h : 2*h]
		if accelerated {
			stage(&w[0], &roots[0], h, m)
			continue
		}
		for base := 0; base < m; base += 2 * h {
			a, b := w[base:base+h], w[base+h:base+2*h]
			for j, r := range roots {
				x, y := a[j], b[j]*r
				a[j], b[j] = x+y, x-y
			}
		}
	}
	if p.phase != nil {
		p.combine(span)
	}
	if vectorFinish && accelerated && m%4 == 0 && len(out) >= 2*n {
		finish(&w[0], &p.twist[0], &out[0], m)
		return
	}
	// Place the negated, reversed DCT in the middle, then reflect its ends.
	for i, x := range w {
		v := x * p.twist[i]
		out[m+n-1-2*i] = -real(v)
		out[m+2*i] = -imag(v)
	}
	for i := 0; i < m; i++ {
		out[i] = -out[n-1-i]
		out[2*n-1-i] = out[n+i]
	}
}
