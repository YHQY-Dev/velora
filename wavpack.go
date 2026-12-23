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
	return info(CodecWavPack, ContainerWavPack, d.Format(), d.Frames)
}

// OpenWavPack opens a lossless integer WavPack stream.
func OpenWavPack(src io.Reader) (Decoder, error) { return openWavPack(src, src, 0, options{}) }
func openWavPack(src, original io.Reader, skip int64, o options) (Decoder, error) {
	s, start := seekOrigin(original)
	r, e := wv.Open(src)
	if e != nil {
		return nil, e
	}
	d := &wavpackStream{r}
	if s == nil || start < skip {
		return d, nil
	}
	r.EnableIndex(o.limits(128, 16))
	return &positioned{Decoder: d, seek: func(n int64) error {
		if n < 0 || n > 0xffffffff || d.Frames >= 0 && n > d.Frames {
			return ErrFrameRange
		}
		err := r.SeekFrame(s, start-skip, n)
		if err == io.EOF {
			return ErrFrameRange
		}
		return err
	}}, nil
}
