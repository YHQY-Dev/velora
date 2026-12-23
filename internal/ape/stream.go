package ape

import (
	"encoding/binary"
	"hash/crc32"
	"io"
)

var le = binary.LittleEndian

type Stream struct {
	Rate, Channels, Depth     int
	Frames                    int64
	src                       io.Reader
	table                     []byte
	start, end, pos           int64
	block, last, level, index int
	raw, pcm, pending         []byte
	err                       error
}

func Open(src io.Reader) (*Stream, error) {
	var header [76]byte
	if _, e := io.ReadFull(src, header[:]); e != nil {
		return nil, e
	}
	if string(header[:4]) != "MAC " {
		return nil, invalid
	}
	if le.Uint16(header[4:]) != 3990 || le.Uint32(header[8:]) != 52 || le.Uint32(header[12:]) != 24 {
		return nil, unsupported
	}
	count := int(le.Uint32(header[64:]))
	if count <= 0 || count > 1<<20 || int(le.Uint32(header[16:])) != 4*count {
		return nil, invalid
	}
	s := &Stream{src: src, table: make([]byte, count*4), level: int(le.Uint16(header[52:])), block: int(le.Uint32(header[56:])), last: int(le.Uint32(header[60:])), Depth: int(le.Uint16(header[68:])), Channels: int(le.Uint16(header[70:])), Rate: int(le.Uint32(header[72:]))}
	if s.block < 1 || s.block > 1<<20 || s.last < 1 || s.last > s.block || s.Rate < 1 || s.Rate > 768000 {
		return nil, invalid
	}
	if s.level%1000 != 0 || s.level < 1000 || s.level > 5000 || s.block > 73728 && s.level < 5000 || s.Depth != 16 && s.Depth != 24 || s.Channels < 1 || s.Channels > 2 {
		return nil, unsupported
	}
	s.Frames = int64(count-1)*int64(s.block) + int64(s.last)
	if _, e := io.ReadFull(src, s.table); e != nil {
		return nil, e
	}
	skip := int64(le.Uint32(header[20:]))
	if skip > 16<<20 {
		return nil, unsupported
	}
	s.start = 76 + int64(len(s.table)) + skip
	s.end = s.start + int64(le.Uint64(header[24:]))
	if s.end < s.start || s.end > 0xffffffff || s.offset(0) != s.start {
		return nil, unsupported
	}
	if _, e := io.CopyN(io.Discard, src, skip); e != nil {
		return nil, io.ErrUnexpectedEOF
	}
	s.pos = s.start
	return s, nil
}
func (s *Stream) offset(i int) int64 {
	if i == len(s.table)/4 {
		return s.end
	}
	return int64(le.Uint32(s.table[i*4:]))
}
func (s *Stream) aligned(i int) int64 { return s.start + ((s.offset(i) - s.start) &^ 3) }
func (s *Stream) Seek(r io.ReadSeeker, start, n int64) error {
	if n < 0 || n > s.Frames {
		return invalid
	}
	i := int(n / int64(s.block))
	if n == s.Frames {
		i = len(s.table) / 4
	}
	off := s.aligned(i)
	if off < s.start || off > s.end {
		return invalid
	}
	if _, e := r.Seek(start+off, io.SeekStart); e != nil {
		return e
	}
	s.src = r
	s.pos = off
	s.index = i
	s.pending = nil
	s.err = nil
	if n == s.Frames {
		return nil
	}
	if e := s.next(); e != nil {
		s.err = e
		return e
	}
	s.pending = s.pending[int(n%int64(s.block))*s.Channels*(s.Depth/8):]
	return nil
}
func (s *Stream) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(s.pending) == 0 {
		if s.err == nil {
			s.err = s.next()
		}
		if s.err != nil {
			return 0, s.err
		}
	}
	n := copy(p, s.pending)
	s.pending = s.pending[n:]
	return n, nil
}
func (s *Stream) next() error {
	i := s.index
	if i == len(s.table)/4 {
		return io.EOF
	}
	off := s.aligned(i)
	end := s.start + ((s.offset(i+1) - s.start + 3) &^ 3)
	size := end - off
	keep := s.pos - off
	if off < s.start || end > s.end || s.offset(i+1)-s.offset(i) < 8 || size > 16<<20 || keep < 0 || keep > 4 || keep > int64(len(s.raw)) {
		return invalid
	}
	tail := s.raw[int64(len(s.raw))-keep:]
	if cap(s.raw) < int(size) {
		s.raw = make([]byte, size)
	}
	s.raw = s.raw[:size]
	copy(s.raw, tail)
	if _, e := io.ReadFull(s.src, s.raw[keep:]); e != nil {
		if e == io.EOF {
			return io.ErrUnexpectedEOF
		}
		return e
	}
	s.pos = end
	n := s.block
	if i == len(s.table)/4-1 {
		n = s.last
	}
	need := n * s.Channels * (s.Depth / 8)
	if cap(s.pcm) < need {
		s.pcm = make([]byte, need)
	}
	s.pcm = s.pcm[:need]
	c := code{data: s.raw, offset: int(s.offset(i) - off)}
	if e := s.decode(&c, n); e != nil {
		return e
	}
	s.pending = s.pcm
	s.index++
	return nil
}
func (s *Stream) decode(c *code, n int) error {
	checksum := c.word()
	var flags uint32
	if checksum>>31 != 0 {
		flags = c.word()
		checksum &= 0x7fffffff
	}
	if flags&^7 != 0 {
		return unsupported
	}
	c.next()
	c.lo = c.word()
	c.span = 1 << 31
	var pred [2]predictor
	pred[0].init(s.level)
	pred[1].init(s.level)
	avg := [2]uint32{16384, 16384}
	p := s.pcm
	for i := 0; i < n; i++ {
		var l, r int32
		if s.Channels == 2 && flags&7 == 0 {
			side := pred[0].run(c.residual(&avg[0]), pred[1].pcm)
			mid := pred[1].run(c.residual(&avg[1]), side)
			l = mid - side/2
			r = l + side
		} else if flags&3 == 0 {
			l = pred[0].run(c.residual(&avg[0]), 0)
			r = l
		}
		if c.bad {
			return invalid
		}
		for j := 0; j < s.Channels; j++ {
			for k := 0; k < s.Depth; k += 8 {
				p[0] = byte(l >> k)
				p = p[1:]
			}
			l = r
		}
	}
	if crc32.ChecksumIEEE(s.pcm)>>1 != checksum {
		return invalid
	}
	return nil
}
