package tta

import "math/bits"

type bitStream struct {
	p     []byte
	value uint64
	n     uint
}

// Only refill below 27 bits (the maximum Rice parameter), so a full
// little-endian word fits without dropping any unread bits.
func (r *bitStream) fill() bool {
	if len(r.p) >= 4 {
		r.value |= uint64(le.Uint32(r.p)) << r.n
		r.p = r.p[4:]
		r.n += 32
		return true
	}
	if len(r.p) == 0 {
		return false
	}
	r.value |= uint64(r.p[0]) << r.n
	r.p = r.p[1:]
	r.n += 8
	return true
}

func (r *bitStream) take(n uint) (uint32, bool) {
	for r.n < n {
		if !r.fill() {
			return 0, false
		}
	}
	v := uint32(r.value & ((1 << n) - 1))
	r.value >>= n
	r.n -= n
	return v, true
}
func (r *bitStream) unary() (uint64, bool) {
	var q uint64
	for {
		if r.n == 0 && !r.fill() {
			return 0, false
		}
		count := uint(bits.TrailingZeros64(^r.value))
		q += uint64(count)
		if count < r.n {
			r.value >>= count + 1
			r.n -= count + 1
			return q, true
		}
		r.value, r.n = 0, 0
	}
}

type rice struct {
	k   uint
	sum uint32
}

func (s *rice) update(v uint32) {
	s.sum += v - (s.sum >> 4)
	if s.k > 0 && s.sum < 1<<(s.k+4) {
		s.k--
	} else if s.k < 27 && uint64(s.sum) > 1<<(s.k+5) {
		s.k++
	}
}

type channel struct {
	rice                   [2]rice
	last, err              int32
	weights, step, history [8]int32
}

func (c *channel) residual(r *bitStream) (int32, bool) {
	q, ok := r.unary()
	if !ok {
		return 0, false
	}
	depth := 0
	if q > 0 {
		depth = 1
		q--
	}
	k := c.rice[depth].k
	rem, ok := r.take(k)
	if !ok {
		return 0, false
	}
	v := q<<k | uint64(rem)
	if depth != 0 {
		c.rice[1].update(uint32(v))
		v += 1 << c.rice[0].k
	}
	if v > 0xffffffff {
		return 0, false
	}
	c.rice[0].update(uint32(v))
	return -int32(v>>1 ^ -(v & 1)), true
}

// The adaptive filter uses wrapping 32-bit arithmetic. Its last four taps
// track successive differences, before the fixed order-one predictor.
func (c *channel) predict(v int32, w int) int32 {
	shift := uint(10)
	if w == 2 {
		shift = 9
	}
	sum := int32(1 << (shift - 1))
	d, h := &c.step, &c.history
	direction := c.err>>31 | int32(uint32(-c.err)>>31)
	for i := range c.weights {
		c.weights[i] += direction * d[i]
		sum += c.weights[i] * h[i]
	}
	c.err = v
	v += sum >> shift
	copy(d[:4], d[1:5])
	copy(h[:4], h[1:5])
	d[4] = (h[4] >> 30) | 1
	d[5] = ((h[5] >> 30) | 1) << 1
	d[6] = ((h[6] >> 30) | 1) << 1
	d[7] = ((h[7] >> 30) | 1) << 2
	h[6], h[5], h[4], h[7] = v-h[7], -h[6], -h[5], v
	h[5] += h[6]
	h[4] += h[5]
	k := uint(5)
	if w == 1 {
		k = 4
	}
	c.last = v + c.last + ((-c.last) >> k)
	return c.last
}
