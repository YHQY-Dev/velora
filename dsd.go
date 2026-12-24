package velora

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
func (d dsdDecoder) Format() PCMFormat          { return PCMFormat{d.r.Rate, d.r.Channels, 24} }
func (d dsdDecoder) Info() StreamInfo {
	c := ContainerDFF
	if d.r.DSF {
		c = ContainerDSF
	}
	return info(CodecDSD, c, d.Format(), d.r.Frames)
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
