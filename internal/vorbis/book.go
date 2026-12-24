// Package vorbis implements the Vorbis I packet format (Xiph.Org specification).
package vorbis

import (
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"math"
	"math/bits"
)

var ErrInvalid = fault.Invalid("velora: invalid Vorbis stream")
var ErrUnsupported = fault.Feature("velora: unsupported Vorbis feature")

type cursor struct {
	data []byte
	pos  int
	bad  bool
}

func (b *cursor) read(n int) int {
	if n < 0 || n > 32 || b.pos+n > len(b.data)*8 {
		b.bad = true
		return 0
	}
	if i := b.pos >> 3; n <= 24 && i+4 <= len(b.data) {
		v := binary.LittleEndian.Uint32(b.data[i:]) >> (b.pos & 7)
		b.pos += n
		return int(v & ((1 << n) - 1))
	}
	var v uint64
	for i, j := b.pos>>3, 0; j < n+(b.pos&7); i, j = i+1, j+8 {
		v |= uint64(b.data[i]) << j
	}
	v >>= uint(b.pos & 7)
	b.pos += n
	return int(v & ((1 << n) - 1))
}
func (b *cursor) flag() bool { return b.read(1) != 0 }
func (b *cursor) number() float64 {
	v := uint32(b.read(32))
	m := int(v & 0x1fffff)
	if v>>31 != 0 {
		m = -m
	}
	return math.Ldexp(float64(m), int(v>>21&1023)-788)
}
func ilog(n int) int { return bits.Len(uint(n)) }

type prefix struct {
	node  int32
	width uint8
}
type book struct {
	fast     [256]prefix
	dim      int
	nodes    [][2]int32
	values   []float64
	integers []int16
}

func (c *book) hasValues() bool { return c.integers != nil || c.values != nil }
func (c *book) value(i int) float64 {
	if c.integers != nil {
		return float64(c.integers[i])
	}
	return c.values[i]
}

func (c *book) symbol(b *cursor) int {
	node := 0
	if i := b.pos >> 3; !b.bad && i+1 < len(b.data) {
		key := byte((uint16(b.data[i]) | uint16(b.data[i+1])<<8) >> (b.pos & 7))
		entry := c.fast[key]
		b.pos += int(entry.width)
		node = int(entry.node)
		if node < 0 {
			return ^node
		}
		if node == 0 {
			b.bad = true
			return 0
		}
	}
	for !b.bad {
		next := int(c.nodes[node][b.read(1)])
		if next < 0 {
			return ^next
		}
		if next == 0 {
			break
		}
		node = next
	}
	b.bad = true
	return 0
}

// Group small setup allocations by element type. Each region has an
// independent capacity so a malformed tree cannot overwrite another book.
type bookStorage struct {
	lengths  []byte
	nodes    [][2]int32
	integers []int16
}

func region[T any](pool *[]T, n, chunk int) []T {
	if len(*pool) < n {
		if n > chunk/2 {
			return make([]T, n)
		}
		*pool = make([]T, chunk)
	}
	out := (*pool)[:n:n]
	*pool = (*pool)[n:]
	return out
}

// Assign the leftmost free code of each requested length in entry order.
func (c *book) tree(length []byte, storage *bookStorage) bool {
	// A complete prefix tree has one fewer internal nodes than leaves.
	// Reserve once, using the actual population for sparse codebooks.
	population := 0
	for _, n := range length {
		if n != 0 {
			population++
		}
	}
	if population == 0 {
		return false
	}
	c.nodes = region(&storage.nodes, population, 2048)[:1]
	var free [33]uint64
	leaves := 0
	for i, width := range length {
		n := int(width)
		if n == 0 {
			continue
		}
		if n > 32 {
			return false
		}
		leaves++
		j := n
		for j > 0 && free[j] == 0 {
			j--
		}
		if j == 0 && leaves > 1 {
			return false
		}
		code := free[j]
		free[j] = 0
		for j < n {
			j++
			code <<= 1
			free[j] = code | 1
		}
		node := 0
		for k := n - 1; k >= 0; k-- {
			bit := (code >> k) & 1
			if k == 0 {
				c.nodes[node][bit] = ^int32(i)
				break
			}
			if c.nodes[node][bit] == 0 {
				c.nodes[node][bit] = int32(len(c.nodes))
				c.nodes = append(c.nodes, [2]int32{})
			}
			node = int(c.nodes[node][bit])
		}
	}
	if leaves != 1 && free != [33]uint64{} {
		return false
	}
	for key := range c.fast {
		node := 0
		for j := 0; j < 8; j++ {
			node = int(c.nodes[node][(key>>j)&1])
			if node <= 0 || j == 7 {
				c.fast[key] = prefix{int32(node), uint8(j + 1)}
				break
			}
		}
	}
	return true
}
func (c *book) parse(b *cursor, budget *int, storage *bookStorage) bool {
	if b.read(24) != 0x564342 {
		return false
	}
	c.dim = b.read(16)
	n := b.read(24)
	if c.dim == 0 || c.dim > 1024 || n < 1 || n > 1<<18 || n > *budget {
		return false
	}
	*budget -= n
	if cap(storage.lengths) < n {
		storage.lengths = make([]byte, n)
	}
	length := storage.lengths[:n]
	if b.flag() {
		width := b.read(5) + 1
		for i := 0; i < n; width++ {
			count := b.read(ilog(n - i))
			if width > 32 || count > n-i || b.bad {
				return false
			}
			for j := 0; j < count; j++ {
				length[i] = byte(width)
				i++
			}
		}
	} else {
		sparse := b.flag()
		if n > len(b.data)*8-b.pos {
			return false
		}
		for i := range length {
			if !sparse || b.flag() {
				length[i] = 1 + byte(b.read(5))
			} else {
				length[i] = 0
			}
		}
	}
	if b.bad || !c.tree(length, storage) {
		return false
	}
	kind := b.read(4)
	if kind == 0 {
		return !b.bad
	}
	if kind > 2 || n > *budget/c.dim {
		return false
	}
	base, delta := b.number(), b.number()
	width := b.read(4) + 1
	sequential := b.flag()
	count := n * c.dim
	if kind == 1 {
		count = int(math.Pow(float64(n), 1/float64(c.dim)))
		for math.Pow(float64(count+1), float64(c.dim)) <= float64(n) {
			count++
		}
		for math.Pow(float64(count), float64(c.dim)) > float64(n) {
			count--
		}
	}
	if count == 0 || count*width > len(b.data)*8-b.pos {
		return false
	}
	var small [256]uint16
	raw := small[:]
	if count > len(raw) {
		raw = make([]uint16, count)
	}
	raw = raw[:count]
	for i := range raw {
		raw[i] = uint16(b.read(width))
	}
	*budget -= n * c.dim
	// Most residue books contain small exact integers. Bound every
	// possible accumulated value before selecting the narrow layout.
	bound := math.Abs(base) + math.Abs(delta)*float64((uint(1)<<width)-1)
	if sequential {
		bound *= float64(c.dim)
	}
	if math.Trunc(base) == base && math.Trunc(delta) == delta && bound <= 32767 {
		c.integers = region(&storage.integers, n*c.dim, 8192)
	} else {
		c.values = make([]float64, n*c.dim)
	}
	for i := 0; i < n; i++ {
		index := i
		last := 0.
		for j := 0; j < c.dim; j++ {
			k := i*c.dim + j
			at := k
			if kind == 1 {
				at = index % count
				index /= count
			}
			v := float64(raw[at])*delta + base + last
			if math.IsInf(v, 0) || math.IsNaN(v) {
				return false
			}
			if c.integers != nil {
				c.integers[k] = int16(v)
			} else {
				c.values[k] = v
			}
			if sequential {
				last = v
			}
		}
	}
	return !b.bad
}
