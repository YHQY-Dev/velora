package layer3

import "encoding/binary"

// Each count1 code and its sign bits fit in ten bits. Store the signed
// quadruple so that no intermediate sample escapes a truncated part.
type quartet struct {
	v    [4]float64
	bits int
}

var quads [2][1024]quartet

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
	}
}

// Read a pair including sign bits from one word. The largest code is 19
// bits; sign bits plus two 13-bit extensions still fit a 64-bit load
// at any bit alignment. Short tails use the bounded cursor.
func (t *lookup) batch(b *cursor, w int, x []float64) {
	pos := b.pos
	for len(x) > 0 && b.end-pos >= 21 && pos/8+4 <= len(b.data) {
		word := binary.BigEndian.Uint32(b.data[pos/8:]) << uint(pos&7)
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
