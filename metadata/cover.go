package metadata

import (
	"bytes"
	"io"
)

// OpenCover locates native FLAC pictures or plain ID3v2.3/2.4 APIC frames.
// It prefers the first front cover, otherwise the first embedded image.
// A nil section with nil error means no cover. The encoded section borrows
// src; keep it open. Neither scanning nor reading changes src's file offset.
func OpenCover(src io.ReaderAt, size int64) (*io.SectionReader, string, error) {
	if src == nil || size < 0 {
		return nil, "", ErrInvalid
	}
	var art coverScan
	r := reader{src: io.NewSectionReader(src, 0, size), size: size, budget: maxBytes, items: 65536, art: &art}
	h, err := r.at(0, 10)
	if err != nil {
		return nil, "", err
	}
	switch {
	case string(h[:4]) == "fLaC":
		err = r.flac()
	case string(h[:3]) == "ID3" && (h[3] == 3 || h[3] == 4) && h[5] == 0:
		n := syncSize(h[6:])
		if n < 0 {
			return nil, "", ErrInvalid
		}
		err = r.sparseID3(h[3], int64(n))
	default:
		err = ErrUnsupported
	}
	if err != nil || art.length == 0 {
		return nil, "", err
	}
	return io.NewSectionReader(src, art.offset, art.length), r.CoverMIME, nil
}

type coverScan struct{ offset, length int64 }

func (r *reader) rememberCover(mime string, front bool, pos, n int64) {
	if n == 0 || mime == "-->" || r.art.length != 0 && !front {
		return
	}
	r.front, r.CoverMIME = front, mime
	*r.art = coverScan{pos, n}
}
func (r *reader) pictureBlock(pos, n int64) error {
	if n < 32 {
		return ErrInvalid
	}
	h, err := r.at(pos, 8)
	if err != nil {
		return err
	}
	m := int64(be.Uint32(h[4:]))
	if m > n-32 {
		return ErrInvalid
	}
	if m > 64<<10 {
		return ErrLimit
	}
	b, err := r.at(pos+8, m+4)
	if err != nil {
		return err
	}
	desc := int64(be.Uint32(b[m:]))
	if desc > n-32-m {
		return ErrInvalid
	}
	start := 32 + m + desc
	size, err := r.at(pos+start-4, 4)
	if err != nil {
		return err
	}
	length := int64(be.Uint32(size))
	if length > n-start {
		return ErrInvalid
	}
	r.rememberCover(string(b[:m]), be.Uint32(h) == 3, pos+start, length)
	return nil
}
func (r *reader) pictureFrame(pos, n int64) error {
	// Only scan the MIME, type and description. UTF-16 terminators must
	// be aligned to the start of the description, not the frame header.
	var header []byte
	start, scan := 0, 1
	for int64(len(header)) < n {
		if len(header) >= 64<<10 {
			return ErrLimit
		}
		size := n - int64(len(header))
		if size > 512 {
			size = 512
		}
		b, err := r.at(pos+int64(len(header)), size)
		if err != nil {
			return err
		}
		header = append(header, b...)
		if header[0] > 3 {
			return ErrInvalid
		}
		if start == 0 {
			i := bytes.IndexByte(header[scan:], 0)
			if i < 0 {
				scan = len(header)
				continue
			}
			scan += i
			if scan+2 >= len(header) {
				continue
			}
			start = scan + 2
			scan = start
		}
		step := 1
		if header[0] == 1 || header[0] == 2 {
			step = 2
		}
		for ; scan+step <= len(header); scan += step {
			if header[scan] == 0 && header[scan+step-1] == 0 {
				off := int64(scan + step)
				r.rememberCover(string(header[1:start-2]), header[start-1] == 3, pos+off, n-off)
				return nil
			}
		}
	}
	return ErrInvalid
}
