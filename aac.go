package velora

import (
	"github.com/YHQY-Dev/velora/internal/aac"
	"github.com/YHQY-Dev/velora/packets"
	"io"
)

var ErrInvalidAAC = aac.ErrInvalid
var ErrUnsupportedAAC = aac.ErrUnsupported

// OpenADTS decodes mono or stereo AAC-LC. ADTS has no standard priming edit.
func OpenADTS(src io.Reader) (Decoder, error) {
	s, pos := seekOrigin(src)
	return openADTS(src, s, pos)
}
func openADTS(src io.Reader, s io.ReadSeeker, pos int64) (Decoder, error) {
	var reset func() (*packets.AAC, error)
	if s != nil {
		reset = func() (*packets.AAC, error) {
			if _, err := s.Seek(pos, io.SeekStart); err != nil {
				return nil, err
			}
			return packets.OpenADTS(s)
		}
	}
	p, err := packets.OpenADTS(src)
	if err != nil {
		return nil, err
	}
	return openAAC(p, reset)
}

// OpenM4A decodes single-track AAC-LC, applying a single normal-rate edit.
func OpenM4A(src io.ReaderAt, size int64) (Decoder, error) {
	reset := func() (*packets.AAC, error) { return packets.OpenM4A(src, size) }
	p, err := reset()
	if err != nil {
		return nil, err
	}
	return openAAC(p, reset)
}

type aacStream struct {
	source     *packets.AAC
	codec      *aac.Decoder
	buf        [4096]byte
	pending    []byte
	skip, left int64
	err        error
}

func (d *aacStream) Format() PCMFormat { return PCMFormat{d.source.SampleRate, d.source.Channels, 16} }
func (d *aacStream) init(p *packets.AAC) error {
	c, e := aac.New(p.SampleRate, p.Channels)
	if e != nil {
		return e
	}
	*d = aacStream{source: p, codec: c, skip: p.Priming, left: p.Frames}
	if d.left == 0 {
		d.left = -1
	}
	return nil
}
func openAAC(p *packets.AAC, reset func() (*packets.AAC, error)) (Decoder, error) {
	d := new(aacStream)
	if err := d.init(p); err != nil {
		return nil, err
	}
	if reset == nil {
		return d, nil
	}
	return &positioned{Decoder: d, seek: func(n int64) error {
		if n < 0 || n > 1<<60 || p.Frames != 0 && n > p.Frames {
			return ErrFrameRange
		}
		next, err := reset()
		if err != nil {
			return err
		}
		if err = d.init(next); err != nil {
			return err
		}
		_, err = io.CopyN(io.Discard, d, n*int64(2*p.Channels))
		if err == io.EOF {
			return ErrFrameRange
		}
		return err
	}}, nil
}
func (d *aacStream) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for len(d.pending) == 0 {
		if d.err != nil {
			return 0, d.err
		}
		if d.left == 0 {
			return 0, io.EOF
		}
		unit, e := d.source.Next()
		if e == nil {
			e = d.codec.Decode(unit, d.buf[:])
		}
		if e != nil {
			d.err = e
			return 0, e
		}
		if d.skip >= 1024 {
			d.skip -= 1024
			continue
		}
		n := 1024 - d.skip
		if d.left >= 0 {
			if n > d.left {
				n = d.left
			}
			d.left -= n
		}
		width := int64(d.source.Channels * 2)
		d.pending = d.buf[d.skip*width : (d.skip+n)*width]
		d.skip = 0
	}
	n := copy(p, d.pending)
	d.pending = d.pending[n:]
	return n, nil
}
