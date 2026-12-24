package decode

import (
	"github.com/YHQY-Dev/velora/v2/internal/tak"
	"io"
)

const CodecTAK Codec = "tak"
const ContainerTAK Container = "tak"

type takStream struct{ *tak.Stream }

func (d *takStream) Format() PCMFormat {
	return PCMFormat{SampleRate: d.Rate, Channels: d.Channels, BitsPerSample: d.Depth}
}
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
	r.ConfigureIndex(128, 4)
	return &positioned{Decoder: d, seek: func(n int64) error {
		if n < 0 || d.Frames != 0 && n > d.Frames {
			return ErrFrameRange
		}
		return d.Locate(s, pos, n)
	}}, nil
}
