package velora

import (
	"github.com/YHQY-Dev/velora/internal/tak"
	"io"
)

const CodecTAK Codec = "tak"
const ContainerTAK Container = "tak"

type takStream struct{ *tak.Stream }

func (d *takStream) Format() PCMFormat { return PCMFormat{d.Rate, d.Channels, d.Depth} }
func (d *takStream) Info() StreamInfo {
	frames := d.Frames
	if frames == 0 {
		frames = -1
	}
	return info(CodecTAK, ContainerTAK, d.Format(), frames)
}

// OpenTAK reads mono or stereo TAK codec 2 streams.
func OpenTAK(src io.Reader) (Decoder, error) { return openTAK(src, src, 0) }
func openTAK(src, original io.Reader, prefix int64) (Decoder, error) {
	s, pos := seekOrigin(original)
	pos -= prefix
	r, e := tak.Open(src)
	if e != nil {
		return nil, e
	}
	d := &takStream{r}
	if s == nil || pos < 0 {
		return d, nil
	}
	return &positioned{Decoder: d, seek: func(n int64) error {
		if n < 0 || d.Frames != 0 && n > d.Frames {
			return ErrFrameRange
		}
		if _, e := s.Seek(pos, io.SeekStart); e != nil {
			return e
		}
		next, e := tak.Open(s)
		if e != nil {
			return e
		}
		if next.Rate != d.Rate || next.Channels != d.Channels || next.Depth != d.Depth || next.Frames != d.Frames {
			return ErrFrameRange
		}
		d.Stream = next
		_, e = io.CopyN(io.Discard, next, n*int64(next.Channels*next.Depth/8))
		return e
	}}, nil
}
