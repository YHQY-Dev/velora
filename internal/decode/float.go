package decode

import (
	"encoding/binary"
	"io"
	"math"

	"github.com/YHQY-Dev/velora/v2/internal/pcm"
)

// FloatDecoder reads interleaved samples, not bytes or frames. Unit amplitude
// denotes full scale. Values outside [-1,1] are not clipped.
type FloatDecoder interface {
	Info() StreamInfo
	Read([]float32) (int, error)
}
type SeekableFloatDecoder interface {
	FloatDecoder
	SeekFrame(int64) error
}

// OpenFloat32 selects native transform output before integer quantization.
// Integer sources are normalized directly at their original precision.
func OpenFloat32(src io.Reader, opts ...Option) (FloatDecoder, error) {
	d, e := Open(src, opts...)
	if e != nil {
		return nil, e
	}
	return floatOutput(d)
}
func floatOutput(d Decoder) (FloatDecoder, error) {
	base := d
	if s, ok := d.(*positioned); ok {
		base = s.Decoder
	}
	if w, ok := base.(*waveReader); ok && w.fp != nil {
		w.fp.native = true
	}
	if b, ok := base.(*broadcastStream); ok {
		b.native = true
	}
	switch x := d.(type) {
	case mp3Stream:
		x.r.EnableFloat()
		return floatMP3{x.r}, nil
	case *seekMP3:
		x.r.EnableFloat()
		return seekFloat{floatMP3{x.r}}, nil
	case *oggStream:
		x.enableFloat()
	case *seekOgg:
		x.enableFloat()
		x.limitHistory()
	case *aacStream:
		x.enableFloat()
	case *seekAAC:
		x.enableFloat()
		x.index.stride *= 2
	}
	f := &floatStream{src: d, width: d.Format().BitsPerSample / 8, native: d.Info().BitsPerSample == 0}
	if w, ok := base.(*waveReader); ok && w.fp != nil {
		f.native = true
	}
	if w, ok := base.(*wavpackStream); ok && w.Float {
		w.Native = true
		f.native = true
	}
	if s, ok := d.(SeekableDecoder); ok {
		return &seekSamples{f, s}, nil
	}
	return f, nil
}

func (d *aacStream) enableFloat() {
	n := 4096 * d.source.Channels
	if d.he != nil {
		n = 2 * len(d.he)
	}
	d.floats = make([]byte, n)
}

type floatStream struct {
	src    Decoder
	width  int
	native bool
	buf    [4096]byte
}
type seekSamples struct {
	*floatStream
	target SeekableDecoder
}

func (d *seekSamples) SeekFrame(frame int64) error { return d.target.SeekFrame(frame) }
func (d *floatStream) Info() StreamInfo            { return d.src.Info() }
func (d *floatStream) Read(out []float32) (int, error) {
	if len(out) == 0 {
		return 0, nil
	}
	w := d.width
	n := len(out)
	if n > len(d.buf)/w {
		n = len(d.buf) / w
	}
	b := d.buf[:n*w]
	size, e := d.src.Read(b)
	// A fragmented integer source can stop in the middle of a sample. Don't
	// block for a full output buffer, only finish that one sample.
	if rem := size % w; rem != 0 {
		if e == nil {
			m, err := io.ReadFull(d.src, b[size:size+w-rem])
			size += m
			e = err
		}
		if e == io.EOF {
			e = io.ErrUnexpectedEOF
		}
	}
	n = size / w
	out = out[:n]
	le := binary.LittleEndian
	switch w {
	case 1:
		for i := range out {
			out[i] = float32(int(b[i])-128) / 128
		}
	case 2:
		pcm.Float16(out, b)
	case 3:
		for i := range out {
			p := b[3*i:]
			v := int32(p[0])<<8 | int32(p[1])<<16 | int32(p[2])<<24
			out[i] = float32(v) / 2147483648
		}
	case 4:
		if d.native {
			for i := range out {
				out[i] = math.Float32frombits(le.Uint32(b[4*i:]))
			}
		} else {
			for i := range out {
				out[i] = float32(int32(le.Uint32(b[4*i:]))) / 2147483648
			}
		}
	}
	return n, e
}
