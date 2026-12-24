package wv

import (
	"bytes"
	"io"
)

// Metadata lengths count 16-bit words, optionally with one pad byte.
func metadata(p *[]byte) (byte, []byte, error) {
	b := *p
	if len(b) < 2 {
		return 0, nil, invalid
	}
	id, n := b[0], int(b[1])*2
	b = b[2:]
	if id&128 != 0 {
		if len(b) < 2 {
			return 0, nil, invalid
		}
		n += int(le.Uint16(b)) << 9
		b = b[2:]
	}
	if n > len(b) || n == 0 && id&64 != 0 {
		return 0, nil, invalid
	}
	*p = b[n:]
	return id & 63, b[:n-int(id>>6&1)], nil
}

type sidecar struct {
	src                   io.ReadSeeker
	origin, start, offset int64
	buf                   []byte
	header                [32]byte
	state                 correction
}
type correction struct {
	bitstream
	diff, err, acc, delta [2]int32
}

func OpenCorrected(src, side io.ReadSeeker) (*Stream, error) {
	if src == nil || side == nil {
		return nil, invalid
	}
	origin, e := side.Seek(0, io.SeekCurrent)
	if e != nil {
		return nil, e
	}
	if origin < 0 {
		return nil, invalid
	}
	s := &Stream{src: src, side: &sidecar{src: side, origin: origin}}
	if e := s.next(); e != nil {
		return nil, e
	}
	return s, nil
}
func (s *sidecar) read(h []byte, b *block) error {
	flags := le.Uint32(h[24:])
	if flags&8 == 0 {
		return unsupported
	}
	if flags&0x800 != 0 {
		s.start = s.offset
	}
	p := s.header[:]
	if _, e := io.ReadFull(s.src, p); e != nil {
		if e == io.EOF {
			return io.ErrUnexpectedEOF
		}
		return e
	}
	if string(p[:4]) != "wvpk" || !bytes.Equal(p[8:28], h[8:28]) {
		return invalid
	}
	size := int(le.Uint32(p[4:])) - 24
	if size < 0 || size > 16<<20 || size%2 != 0 {
		return invalid
	}
	s.offset += 32 + int64(size)
	if b == nil {
		_, e := s.src.Seek(int64(size), io.SeekCurrent)
		return e
	}
	s.buf = resize(s.buf, size)
	if _, e := io.ReadFull(s.src, s.buf); e != nil {
		if e == io.EOF {
			return io.ErrUnexpectedEOF
		}
		return e
	}
	s.state = correction{}
	b.fix = &s.state
	b.crc = le.Uint32(p[28:])
	data := s.buf
	for len(data) > 0 {
		id, v, e := metadata(&data)
		if e != nil {
			return e
		}
		switch id {
		case 7:
			if e := b.fix.shaping(v, b.channels); e != nil {
				return e
			}
		case 11:
			if b.fix.data != nil {
				return invalid
			}
			b.fix.data = v
		case 12:
			if len(v) < 4 {
				return invalid
			}
			b.check = le.Uint32(v)
			b.ext.data = v[4:]
		case 0:
		default:
			if id&32 == 0 {
				return unsupported
			}
		}
	}
	return nil
}
func (c *correction) shaping(v []byte, ch int) error {
	if len(v) == 2 {
		for i, x := range v {
			w := int32(int8(x)) * 8
			if w > 0 {
				w += (w + 64) >> 7
			}
			c.acc[i] = w << 16
		}
		return nil
	}
	if len(v) != 4*ch && len(v) != 6*ch {
		return invalid
	}
	for i := 0; i < ch; i++ {
		c.err[i] = expand(le.Uint16(v[4*i:]))
		c.acc[i] = expand(le.Uint16(v[4*i+2:]))
		if len(v) == 6*ch {
			c.delta[i] = expand(le.Uint16(v[4*ch+2*i:]))
		}
	}
	return nil
}
func (b *block) stereo(x *[2]int32) {
	if b.flags&16 != 0 && b.channels == 2 {
		x[1] -= x[0] >> 1
		x[0] += x[1]
	}
}

// Predictor history always follows the lossy path. For cross terms only,
// run the corrected residual through a disposable copy of each predictor.
func (b *block) correct(x [2]int32, i int) [2]int32 {
	c := b.fix
	y := [2]int32{x[0] + c.diff[0], x[1] + c.diff[1]}
	cross := b.flags&32 != 0
	for j := 0; j < b.count; j++ {
		if cross {
			f := b.filters[j]
			f.run(&y, i, b.channels)
		}
		b.filters[j].run(&x, i, b.channels)
	}
	if !cross {
		y = [2]int32{x[0] + c.diff[0], x[1] + c.diff[1]}
	}
	b.stereo(&x)
	b.stereo(&y)
	if b.flags&64 != 0 {
		for j := 0; j < b.channels; j++ {
			c.acc[j] += c.delta[j]
			w := c.acc[j] >> 16
			feedback := -int32((int64(w)*int64(c.err[j]) + 512) >> 10)
			diff := x[j] - y[j]
			if b.flags&0x20000000 != 0 && w < 0 && feedback != 0 {
				if feedback == c.err[j] {
					if feedback > 0 {
						feedback--
					} else {
						feedback++
					}
				}
				diff += feedback
			}
			c.err[j] = diff
			y[j] -= feedback
		}
	}
	return y
}
