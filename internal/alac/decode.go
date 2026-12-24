// Package alac reconstructs Apple Lossless access units.
package alac

import (
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"github.com/YHQY-Dev/velora/v2/packets"
	"math/bits"
)

var Invalid = fault.Invalid("velora: malformed ALAC unit")
var Unsupported = fault.Feature("velora: unsupported ALAC element")

type cursor struct {
	p   []byte
	bit int
	bad bool
}

func (b *cursor) get(n int) int64 {
	if n < 0 || n > 33 || b.bit+n > len(b.p)*8 {
		b.bad = true
		return 0
	}
	// A 33-bit residual fits in one unaligned word at any bit offset.
	if i := b.bit >> 3; len(b.p)-i >= 8 {
		word := binary.BigEndian.Uint64(b.p[i:]) << uint(b.bit&7)
		b.bit += n
		return int64(word >> uint(64-n))
	}
	var x uint64
	for n > 0 {
		m := 8 - b.bit%8
		if m > n {
			m = n
		}
		x = x<<m | uint64(b.p[b.bit/8]>>(8-b.bit%8-m))&((1<<m)-1)
		n -= m
		b.bit += m
	}
	return int64(x)
}
func signed(x int64, n int) int64 { return x << (64 - n) >> (64 - n) }
func (b *cursor) rice(k, width int) int64 {
	// The prefix and payload fit in the same word even at bit offset 7.
	if i := b.bit >> 3; len(b.p)-i >= 8 && k > 0 && k <= 31 && width <= 33 {
		word := binary.BigEndian.Uint64(b.p[i:]) << uint(b.bit&7)
		q := bits.LeadingZeros64(^word)
		if q >= 9 {
			b.bit += 9 + width
			return int64(word << 9 >> uint(64-width))
		}
		b.bit += q + 1
		if k == 1 {
			return int64(q)
		}
		v := word << uint(q+1) >> uint(64-k)
		b.bit += k
		base := int64(q)<<k - int64(q)
		if v < 2 {
			b.bit--
			return base
		}
		return base + int64(v) - 1
	}
	q := int64(0)
	// Nine consecutive ones denote an escape, without a terminator.
	if i := b.bit >> 3; len(b.p)-i >= 2 {
		word := binary.BigEndian.Uint16(b.p[i:]) << uint(b.bit&7)
		q = int64(bits.LeadingZeros16(^word))
		if q >= 9 {
			q = 9
			b.bit += 9
		} else {
			b.bit += int(q) + 1
		}
	} else {
		for q < 9 && b.get(1) != 0 {
			q++
		}
	}
	if q == 9 {
		return b.get(width)
	}
	if k == 1 {
		return q
	}
	v := b.get(k)
	q = (q << k) - q
	if v < 2 {
		b.bit--
		return q
	}
	return q + v - 1
}

type predictor struct {
	mode, shift, scale, n int
	c                     [32]int64
}

func (b *cursor) residual(out []int64, p *predictor, c *packets.LosslessConfig, width int) error {
	history := int64(c.Initial)
	bias := int64(0)
	factor := int64(p.scale * c.Factor / 4)
	for i := 0; i < len(out); i++ {
		k := bits.Len64(uint64(history>>9)+3) - 1
		if k > c.Limit {
			k = c.Limit
		}
		x := b.rice(k, width) + bias
		bias = 0
		if b.bad {
			return Invalid
		}
		out[i] = (x >> 1) ^ -(x & 1)
		if x > 65535 {
			history = 65535
		} else {
			history += factor*x - (factor * history >> 9)
		}
		if history < 0 {
			return Invalid
		}
		if history < 128 && i+1 < len(out) {
			k = 8 - bits.Len64(uint64(history)) + int((history+16)>>6)
			if k > c.Limit {
				k = c.Limit
			}
			run := int(b.rice(k, 16))
			if b.bad || run > len(out)-1-i {
				return Invalid
			}
			for j := 0; j < run; j++ {
				i++
				out[i] = 0
			}
			if run < 65535 {
				bias = 1
			}
			history = 0
		}
	}
	return nil
}
func integrate(x []int64, width int) {
	for i := 1; i < len(x); i++ {
		x[i] = signed(x[i]+x[i-1], width)
	}
}
func sign(x int64) int64 {
	// Predictor residuals change sign frequently. Arithmetic right shift
	// supplies -1 for negatives, and the unsigned term distinguishes + from 0.
	return x>>63 | int64(uint64(-x)>>63)
}
func (p *predictor) restore(x []int64, width int) {
	if p.mode == 15 {
		integrate(x, width)
	}
	if p.n == 0 {
		return
	}
	if p.n == 31 || p.n >= len(x) {
		integrate(x, width)
		return
	}
	integrate(x[:p.n+1], width)
	for i := p.n + 1; i < len(x); i++ {
		base := x[i-p.n-1]
		sum := int64(1) << (p.shift - 1)
		for j := 0; j < p.n; j++ {
			sum += (x[i-1-j] - base) * p.c[j]
		}
		err := x[i]
		x[i] = signed(base+(sum>>p.shift)+err, width)
		direction := sign(err)
		for j := p.n - 1; j >= 0 && direction*err > 0; j-- {
			diff := x[i-1-j] - base
			delta := sign(diff) * direction
			p.c[j] += delta
			err -= ((diff * delta) >> p.shift) * int64(p.n-j)
		}
	}
}

// Decode writes one tightly interleaved little-endian block. Low bytes are
// stored before the compressed planes; a second cursor avoids copying them.
func Decode(data, dst []byte, c *packets.LosslessConfig, ch, n int, work []int64) error {
	b := cursor{p: data}
	// ALAC places the center first and LFE last. Scatter each element
	// directly into the interleaved PCM buffer in speaker order.
	layouts := [9][8]int{{}, {0}, {0, 1}, {2, 0, 1}, {2, 0, 1, 3}, {2, 0, 1, 3, 4}, {2, 0, 1, 4, 5, 3}, {2, 0, 1, 4, 5, 6, 3}, {2, 6, 7, 0, 1, 4, 5, 3}}
	if ch < 1 || ch > 8 || n <= 0 || n > c.Block || len(dst) < n*ch*(c.Depth/8) {
		return Invalid
	}
	for i := 0; i < ch; {
		kind := b.get(3)
		count := 1
		switch kind {
		case 0, 3:
		case 1:
			count = 2
		default:
			return Unsupported
		}
		if i+count > ch || b.bad {
			return Invalid
		}
		if err := element(&b, dst, c, ch, n, layouts[ch][i:i+count], work); err != nil {
			return err
		}
		i += count
	}
	if b.get(3) != 7 || b.bad {
		return Invalid
	}
	return nil
}

func element(b *cursor, dst []byte, c *packets.LosslessConfig, stride, n int, slots []int, work []int64) error {
	ch := len(slots)
	b.get(4)
	if b.get(12) != 0 {
		return Invalid
	}
	short := b.get(1) != 0
	low := int(b.get(2)) * 8
	raw := b.get(1) != 0
	count := c.Block
	if short {
		count = int(b.get(32))
	}
	if count != n || n <= 0 || low >= c.Depth || len(work) < n*ch || len(dst) < n*ch*(c.Depth/8) {
		return Invalid
	}
	width := c.Depth - low + ch - 1
	var shift, weight int64
	var extra cursor
	if !raw {
		if c.Limit == 0 {
			return Invalid
		}
		shift, weight = b.get(8), b.get(8)
		if weight != 0 && (shift > 31 || ch != 2) {
			return Invalid
		}
		var pred [2]predictor
		for i := 0; i < ch; i++ {
			p := &pred[i]
			p.mode = int(b.get(4))
			p.shift = int(b.get(4))
			p.scale = int(b.get(3))
			p.n = int(b.get(5))
			if p.mode != 0 && p.mode != 15 {
				return Unsupported
			}
			if p.shift == 0 && p.n != 0 && p.n != 31 {
				return Invalid
			}
			for j := 0; j < p.n; j++ {
				p.c[j] = signed(b.get(16), 16)
			}
		}
		extra = *b
		b.bit += low * n * ch
		if b.bad || b.bit > 8*len(b.p) {
			return Invalid
		}
		for i := 0; i < ch; i++ {
			plane := work[i*n : (i+1)*n]
			if e := b.residual(plane, &pred[i], c, width); e != nil {
				return e
			}
			pred[i].restore(plane, width)
		}
	} else if low != 0 {
		return Invalid
	}
	// Common interleaved stereo needs neither an extra bits cursor nor
	// a per-sample channel mapping loop.
	if !raw && low == 0 && stride == 2 && ch == 2 && slots[0] == 0 && slots[1] == 1 && c.Depth == 16 {
		for i, left := range work[:n] {
			right := work[n+i]
			if weight != 0 {
				r := left - (weight * right >> shift)
				left, right = r+right, r
			}
			binary.LittleEndian.PutUint32(dst[4*i:], uint32(uint16(left))|uint32(right)<<16)
		}
		return nil
	}
	for i := 0; i < n; i++ {
		if weight != 0 {
			r := work[i] - (weight * work[n+i] >> shift)
			work[i], work[n+i] = r+work[n+i], r
		}
		for j := 0; j < ch; j++ {
			var v int64
			if raw {
				v = b.get(c.Depth)
			} else {
				v = work[j*n+i]<<low | extra.get(low)
			}
			off := (i*stride + slots[j]) * (c.Depth / 8)
			for k := 0; k < c.Depth; k += 8 {
				dst[off+k/8] = byte(v >> k)
			}
		}
	}
	if b.bad || extra.bad {
		return Invalid
	}
	return nil
}
