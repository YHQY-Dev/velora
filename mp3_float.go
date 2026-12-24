package velora

import (
	"github.com/YHQY-Dev/velora/v2/internal/layer3"
	"io"
)

// FloatMP3 reads interleaved float32 samples, not bytes. Full scale is 1;
// overshoots are preserved. Frame positions count samples per channel.
type FloatMP3 interface {
	Read([]float32) (int, error)
	Info() StreamInfo
	SampleRate() int
	Channels() int
	Metadata() MP3Metadata
}

// SeekableFloatMP3 is available when the source supports seeking.
type SeekableFloatMP3 interface {
	FloatMP3
	SeekFrame(int64) error
}
type floatMP3 struct{ r *layer3.Reader }

func (d floatMP3) Read(p []float32) (int, error) { return d.r.ReadFloat(p) }
func (d floatMP3) SampleRate() int               { return d.r.Rate }
func (d floatMP3) Channels() int                 { return d.r.Channels }
func (d floatMP3) Metadata() MP3Metadata         { return d.r.Info }

type seekFloat struct{ floatMP3 }

func (d seekFloat) SeekFrame(n int64) error { return seekLayer3(d.r, n) }

// OpenMP3Float32 bypasses integer quantization and clipping.
func OpenMP3Float32(src io.Reader) (FloatMP3, error) {
	r, err := layer3.OpenFloat(src)
	if err != nil {
		return nil, err
	}
	d := floatMP3{r}
	if s, pos := seekOrigin(src); s != nil {
		r.EnableSeek(s, pos)
		return seekFloat{d}, nil
	}
	return d, nil
}
