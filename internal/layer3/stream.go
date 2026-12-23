package layer3

import (
	"errors"
	"io"
	"math"
)

var ErrInvalid = errors.New("velora: invalid MP3 frame")
var ErrUnsupported = errors.New("velora: unsupported MP3 feature")

type Reader struct {
	src               io.Reader
	Rate, Channels    int
	index, mode, size int
	crc               bool
	storage           [511 + 1441]byte
	saved             int
	filters           [2]filter
	pcm               [4608]byte
	ready             []byte
	err               error
}

func Open(src io.Reader) (*Reader, error) {
	r := &Reader{src: src}
	if err := r.header(true); err != nil {
		return nil, err
	}
	return r, nil
}
func (r *Reader) header(first bool) error {
	var h [10]byte
	if _, err := io.ReadFull(r.src, h[:4]); err != nil {
		if first && err == io.EOF {
			return io.ErrUnexpectedEOF
		}
		return err
	}
	if first && string(h[:3]) == "ID3" {
		if err := full(r.src, h[4:]); err != nil {
			return err
		}
		n := 0
		for _, x := range h[6:] {
			if x >= 128 {
				return ErrInvalid
			}
			n = n*128 + int(x)
		}
		if h[3] == 4 && h[5]&16 != 0 {
			n += 10
		}
		if _, err := io.CopyN(io.Discard, r.src, int64(n)); err != nil {
			if err == io.EOF {
				return io.ErrUnexpectedEOF
			}
			return err
		}
		if err := full(r.src, h[:4]); err != nil {
			return err
		}
	}
	if !first && string(h[:3]) == "TAG" {
		if err := full(r.src, make([]byte, 124)); err != nil {
			return err
		}
		return io.EOF
	}
	if h[0] != 255 || h[1]&0xe0 != 0xe0 {
		return ErrInvalid
	}
	if h[1]&30 != 26 {
		return ErrUnsupported
	}
	r.crc = h[1]&1 == 0
	rate := int(h[2] >> 2 & 3)
	br := h[2] >> 4
	if rate == 3 || br == 15 {
		return ErrInvalid
	}
	if br == 0 {
		return ErrUnsupported
	}
	channels := 2
	if h[3]>>6 == 3 {
		channels = 1
	}
	if !first && (r.index != rate || r.Channels != channels) {
		return ErrUnsupported
	}
	r.index = rate
	r.Rate = [3]int{44100, 48000, 32000}[rate]
	r.Channels = channels
	r.mode = 0
	if h[3]>>6 == 1 {
		r.mode = int(h[3] >> 4 & 3)
		if r.mode&1 != 0 {
			return ErrUnsupported
		}
	}
	r.size = 144000*[15]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}[br]/r.Rate + int(h[2]>>1&1) - 4
	return nil
}
func full(src io.Reader, p []byte) error {
	_, err := io.ReadFull(src, p)
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}
func (r *Reader) Read(dst []byte) (int, error) {
	if len(dst) == 0 {
		return 0, nil
	}
	if r.err != nil {
		return 0, r.err
	}
	if len(r.ready) == 0 {
		if r.size == 0 {
			r.err = r.header(false)
		}
		if r.err == nil {
			r.err = r.frame()
		}
		if r.err != nil {
			return 0, r.err
		}
		r.size = 0
	}
	n := copy(dst, r.ready)
	r.ready = r.ready[n:]
	return n, nil
}
func (r *Reader) frame() error {
	side := 17
	if r.Channels == 2 {
		side = 32
	}
	if r.crc {
		side += 2
	}
	var info [34]byte
	if err := full(r.src, info[:side]); err != nil {
		return err
	}
	b := cursor{data: info[:side], end: side * 8}
	if r.crc {
		b.take(16)
	}
	back := b.take(9)
	if back > r.saved {
		return ErrInvalid
	}
	b.take(7 - 2*r.Channels)
	var reuse [2]int
	for c := 0; c < r.Channels; c++ {
		reuse[c] = b.take(4)
	}
	l := &layout[r.index]
	var parts [2][2]part
	for g := range parts {
		for c := 0; c < r.Channels; c++ {
			parts[g][c] = parse(&b, l)
		}
	}
	if b.bad {
		return ErrInvalid
	}
	n := r.saved + r.size - side
	if err := full(r.src, r.storage[r.saved:n]); err != nil {
		return err
	}
	main := r.storage[r.saved-back : n]
	pos := 0
	var sf [2][22]int
	for g := range parts {
		var x [2][576]float64
		for c := 0; c < r.Channels; c++ {
			p := parts[g][c]
			end := pos + p.length
			if end > 8*len(main) {
				return ErrInvalid
			}
			bits := cursor{data: main, pos: pos, end: end}
			if !p.decode(&bits, l, g*reuse[c], &sf[c], &x[c]) {
				return ErrInvalid
			}
			pos = end
		}
		if r.mode == 2 {
			for i, m := range x[0] {
				s := x[1][i]
				x[0][i], x[1][i] = (m+s)/math.Sqrt2, (m-s)/math.Sqrt2
			}
		}
		for c := 0; c < r.Channels; c++ {
			r.filters[c].render(parts[g][c], &x[c], r.pcm[2*(g*576*r.Channels+c):], 2*r.Channels)
		}
	}
	r.saved = n
	if n > 511 {
		r.saved = 511
		copy(r.storage[:511], r.storage[n-511:n])
	}
	r.ready = r.pcm[:2304*r.Channels]
	return nil
}
