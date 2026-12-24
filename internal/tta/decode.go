// Package tta decodes unencrypted integer True Audio 1 frames.
package tta

import (
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"hash/crc32"
	"io"
	"math"
)

var invalid = fault.Invalid("velora: invalid TTA stream")
var unsupported = fault.Feature("velora: unsupported TTA profile")
var le = binary.LittleEndian

type Stream struct {
	Rate, Channels, Bits int
	Total                int64
	src                  io.Reader
	offsets              []int64
	length, index        int
	buf, pcm, pending    []byte
	cached               bool
	err                  error
}

func checked(src io.Reader, b []byte) error {
	if _, e := io.ReadFull(src, b); e != nil {
		if e == io.EOF {
			return io.ErrUnexpectedEOF
		}
		return e
	}
	n := len(b) - 4
	if crc32.ChecksumIEEE(b[:n]) != le.Uint32(b[n:]) {
		return invalid
	}
	return nil
}
func Open(src io.Reader) (*Stream, error) {
	var h [22]byte
	if e := checked(src, h[:]); e != nil {
		return nil, e
	}
	if string(h[:4]) != "TTA1" {
		return nil, invalid
	}
	s := &Stream{src: src, Channels: int(le.Uint16(h[6:])), Bits: int(le.Uint16(h[8:])), Rate: int(le.Uint32(h[10:])), Total: int64(le.Uint32(h[14:]))}
	if le.Uint16(h[4:]) != 1 || s.Channels < 1 || s.Channels > 8 || s.Rate < 1 || s.Rate > 384000 || (s.Bits != 8 && s.Bits != 16 && s.Bits != 24) {
		return nil, unsupported
	}
	s.length = s.Rate * 256 / 245
	count := (s.Total + int64(s.length) - 1) / int64(s.length)
	if count > 1<<20 {
		return nil, unsupported
	}
	table := make([]byte, 4*count+4)
	if e := checked(src, table); e != nil {
		return nil, e
	}
	s.offsets = make([]int64, count+1)
	s.offsets[0] = int64(len(h) + len(table))
	for i := 1; i < len(s.offsets); i++ {
		n := le.Uint32(table[4*(i-1):])
		if n < 5 || n > 32<<20 {
			return nil, invalid
		}
		s.offsets[i] = s.offsets[i-1] + int64(n)
	}
	return s, nil
}
func (s *Stream) SeekFrame(src io.ReadSeeker, base, n int64) error {
	i := int(n / int64(s.length))
	if n == s.Total {
		i = len(s.offsets) - 1
	} else if s.cached && i == s.index-1 {
		// The cursor is already at the following compressed frame.
		s.pending = s.pcm[int(n%int64(s.length))*s.Channels*s.Bits/8:]
		s.err = nil
		return nil
	}
	s.cached = false
	if base > math.MaxInt64-s.offsets[i] {
		return invalid
	}
	if _, e := src.Seek(base+s.offsets[i], io.SeekStart); e != nil {
		return e
	}
	s.src, s.index, s.pending, s.err = src, i, nil, nil
	if skip := int(n % int64(s.length)); skip != 0 && n != s.Total {
		s.err = s.next()
		if s.err == nil {
			s.pending = s.pending[skip*s.Channels*s.Bits/8:]
		}
	}
	return s.err
}
func (s *Stream) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(s.pending) == 0 && s.err == nil {
		s.err = s.next()
	}
	n := copy(p, s.pending)
	s.pending = s.pending[n:]
	return n, s.err
}
func resize(p []byte, n int) []byte {
	if cap(p) < n {
		return make([]byte, n)
	}
	return p[:n]
}
func (s *Stream) next() error {
	i := s.index
	if i >= len(s.offsets)-1 {
		return io.EOF
	}
	s.cached = false
	s.buf = resize(s.buf, int(s.offsets[i+1]-s.offsets[i]))
	if e := checked(s.src, s.buf); e != nil {
		return e
	}
	frames := s.length
	if left := s.Total - int64(i)*int64(frames); left < int64(frames) {
		frames = int(left)
	}
	w := s.Bits / 8
	s.pcm = resize(s.pcm, frames*w*s.Channels)
	r := bitStream{p: s.buf[:len(s.buf)-4]}
	var state [8]channel
	var values [8]int32
	for j := range state {
		state[j].rice = [2]rice{{10, 16384}, {10, 16384}}
	}
	out := s.pcm
	for f := 0; f < frames; f++ {
		for j := 0; j < s.Channels; j++ {
			x, ok := state[j].residual(&r)
			if !ok {
				return invalid
			}
			values[j] = state[j].predict(x, w)
		}
		if last := s.Channels - 1; last > 0 {
			values[last] += values[last-1] / 2
			for j := last - 1; j >= 0; j-- {
				values[j] = values[j+1] - values[j]
			}
		}
		for _, v := range values[:s.Channels] {
			out[0] = byte(v)
			if w == 1 {
				out[0] ^= 128
			}
			if w >= 2 {
				out[1] = byte(v >> 8)
			}
			if w == 3 {
				out[2] = byte(v >> 16)
			}
			out = out[w:]
		}
	}
	// Only the partial final byte may contain zero padding, even when the
	// bit reader prefetched a full word.
	if len(r.p) != 0 || r.n >= 8 || r.value != 0 {
		return invalid
	}
	s.pending = s.pcm
	s.cached = true
	s.index++
	return nil
}
