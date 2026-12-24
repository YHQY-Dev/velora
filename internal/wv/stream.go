// Package wv decodes WavPack 4/5 integer lossless and hybrid base blocks.
package wv

import (
	"github.com/YHQY-Dev/velora/internal/fault"
	"io"
)

var invalid = fault.Invalid("velora: invalid WavPack block")
var unsupported = fault.Feature("velora: unsupported WavPack mode")
var rates = [16]int{6000, 8000, 9600, 11025, 12000, 16000, 22050, 24000, 32000, 44100, 48000, 64000, 88200, 96000, 192000}

type block struct {
	entropy
	filters            [16]filter
	count, channels, n int
	flags, crc         uint32
	ext                bitstream
	extra              [4]byte
	check              uint32
}
type Stream struct {
	Rate, Channels, Depth int
	Frames, position      int64
	src                   io.Reader
	buf, pcm, data        []byte
	err                   error
	header                [32]byte
	offset                int64 // relative byte offset of the next header
	index                 *blockIndex
}

func Open(src io.Reader) (*Stream, error) {
	s := &Stream{src: src}
	if err := s.next(); err != nil {
		return nil, err
	}
	return s, nil
}
func (s *Stream) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(s.data) == 0 {
		if s.err == nil {
			s.err = s.next()
		}
		if s.err != nil {
			return 0, s.err
		}
	}
	n := copy(p, s.data)
	s.data = s.data[n:]
	return n, nil
}
func resize(p []byte, n int) []byte {
	if cap(p) < n {
		return make([]byte, n)
	}
	return p[:n]
}
func (s *Stream) readHeader() error {
	if s.Rate != 0 && s.Frames >= 0 && s.position == s.Frames {
		return io.EOF
	}
	h := s.header[:]
	if _, e := io.ReadFull(s.src, h); e != nil {
		if e == io.EOF && s.Frames >= 0 {
			return io.ErrUnexpectedEOF
		}
		return e
	}
	if string(h[:4]) != "wvpk" {
		if s.Frames < 0 && (string(h[:4]) == "APET" || string(h[:3]) == "TAG") {
			return io.EOF
		}
		return invalid
	}
	size := int(le.Uint32(h[4:])) - 24
	ver := le.Uint16(h[8:])
	if size < 0 || size > 16<<20 || size%2 != 0 {
		return invalid
	}
	if ver < 0x402 || ver > 0x410 || h[10] != 0 || h[11] != 0 {
		return unsupported
	}
	if s.Rate == 0 {
		s.Frames = int64(le.Uint32(h[12:]))
		if s.Frames == 0xffffffff {
			s.Frames = -1
		}
	}
	if int64(le.Uint32(h[16:])) != s.position {
		return invalid
	}
	n := int(le.Uint32(h[20:]))
	if n < 1 || n > 1<<20 || s.Frames >= 0 && s.position+int64(n) > s.Frames {
		return invalid
	}
	flags := le.Uint32(h[24:])
	if flags&0x1800 != 0x1800 || flags&0x80000080 != 0 {
		return unsupported
	}
	return nil
}

func (s *Stream) next() error {
	if err := s.readHeader(); err != nil {
		return err
	}
	return s.decodeBlock()
}

func (s *Stream) decodeBlock() error {
	h := s.header[:]
	size := int(le.Uint32(h[4:])) - 24
	n := int(le.Uint32(h[20:]))
	flags := le.Uint32(h[24:])
	depth := 8 * (1 + int(flags&3))
	ch := 2
	if flags&4 != 0 {
		ch = 1
	}
	b := block{flags: flags, n: n, channels: ch, crc: le.Uint32(h[28:])}
	if flags&0x40000000 != 0 {
		b.channels = 1
	}
	rate := rates[flags>>23&15]
	s.buf = resize(s.buf, size)
	if _, e := io.ReadFull(s.src, s.buf); e != nil {
		if e == io.EOF {
			return io.ErrUnexpectedEOF
		}
		return e
	}
	if e := b.parse(s.buf, &rate); e != nil {
		return e
	}
	if rate == 0 || s.Rate != 0 && (rate != s.Rate || s.Channels != ch || s.Depth != depth) {
		return unsupported
	}
	s.Rate, s.Channels, s.Depth = rate, ch, depth
	s.pcm = resize(s.pcm, n*ch*(depth/8))
	if e := b.decode(s.pcm, ch, depth); e != nil {
		return e
	}
	s.advance()
	s.data = s.pcm
	return nil
}
func (b *block) parse(p []byte, rate *int) error {
	var terms, weights, seed, stats []byte
	for len(p) >= 2 {
		id := p[0]
		n := int(p[1]) * 2
		p = p[2:]
		if id&128 != 0 {
			if len(p) < 2 {
				return invalid
			}
			n += int(le.Uint16(p)) << 9
			p = p[2:]
		}
		if n > len(p) {
			return invalid
		}
		v := p[:n]
		p = p[n:]
		if id&64 != 0 {
			if n == 0 {
				return invalid
			}
			v = v[:n-1]
		}
		switch id & 63 {
		case 0, 0x25:
		case 2:
			terms = v
		case 3:
			weights = v
		case 4:
			seed = v
		case 5:
			stats = v
		case 6:
			if b.flags&8 == 0 || b.hybrid.channels != 0 {
				return invalid
			}
			if err := b.hybrid.init(v, b.flags, b.channels); err != nil {
				return err
			}
		case 9:
			if len(v) != 4 {
				return invalid
			}
			copy(b.extra[:], v)
		case 10:
			b.data = v
		case 12:
			if len(v) < 4 {
				return invalid
			}
			b.check = le.Uint32(v)
			b.ext.data = v[4:]
		case 0x27:
			if len(v) < 3 {
				return invalid
			}
			*rate = int(v[0]) + int(v[1])<<8 + int(v[2])<<16
		default:
			if id&32 == 0 {
				return unsupported
			}
		}
	}
	if b.flags&8 != 0 && b.hybrid.channels == 0 {
		return invalid
	}
	if len(p) > 0 || len(b.data) == 0 || b.extra[0] > 31 || b.extra[0] > 0 && b.ext.data == nil {
		return invalid
	}
	return b.setup(terms, weights, seed, stats)
}
func (b *block) decode(dst []byte, ch, depth int) error {
	crc, ext := ^uint32(0), ^uint32(0)
	shift := b.flags >> 13 & 31
	for i := 0; i < b.n; i++ {
		var x [2]int32
		for c := 0; c < b.channels; c++ {
			x[c] = b.sample(c)
		}
		if b.bad {
			return invalid
		}
		for j := 0; j < b.count; j++ {
			b.filters[j].run(&x, i, b.channels)
		}
		if b.flags&16 != 0 && b.channels == 2 {
			x[1] -= x[0] >> 1
			x[0] += x[1]
		}
		for c := 0; c < b.channels; c++ {
			crc = 3*crc + uint32(x[c])
			v := x[c]
			if n := b.extra[0]; n > 0 {
				v = v<<n | int32(b.ext.read(int(n)))
				ext = 9*ext + uint32(v&65535)*3 + (uint32(v) >> 16)
			}
			if z := b.extra[1]; z != 0 {
				v <<= z
			} else if o := b.extra[2]; o != 0 {
				v = (v+1)<<o - 1
			} else if d := b.extra[3]; d != 0 {
				v = (v+(v&1))<<d - (v & 1)
			}
			if b.flags&8 != 0 {
				if int(shift) >= depth {
					return invalid
				}
				max := int32((uint32(1) << (depth - 1 - int(shift))) - 1)
				if v > max {
					v = max
				} else if v < ^max {
					v = ^max
				}
			}
			x[c] = v << shift
		}
		if b.channels < ch {
			x[1] = x[0]
		}
		for c := 0; c < ch; c++ {
			v := x[c]
			if depth == 8 {
				v += 128
			}
			for k := 0; k < depth; k += 8 {
				dst[0] = byte(v >> k)
				dst = dst[1:]
			}
		}
	}
	if crc != b.crc || b.ext.bad || b.extra[0] != 0 && ext != b.check {
		return invalid
	}
	return nil
}
