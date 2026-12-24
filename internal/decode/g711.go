package decode

import (
	"encoding/binary"
	"io"
	"math"
)

const (
	CodecALaw  Codec = "alaw"
	CodecMuLaw Codec = "mulaw"
)

func lawTable(a bool) (out [256]uint16) {
	for i := range out {
		x := i ^ 0xff
		if a {
			x = i ^ 0x55
		}
		exp := (x >> 4) & 7
		mant := x & 15
		v := ((mant*8 + 132) << exp) - 132
		if a {
			v = mant*16 + 8
			if exp > 0 {
				v = (v + 256) << (exp - 1)
			}
		}
		if (x&128 != 0) != a {
			v = -v
		}
		out[i] = uint16(v)
	}
	return
}

var aLaw, muLaw = lawTable(true), lawTable(false)

type g711 struct {
	raw     *integerPCM
	table   *[256]uint16
	sample  [2]byte
	pending bool
}

func (d *g711) Info() StreamInfo  { return d.raw.info }
func (d *g711) Format() PCMFormat { f := d.raw.format; f.BitsPerSample = 16; return f }
func (d *g711) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if d.pending {
		p[0] = d.sample[1]
		d.pending = false
		return 1, nil
	}
	out := p
	if len(p) == 1 {
		out = d.sample[:]
	}
	n, err := d.raw.Read(out[:len(out)/2])
	for i := n - 1; i >= 0; i-- {
		binary.LittleEndian.PutUint16(out[i*2:], d.table[out[i]])
	}
	if n != 0 && len(p) == 1 {
		p[0] = out[0]
		d.pending = true
		return 1, nil
	}
	return n * 2, err
}
func openLaw(src, original io.Reader, k Container, f PCMFormat, size int64, codec Codec) (Decoder, error) {
	if f.Channels < 1 || f.Channels > 65535 || f.SampleRate < 1 || f.SampleRate > math.MaxInt32 || f.BitsPerSample != 8 || size < -1 || size >= 0 && size%int64(f.Channels) != 0 {
		return nil, errPCMHeader
	}
	frames := size
	if size >= 0 {
		frames /= int64(f.Channels)
	}
	s := info(codec, k, f, frames)
	s.TrimStart, s.TrimEnd = 0, 0
	s.NominalBitrate = int64(f.SampleRate) * int64(f.Channels) * 8
	s.AverageBitrate = s.NominalBitrate
	d := &g711{raw: &integerPCM{src: src, format: f, info: s, unsigned8: true, left: size}, table: &muLaw}
	if codec == CodecALaw {
		d.table = &aLaw
	}
	if size >= 0 {
		if seek, ok := d.raw.start(original, size).(SeekableDecoder); ok {
			return &positioned{Decoder: d, seek: func(n int64) error {
				if err := seek.SeekFrame(n); err != nil {
					return err
				}
				d.pending = false
				return nil
			}}, nil
		}
	}
	return d, nil
}
