package aac

import "encoding/binary"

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
func (b *bits) vector(id int, dst []int) {
	v := b.symbol(id)
	base := [12]int{0, 3, 3, 3, 3, 9, 9, 8, 8, 13, 13, 17}[id]
	signed := id <= 2 || id == 5 || id == 6
	for j := len(dst) - 1; j >= 0; j-- {
		dst[j] = v % base
		v /= base
		if signed {
			dst[j] -= base / 2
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
	if id == 11 {
		for j, x := range dst {
			if x == 16 || x == -16 {
				n := 4
				for b.read(1) != 0 {
					n++
					if n > 12 {
						b.bad = true
						return
					}
				}
				dst[j] = (x / 16) * (1<<n | b.read(n))
			}
		}
	}
}
