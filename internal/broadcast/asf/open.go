package asf

import (
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"io"
)

func asfReadAt(src io.ReaderAt, p []byte, off int64) error {
	n, err := src.ReadAt(p, off)
	if n == len(p) && err == io.EOF {
		return nil
	}
	if n != len(p) && err == nil {
		return io.ErrUnexpectedEOF
	}
	return truncated(err)
}
func truncated(err error) error {
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}
func (h header) Supported() bool { return h.StreamNumber != 0 && !h.encrypted && h.spread <= 1 }
func Open(src io.ReaderAt, size int64) ([]byte, *packetReader, error) {
	h, err := Inspect(src, size)
	if err != nil {
		return nil, nil, err
	}
	if !h.Supported() {
		return nil, nil, fault.Unsupported
	}
	p, err := openPacketsAt(src, size, h, 0)
	return h.CodecConfig, p, err
}
