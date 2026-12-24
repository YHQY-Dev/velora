package decode

import (
	"github.com/YHQY-Dev/velora/v2/internal/wv"
	"io"
)

const CodecWavPack Codec = "wavpack"
const ContainerWavPack Container = "wv"

type wavpackStream struct{ *wv.Stream }

func (d *wavpackStream) Format() PCMFormat {
	return PCMFormat{SampleRate: d.Rate, Channels: d.Channels, BitsPerSample: d.Depth}
}
func (d *wavpackStream) Info() StreamInfo {
	return info(CodecWavPack, ContainerWavPack, d.Format(), d.Frames)
}

// OpenWavPackCorrectedFloat32 restores hybrid audio without quantizing
// IEEE float samples to integer PCM. Both files remain caller-owned.
func OpenWavPackCorrectedFloat32(src, correction io.ReadSeeker) (FloatDecoder, error) {
	d, e := OpenWavPackCorrected(src, correction)
	if e != nil {
		return nil, e
	}
	return floatOutput(d)
}

// OpenWavPackCorrected restores hybrid audio using a matching .wvc.
// Both sources must be positioned at the first block. Missing or mismatched
// correction blocks are errors, never a silent switch to lossy decoding.
func OpenWavPackCorrected(src, correction io.ReadSeeker) (Decoder, error) {
	if src == nil || correction == nil {
		return nil, ErrInvalidOption
	}
	base, err := src.Seek(0, io.SeekCurrent)
	if err != nil {
		return nil, err
	}
	if base < 0 {
		return nil, ErrInvalidOption
	}
	r, e := wv.OpenCorrected(src, correction)
	if e != nil {
		return nil, e
	}
	return wrapWavPack(r, src, base, options{}), nil
}

// OpenWavPack reads WavPack without a correction stream.
func OpenWavPack(src io.Reader) (Decoder, error) { return openWavPack(src, src, 0, options{}) }
func openWavPack(src, original io.Reader, skip int64, o options) (Decoder, error) {
	s, start := seekOrigin(original)
	r, e := wv.Open(src)
	if e != nil {
		return nil, e
	}
	return wrapWavPack(r, s, start-skip, o), nil
}
func wrapWavPack(r *wv.Stream, s io.ReadSeeker, start int64, o options) Decoder {
	d := &wavpackStream{r}
	if s == nil || start < 0 {
		return d
	}
	r.EnableIndex(o.limits(128, 16))
	return &positioned{Decoder: d, seek: func(n int64) error {
		if n < 0 || n > 0xffffffff || d.Frames >= 0 && n > d.Frames {
			return ErrFrameRange
		}
		err := r.SeekFrame(s, start, n)
		if err == io.EOF {
			return ErrFrameRange
		}
		return err
	}}
}
