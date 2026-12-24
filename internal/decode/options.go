package decode

import (
	"errors"
	"io"
)

// SeekPolicy changes checkpoint density, never the requested frame.
type SeekPolicy uint8

const (
	SeekBalanced SeekPolicy = iota
	SeekDisabled
	SeekLowMemory
	SeekFast
)

var ErrInvalidOption = errors.New("velora: invalid decoder option")

type options struct {
	policy SeekPolicy
	budget int
	track  int // one-based; zero uses the container default
}

// Option configures Open and OpenFloat32. Later options of the same kind win.
type Option struct {
	kind  uint8
	value int
}

func WithSeekPolicy(p SeekPolicy) Option { return Option{1, int(p)} }

// WithIndexBudget sets a positive byte target for optional checkpoints.
// Estimates exclude mandatory headers, the origin, packet buffers and allocator overhead.
func WithIndexBudget(bytes int) Option { return Option{2, bytes} }
func WithTrack(index int) Option       { return Option{3, index} }
func parseOptions(opts []Option) (options, error) {
	var o options
	for _, arg := range opts {
		switch arg.kind {
		case 1:
			if arg.value > int(SeekFast) {
				return o, ErrInvalidOption
			}
			o.policy = SeekPolicy(arg.value)
		case 2:
			if arg.value <= 0 {
				return o, ErrInvalidOption
			}
			o.budget = arg.value
		case 3:
			if arg.value < 0 || arg.value == int(^uint(0)>>1) {
				return o, ErrInvalidOption
			}
			o.track = arg.value + 1
		default:
			return o, ErrInvalidOption
		}
	}
	return o, nil
}
func (o options) limits(max, cost int) (int, int) {
	scale := 4
	switch o.policy {
	case SeekLowMemory:
		max /= 4
		scale = 16
	case SeekFast:
		max *= 4
		scale = 1
	}
	if o.budget != 0 && max > o.budget/cost {
		max = o.budget / cost
	}
	max &^= 1
	if max < 2 {
		max = 1
	}
	return max, scale
}

// Open detects the container and returns interleaved integer PCM.
func Open(src io.Reader, opts ...Option) (Decoder, error) {
	if src == nil {
		return nil, ErrInvalidOption
	}
	o, e := parseOptions(opts)
	if e != nil {
		return nil, e
	}
	d, e := detect(src, o)
	if e == io.EOF {
		return nil, io.ErrUnexpectedEOF
	}
	if e != nil {
		return nil, e
	}
	if o == (options{}) {
		return d, nil
	}
	switch x := d.(type) {
	case *seekMP3:
		x.r.ConfigureIndex(o.limits(128, 544))
	case *positioned:
		if o.policy == SeekDisabled {
			return x.Decoder, nil
		}
		if t, ok := x.Decoder.(*takStream); ok {
			t.ConfigureIndex(o.limits(128, 24))
		}
		if f, ok := x.Decoder.(flacStream); ok {
			f.r.ConfigureIndex(o.limits(4096, 24))
		}
	case *seekAAC:
		if o.policy == SeekDisabled {
			return x.aacStream, nil
		}
		if x.he != nil {
			x.index.configure(o, 4, 512<<10, x.Format())
		} else {
			x.index.configure(o, 64, 16384, x.Format())
		}
	case dsdDecoder:
		if o.policy == SeekDisabled {
			return struct{ Decoder }{d}, nil
		}
	case *seekOgg:
		if o.policy == SeekDisabled {
			return x.oggStream, nil
		}
		x.options = o
		x.limitHistory()
	}
	return d, nil
}
func (s *seekIndex) configure(o options, max, cost int, f PCMFormat) {
	limit, scale := o.limits(max, cost)
	s.limit = limit
	s.stride = int64(f.Channels) * int64(f.SampleRate) * int64(f.BitsPerSample/8) * int64(scale) / 4
}
