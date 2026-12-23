// Package layer3 implements MPEG Layer III decoding.
package layer3

import (
	"encoding/binary"
	"math"
)

type cursor struct {
	data     []byte
	pos, end int
	bad      bool
}

func (b *cursor) take(n int) int {
	if b.pos+n > b.end {
		b.bad = true
		return 0
	}
	if n == 0 {
		return 0
	}
	v := b.peek()
	b.pos += n
	return int(v >> uint(32-n))
}
func (b *cursor) peek() uint32 {
	i := b.pos >> 3
	s := uint(b.pos & 7)
	if i+4 <= len(b.data) {
		return binary.BigEndian.Uint32(b.data[i:]) << s
	}
	var v uint32
	for j := i; j < len(b.data); j++ {
		v |= uint32(b.data[j]) << uint(24-8*(j-i))
	}
	return v << s
}

// A node stores two branches. Negative branches are complemented symbols.
type tree [][2]int

func (t *tree) add(code, n, v int) {
	if len(*t) == 0 {
		*t = append(*t, [2]int{})
	}
	p := 0
	for i := n - 1; i >= 0; i-- {
		s := code >> i & 1
		if i == 0 {
			(*t)[p][s] = ^v
			return
		}
		if (*t)[p][s] == 0 {
			(*t)[p][s] = len(*t)
			*t = append(*t, [2]int{})
		}
		p = (*t)[p][s]
	}
}
func (t tree) read(b *cursor) int {
	p := 0
	for p >= 0 && !b.bad {
		p = t[p][b.take(1)]
	}
	if b.bad {
		return 0
	}
	return ^p
}

// Resolve nine bits at once. Longer codes share a secondary table per
// prefix, sized to the deepest leaf, not the global 19-bit maximum.
type entry struct {
	value       uint16
	bits, extra uint8
}
type lookup struct {
	tree
	prefix [512]entry
	direct [2048]pairCode
	suffix []entry
	fast   pairPlans
}

func (t tree) depth(p int) int {
	if p < 0 {
		return 0
	}
	a, b := t.depth(t[p][0]), t.depth(t[p][1])
	if a > b {
		return 1 + a
	}
	return 1 + b
}
func (t *lookup) build() {
	if len(t.tree) == 0 {
		return
	}
	for i := range t.prefix {
		p, n := 0, 0
		for n < 9 && p >= 0 {
			p = t.tree[p][i>>(8-n)&1]
			n++
		}
		if p < 0 {
			t.prefix[i] = entry{value: uint16(^p), bits: uint8(n)}
			continue
		}
		width := t.tree.depth(p)
		t.prefix[i] = entry{value: uint16(len(t.suffix)), extra: uint8(width)}
		for j := 0; j < 1<<width; j++ {
			q, k := p, 0
			for q >= 0 {
				q = t.tree[q][j>>(width-k-1)&1]
				k++
			}
			t.suffix = append(t.suffix, entry{value: uint16(^q), bits: uint8(9 + k)})
		}
	}
}
func (t *lookup) read(b *cursor) int {
	bits := b.peek()
	e := t.prefix[bits>>23]
	if e.extra != 0 {
		idx := (bits << 9) >> (32 - e.extra)
		e = t.suffix[int(e.value)+int(idx)]
	}
	if b.pos+int(e.bits) > b.end {
		return t.tree.read(b)
	}
	b.pos += int(e.bits)
	return int(e.value)
}

var pairs [25]lookup
var quad lookup

const maxMagnitude = 15 + (1 << 13) - 1

// Quarter-power exponents: gain >= -210, subblock attenuation <= 56,
// and a scale factor of at most 31 plus preemphasis of at most 3.
var gainTable [448]float64

func init() {
	for i := range gainTable {
		gainTable[i] = math.Exp2(float64(i-402) / 4)
	}
	for i, book := range books {
		code := 0
		for _, entry := range book {
			n := int(entry >> 8)
			pairs[i].add(code>>(19-n), n, int(entry&255))
			code += 1 << (19 - n)
		}
	}
	for v, c := range []string{"1", "0101", "0100", "00101", "0110", "000101", "00100", "000100", "0111", "00011", "00110", "000000", "00111", "000010", "000011", "000001"} {
		code := 0
		for _, s := range c {
			code = 2*code + int(s-'0')
		}
		quad.add(code, len(c), v)
	}
	for i := range pairs {
		pairs[i].build()
		if i > 0 && len(pairs[i].tree) > 0 {
			pairs[i].compile(i >= 16)
		}
	}
	quad.build()
	buildQuads()
	for i := 0; i <= maxMagnitude; i++ {
		v := math.Pow(float64(i), 4.0/3)
		signedPower[2*i], signedPower[2*i+1] = v, -v
	}
	preparePairs()
}

var extension = [16]int{1, 2, 3, 4, 6, 8, 10, 13, 4, 5, 6, 7, 8, 9, 11, 13}

func (b *cursor) value(v, width int) float64 {
	if v == 0 {
		return 0
	}
	if v == 15 {
		v += b.take(width)
	}
	return signedPower[2*v+b.take(1)]
}

type bands struct {
	long  [23]int
	short [14]int
}

var layout = [3]bands{
	{[23]int{0, 4, 8, 12, 16, 20, 24, 30, 36, 44, 52, 62, 74, 90, 110, 134, 162, 196, 238, 288, 342, 418, 576}, [14]int{0, 4, 8, 12, 16, 22, 30, 40, 52, 66, 84, 106, 136, 192}},
	{[23]int{0, 4, 8, 12, 16, 20, 24, 30, 36, 42, 50, 60, 72, 88, 106, 128, 156, 190, 230, 276, 330, 384, 576}, [14]int{0, 4, 8, 12, 16, 22, 28, 38, 50, 64, 80, 100, 126, 192}},
	{[23]int{0, 4, 8, 12, 16, 20, 24, 30, 36, 44, 54, 66, 82, 102, 126, 156, 194, 240, 296, 364, 448, 550, 576}, [14]int{0, 4, 8, 12, 16, 22, 30, 42, 58, 78, 104, 138, 180, 192}},
}

type part struct {
	length, count, gain, compress, block, pre, scale, quad int
	lines                                                  int // exclusive upper bound before antialiasing
	mixed                                                  bool
	book, sub                                              [3]int
	split                                                  [2]int
}

func parse(b *cursor, l *bands, lsf bool) part {
	width := 4
	if lsf {
		width = 9
	}
	p := part{length: b.take(12), count: b.take(9) * 2, gain: b.take(8) - 210, compress: b.take(width)}
	if p.count > 576 {
		b.bad = true
	}
	if b.take(1) != 0 {
		p.block = b.take(2)
		p.mixed = b.take(1) != 0
		if p.block == 0 {
			b.bad = true
		}
		p.book[0] = b.take(5)
		p.book[1] = b.take(5)
		for i := range p.sub {
			p.sub[i] = b.take(3)
		}
		p.split = [2]int{l.short[3] * 3, 576}
		if p.block != 2 {
			p.split[0] = l.long[8]
		}
	} else {
		for i := range p.book {
			p.book[i] = b.take(5)
		}
		a := b.take(4) + 1
		c := a + b.take(3) + 1
		if c > 22 {
			c = 22
		}
		p.split = [2]int{l.long[a], l.long[c]}
	}
	if !lsf {
		p.pre = b.take(1)
	}
	p.scale = 2 << b.take(1)
	p.quad = b.take(1)
	return p
}
func (p *part) unpack(b *cursor, x *[576]float64) bool {
	i := 0
	for r, t := range p.book {
		end := p.count
		if r < 2 && p.split[r] < end {
			end = p.split[r]
		}
		if t == 0 || i >= end {
			i = end
			continue
		}
		if t == 4 || t == 14 {
			return false
		}
		w := 0
		if t >= 16 {
			w = extension[t-16]
			t &= 24
		}
		pairs[t].batch(b, w, x[i:end])
		i = end
	}
	if b.bad {
		return false
	}
	i = decodeQuads(b, p.quad, x, i)
	p.lines = i
	if p.block == 2 {
		p.lines = 576
	}
	return true
}

var widths = [16][2]int{{0, 0}, {0, 1}, {0, 2}, {0, 3}, {3, 0}, {1, 1}, {1, 2}, {1, 3}, {2, 1}, {2, 2}, {2, 3}, {3, 1}, {3, 2}, {3, 3}, {4, 2}, {4, 3}}
var pre = [22]int{11: 1, 1, 1, 1, 2, 2, 3, 3, 3, 2, 0}

func (p *part) decode(b *cursor, l *bands, reuse int, sf *factors, out *[576]float64, lsf, intensity bool) bool {
	long, start := p.shape(lsf)
	sf.read(b, p, reuse, lsf, intensity)
	x := out
	if start != 13 {
		x = &[576]float64{}
	}
	if !p.unpack(b, x) {
		return false
	}
	if start == 13 && scaleLong(p, &l.long, &sf.long, out) {
		return true
	}
	for i := 0; i < long && l.long[i] < p.lines; i++ {
		gain := gainTable[402+p.gain-p.scale*(sf.long[i]+p.pre*pre[i])]
		lo, hi := l.long[i], l.long[i+1]
		src, dst := x[lo:hi], out[lo:hi]
		// Long-band boundaries are even at every supported rate.
		for len(src) >= 4 {
			dst[0] = src[0] * gain
			dst[1] = src[1] * gain
			dst[2] = src[2] * gain
			dst[3] = src[3] * gain
			src, dst = src[4:], dst[4:]
		}
		if len(src) == 2 {
			dst[0] = src[0] * gain
			dst[1] = src[1] * gain
		}
	}
	for i := start; i < 13; i++ {
		k := 3 * l.short[i]
		for c, s := range sf.short[i] {
			gain := gainTable[402+p.gain-8*p.sub[c]-p.scale*s]
			for j := l.short[i]; j < l.short[i+1]; j++ {
				out[j*3+c] = x[k] * gain
				k++
			}
		}
	}
	return true
}
