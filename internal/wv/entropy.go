package wv

import (
	"math"
	"math/bits"
)

type bitstream struct {
	data []byte
	pos  int
	bad  bool
}

func (b *bitstream) read(n int) uint32 {
	if n < 0 || n > 32 || b.pos+n > 8*len(b.data) {
		b.bad = true
		return 0
	}
	if i := b.pos >> 3; len(b.data)-i >= 8 {
		word := le.Uint64(b.data[i:]) >> uint(b.pos&7)
		b.pos += n
		return uint32(word) & ((1 << n) - 1)
	}
	var x uint64
	shift := b.pos % 8
	for i := 0; i < n+shift; i += 8 {
		x |= uint64(b.data[b.pos/8+i/8]) << i
	}
	b.pos += n
	return uint32(x>>shift) & ((1 << n) - 1)
}
func (b *bitstream) unary(limit int) int {
	// A 64-bit window includes both the longest legal run and its stop bit.
	if i := b.pos >> 3; len(b.data)-i >= 8 {
		ones := bits.TrailingZeros64(^(le.Uint64(b.data[i:]) >> uint(b.pos&7)))
		if ones <= limit {
			b.pos += ones + 1
			return ones
		}
		b.pos += limit + 1
		b.bad = true
		return 0
	}
	for i := 0; i <= limit; i++ {
		if b.read(1) == 0 {
			return i
		}
	}
	b.bad = true
	return 0
}
func (b *bitstream) extended() int {
	n := b.unary(31)
	if n < 2 {
		return n
	}
	return 1<<(n-1) | int(b.read(n-1))
}

// truncated binary: only the upper part of the alphabet needs a final bit.
func (b *bitstream) bounded(size uint32) uint32 {
	if size <= 1 {
		return 0
	}
	n := bits.Len32(size - 1)
	cut := uint32(1<<n) - size
	x := b.read(n - 1)
	if x < cut {
		return x
	}
	return x*2 + b.read(1) - cut
}
func expand(u uint16) int32 {
	if int16(u) < 0 {
		if u == 32768 {
			return 0
		}
		return -expand(-u)
	}
	sig := int32(math.Round(256 * math.Exp2(float64(u&255)/256)))
	e := int(u>>8) - 9
	if e < 0 {
		return sig >> (-e)
	}
	return sig << e
}

type medians [3]uint32

func (m *medians) interval(zone int) (uint32, uint32) {
	// The three adaptation rates are powers of two. Keep each divisor
	// constant so the hot entropy loop needs no variable division.
	a := 1 + m[0]/16
	if zone == 0 {
		m[0] -= 2 * ((m[0] + 126) / 128)
		return 0, a
	}
	m[0] += 5 * ((m[0] + 128) / 128)
	b := 1 + m[1]/16
	if zone == 1 {
		m[1] -= 2 * ((m[1] + 62) / 64)
		return a, b
	}
	m[1] += 5 * ((m[1] + 64) / 64)
	c := 1 + m[2]/16
	if zone == 2 {
		m[2] -= 2 * ((m[2] + 30) / 32)
	} else {
		m[2] += 5 * ((m[2] + 32) / 32)
	}
	return a + b + uint32(zone-2)*c, c
}

type entropy struct {
	fix *correction
	bitstream
	hybrid       hybrid
	levels       [2]medians
	carry, zeros int
}

func (e *entropy) sample(ch int) int32 {
	if e.fix != nil {
		e.fix.diff[ch] = 0
	}
	if e.zeros > 0 {
		if e.hybrid.bitrate {
			e.hybrid.observe(ch, 0)
		}
		e.zeros--
		if e.zeros == 0 {
			e.zeros = -1
		}
		return 0
	}
	if e.zeros == 0 && e.carry == 0 && e.levels[0][0] < 2 && e.levels[1][0] < 2 {
		n := e.extended()
		if n > 0 {
			if e.hybrid.bitrate {
				e.hybrid.observe(ch, 0)
			}
			e.levels = [2]medians{}
			e.zeros = n - 1
			if n == 1 {
				e.zeros = -1
			}
			return 0
		}
	}
	e.zeros = 0
	zone := 0
	if e.carry >= 0 {
		ones := e.unary(16)
		if ones == 16 {
			ones += e.extended()
		}
		zone = ones/2 + e.carry
		e.carry = 2*(ones&1) - 1
	} else {
		e.carry = 0
	}
	base, size := e.levels[ch].interval(zone)
	var x int32
	if e.hybrid.channels > 0 {
		x = int32(e.midpoint(ch, base, size))
		if e.hybrid.bitrate {
			e.hybrid.observe(ch, uint32(x))
		}
	} else {
		x = int32(base + e.bounded(size))
	}
	if e.read(1) == 0 {
		return x
	}
	if e.fix != nil {
		e.fix.diff[ch] = -e.fix.diff[ch]
	}
	return ^x
}
