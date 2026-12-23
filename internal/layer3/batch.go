package layer3

import (
	"encoding/binary"
)

// A direct entry includes the signs; zero length denotes a long or escape code.
type pairCode struct{ n, a, b, pad uint8 }

func (t *lookup) compile(extended bool) {
	for i := range t.direct {
		b := cursor{data: []byte{byte(i >> 3), byte(i << 5)}, end: 11}
		v := t.tree.read(&b)
		a, c := v>>4, v&15
		if extended && (a == 15 || c == 15) {
			continue
		}
		if a != 0 {
			a = 2*a + b.take(1)
		}
		if c != 0 {
			c = 2*c + b.take(1)
		}
		if !b.bad {
			t.direct[i] = pairCode{n: uint8(b.pos), a: uint8(a), b: uint8(c)}
		}
	}
}

// Table A codes a zero quartet with one bit. Skip consecutive zeros in
// one operation; the untouched spectral buffer is zero-initialized.
func decodeQuads(b *cursor, table int, x *[576]float64, i int) int {
	pos := b.pos
	lut := &quads[table]
	runs := &quadRun[table]
	for i <= 536 && pos+10 <= b.end && pos/8+8 <= len(b.data) {
		word := binary.BigEndian.Uint64(b.data[pos/8:]) << uint(pos&7)
		// Even at bit offset seven we can consume 47 bits and still
		// have a full ten-bit prefix. Reload only after crossing it.
		limit := pos + 47
		if limit > b.end-10 {
			limit = b.end - 10
		}
		for i <= 536 && pos <= limit {
			d := runs[word>>54]
			word <<= d.n
			pos += int(d.n)
			i += int(d.zeros)
			*(*[4]float64)(x[i:]) = lut[d.idx].v
			i += 4
		}
	}
	b.pos = pos
	for ; i <= 572 && b.pos < b.end; i += 4 {
		q := &lut[b.peek()>>22]
		if b.pos+q.bits > b.end {
			break
		}
		b.pos += q.bits
		*(*[4]float64)(x[i:]) = q.v
	}
	return i
}

// Each count1 code and its sign bits fit in ten bits. Store the signed
// quadruple so that no intermediate sample escapes a truncated part.
type quartet struct {
	v    [4]float64
	bits int
}

var quads [2][1024]quartet

type run struct {
	idx      uint16
	n, zeros uint8
}

var quadRun [2][1024]run

func buildQuads() {
	for table := range quads {
		for i := range quads[table] {
			q := &quads[table][i]
			b := cursor{data: []byte{byte(i >> 2), byte(i << 6)}, end: 10}
			v := 0
			if table == 0 {
				v = quad.tree.read(&b)
			} else {
				v = 15 - b.take(4)
			}
			for k := range q.v {
				if v>>(3-k)&1 != 0 {
					q.v[k] = float64(1 - 2*b.take(1))
				}
			}
			q.bits = b.pos
		}
		for i, q := range quads[table] {
			d := run{idx: uint16(i), n: uint8(q.bits)}
			if table == 0 {
				for d.n < 10 && q.bits == 1 {
					j := (i << d.n) & 1023
					q = quads[table][j]
					if int(d.n)+q.bits > 10 {
						break
					}
					d.idx = uint16(j)
					d.n += uint8(q.bits)
					d.zeros += 4
				}
			}
			quadRun[table][i] = d
		}
	}
}

// Read a pair including sign bits from one word. The largest code is 19
// bits; sign bits plus two 13-bit extensions still fit a 64-bit load
// at any bit alignment. Short tails use the bounded cursor.
func (t *lookup) batch(b *cursor, w int, x []float64) {
	if len(x) >= 4 && !b.bad {
		x = acceleratedPairs(t, b, w, x)
	}
	pos := b.pos
	for len(x) > 0 && b.end-pos >= 21 && pos/8+4 <= len(b.data) {
		word := binary.BigEndian.Uint32(b.data[pos/8:]) << uint(pos&7)
		if d := t.direct[word>>21]; d.n != 0 {
			pos += int(d.n)
			x[0], x[1] = signedPower[d.a], signedPower[d.b]
			x = x[2:]
			if len(x) > 0 && b.end-pos >= 11 {
				if next := t.direct[(word<<d.n)>>21]; next.n != 0 {
					x[0], x[1] = signedPower[next.a], signedPower[next.b]
					x = x[2:]
					pos += int(next.n)
				}
			}
			continue
		}
		e := t.prefix[word>>23]
		if e.extra != 0 {
			e = t.suffix[int(e.value)+int((word<<9)>>(32-e.extra))]
		}
		a, c := e.value>>4, e.value&15
		if w != 0 && (a == 15 || c == 15) {
			if b.end-pos < 47 || pos/8+8 > len(b.data) {
				break
			}
			bits := binary.BigEndian.Uint64(b.data[pos/8:]) << uint((pos&7)+int(e.bits))
			pos += int(e.bits)
			x[0] = escape(&bits, &pos, int(a), w)
			x[1] = escape(&bits, &pos, int(c), w)
			x = x[2:]
			continue
		}
		pos += int(e.bits)
		word <<= e.bits
		// A zero coefficient consumes no sign bit.
		na, nc := int((a+15)>>4), int((c+15)>>4)
		x[0] = signedPower[a*2+uint16(word>>31)]
		x[1] = signedPower[c*2+uint16((word<<na)>>31)]
		pos += na + nc
		x = x[2:]
	}
	b.pos = pos
	for len(x) > 0 && !b.bad {
		v := t.read(b)
		x[0] = b.value(v>>4, w)
		x[1] = b.value(v&15, w)
		x = x[2:]
	}
}

func escape(bits *uint64, pos *int, v, w int) float64 {
	if v == 0 {
		return 0
	}
	if v == 15 {
		v += int(*bits >> uint(64-w))
		*bits <<= w
		*pos += w
	}
	neg := *bits >> 63
	*bits <<= 1
	*pos += 1
	return signedPower[2*v+int(neg)]
}

var signedPower [2 * (maxMagnitude + 1)]float64
