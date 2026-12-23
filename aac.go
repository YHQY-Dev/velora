package velora

import (
	"io"

	"github.com/YHQY-Dev/velora/internal/aac"
	"github.com/YHQY-Dev/velora/packets"
)

var ErrInvalidAAC = aac.ErrInvalid
var ErrUnsupportedAAC = aac.ErrUnsupported

// OpenADTS decodes mono or stereo AAC-LC. ADTS has no standard priming edit.
func OpenADTS(src io.Reader) (Decoder, error) {
	s, pos := seekOrigin(src)
	return openADTS(src, s, pos)
}
func openADTS(src io.Reader, s io.ReadSeeker, pos int64) (Decoder, error) {
	var reset func() (*packets.Audio, error)
	if s != nil {
		reset = func() (*packets.Audio, error) {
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
	return openAAC(p, reset, s)
}

// OpenM4A decodes single-track AAC-LC or ALAC with at most one normal-rate edit.
func OpenM4A(src io.ReaderAt, size int64) (Decoder, error) {
	p, err := packets.OpenM4A(src, size)
	if err != nil {
		return nil, err
	}
	// The sample table is immutable; its remaining suffix is the cursor.
	initial := *p
	if p.ALAC != nil {
		return openLossless(p)
	}
	return openAAC(p, func() (*packets.Audio, error) { next := initial; return &next, nil }, nil)
}

type aacStream struct {
	container  Container
	source     *packets.Audio
	codec      *aac.Decoder
	buf        [4096]byte
	floats     []byte
	pending    []byte
	skip, left int64
	err        error
}

func (d *aacStream) Format() PCMFormat {
	depth := 16
	if d.floats != nil {
		depth = 32
	}
	return PCMFormat{d.source.SampleRate, d.source.Channels, depth}
}
func (d *aacStream) init(p *packets.Audio) error {
	c := d.codec
	if c == nil {
		var e error
		c, e = aac.New(p.SampleRate, p.Channels)
		if e != nil {
			return e
		}
	} else {
		if d.source.SampleRate != p.SampleRate || d.source.Channels != p.Channels {
			return ErrInvalidAAC
		}
		// Bookmarks refer to this cursor, not a particular payload buffer.
		*d.source = *p
		p = d.source
		c.Reset()
	}
	*d = aacStream{floats: d.floats, container: d.container, source: p, codec: c, skip: p.Priming, left: p.Frames}
	if d.left == 0 {
		d.left = -1
	}
	return nil
}
func openAAC(p *packets.Audio, reset func() (*packets.Audio, error), s io.Seeker) (Decoder, error) {
	d := &aacStream{container: ContainerADTS}
	if reset != nil && s == nil {
		d.container = ContainerM4A
	}
	if err := d.init(p); err != nil {
		return nil, err
	}
	if reset == nil {
		return d, nil
	}
	return &seekAAC{aacStream: d, reset: reset, s: s}, nil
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
		dst := d.buf[:]
		if d.floats != nil {
			dst = d.floats
		}
		unit, e := d.source.Next()
		if e == nil {
			e = d.codec.Render(unit, dst, d.floats != nil)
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
		width := int64(d.source.Channels * d.Format().BitsPerSample / 8)
		d.pending = dst[d.skip*width : (d.skip+n)*width]
		d.skip = 0
	}
	n := copy(p, d.pending)
	d.pending = d.pending[n:]
	return n, nil
}
