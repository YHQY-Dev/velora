// Package opus implements the entropy primitives shared by SILK and CELT.
package opus

import (
	"encoding/binary"
	"math/bits"
)

// Range decodes one frame. The front stream is arithmetic coded, while
// raw CELT bits grow backwards from the last byte (RFC 6716 section 4.1).
type Range struct {
	data        []byte
	span, value uint32
	front, tail int
	bad         bool
}

func NewRange(frame []byte) Range {
	r := Range{data: frame, span: 128}
	r.value = 127 - r.octet(0)>>1
	r.normalize()
	return r
}
func (r *Range) octet(i int) uint32 {
	if i >= len(r.data) {
		return 0
	}
	return uint32(r.data[i])
}
func (r *Range) normalize() {
	for r.span <= 1<<23 {
		next := (r.octet(r.front)&1)<<7 | r.octet(r.front+1)>>1
		r.value = r.value<<8 | (255 - next)
		r.span <<= 8
		r.front++
	}
}

// Tell counts whole bits conservatively, including the termination bit.
func (r *Range) Tell() int     { return 8*(r.front+1) + r.tail - bits.Len32(r.span) + 1 }
func (r *Range) Invalid() bool { return r.bad || r.Tell() > 8*len(r.data) }
func (r *Range) rank(total uint32) (uint32, uint32) {
	unit := r.span / total
	q := r.value / unit
	if q >= total {
		return 0, unit
	}
	return total - 1 - q, unit
}
func (r *Range) update(lo, hi, total, unit uint32) {
	offset := (total - hi) * unit
	r.value -= offset
	if lo == 0 {
		r.span -= offset
	} else {
		r.span = (hi - lo) * unit
	}
	r.normalize()
}

// Symbol accepts ascending cumulative endpoints. Zero probability entries
// are permitted; the last endpoint is the total frequency.
func (r *Range) Symbol(cdf []uint16) int {
	if len(cdf) == 0 || cdf[len(cdf)-1] == 0 {
		r.bad = true
		return 0
	}
	total := uint32(cdf[len(cdf)-1])
	rank, unit := r.rank(total)
	lo := uint32(0)
	for i, v := range cdf {
		hi := uint32(v)
		if hi > total || hi < lo {
			r.bad = true
			return 0
		}
		if rank < hi {
			r.update(lo, hi, total, unit)
			return i
		}
		lo = hi
	}
	r.bad = true
	return 0
}

// Bit decodes a one with probability 2^-logp.
func (r *Range) Bit(logp uint) bool {
	if logp == 0 || logp > 23 {
		r.bad = true
		return false
	}
	cut := r.span >> logp
	one := r.value < cut
	if one {
		r.span = cut
	} else {
		r.span -= cut
		r.value -= cut
	}
	r.normalize()
	return one
}
func (r *Range) Raw(n uint) uint32 {
	if n > 32 || r.tail+int(n) > 8*len(r.data) {
		r.bad = true
		return 0
	}
	// Uniform alphabets need at most 24 raw bits, fitting in the last
	// four bytes even with an unaligned cursor.
	if end := len(r.data) - (r.tail >> 3); end >= 4 && n <= 24 {
		word := binary.BigEndian.Uint32(r.data[end-4:end]) >> uint(r.tail&7)
		r.tail += int(n)
		return word & ((1 << n) - 1)
	}
	var v uint32
	for i := uint(0); i < n; {
		shift := uint(r.tail & 7)
		take := 8 - shift
		if take > n-i {
			take = n - i
		}
		v |= uint32(r.data[len(r.data)-1-r.tail/8]>>shift) & ((1 << take) - 1) << i
		r.tail += int(take)
		i += take
	}
	return v
}

// Uniform decodes [0,total), separating the low bits for large alphabets.
func (r *Range) Uniform(total uint32) uint32 {
	if total < 2 {
		r.bad = true
		return 0
	}
	shift := bits.Len32(total-1) - 8
	if shift < 0 {
		shift = 0
	}
	count := ((total - 1) >> shift) + 1
	v, unit := r.rank(count)
	r.update(v, v+1, count, unit)
	v = v<<shift | r.Raw(uint(shift))
	if v >= total {
		r.bad = true
		return total - 1
	}
	return v
}
