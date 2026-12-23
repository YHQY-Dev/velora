package velora

import (
	"github.com/YHQY-Dev/velora/internal/wv"
	"io"
)

const CodecWavPack Codec = "wavpack"
const ContainerWavPack Container = "wv"

type wavpackStream struct{ *wv.Stream }

func (d *wavpackStream) Format() PCMFormat { return PCMFormat{d.Rate, d.Channels, d.Depth} }
func (d *wavpackStream) Info() StreamInfo {
	return StreamInfo{CodecWavPack, ContainerWavPack, d.Rate, d.Channels, d.Depth, d.Frames}
}

// OpenWavPack opens a lossless integer WavPack stream.
func OpenWavPack(src io.Reader) (Decoder, error) { return openWavPack(src, src, 0) }
func openWavPack(src, original io.Reader, skip int64) (Decoder, error) {
	s, start := seekOrigin(original)
	r, e := wv.Open(src)
	if e != nil {
		return nil, e
	}
	d := &wavpackStream{r}
	if s == nil || start < skip {
		return d, nil
	}
	return &positioned{Decoder: d, seek: func(n int64) error {
		if n < 0 || n > 0xffffffff || d.Frames >= 0 && n > d.Frames {
			return ErrFrameRange
		}
		if _, err := s.Seek(start-skip, io.SeekStart); err != nil {
			return err
		}
		next, err := wv.Open(s)
		if err != nil {
			return err
		}
		if _, err = io.CopyN(io.Discard, next, n*int64(d.Channels*d.Depth/8)); err != nil {
			if err == io.EOF {
				return ErrFrameRange
			}
			return err
		}
		d.Stream = next
		return nil
	}}, nil
}
