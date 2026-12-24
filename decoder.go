package velora

import (
	"github.com/YHQY-Dev/velora/v2/internal/decode"
	"io"
)

// Decoder returns interleaved integer PCM bytes in Format().
type Decoder interface {
	io.Reader
	Format() PCMFormat
	Info() StreamInfo
}

// FloatDecoder returns interleaved samples, including overshoots beyond full scale.
type FloatDecoder interface {
	Read([]float32) (int, error)
	Info() StreamInfo
}

// FrameSeeker positions the next read at a zero-based playable frame.
type FrameSeeker interface{ SeekFrame(int64) error }
type SeekableDecoder interface {
	Decoder
	FrameSeeker
}
type SeekableFloatDecoder interface {
	FloatDecoder
	FrameSeeker
}

// SeekFrame accepts either kind of decoder. An unsuccessful seek may move the cursor.
func SeekFrame(d interface{ Info() StreamInfo }, frame int64) error {
	if s, ok := d.(FrameSeeker); ok {
		return s.SeekFrame(frame)
	}
	return ErrNotSeekable
}

// Open detects the container at the current position. The caller owns src.
func Open(src io.Reader, opts ...Option) (Decoder, error) { return decode.Open(src, opts...) }

// OpenFloat32 selects native floating output where available.
func OpenFloat32(src io.Reader, opts ...Option) (FloatDecoder, error) {
	return decode.OpenFloat32(src, opts...)
}

// Option applies to Open and OpenFloat32. Later values override earlier ones.
type Option = decode.Option
type SeekPolicy = decode.SeekPolicy

const (
	SeekBalanced  = decode.SeekBalanced
	SeekDisabled  = decode.SeekDisabled
	SeekLowMemory = decode.SeekLowMemory
	SeekFast      = decode.SeekFast
)

func WithSeekPolicy(p SeekPolicy) Option { return decode.WithSeekPolicy(p) }

// WithIndexBudget limits optional checkpoints, not mandatory container tables.
func WithIndexBudget(bytes int) Option { return decode.WithIndexBudget(bytes) }

// WithTrack selects a zero-based audio index from Probe, including unsupported entries.
func WithTrack(index int) Option { return decode.WithTrack(index) }
