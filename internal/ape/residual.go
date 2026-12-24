// Package ape decodes independently coded Monkey's Audio 3.99 frames.
package ape

import "github.com/YHQY-Dev/velora/v2/internal/fault"

var invalid = fault.Invalid("velora: corrupt Monkey's Audio frame")
var unsupported = fault.Feature("velora: unsupported Monkey's Audio format")

// Cumulative counts in a 16-bit alphabet; after symbol 18 every bin has width one.
var edges = [...]uint32{0, 19578, 36160, 48417, 56323, 60899, 63265, 64435, 64971, 65232, 65351, 65416, 65447, 65466, 65476, 65482, 65485, 65488, 65490}

type code struct {
	data     []byte
	offset   int
	lo, span uint32
	bad      bool
}

// Bytes within a little endian word are consumed most significant first.
func (c *code) next() uint32 {
	if c.offset >= len(c.data) {
		if c.offset >= len(c.data)+4 {
			c.bad = true
		}
		c.offset++
		return 0
	}
	x := c.data[c.offset^3]
	c.offset++
	return uint32(x)
}
func (c *code) word() uint32 { return c.next()<<24 | c.next()<<16 | c.next()<<8 | c.next() }
func (c *code) get(total uint32) uint32 {
	for c.span <= 1<<23 {
		if c.span == 0 {
			c.bad = true
			return 0
		}
		c.span <<= 8
		c.lo = c.lo<<8 | c.next()
	}
	c.span /= total
	if c.span == 0 {
		c.bad = true
		return 0
	}
	v := (c.lo >> 1) / c.span
	if v >= total {
		c.bad = true
		return 0
	}
	c.lo -= 2 * v * c.span
	return v
}
func (c *code) residual(avg *uint32) int32 {
	v := c.get(65536)
	var q uint32
	if v >= 65490 {
		q = v - 65490 + 18
	} else {
		for edges[q+1] <= v {
			q++
		}
		c.lo += 2 * (v - edges[q]) * c.span
		c.span *= edges[q+1] - edges[q]
	}
	if q == 63 {
		q = c.get(65536)<<16 | c.get(65536)
	}
	p := *avg >> 5
	if p == 0 {
		p = 1
	}
	var k uint
	for p>>k > 65535 {
		k++
	}
	var r uint32
	if k == 0 {
		r = c.get(p)
	} else {
		r = c.get((p>>k)+1)<<k | c.get(1<<k)
	}
	x := q*p + r
	*avg += ((x + 1) >> 1) - ((*avg + 16) >> 5)
	if x&1 == 0 {
		return -int32(x >> 1)
	}
	return int32((x >> 1) + 1)
}
