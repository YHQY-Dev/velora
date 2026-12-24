// SPDX-License-Identifier: MPL-2.0
// Adapted from tak-rs 0.1.0; see NOTICE.
package tak

import (
	"bufio"
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"io"
)

var invalid = fault.Invalid("velora: malformed TAK stream")
var unsupported = fault.Feature("velora: unsupported TAK profile")
var table = func() (t [256]uint32) {
	for i := range t {
		x := uint32(i) << 16
		for k := 0; k < 8; k++ {
			x <<= 1
			if x&0x1000000 != 0 {
				x ^= 0x1864cfb
			}
		}
		t[i] = x
	}
	return
}()

type bits struct {
	src         *bufio.Reader
	offset      int64
	cache       uint64
	count, used int
	crc         uint32
	err         error
}

func (b *bits) get(n int) int {
	for b.count < n {
		if b.err != nil {
			return 0
		}
		x, e := b.src.ReadByte()
		if e != nil {
			if e == io.EOF {
				e = io.ErrUnexpectedEOF
			}
			b.err = e
			return 0
		}
		b.used++
		b.crc = (b.crc << 8 & 0xffffff) ^ table[byte(b.crc>>16)^x]
		b.cache |= uint64(x) << b.count
		b.count += 8
	}
	v := b.cache & (1<<n - 1)
	b.count -= n
	b.cache >>= n
	return int(v)
}
func (b *bits) signed(n int) int32 { return int32(b.get(n)<<(32-n)) >> (32 - n) }
func (b *bits) shift() int {
	if b.get(1) != 0 {
		return b.get(4) + 1
	}
	return 0
}
func (b *bits) finish() error {
	if b.err != nil {
		return b.err
	}
	var c [3]byte
	if _, e := io.ReadFull(b.src, c[:]); e != nil {
		return io.ErrUnexpectedEOF
	}
	if b.crc != uint32(c[0])|uint32(c[1])<<8|uint32(c[2])<<16 || b.cache != 0 {
		return invalid
	}
	*b = bits{src: b.src, crc: 0xb704ce, offset: b.offset + int64(b.used) + 3}
	return nil
}

type config struct {
	Rate, Channels, Depth, block int
	Frames                       int64
}

func (b *bits) config() (config, error) {
	var c config
	if b.get(6) != 2 {
		return c, unsupported
	}
	b.get(4)
	size := b.get(4)
	c.Frames = int64(b.get(24)) | int64(b.get(11))<<24
	if b.get(3) != 0 || size > 9 {
		return c, unsupported
	}
	c.Rate = b.get(18) + 6000
	c.Depth = b.get(5) + 8
	c.Channels = b.get(4) + 1
	if c.Channels > 2 || c.Depth%8 != 0 || c.Depth > 24 {
		return c, unsupported
	}
	if size < 4 {
		c.block = c.Rate * [4]int{3, 4, 6, 8}[size] / 32
	} else {
		c.block = [6]int{4096, 8192, 16384, 512, 1024, 2048}[size-4]
	}
	if b.get(1) != 0 {
		if b.get(5)+1 > c.Depth {
			return c, invalid
		}
		if b.get(1) != 0 {
			b.get(c.Channels * 6)
		}
	}
	return c, b.err
}

type Stream struct {
	config
	b             bits
	planes        [2][]int32
	pcm, pending  []byte
	index         int
	pos           int64
	err           error
	done          bool
	points        []point
	stride, limit int
}

func Open(src io.Reader) (*Stream, error) {
	s := &Stream{b: bits{src: bufio.NewReaderSize(src, 32768), crc: 0xb704ce}}
	var h [4]byte
	if _, e := io.ReadFull(s.b.src, h[:]); e != nil {
		return nil, e
	}
	if string(h[:]) != "tBaK" {
		return nil, invalid
	}
	for {
		if _, e := io.ReadFull(s.b.src, h[:]); e != nil {
			return nil, io.ErrUnexpectedEOF
		}
		s.b.offset += 4
		n := int(h[1]) | int(h[2])<<8 | int(h[3])<<16
		switch h[0] & 127 {
		case 0:
			if n != 0 || s.Rate == 0 {
				return nil, invalid
			}
			for c := 0; c < s.Channels; c++ {
				s.planes[c] = make([]int32, s.block)
			}
			s.pcm = make([]byte, s.block*s.Channels*s.Depth/8)
			s.b.offset += 4 // signature
			s.ConfigureIndex(1, 1)
			return s, nil
		case 1:
			if s.Rate != 0 {
				return nil, invalid
			}
			cfg, e := s.b.config()
			if e != nil {
				return nil, e
			}
			if s.b.used+3 != n {
				return nil, invalid
			}
			if e = s.b.finish(); e != nil {
				return nil, e
			}
			s.config = cfg
		default:
			s.b.offset += int64(n)
			if _, e := s.b.src.Discard(n); e != nil {
				return nil, io.ErrUnexpectedEOF
			}
		}
	}
}
func (s *Stream) next() error {
	if s.done {
		return io.EOF
	}
	b := &s.b
	if b.get(16) != 0xa0ff {
		return invalid
	}
	flags := b.get(3)
	if flags&4 != 0 {
		return unsupported
	}
	if b.get(21) != s.index&0x1fffff {
		return invalid
	}
	last := flags&1 != 0
	n := s.block
	if last {
		n = b.get(16) + 1
	}
	if n > s.block {
		return invalid
	}
	if flags&2 != 0 {
		c, e := b.config()
		if e != nil {
			return e
		}
		if c.Frames == 0 {
			c.Frames = s.Frames
		}
		if c != s.config {
			return invalid
		}
		if b.get(6)&1 != 0 {
			b.get(25)
		}
	}
	if e := b.finish(); e != nil {
		return e
	}
	end := s.pos + int64(n)
	if s.Frames != 0 && (end > s.Frames || last && end != s.Frames) {
		return invalid
	}
	var shifts, orders [2]int
	for i := 0; i < s.Channels; i++ {
		v := s.planes[i][:n]
		if n < 16 {
			for j := range v {
				v[j] = b.signed(s.Depth)
			}
			continue
		}
		shifts[i] = b.shift()
		if shifts[i] >= s.Depth {
			return invalid
		}
		v[0] = b.signed(s.Depth - shifts[i])
		orders[i] = b.get(2)
		if e := b.subframes(v[1:], s.Rate); e != nil {
			return e
		}
	}
	if s.Channels == 2 && n >= 16 {
		start := 1
		if b.get(1) != 0 {
			cut := 1 + b.get(6)*((s.Rate+2047)/2048)*8
			if cut <= 1 || cut >= n {
				return invalid
			}
			if e := b.pair(s.planes[0][1:cut], s.planes[1][1:cut]); e != nil {
				return e
			}
			start = cut
		}
		if e := b.pair(s.planes[0][start:n], s.planes[1][start:n]); e != nil {
			return e
		}
	}
	if e := b.finish(); e != nil {
		return e
	}
	width := s.Depth / 8
	for c := 0; c < s.Channels; c++ {
		v := s.planes[c][:n]
		integrate(v, orders[c])
		for i, x := range v {
			x <<= shifts[c]
			if width == 1 {
				x += 128
			}
			off := (i*s.Channels + c) * width
			for j := 0; j < width; j++ {
				s.pcm[off+j] = byte(x >> (8 * j))
			}
		}
	}
	s.pending = s.pcm[:n*width*s.Channels]
	s.index++
	s.done = last
	s.pos = end
	if !last {
		s.record()
	}
	return nil
}
func (s *Stream) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(s.pending) == 0 && s.err == nil {
		s.err = s.next()
	}
	if s.err != nil {
		return 0, s.err
	}
	n := copy(p, s.pending)
	s.pending = s.pending[n:]
	return n, nil
}
