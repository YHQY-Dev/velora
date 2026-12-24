package decode

import (
	"github.com/YHQY-Dev/velora/v2/internal/ape"
	"io"
)

const CodecAPE Codec = "ape"
const ContainerAPE Container = "ape"

type apeTrack struct{ *ape.Stream }

func (d apeTrack) Format() PCMFormat {
	return PCMFormat{SampleRate: d.Rate, Channels: d.Channels, BitsPerSample: d.Depth}
}
func (d apeTrack) Info() StreamInfo { return info(CodecAPE, ContainerAPE, d.Format(), d.Frames) }

// OpenAPE opens a Monkey's Audio 3.99 stream with an embedded seek table.
func OpenAPE(src io.Reader) (Decoder, error) { return openAPE(src, src, 0) }
func openAPE(src, original io.Reader, skip int64) (Decoder, error) {
	r, start := seekOrigin(original)
	s, err := ape.Open(src)
	if err != nil {
		return nil, err
	}
	d := apeTrack{s}
	if r == nil || start < skip {
		return d, nil
	}
	return &positioned{Decoder: d, seek: func(n int64) error {
		if n < 0 || n > s.Frames {
			return ErrFrameRange
		}
		return s.Seek(r, start-skip, n)
	}}, nil
}
