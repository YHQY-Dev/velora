package decode

import (
	"io"

	"github.com/YHQY-Dev/velora/v2/internal/aac"
	"github.com/YHQY-Dev/velora/v2/internal/scan"
	"github.com/YHQY-Dev/velora/v2/packets"
)

var ErrInvalidAAC = aac.ErrInvalid
var ErrUnsupportedAAC = aac.ErrUnsupported

// OpenADTS decodes AAC-LC channel configurations 1–7. ADTS has no standard priming edit.
func OpenADTS(src io.Reader) (Decoder, error) {
	s, pos := seekOrigin(src)
	return openADTS(src, s, pos)
}
func openADTS(src io.Reader, s io.ReadSeeker, pos int64) (Decoder, error) {
	var reset func() (*packets.Audio, error)
	if s != nil {
		cursor := scan.New(src, s)
		src, s = cursor, cursor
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

// OpenM4A decodes the first sound track, honoring its edit list.
func OpenM4A(src io.ReaderAt, size int64) (Decoder, error) {
	return OpenM4ATrack(src, size, 0)
}

// M4ATrackCount counts sound tracks, including unsupported codecs.
func M4ATrackCount(src io.ReaderAt, size int64) (int, error) { return packets.M4ATrackCount(src, size) }

// OpenM4ATrack selects a zero-based sound track in movie order.
func OpenM4ATrack(src io.ReaderAt, size int64, index int) (Decoder, error) {
	p, err := packets.OpenM4ATrack(src, size, index)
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
	multi      []byte
	he         []byte
	prepared   bool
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
	if d.he != nil {
		return PCMFormat{SampleRate: len(d.he) / 4096 * d.source.SampleRate, Channels: 2, BitsPerSample: depth}
	}
	return PCMFormat{SampleRate: d.source.SampleRate, Channels: d.source.Channels, BitsPerSample: depth}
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
	c.BackPairFirst = p.BackPairFirst()
	c.FrontPairFirst = p.FrontPairFirst()
	c.Downsampled = p.DownsampledSBR()
	unit, e := p.Next()
	if e != nil {
		return e
	}
	if e = c.Prepare(unit); e != nil {
		return e
	}
	if d.codec != nil && (d.he != nil) != c.HE() {
		return ErrInvalidAAC
	}
	*d = aacStream{multi: d.multi, floats: d.floats, container: d.container, source: p, codec: c, skip: p.Priming, left: p.Frames, prepared: true}
	if p.Channels > 2 && d.multi == nil {
		d.multi = make([]byte, 2048*p.Channels)
	}
	if c.HE() {
		factor := int64(2)
		if p.DownsampledSBR() {
			factor = 1
		}
		d.he = make([]byte, 4096*factor)
		d.skip *= factor
		d.left *= factor
	}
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
	stream := &seekAAC{aacStream: d, reset: reset, s: s}
	if d.he != nil {
		stream.index.limit = 4
	}
	return stream, nil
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
		if d.multi != nil {
			dst = d.multi
		}
		block := int64(1024)
		if d.he != nil {
			dst = d.he
			block = int64(len(d.he) / 4)
		}
		if d.floats != nil {
			dst = d.floats
		}
		width := int64(d.Format().Channels * d.Format().BitsPerSample / 8)
		direct := d.skip == 0 && int64(len(p)) >= width*block && (d.left < 0 || d.left >= block)
		if direct {
			dst = p[:width*block]
		}
		var e error
		if d.prepared {
			e = d.codec.Output(dst, d.floats != nil)
			d.prepared = false
		} else {
			var unit []byte
			unit, e = d.source.Next()
			if e == nil {
				e = d.codec.Render(unit, dst, d.floats != nil)
			}
		}
		if e != nil {
			d.err = e
			return 0, e
		}
		if d.skip >= block {
			d.skip -= block
			continue
		}
		n := block - d.skip
		if d.left >= 0 {
			if n > d.left {
				n = d.left
			}
			d.left -= n
		}
		if direct {
			return int(width * n), nil
		}
		d.pending = dst[d.skip*width : (d.skip+n)*width]
		d.skip = 0
	}
	n := copy(p, d.pending)
	d.pending = d.pending[n:]
	return n, nil
}
