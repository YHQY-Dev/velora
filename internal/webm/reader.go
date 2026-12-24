// Package webm demultiplexes the first supported audio track without indexing
// media payloads. Element extents are always relative to the enclosing master.
package webm

import (
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"github.com/YHQY-Dev/velora/v2/internal/ogg"
	"io"
	"math/bits"
)

var invalid = fault.Invalid("velora: malformed WebM audio")
var unsupported = fault.Feature("velora: unsupported WebM audio feature")

type span struct{ pos, end int64 }
type Reader struct {
	src              io.ReaderAt
	segment, cluster span
	track            uint64
	lace             lacing
	Codec            string
	Private          []byte
	headers          [][]byte
	buf              []byte
	head             [16]byte
	Padding          int64
	Samples          int64
}

func vint(p []byte, id bool) (uint64, int) {
	if len(p) == 0 || p[0] == 0 {
		return 0, 0
	}
	n := bits.LeadingZeros8(p[0]) + 1
	if n > len(p) || id && n > 4 {
		return 0, 0
	}
	v := uint64(p[0])
	if !id {
		v ^= 1 << (8 - n)
	}
	for _, b := range p[1:n] {
		v = v<<8 | uint64(b)
	}
	return v, n
}
func (r *Reader) element(parent *span) (uint64, span, error) {
	size := parent.end - parent.pos
	if size == 0 {
		return 0, span{}, io.EOF
	}
	if size > 12 {
		size = 12
	}
	if size < 2 {
		return 0, span{}, invalid
	}
	p := r.head[:size]
	if _, e := r.src.ReadAt(p, parent.pos); e != nil {
		return 0, span{}, e
	}
	id, n := vint(p, true)
	length, m := vint(p[n:], false)
	if n == 0 || m == 0 {
		return 0, span{}, invalid
	}
	pos := parent.pos + int64(n+m)
	if length == 1<<(7*m)-1 {
		if id != 0x18538067 {
			return 0, span{}, unsupported
		}
		length = uint64(parent.end - pos)
	}
	if int64(length) > parent.end-pos {
		return 0, span{}, invalid
	}
	parent.pos = pos + int64(length)
	return id, span{pos, parent.pos}, nil
}
func (r *Reader) read(s span, max int64) ([]byte, error) {
	n := s.end - s.pos
	if n < 1 || n > max {
		return nil, invalid
	}
	if int64(cap(r.buf)) < n {
		r.buf = make([]byte, n)
	}
	p := r.buf[:n]
	_, e := r.src.ReadAt(p, s.pos)
	return p, e
}
func (r *Reader) number(s span) (uint64, error) {
	p, e := r.read(s, 8)
	var x uint64
	for _, b := range p {
		x = x<<8 | uint64(b)
	}
	return x, e
}
func Open(src io.ReaderAt, size int64) (*Reader, error) {
	r := &Reader{src: src}
	file := span{0, size}
	id, header, e := r.element(&file)
	if e != nil {
		return nil, e
	}
	if id != 0x1a45dfa3 {
		return nil, invalid
	}
	webm := false
	for header.pos < header.end {
		id, s, e := r.element(&header)
		if e != nil {
			return nil, e
		}
		if id == 0x4282 {
			p, e := r.read(s, 32)
			if e != nil {
				return nil, e
			}
			webm = string(p) == "webm"
		}
	}
	if !webm {
		return nil, unsupported
	}
	for file.pos < file.end {
		id, s, e := r.element(&file)
		if e != nil {
			return nil, e
		}
		if id == 0x18538067 {
			r.segment = s
			break
		}
	}
	for r.segment.pos < r.segment.end {
		id, s, e := r.element(&r.segment)
		if e != nil {
			return nil, e
		}
		if id == 0x1f43b675 {
			return nil, unsupported
		}
		if id != 0x1654ae6b {
			continue
		}
		for s.pos < s.end {
			id, t, e := r.element(&s)
			if e != nil {
				return nil, e
			}
			if id == 0xae {
				if e := r.entry(t); e != nil {
					return nil, e
				}
				if r.track != 0 {
					return r, nil
				}
			}
		}
	}
	return nil, unsupported
}
func (r *Reader) entry(s span) error {
	var num, kind uint64
	var codec string
	var priv span
	encoded := false
	for s.pos < s.end {
		id, v, e := r.element(&s)
		if e != nil {
			return e
		}
		switch id {
		case 0xd7:
			num, e = r.number(v)
		case 0x83:
			kind, e = r.number(v)
		case 0x86:
			var b []byte
			b, e = r.read(v, 256)
			codec = string(b)
		case 0x63a2:
			priv = v
		case 0x6d80:
			encoded = true
		}
		if e != nil {
			return e
		}
	}
	if kind != 2 || codec != "A_OPUS" && codec != "A_VORBIS" {
		return nil
	}
	if encoded {
		return unsupported
	}
	if num == 0 {
		return invalid
	}
	r.track, r.Codec = num, codec
	p, e := r.read(priv, 4<<20)
	if e != nil {
		return e
	}
	r.Private = p
	r.buf = nil
	if codec == "A_VORBIS" {
		if p[0] != 2 {
			return invalid
		}
		p = p[1:]
		var lengths [2]int
		for i := range lengths {
			for {
				if len(p) == 0 {
					return invalid
				}
				v := p[0]
				p = p[1:]
				lengths[i] += int(v)
				if v != 255 {
					break
				}
			}
		}
		a, b := lengths[0], lengths[0]+lengths[1]
		if b >= len(p) {
			return invalid
		}
		r.Private = p[:a]
		r.headers = [][]byte{p[a:b], p[b:]}
	}
	return nil
}
func (r *Reader) PageCheckpoint() func() {
	if r.lace.count != 0 {
		return nil
	}
	segment, cluster, headers := r.segment, r.cluster, r.headers
	samples := r.Samples
	return func() {
		r.segment, r.cluster, r.headers = segment, cluster, headers
		r.lace = lacing{}
		r.Samples = samples
		r.Padding = 0
	}
}
func (r *Reader) Next() (ogg.Packet, error) {
	if r.lace.count != 0 {
		return r.pop(), nil
	}
	if len(r.headers) > 0 {
		p := r.headers[0]
		r.headers = r.headers[1:]
		return ogg.Packet{Data: p}, nil
	}
	for {
		for r.cluster.pos == r.cluster.end {
			id, s, e := r.element(&r.segment)
			if e != nil {
				return ogg.Packet{}, e
			}
			if id == 0x1f43b675 {
				r.cluster = s
			}
		}
		id, s, e := r.element(&r.cluster)
		if e != nil {
			return ogg.Packet{}, e
		}
		var block span
		var pad uint64
		switch id {
		case 0xa3:
			block = s
		case 0xa0:
			for s.pos < s.end {
				id, v, e := r.element(&s)
				if e != nil {
					return ogg.Packet{}, e
				}
				switch id {
				case 0xa1:
					block = v
				case 0x75a2:
					pad, e = r.number(v)
					if e != nil {
						return ogg.Packet{}, e
					}
				}
			}
		default:
			continue
		}
		p, e := r.read(block, 16<<20)
		if e != nil {
			return ogg.Packet{}, e
		}
		num, n := vint(p, false)
		if n == 0 || len(p) <= n+3 {
			return ogg.Packet{}, invalid
		}
		if num != r.track {
			continue
		}
		if pad > 120000000 {
			return ogg.Packet{}, unsupported
		}
		if e := r.lace.parse(p[n+3:], p[n+2]&6, int64(pad)); e != nil {
			return ogg.Packet{}, e
		}
		return r.pop(), nil
	}
}
