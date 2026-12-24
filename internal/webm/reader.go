// Package webm demultiplexes a selected audio track without indexing
// media payloads. Element extents are always relative to the enclosing master.
package webm

import (
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"github.com/YHQY-Dev/velora/v2/internal/ogg"
	"io"
	"math"
	"math/bits"
)

var invalid = fault.Invalid("velora: malformed WebM audio")
var unsupported = fault.Feature("velora: unsupported WebM audio feature")

type span struct{ pos, end int64 }
type Reader struct {
	Matroska         bool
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

type Track struct {
	Codec, Language, Name string
	Matroska              bool
	Default, Supported    bool
	SampleRate, Channels  int
}

func Open(src io.ReaderAt, size int64) (*Reader, error) { return OpenTrack(src, size, -1) }
func OpenTrack(src io.ReaderAt, size int64, index int) (*Reader, error) {
	return parse(src, size, index, nil)
}
func Tracks(src io.ReaderAt, size int64) ([]Track, error) {
	var out []Track
	_, err := parse(src, size, -1, &out)
	return out, err
}
func parse(src io.ReaderAt, size int64, index int, out *[]Track) (*Reader, error) {
	count := 0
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
			r.Matroska = string(p) == "matroska"
			webm = string(p) == "webm" || r.Matroska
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
				if e := r.entry(t, index, &count, out); e != nil {
					return nil, e
				}
				if r.track != 0 {
					return r, nil
				}
			}
		}
		if out != nil && count > 0 {
			return r, nil
		}
		if index >= count {
			return nil, fault.TrackRange
		}
		return nil, unsupported
	}
	return nil, unsupported
}
func (r *Reader) audioInfo(s span, t *Track) error {
	for s.pos < s.end {
		id, v, err := r.element(&s)
		if err != nil {
			return err
		}
		switch id {
		case 0x9f:
			n, e := r.number(v)
			if e != nil {
				return e
			}
			if n == 0 || n > 255 {
				return invalid
			}
			t.Channels = int(n)
		case 0xb5:
			n, e := r.number(v)
			if e != nil {
				return e
			}
			var rate float64
			switch v.end - v.pos {
			case 4:
				rate = float64(math.Float32frombits(uint32(n)))
			case 8:
				rate = math.Float64frombits(n)
			default:
				return invalid
			}
			if rate >= 1 && rate <= 1<<30 && rate == math.Trunc(rate) {
				t.SampleRate = int(rate)
			}
		}
	}
	return nil
}
func (r *Reader) entry(s span, index int, count *int, out *[]Track) error {
	track := Track{Default: true}
	var ietf string
	var num, kind uint64
	var codec string
	var priv, audio span
	encoded := false
	for s.pos < s.end {
		id, v, e := r.element(&s)
		if e != nil {
			return e
		}
		switch id {
		case 0x88:
			var value uint64
			value, e = r.number(v)
			track.Default = value != 0
		case 0x536e:
			var name []byte
			name, e = r.read(v, 4096)
			track.Name = string(name)
		case 0x22b59c, 0x22b59d:
			var data []byte
			data, e = r.read(v, 256)
			if id == 0x22b59d {
				ietf = string(data)
			} else {
				track.Language = string(data)
			}
		case 0xd7:
			num, e = r.number(v)
		case 0x83:
			kind, e = r.number(v)
		case 0x86:
			var b []byte
			b, e = r.read(v, 256)
			codec = string(b)
		case 0xe1:
			audio = v
		case 0x63a2:
			priv = v
		case 0x6d80:
			encoded = true
		}
		if e != nil {
			return e
		}
	}
	if kind != 2 {
		return nil
	}
	if *count >= 256 {
		return fault.Limit
	}
	current := *count
	(*count)++
	if num == 0 {
		return invalid
	}
	if ietf != "" {
		track.Language = ietf
	}
	track.Matroska = r.Matroska
	track.Codec = codec
	track.Supported = !encoded && (codec == "A_OPUS" || codec == "A_VORBIS")
	if out != nil {
		if err := r.audioInfo(audio, &track); err != nil {
			return err
		}
		*out = append(*out, track)
		return nil
	}
	if index >= 0 && index != current || index < 0 && !track.Supported {
		return nil
	}
	if !track.Supported {
		return unsupported
	}
	r.track, r.Codec = num, codec
	p, e := r.read(priv, 4<<20)
	if e != nil {
		return e
	}
	r.Private = p
	r.buf = nil
	if codec == "A_VORBIS" {
		if len(p) == 0 || p[0] != 2 {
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
