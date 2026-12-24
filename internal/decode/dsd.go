package decode

import (
	"github.com/YHQY-Dev/velora/v2/internal/dsd"
	"io"
)

const (
	CodecDSD     Codec     = "dsd"
	ContainerDSF Container = "dsf"
	ContainerDFF Container = "dff"
)

type dsdDecoder struct{ r *dsd.Stream }

func (d dsdDecoder) Read(p []byte) (int, error) { return d.r.Read(p) }
func (d dsdDecoder) Format() PCMFormat {
	return PCMFormat{SampleRate: d.r.Rate, Channels: d.r.Channels, BitsPerSample: 24}
}
func (d dsdDecoder) Info() StreamInfo {
	c := ContainerDFF
	if d.r.DSF {
		c = ContainerDSF
	}
	s := info(CodecDSD, c, d.Format(), d.r.Frames)
	s.SourceRate *= 8
	s.NominalBitrate = int64(s.SourceRate) * int64(s.Channels)
	return s
}
func (d dsdDecoder) SeekFrame(n int64) error {
	if n < 0 || n > d.r.Frames {
		return ErrFrameRange
	}
	return d.r.SeekFrame(n)
}

// OpenDSD reads raw DSF or DSDIFF and emits 24-bit PCM at one eighth of the bit rate.
func OpenDSD(src io.ReaderAt, size int64) (Decoder, error) {
	r, e := dsd.Open(src, size)
	if e != nil {
		return nil, e
	}
	return dsdDecoder{r}, nil
}
