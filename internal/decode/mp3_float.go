package decode

import (
	"github.com/YHQY-Dev/velora/v2/internal/layer3"
	"io"
)

// FloatMP3 reads interleaved float32 samples, not bytes. Full scale is 1;
// overshoots are preserved. Frame positions count samples per channel.
type FloatMP3 interface {
	FloatDecoder
	Metadata() MP3Metadata
}

type floatMP3 struct{ r *layer3.Reader }

func (d floatMP3) Read(p []float32) (int, error) { return d.r.ReadFloat(p) }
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
