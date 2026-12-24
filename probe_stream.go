package velora

import (
	"bytes"
	"io"
	"math"
	"time"
)

func clockDuration(ticks, rate uint64) time.Duration {
	if rate == 0 || rate > math.MaxUint32 || ticks/rate > math.MaxInt64/1_000_000_000 {
		return 0
	}
	n := ticks/rate*uint64(time.Second) + ticks%rate*uint64(time.Second)/rate
	if n > math.MaxInt64 {
		return 0
	}
	return time.Duration(n)
}

// ProbeStream inspects a sequential source and returns a reader replaying the
// prefix, including on failure. Continue reading from the returned reader, not
// src. Containers requiring a file extent return ErrRandomAccess. The replay
// reader does not add seek capability or take ownership of src.
func ProbeStream(src io.Reader) (MediaInfo, io.Reader, error) {
	if src == nil {
		return MediaInfo{}, nil, ErrInvalidOption
	}
	p := prefixReader{src: src}
	var h [8]byte
	_, err := p.ReadAt(h[:], 0)
	var m MediaInfo
	if err == nil {
		switch string(h[:4]) {
		case "\x30\x26\xb2\x75", "DSD ", "FRM8", "\x1a\x45\xdf\xa3":
			err = ErrRandomAccess
		default:
			if string(h[4:]) == "ftyp" {
				err = ErrRandomAccess
			} else {
				m, err = Probe(&p, math.MaxInt64)
			}
		}
	}
	if err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	replay := bytes.NewReader(p.buf)
	p.buf = nil
	return m, io.MultiReader(replay, &p), err
}

type prefixReader struct {
	src     io.Reader
	buf     []byte
	pending error
}

// Split a final (n, err) so ReadFull cannot hide an input failure at an
// exact header boundary. Replay delivers the same failure after the prefix.
func (p *prefixReader) Read(dst []byte) (int, error) {
	if len(dst) == 0 {
		return 0, nil
	}
	if p.pending != nil {
		return 0, p.pending
	}
	for i := 0; i < 100; i++ {
		n, err := p.src.Read(dst)
		if n != 0 || err != nil {
			p.pending = err
			if n != 0 {
				return n, nil
			}
			return 0, err
		}
	}
	p.pending = io.ErrNoProgress
	return 0, p.pending
}

func (p *prefixReader) ReadAt(dst []byte, off int64) (int, error) {
	if off < 0 || off > 8<<20-int64(len(dst)) {
		return 0, ErrLimit
	}
	end := int(off) + len(dst)
	var err error
	if end > len(p.buf) {
		start := len(p.buf)
		p.buf = append(p.buf, make([]byte, end-start)...)
		n, e := io.ReadFull(p, p.buf[start:])
		p.buf = p.buf[:start+n]
		err = e
	}
	if off > int64(len(p.buf)) {
		return 0, err
	}
	return copy(dst, p.buf[off:]), err
}
