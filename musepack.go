package velora

import (
	"github.com/YHQY-Dev/velora/internal/musepack"
	"io"
)

const CodecMusepack Codec = "musepack"
const ContainerMusepack Container = "mpc"

type mpcStream struct{ *musepack.Decoder }

func (d *mpcStream) Format() PCMFormat { return PCMFormat{d.Rate, d.Channels, 16} }
func (d *mpcStream) Info() StreamInfo {
	return info(CodecMusepack, ContainerMusepack, d.Format(), d.Frames)
}

// OpenMusepack reads SV8 audio packets with a declared sample count.
func OpenMusepack(src io.Reader) (Decoder, error) { return openMusepack(src, src, 0) }
func openMusepack(src, original io.Reader, prefix int64) (Decoder, error) {
	s, pos := seekOrigin(original)
	pos -= prefix
	r, e := musepack.Open(src)
	if e != nil {
		return nil, e
	}
	d := &mpcStream{r}
	if s == nil || pos < 0 {
		return d, nil
	}
	return &positioned{Decoder: d, seek: func(n int64) error {
		if n < 0 || n > d.Frames {
			return ErrFrameRange
		}
		if _, e := s.Seek(pos, io.SeekStart); e != nil {
			return e
		}
		next, e := musepack.Open(s)
		if e != nil {
			return e
		}
		if next.Rate != d.Rate || next.Channels != d.Channels || next.Frames != d.Frames {
			return ErrFrameRange
		}
		d.Decoder = next
		_, e = io.CopyN(io.Discard, next, n*int64(next.Channels*2))
		return e
	}}, nil
}
