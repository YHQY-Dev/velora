package velora

import (
	"bytes"
	"io"
	"math"

	"github.com/YHQY-Dev/velora/internal/ogg"
	"github.com/YHQY-Dev/velora/internal/opus"
	"github.com/YHQY-Dev/velora/internal/vorbis"
	"github.com/YHQY-Dev/velora/packets"
)

var (
	ErrInvalidOgg        = ogg.ErrInvalid
	ErrUnsupportedOgg    = ogg.ErrUnsupported
	ErrInvalidVorbis     = vorbis.ErrInvalid
	ErrUnsupportedVorbis = vorbis.ErrUnsupported
)

// OpenOgg decodes sequential Vorbis or Opus links with the same PCM format.
// A seekable source enables exact sample-frame positioning by replay.
func OpenOgg(src io.Reader) (Decoder, error) {
	s, pos := seekOrigin(src)
	return openOgg(src, s, pos)
}

type oggStream struct {
	src      io.Reader
	link     *oggLink
	position int64
	err      error
}

type oggLink struct {
	io.Reader
	Rate, Channels int
}

// Inspect the first signature without reading ahead into another link.
func readLink(src io.Reader) (*oggLink, error) {
	var head [27 + 255 + 8]byte
	if _, e := io.ReadFull(src, head[:27]); e != nil {
		return nil, e
	}
	n := 27 + int(head[26])
	if _, e := io.ReadFull(src, head[27:n+8]); e != nil {
		return nil, e
	}
	input := io.MultiReader(bytes.NewReader(head[:n+8]), src)
	if string(head[n:n+8]) == "OpusHead" {
		p, e := packets.OpenOpus(input)
		if e != nil {
			return nil, e
		}
		return &oggLink{opus.New(p), 48000, p.Channels}, nil
	}
	r := ogg.New(input)
	p, err := r.Next()
	if err != nil {
		return nil, err
	}
	if len(p.Data) < 7 || string(p.Data[:7]) != "\x01vorbis" {
		return nil, ErrUnsupportedOgg
	}
	v, e := vorbis.Open(r, p.Data)
	if e != nil {
		return nil, e
	}
	return &oggLink{v, v.Rate, v.Channels}, nil
}
func openOgg(src io.Reader, s io.ReadSeeker, pos int64) (Decoder, error) {
	link, err := readLink(src)
	if err != nil {
		return nil, err
	}
	d := &oggStream{src: src, link: link}
	if s != nil && pos >= 0 {
		return &seekOgg{d, s, pos}, nil
	}
	return d, nil
}
func (d *oggStream) Format() PCMFormat { return PCMFormat{d.link.Rate, d.link.Channels, 16} }
func (d *oggStream) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for d.err == nil {
		n, err := d.link.Read(p)
		d.position += int64(n)
		if err != io.EOF {
			d.err = err
			return n, err
		}
		// Distinguish clean EOF between links from a truncated page header.
		var first [1]byte
		if _, d.err = io.ReadFull(d.src, first[:]); d.err != nil {
			break
		}
		next, e := readLink(io.MultiReader(bytes.NewReader(first[:]), d.src))
		if e != nil {
			d.err = e
			break
		}
		if next.Rate != d.link.Rate || next.Channels != d.link.Channels {
			d.err = ErrUnsupportedOgg
			break
		}
		d.link = next
	}
	return 0, d.err
}

type seekOgg struct {
	*oggStream
	s      io.ReadSeeker
	origin int64
}

func (d *seekOgg) SeekFrame(frame int64) error {
	width := int64(2 * d.link.Channels)
	if frame < 0 || frame > math.MaxInt64/width {
		return ErrFrameRange
	}
	target := frame * width
	if target < d.position || d.err != nil {
		if _, e := d.s.Seek(d.origin, io.SeekStart); e != nil {
			return e
		}
		link, e := readLink(d.s)
		if e != nil {
			d.err = e
			return e
		}
		*d.oggStream = oggStream{src: d.s, link: link}
	}
	if target == d.position {
		return nil
	}
	_, err := io.CopyN(io.Discard, d.oggStream, target-d.position)
	if err == io.EOF {
		return ErrFrameRange
	}
	return err
}
