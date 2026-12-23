//go:build (amd64 || arm64) && !purego

package layer3

import (
	"golang.org/x/sys/cpu"
	"runtime"
)

// Each book has one plan per supported linbits width. Keep the portable
// decoder's lookup tables independent of the native instruction set.
type pairPlans [14][]uint64

const prefixBits = 11 // also used by executePairs
const prefixCount = 1 << prefixBits

var pairValues [1024][2]float64

func preparePairs() {
	if runtime.GOARCH == "amd64" && (!cpu.X86.HasBMI1 || !cpu.X86.HasBMI2) {
		return
	}
	for i := range pairValues {
		pairValues[i] = [2]float64{signedPower[i>>5], signedPower[i&31]}
	}
	for i := range pairs {
		if i < 16 && len(pairs[i].tree) != 0 {
			pairs[i].plan(0)
		}
	}
	for i, w := range extension {
		pairs[(16+i)&24].plan(w)
	}
}

// A general plan consumes the length in byte 0. Bytes 1 and 2 are base
// indices into signedPower. The high two words are BEXTR controls selecting
// extra index bits (linbits followed by sign) from the left-aligned stream.
func pairPlan(v, n, w int) uint64 {
	var d uint64
	for i, m := range [2]int{v >> 4, v & 15} {
		if m == 0 {
			continue
		}
		size := 1
		if m == 15 {
			size += w
		}
		n += size
		d |= uint64(2*m)<<(8+8*i) | uint64(size<<8|(64-n))<<(32+16*i)
	}
	return d | uint64(n)
}

// Negative descriptors bypass both extractions. They contain the number
// of output lines and up to two byte offsets into pairValues.
func directPlan(d, word uint64) uint64 {
	if uint8(d) > prefixBits {
		return d
	}
	var offset uint64
	for k := 0; k < 2; k++ {
		control := uint16(d >> (32 + 16*k))
		extra := (word >> (control & 255)) & ((1 << (control >> 8)) - 1)
		index := (d >> (8 + 8*k) & 255) + extra
		if index >= 32 {
			return d
		}
		offset = offset*32 + index
	}
	return 1<<63 | offset<<20 | 2<<8 | (d & 255)
}

func (t *lookup) plan(w int) {
	// Only a small fraction of prefixes need a secondary table.
	a := make([]uint64, prefixCount, prefixCount+len(t.suffix))
	for i := 0; i < prefixCount; i++ {
		p, n := 0, 0
		for n < prefixBits && p >= 0 {
			p = t.tree[p][i>>(prefixBits-1-n)&1]
			n++
		}
		if p < 0 {
			a[i] = directPlan(pairPlan(^p, n, w), uint64(i)<<(64-prefixBits))
			continue
		}
		// Zero length selects a secondary table by offset and bit field.
		depth := t.tree.depth(p)
		a[i] = uint64(len(a))<<8 | uint64(depth<<8|(64-prefixBits-depth))<<32
		for j := 0; j < 1<<depth; j++ {
			q, k := p, 0
			for q >= 0 {
				q = t.tree[q][j>>(depth-k-1)&1]
				k++
			}
			a = append(a, pairPlan(^q, prefixBits+k, w))
		}
	}
	// Do not chain a previously merged entry: the plan stores only two pairs.
	var single [prefixCount]uint64
	copy(single[:], a)
	for i, d := range single {
		if int64(d) >= 0 {
			continue
		}
		n := d & 255
		next := single[i<<n&(prefixCount-1)]
		if int64(next) < 0 && n+(next&255) <= prefixBits {
			a[i] = d + (next & 255) + 2<<8 | (next&0xffff0000)<<16
		}
	}
	t.fast[w] = a
}

//go:noescape
func executePairs(src *byte, pos, limit int, dst *float64, count int, plans *uint64) (next, done int)

func acceleratedPairs(t *lookup, b *cursor, w int, x []float64) []float64 {
	a := t.fast[w]
	if a == nil {
		return x
	}
	// All pair bits must be present even on the longest escape path.
	limit := b.end - 21 - 2*w
	if last := len(b.data)*8 - 57; last < limit {
		limit = last
	}
	if b.pos > limit {
		return x
	}
	next, done := executePairs(&b.data[0], b.pos, limit, &x[0], len(x), &a[0])
	b.pos = next
	return x[done:]
}
