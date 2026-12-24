package decode

import (
	"github.com/YHQY-Dev/velora/v2/internal/tta"
	"io"
)

const CodecTTA Codec = "tta"
const ContainerTTA Container = "tta"

type ttaStream struct{ *tta.Stream }

func (d ttaStream) Format() PCMFormat {
	return PCMFormat{SampleRate: d.Rate, Channels: d.Channels, BitsPerSample: d.Bits}
}
func (d ttaStream) Info() StreamInfo { return info(CodecTTA, ContainerTTA, d.Format(), d.Total) }
func openTTA(src, original io.Reader) (Decoder, error) {
	s, pos := seekOrigin(original)
	r, e := tta.Open(src)
	if e != nil {
		return nil, e
	}
	d := ttaStream{r}
	if s == nil || pos < 4 {
		return d, nil
	}
	return &positioned{Decoder: d, seek: func(n int64) error {
		if n < 0 || n > r.Total {
			return ErrFrameRange
		}
		return r.SeekFrame(s, pos-4, n)
	}}, nil
}
