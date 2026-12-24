// Package wv decodes WavPack 4/5 integer, IEEE float and hybrid base blocks.
package wv

import (
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"io"
)

var invalid = fault.Invalid("velora: invalid WavPack block")
var unsupported = fault.Feature("velora: unsupported WavPack mode")
var rates = [16]int{6000, 8000, 9600, 11025, 12000, 16000, 22050, 24000, 32000, 44100, 48000, 64000, 88200, 96000, 192000}

type block struct {
	entropy
	filters                   [16]filter
	count, channels, n, total int
	flags, crc                uint32
	ext                       bitstream
	extra                     [4]byte
	check                     uint32
	fp                        *floatInfo
}
type Stream struct {
	side                     *sidecar
	Rate, Channels, Depth    int
	Frames, position         int64
	Float, Native, converted bool
	src                      io.Reader
	buf, pcm, data, part     []byte
	err                      error
	header                   [32]byte
	offset                   int64 // relative byte offset of the next header
	index                    *blockIndex
}

// Inspect reads only the common mono/stereo block header. Nonstandard
// sample rates and channel groups need metadata from the full parser.
func Inspect(src io.Reader) (s Stream, ok bool, err error) {
	s.src = src
	if err = s.readHeader(); err != nil {
		return
	}
	flags := le.Uint32(s.header[24:])
	s.Rate = rates[flags>>23&15]
	if flags&0x1800 != 0x1800 || s.Rate == 0 {
		return
	}
	s.Depth = 8 * (1 + int(flags&3))
	s.Channels = 2
	if flags&4 != 0 {
		s.Channels = 1
	}
	ok = true
	return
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
	if s.Float && !s.Native && !s.converted {
		integerOutput(s.data)
		s.converted = true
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
	if flags&0x80000000 != 0 || flags&128 != 0 && (flags&3 != 3 || flags&0x100 != 0) {
		return unsupported
	}
	return nil
}

func (s *Stream) next() error {
	if err := s.readHeader(); err != nil {
		return err
	}
	return s.group(nil)
}

// group consumes all blocks sharing the same sample interval. Only the
// initial block is indexed, and no partial group is exposed to a caller.
// A non-nil skip source is used for header-only seeks.
func (s *Stream) group(skip io.Seeker) error {
	n := le.Uint32(s.header[20:])
	var size int64
	for first := 0; ; {
		flags := le.Uint32(s.header[24:])
		last := flags&0x1000 != 0
		if (flags&0x800 != 0) != (first == 0) || le.Uint32(s.header[20:]) != n {
			return invalid
		}
		ch := 2
		if flags&4 != 0 {
			ch = 1
		}
		payload := int64(le.Uint32(s.header[4:])) - 24
		size += 32 + payload
		if skip != nil && s.side != nil {
			if e := s.side.read(s.header[:], nil); e != nil {
				return e
			}
		}
		if skip == nil {
			if e := s.decodeBlock(first); e != nil {
				return e
			}
		} else if !last {
			if _, e := skip.Seek(payload, io.SeekCurrent); e != nil {
				return e
			}
		}
		first += ch
		if first > s.Channels || last != (first == s.Channels) {
			return invalid
		}
		if last {
			break
		}
		if e := s.readHeader(); e != nil {
			if e == io.EOF {
				return io.ErrUnexpectedEOF
			}
			return e
		}
	}
	s.advance(size)
	if skip == nil {
		s.data = s.pcm
		s.converted = false
	}
	return nil
}

func (s *Stream) decodeBlock(first int) error {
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
	if s.side != nil {
		if e := s.side.read(h, &b); e != nil {
			return e
		}
	}
	if b.extra[0] > 0 && b.ext.data == nil && (flags&8 == 0 || b.fix != nil) {
		return invalid
	}
	if (flags&128 != 0) != (b.fp != nil) {
		return unsupported
	}
	if rate == 0 || s.Rate != 0 && (rate != s.Rate || s.Depth != depth || s.Float != (b.fp != nil)) {
		return unsupported
	}
	if s.Rate == 0 {
		total := b.total
		if total == 0 {
			total = ch
		}
		if total > 8 {
			return unsupported
		}
		s.Rate, s.Channels, s.Depth = rate, total, depth
		s.Float = b.fp != nil
	}
	if first+ch > s.Channels || b.total != 0 && b.total != s.Channels {
		return invalid
	}
	w := depth / 8
	stride := s.Channels * w
	s.pcm = resize(s.pcm, n*stride)
	if ch == s.Channels {
		return b.decode(s.pcm, ch, depth)
	}
	width := ch * w
	s.part = resize(s.part, n*width)
	if e := b.decode(s.part, ch, depth); e != nil {
		return e
	}
	for i := 0; i < n; i++ {
		copy(s.pcm[i*stride+first*w:], s.part[i*width:(i+1)*width])
	}
	return nil
}
func (b *block) parse(p []byte, rate *int) error {
	var terms, weights, seed, stats []byte
	for len(p) >= 2 {
		id, v, e := metadata(&p)
		if e != nil {
			return e
		}
		switch id {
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
		case 8:
			if len(v) != 4 || v[1] > 31 || v[3] != 127 || b.fp != nil {
				return unsupported
			}
			b.fp = &floatInfo{v[0], v[1], v[2]}
		case 9:
			if len(v) != 4 || b.flags&128 != 0 {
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
		case 13:
			if len(v) < 1 || len(v) > 5 || v[0] == 0 || b.total != 0 {
				return unsupported
			}
			b.total = int(v[0])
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
	if len(p) > 0 || len(b.data) == 0 || b.extra[0] > 31 {
		return invalid
	}
	return b.setup(terms, weights, seed, stats)
}
func (b *block) decode(dst []byte, ch, depth int) error {
	crc, ext := ^uint32(0), ^uint32(0)
	shift := b.flags >> 13 & 31
	plainStereo := depth == 16 && b.channels == 2 && b.flags&8 == 0 && shift == 0 && b.extra == [4]byte{}
	for i := 0; i < b.n; i++ {
		var x [2]int32
		for c := 0; c < b.channels; c++ {
			x[c] = b.sample(c)
		}
		if b.bad {
			return invalid
		}
		if b.fix != nil {
			x = b.correct(x, i)
		} else {
			for j := 0; j < b.count; j++ {
				b.filters[j].run(&x, i, b.channels)
			}
			b.stereo(&x)
		}
		if plainStereo {
			crc = 9*crc + 3*uint32(x[0]) + uint32(x[1])
			le.PutUint32(dst, uint32(uint16(x[0]))|uint32(x[1])<<16)
			dst = dst[4:]
			continue
		}
		for c := 0; c < b.channels; c++ {
			crc = 3*crc + uint32(x[c])
			v := x[c]
			if b.fp != nil {
				var u uint32
				if b.flags&8 != 0 && b.fix == nil {
					u = b.fp.lossy(v)
				} else {
					u = b.fp.restore(v, &b.ext)
				}
				ext = 27*ext + 9*(u&0x7fffff) + 3*((u>>23)&255) + (u >> 31)
				x[c] = int32(u)
				continue
			}
			if n := b.extra[0]; n > 0 {
				v <<= n
				if b.ext.data != nil {
					v |= int32(b.ext.read(int(n)))
				}
				ext = 9*ext + uint32(v&65535)*3 + (uint32(v) >> 16)
			}
			if z := b.extra[1]; z != 0 {
				v <<= z
			} else if o := b.extra[2]; o != 0 {
				v = (v+1)<<o - 1
			} else if d := b.extra[3]; d != 0 {
				v = (v+(v&1))<<d - (v & 1)
			}
			if b.flags&8 != 0 && b.fix == nil {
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
		if depth == 16 && ch == 2 {
			dst[0], dst[1], dst[2], dst[3] = byte(x[0]), byte(x[0]>>8), byte(x[1]), byte(x[1]>>8)
			dst = dst[4:]
			continue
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
	if crc != b.crc || b.fix != nil && b.fix.bad || b.ext.bad || (b.extra[0] != 0 || b.fp != nil) && b.ext.data != nil && ext != b.check {
		return invalid
	}
	return nil
}
