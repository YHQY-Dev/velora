package aac

import (
	"encoding/binary"
	mbits "math/bits"
)

type bits struct {
	data []byte
	pos  int
	bad  bool
}

func (b *bits) read(n int) int {
	if b.bad || n < 0 || n > 24 || b.pos+n > 8*len(b.data) {
		b.bad = true
		return 0
	}
	i := b.pos / 8
	var word uint32
	if i+4 <= len(b.data) {
		word = binary.BigEndian.Uint32(b.data[i:])
	} else {
		for j, v := range b.data[i:] {
			word |= uint32(v) << (24 - 8*j)
		}
	}
	v := word << (b.pos & 7) >> (32 - n)
	b.pos += n
	return int(v)
}
func (b *bits) skip(n int) {
	if n < 0 || b.pos+n > 8*len(b.data) {
		b.bad = true
		return
	}
	b.pos += n
}

// Each Annex A entry stores the code length above its nine-bit symbol.
// Sorting by binary fraction lets us reconstruct every code cumulatively.
type codebook struct {
	nodes [][2]int
	head  [256]int
}

var books [12]codebook

// Spectral prefixes include sign bits. For book 11 a signed 16 marks
// a variable-width escape payload that follows both signs.
// A zero length defers to the tree, including for truncated packets.
type vectorPrefix struct {
	values [4]int8
	length uint8
}

const prefixBits = 13

var vectors [11][1 << prefixBits]vectorPrefix

func init() {
	for i, order := range trees {
		c := &books[i]
		c.nodes = make([][2]int, 1, len(order))
		next := 0
		for _, entry := range order {
			n := int(entry >> 9)
			id := int(entry & 511)
			node := 0
			for j := 0; j < n; j++ {
				bit := next >> (19 - j) & 1
				if j == n-1 {
					c.nodes[node][bit] = ^id
					break
				}
				if c.nodes[node][bit] == 0 {
					c.nodes[node][bit] = len(c.nodes)
					c.nodes = append(c.nodes, [2]int{})
				}
				node = c.nodes[node][bit]
			}
			next += 1 << (20 - n)
		}
		if next != 1<<20 {
			panic("invalid AAC prefix space")
		}
		for key := range c.head {
			node := 0
			for j := 7; j >= 0; j-- {
				node = c.nodes[node][key>>j&1]
				if node < 0 {
					c.head[key] = node*16 + j
					break
				}
				if j == 0 {
					c.head[key] = node * 16
				}
			}
		}
		if i == 0 {
			continue
		}
		size := 2
		if i <= 4 {
			size = 4
		}
		for j := range vectors[i-1] {
			b := bits{data: []byte{byte(j >> (prefixBits - 8)), byte(j << (16 - prefixBits))}}
			var dst [4]int16
			b.signedVector(i, dst[:size])
			if !b.bad && b.pos <= prefixBits {
				p := &vectors[i-1][j]
				p.length = uint8(b.pos)
				for k, v := range dst {
					p.values[k] = int8(v)
				}
			}
		}
	}
}
func (b *bits) symbol(id int) int {
	c := &books[id]
	node := 0
	if b.pos+8 <= 8*len(b.data) {
		v := c.head[b.read(8)]
		b.pos -= v & 15
		node = v >> 4
	}
	for node >= 0 && !b.bad {
		node = c.nodes[node][b.read(1)]
	}
	if b.bad {
		return 0
	}
	return ^node
}

// Decode a whole scalefactor band against one codebook. A complete
// prefix includes all sign bits; long escapes still use the checked tree.
func (b *bits) vectors(id int, dst []int16) {
	table := &vectors[id-1]
	step := 2
	if id <= 4 {
		step = 4
	}
	pos := b.pos
	for len(dst) > 0 {
		if i := pos >> 3; i+4 <= len(b.data) {
			key := binary.BigEndian.Uint32(b.data[i:]) << (pos & 7) >> (32 - prefixBits)
			p := &table[key]
			if p.length != 0 {
				pos += int(p.length)
				dst[0], dst[1] = int16(p.values[0]), int16(p.values[1])
				if step == 4 {
					dst[2], dst[3] = int16(p.values[2]), int16(p.values[3])
				} else if id == 11 && (dst[0] == 16 || dst[0] == -16 || dst[1] == 16 || dst[1] == -16) {
					b.pos = pos
					b.escapes(dst[:2])
					if b.bad {
						return
					}
					pos = b.pos
				}
				dst = dst[step:]
				continue
			}
		}
		b.pos = pos
		b.vectorSlow(id, dst[:step])
		if b.bad {
			return
		}
		pos = b.pos
		dst = dst[step:]
	}
	b.pos = pos
}
func (b *bits) signedVector(id int, dst []int16) {
	v := b.symbol(id)
	base := [12]int{0, 3, 3, 3, 3, 9, 9, 8, 8, 13, 13, 17}[id]
	signed := id <= 2 || id == 5 || id == 6
	for j := len(dst) - 1; j >= 0; j-- {
		dst[j] = int16(v % base)
		v /= base
		if signed {
			dst[j] -= int16(base / 2)
		}
	}
	if signed {
		return
	}
	for j, x := range dst {
		if x != 0 && b.read(1) != 0 {
			dst[j] = -x
		}
	}
}
func (b *bits) vectorSlow(id int, dst []int16) {
	b.signedVector(id, dst)
	if id == 11 {
		b.escapes(dst)
	}
}
func (b *bits) escapes(dst []int16) {
	for j, x := range dst {
		if x == 16 || x == -16 {
			// At most eight unary ones, a zero and twelve payload bits.
			// Four source bytes cover this even when seven bits were consumed.
			if i := b.pos >> 3; !b.bad && i+4 <= len(b.data) {
				word := binary.BigEndian.Uint32(b.data[i:]) << (b.pos & 7)
				ones := mbits.LeadingZeros32(^word)
				if ones > 8 {
					b.pos += 9
					b.bad = true
					return
				}
				width := 4 + ones
				payload := word << (ones + 1) >> (32 - width)
				dst[j] = (x / 16) * (1<<width | int16(payload))
				b.pos += ones + 1 + width
				continue
			}
			n := 4
			for b.read(1) != 0 {
				n++
				if n > 12 {
					b.bad = true
					return
				}
			}
			dst[j] = (x / 16) * (1<<n | int16(b.read(n)))
		}
	}
}
