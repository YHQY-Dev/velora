// Package dsd decimates raw DSF and DSDIFF bitstreams into signed 24-bit PCM.
package dsd

import (
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"io"
	"math/bits"
)

var invalid = fault.Invalid("velora: malformed DSD file")
var unsupported = fault.Feature("velora: unsupported DSD profile")
var le = binary.LittleEndian
var be = binary.BigEndian

type Stream struct {
	Rate, Channels int
	Frames         int64
	DSF            bool
	src            io.ReaderAt
	offset, pos    int64
	reverse        bool
	cache          []byte
	base           int64
	history        [8][taps]byte
	pcm            [3 * 8]byte
	pending        []byte
	err            error
	primed         bool
}

func Open(src io.ReaderAt, size int64) (*Stream, error) {
	if src == nil || size < 16 {
		return nil, invalid
	}
	s := &Stream{src: src, base: -1}
	var h [16]byte
	if _, e := src.ReadAt(h[:], 0); e != nil {
		return nil, e
	}
	var e error
	switch string(h[:4]) {
	case "DSD ":
		s.DSF = true
		e = s.dsf(size)
	case "FRM8":
		if string(h[12:]) != "DSD " || be.Uint64(h[4:]) > uint64(size-12) {
			return nil, invalid
		}
		e = s.dff(16, 12+int64(be.Uint64(h[4:])), false)
	default:
		return nil, invalid
	}
	if e != nil {
		return nil, e
	}
	if s.Channels < 1 || s.Channels > 8 || s.Rate < 8 || s.Rate%8 != 0 || s.Rate > 49152000 || s.Frames <= 0 {
		return nil, unsupported
	}
	s.Rate /= 8
	return s, nil
}
func (s *Stream) dsf(size int64) error {
	var h [92]byte
	if _, e := s.src.ReadAt(h[:], 0); e != nil {
		return e
	}
	if le.Uint64(h[4:]) != 28 || le.Uint64(h[12:]) != uint64(size) || string(h[28:32]) != "fmt " || le.Uint64(h[32:]) != 52 || string(h[80:84]) != "data" {
		return invalid
	}
	if le.Uint32(h[40:]) != 1 || le.Uint32(h[44:]) != 0 || le.Uint32(h[72:]) != 4096 {
		return unsupported
	}
	s.Channels = int(le.Uint32(h[52:]))
	s.Rate = int(le.Uint32(h[56:]))
	switch le.Uint32(h[60:]) {
	case 1:
		s.reverse = true
	case 8:
	default:
		return unsupported
	}
	count := le.Uint64(h[64:])
	s.Frames = int64(count / 8)
	s.offset = 92
	n := le.Uint64(h[84:])
	if s.Channels < 1 || s.Channels > 8 || n < 12 || n > uint64(size-80) || uint64((s.Frames+4095)/4096) > (n-12)/4096/uint64(s.Channels) {
		return invalid
	}
	return nil
}
func (s *Stream) dff(start, end int64, prop bool) error {
	var h [16]byte
	for start < end {
		if end-start < 12 {
			return invalid
		}
		if _, e := s.src.ReadAt(h[:12], start); e != nil {
			return e
		}
		n := be.Uint64(h[4:])
		start += 12
		if n > uint64(end-start) {
			return invalid
		}
		id := string(h[:4])
		if n >= 4 && (id == "PROP" || id == "FS  " || id == "CHNL" || id == "CMPR") {
			if _, e := s.src.ReadAt(h[12:], start); e != nil {
				return e
			}
		}
		switch id {
		case "PROP":
			if prop || n < 4 || string(h[12:]) != "SND " {
				return unsupported
			}
			if e := s.dff(start+4, start+int64(n), true); e != nil {
				return e
			}
		case "FS  ":
			if !prop || n != 4 || s.Rate != 0 {
				return invalid
			}
			s.Rate = int(be.Uint32(h[12:]))
		case "CHNL":
			if !prop || n < 6 || s.Channels != 0 {
				return invalid
			}
			s.Channels = int(be.Uint16(h[12:]))
			if n != uint64(2+4*s.Channels) {
				return invalid
			}
		case "CMPR":
			if n < 4 || string(h[12:]) != "DSD " {
				return unsupported
			}
		case "DST ":
			return unsupported
		case "DSD ":
			if prop || s.offset != 0 || s.Channels == 0 || n%uint64(s.Channels) != 0 {
				return invalid
			}
			s.offset = start
			s.Frames = int64(n) / int64(s.Channels)
		}
		start += int64(n)
		if n&1 != 0 {
			if start == end {
				return invalid
			}
			start++
		}
	}
	return nil
}
func (s *Stream) advance(frame int64) error {
	if frame >= 0 && frame < s.Frames && frame/4096 != s.base {
		base := frame / 4096
		off := s.offset + base*4096*int64(s.Channels)
		n := s.Frames - base*4096
		if n > 4096 {
			n = 4096
		}
		s.base = -1
		if s.DSF {
			for ch := 0; ch < s.Channels; ch++ {
				if _, e := s.src.ReadAt(s.cache[ch*4096:int64(ch*4096)+n], off+int64(ch*4096)); e != nil {
					return e
				}
			}
		} else {
			if _, e := s.src.ReadAt(s.cache[:n*int64(s.Channels)], off); e != nil {
				return e
			}
		}
		s.base = base
	}
	for c := 0; c < s.Channels; c++ {
		b := byte(0x69)
		if frame >= 0 && frame < s.Frames {
			i := int(frame % 4096)
			if s.DSF {
				b = s.cache[c*4096+i]
			} else {
				b = s.cache[i*s.Channels+c]
			}
			if s.reverse {
				b = bits.Reverse8(b)
			}
		}
		h := &s.history[c]
		copy(h[:], h[1:])
		h[taps-1] = b
	}
	return nil
}

// Rebuild the finite FIR history on every seek, including the zero-phase lookahead.
func (s *Stream) SeekFrame(n int64) error {
	s.pending = nil
	s.err = nil
	s.pos = n
	if n == s.Frames {
		return nil
	}
	if s.cache == nil {
		s.cache = make([]byte, 4096*s.Channels)
	}
	s.primed = true
	for j := n - taps/2; j < n+taps/2; j++ {
		if e := s.advance(j); e != nil {
			s.err = e
			return e
		}
	}
	return nil
}
func (s *Stream) Read(dst []byte) (int, error) {
	n := 0
	for len(dst) > 0 {
		if len(s.pending) == 0 {
			if s.err != nil {
				return n, s.err
			}
			if s.pos == s.Frames {
				break
			}
			if !s.primed {
				if e := s.SeekFrame(s.pos); e != nil {
					return n, e
				}
			}
			if e := s.advance(s.pos + taps/2); e != nil {
				s.err = e
				return n, e
			}
			for c := 0; c < s.Channels; c++ {
				v := filter(&s.history[c])
				s.pcm[3*c] = byte(v)
				s.pcm[3*c+1] = byte(v >> 8)
				s.pcm[3*c+2] = byte(v >> 16)
			}
			s.pending = s.pcm[:3*s.Channels]
			s.pos++
		}
		k := copy(dst, s.pending)
		s.pending = s.pending[k:]
		dst = dst[k:]
		n += k
	}
	if n == 0 && len(dst) > 0 {
		return 0, io.EOF
	}
	return n, nil
}
