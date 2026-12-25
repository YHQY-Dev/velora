package velora

import (
	"fmt"
	"io"
)

// DecodeError reports where Check stopped. Frame counts complete playable
// PCM frames delivered before the failure, not the compressed byte offset.
// Frame is -1 when opening failed and Info is then empty.
type DecodeError struct {
	Info  StreamInfo
	Frame int64
	Err   error
}

func (e *DecodeError) Unwrap() error { return e.Err }
func (e *DecodeError) Error() string {
	if e.Frame < 0 {
		return fmt.Sprintf("velora: open: %v", e.Err)
	}
	return fmt.Sprintf("velora: %s/%s at PCM frame %d: %v", e.Info.Container, e.Info.Codec, e.Frame, e.Err)
}

// Check opens src and decodes to EOF without retaining PCM. It reports
// decoder errors, not a checksum verification or a guarantee of completeness
// for formats where a shortened stream may also be valid. It consumes src.
func Check(src io.Reader, opts ...Option) error {
	d, err := Open(src, opts...)
	if err != nil {
		return &DecodeError{Frame: -1, Err: err}
	}
	f := d.Format()
	width := int64(f.Channels) * int64(f.BitsPerSample/8)
	n, err := io.Copy(io.Discard, d)
	if err == nil && n%width != 0 {
		err = io.ErrUnexpectedEOF
	}
	if err != nil {
		return &DecodeError{Info: d.Info(), Frame: n / width, Err: err}
	}
	return nil
}
