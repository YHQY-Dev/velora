// Package ogg reassembles a single logical stream (RFC 3533).
package ogg

import (
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"io"
)

var ErrInvalid = fault.Invalid("velora: invalid Ogg stream")
var ErrUnsupported = fault.Feature("velora: unsupported Ogg stream")

// Granule is -1 unless this is the final complete packet in its page.
// Data remains valid until the next call to Next.
type Packet struct {
	Data    []byte
	Granule int64
	EOS     bool
}

// Source supplies codec packets with optional granule positions.
type Source interface {
	Next() (Packet, error)
	PageCheckpoint() func()
}

type Reader struct {
	err                 error
	src                 io.Reader
	serial, sequence    uint32
	started, eos        bool
	granule             int64
	header              [27]byte
	segments            [255]byte
	body                []byte
	packet              []byte
	at, size, pos, last int
}

func New(src io.Reader) *Reader { return &Reader{src: src} }

var table = func() (t [256]uint32) {
	for i := range t {
		v := uint32(i) << 24
		for j := 0; j < 8; j++ {
			if v>>31 != 0 {
				v = v<<1 ^ 0x04c11db7
			} else {
				v <<= 1
			}
		}
		t[i] = v
	}
	return
}()

// Ogg uses the non-reflected CRC, not the IEEE hash/crc32 byte order.
var slices = func() (s [7][256]uint32) {
	for i, v := range table {
		for j := range s {
			v = v<<8 ^ table[v>>24]
			s[j][i] = v
		}
	}
	return
}()

func checksum(v uint32, p []byte) uint32 {
	for len(p) >= 8 {
		v ^= binary.BigEndian.Uint32(p)
		v = slices[6][v>>24] ^ slices[5][byte(v>>16)] ^ slices[4][byte(v>>8)] ^ slices[3][byte(v)] ^ slices[2][p[4]] ^ slices[1][p[5]] ^ slices[0][p[6]] ^ table[p[7]]
		p = p[8:]
	}
	for _, b := range p {
		v = v<<8 ^ table[byte(v>>24)^b]
	}
	return v
}
func (r *Reader) full(p []byte) error {
	_, err := io.ReadFull(r.src, p)
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}
func (r *Reader) page() error {
	h := r.header[:]
	if err := r.full(h[:]); err != nil {
		return err
	}
	le := binary.LittleEndian
	flags := h[5]
	serial, seq := le.Uint32(h[14:]), le.Uint32(h[18:])
	if string(h[:4]) != "OggS" || h[4] != 0 || flags&^7 != 0 {
		return ErrInvalid
	}
	if r.started && serial != r.serial {
		return ErrUnsupported
	}
	if (flags&2 != 0) == r.started || seq != r.sequence || (flags&1 != 0) != (len(r.packet) != 0) {
		return ErrInvalid
	}
	r.size = int(h[26])
	lace := r.segments[:r.size]
	if err := r.full(lace); err != nil {
		return err
	}
	total := 0
	r.last = -1
	for i, l := range lace {
		total += int(l)
		if l < 255 {
			r.last = i
		}
	}
	if cap(r.body) < total {
		// VBR pages often grow by only a few bytes. Round up with
		// bounded headroom, never beyond the largest legal page body.
		capacity := total + total/4
		// Leave room for VBR growth on large one-second audio pages.
		if total >= 16384 {
			capacity = total + total/2
		}
		if capacity > 255*255 {
			capacity = 255 * 255
		}
		r.body = make([]byte, total, capacity)
	}
	r.body = r.body[:total]
	if err := r.full(r.body); err != nil {
		return err
	}
	want := le.Uint32(h[22:])
	le.PutUint32(h[22:], 0)
	if checksum(checksum(checksum(0, h[:]), lace), r.body) != want {
		return ErrInvalid
	}
	r.eos = flags&4 != 0
	r.granule = int64(le.Uint64(h[6:]))
	if r.eos && (r.size > 0 && r.last != r.size-1 || r.size == 0 && len(r.packet) > 0) {
		return ErrInvalid
	}
	r.serial = serial
	r.started = true
	r.sequence++
	r.at = 0
	r.pos = 0
	return nil
}

// Next returns the next complete packet. A failed page cannot be resumed:
// its segment table and body may have been only partially read.
func (r *Reader) Next() (Packet, error) {
	if r.err != nil {
		return Packet{}, r.err
	}
	p, err := r.next()
	r.err = err
	return p, err
}

// PageCheckpoint is available only between complete packets at a page
// boundary. The caller must rewind the source before invoking the result.
func (r *Reader) PageCheckpoint() func() {
	seq, ok := r.PageSequence()
	if !ok {
		return nil
	}
	return r.PageCheckpointAt(seq)
}

func (r *Reader) PageSequence() (uint32, bool) {
	return r.sequence, r.err == nil && r.started && !r.eos && r.at == r.size
}

func (r *Reader) PageCheckpointAt(seq uint32) func() {
	if !r.started {
		return nil
	}
	serial := r.serial
	return func() {
		r.err = nil
		r.serial, r.sequence = serial, seq
		r.started, r.eos = true, false
		r.at, r.size, r.pos = 0, 0, 0
		r.packet = r.packet[:0]
	}
}

func (r *Reader) next() (Packet, error) {
	r.packet = r.packet[:0]
	for {
		if r.at == r.size {
			if r.eos {
				return Packet{}, io.EOF
			}
			if err := r.page(); err != nil {
				return Packet{}, err
			}
			continue
		}
		// Borrow contiguous packets directly. Only a continuation needs
		// storage independent of the page that is about to be overwritten.
		start := r.pos
		for r.at < r.size {
			n := int(r.segments[r.at])
			r.at++
			r.pos += n
			if n < 255 {
				break
			}
		}
		data := r.body[start:r.pos:r.pos]
		if len(r.packet)+len(data) > 16<<20 {
			return Packet{}, ErrUnsupported
		}
		continued := r.segments[r.at-1] == 255
		if len(r.packet) != 0 || continued {
			r.packet = append(r.packet, data...)
			data = r.packet
		}
		if !continued {
			p := Packet{Data: data, Granule: -1}
			if r.at-1 == r.last {
				p.Granule = r.granule
				p.EOS = r.eos
			}
			return p, nil
		}
	}
}
