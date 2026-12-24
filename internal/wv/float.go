package wv

import (
	"math"
	"math/bits"
)

type floatInfo struct{ flags, shift, exponent byte }

// Restore the IEEE representation without going through floating-point
// arithmetic: signed zero, subnormals and NaN payloads are significant.
func (f floatInfo) restore(sample int32, extra *bitstream) uint32 {
	if sample == 0 {
		if f.flags&8 == 0 {
			return 0
		}
		if extra.read(1) != 0 {
			u := extra.read(23)
			if f.exponent >= 25 {
				u |= extra.read(8) << 23
			}
			return u | extra.read(1)<<31
		}
		if f.flags&16 != 0 {
			return extra.read(1) << 31
		}
		return 0
	}
	sample <<= f.shift
	sign := uint32(sample) & 0x80000000
	if sample < 0 {
		sample = -sample
	}
	mag := uint32(sample)
	if mag == 1<<24 {
		u := sign | 0x7f800000
		if extra.read(1) != 0 {
			u |= extra.read(23)
		}
		return u
	}
	if mag == 0 || mag > 1<<24 {
		extra.bad = true
		return 0
	}
	exp := int(f.exponent)
	missing := 24 - bits.Len32(mag)
	if missing >= exp {
		missing = exp - 1
		exp = 0
	} else {
		exp -= missing
	}
	if missing > 0 {
		mag <<= missing
		switch {
		case f.flags&1 != 0 || f.flags&2 != 0 && extra.read(1) != 0:
			mag |= (1 << missing) - 1
		case f.flags&4 != 0:
			mag |= extra.read(missing)
		}
	}
	return sign | uint32(exp)<<23 | mag&0x7fffff
}

// Without a correction file the low mantissa bits and exceptional
// values are not available. Scale the signed residual at the block exponent.
func (f floatInfo) lossy(x int32) uint32 {
	exp := int(f.exponent)
	if exp == 0 {
		exp = 1
	}
	return math.Float32bits(float32(math.Ldexp(float64(x), exp-150+int(f.shift))))
}

func integerOutput(p []byte) {
	for len(p) >= 4 {
		x := float64(math.Float32frombits(le.Uint32(p)))
		var v int32
		switch {
		case math.IsNaN(x):
		case x >= 1:
			v = math.MaxInt32
		case x <= -1:
			v = math.MinInt32
		default:
			v = int32(math.RoundToEven(x * 2147483648))
		}
		le.PutUint32(p, uint32(v))
		p = p[4:]
	}
}
