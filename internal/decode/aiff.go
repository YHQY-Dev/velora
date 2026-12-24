package decode

import (
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"io"
)

const ContainerAIFF Container = "aiff"
const ContainerAIFC Container = "aifc"

var ErrInvalidAIFF = fault.Invalid("velora: invalid AIFF structure")
var ErrUnsupportedAIFF = fault.Feature("velora: unsupported AIFF encoding or layout")

type integerPCM struct {
	unsigned8 bool
	format    PCMFormat
	info      StreamInfo
	src       io.Reader
	left      int64 // -1 for an EOF-terminated AU or CAF payload
	partial   int   // bytes in the unfinished interleaved frame
	little    bool
	buf       [4]byte // only used when the caller requests less than one sample
	pending   []byte
	err       error
}

func (d *integerPCM) Format() PCMFormat { return d.format }
func (d *integerPCM) Info() StreamInfo  { return d.info }

// OpenAIFF reads integer AIFF or AIFF-C (NONE and sowt), COMM before SSND.
func OpenAIFF(src io.Reader) (Decoder, error) { return openAIFF(src, src) }

// AIFF rates have an explicit integer bit and 63 fraction bits. Accept
// only positive integers representable on every supported architecture.
func extendedRate(p []byte) int {
	e := int(binary.BigEndian.Uint16(p)) - 16383
	m := binary.BigEndian.Uint64(p[2:])
	if e < 0 || e > 30 || m>>63 == 0 || m<<(e+1) != 0 {
		return 0
	}
	return int(m >> (63 - e))
}
func openAIFF(src, original io.Reader) (Decoder, error) {
	var h [24]byte
	be := binary.BigEndian
	if e := readHeader(src, h[:12]); e != nil {
		return nil, e
	}
	kind := ContainerAIFF
	switch string(h[8:12]) {
	case "AIFC":
		kind = ContainerAIFC
	case "AIFF":
	default:
		return nil, ErrUnknownFormat
	}
	remaining := int64(be.Uint32(h[4:])) - 4
	if string(h[:4]) != "FORM" || remaining < 0 {
		return nil, ErrInvalidAIFF
	}
	d := &integerPCM{src: src}
	for remaining >= 8 {
		if e := readHeader(src, h[:8]); e != nil {
			return nil, e
		}
		n := int64(be.Uint32(h[4:]))
		skip := n + n%2
		remaining -= 8 + skip
		if remaining < 0 {
			return nil, ErrInvalidAIFF
		}
		switch string(h[:4]) {
		case "COMM":
			need := 18
			if kind == ContainerAIFC {
				need = 22
			}
			if d.format.Channels != 0 || n < int64(need) {
				return nil, ErrInvalidAIFF
			}
			if e := readHeader(src, h[:need]); e != nil {
				return nil, e
			}
			skip -= int64(need)
			channels := int(be.Uint16(h[:]))
			frames := int64(be.Uint32(h[2:]))
			depth := int(be.Uint16(h[6:]))
			rate := extendedRate(h[8:])
			if channels == 0 || depth == 0 {
				return nil, ErrInvalidAIFF
			}
			if depth > 32 || rate == 0 {
				return nil, ErrUnsupportedAIFF
			}
			if kind == ContainerAIFC {
				switch string(h[18:22]) {
				case "sowt":
					d.little = true
				case "NONE":
				default:
					return nil, ErrUnsupportedAIFF
				}
			}
			d.format = PCMFormat{SampleRate: rate, Channels: channels, BitsPerSample: 8 * ((depth + 7) / 8)}
			d.info = info(CodecPCM, kind, d.format, frames)
			d.info.BitsPerSample = depth
		case "SSND":
			if d.format.Channels == 0 {
				return nil, ErrUnsupportedAIFF
			}
			if n < 8 {
				return nil, ErrInvalidAIFF
			}
			if e := readHeader(src, h[:8]); e != nil {
				return nil, e
			}
			offset := int64(be.Uint32(h[:]))
			width := int64(d.format.Channels * d.format.BitsPerSample / 8)
			size := width * d.info.TotalFrames
			if size > n-8-offset {
				return nil, ErrInvalidAIFF
			}
			if e := skipPCM(src, offset); e != nil {
				return nil, e
			}
			return d.start(original, size), nil
		}
		if e := skipPCM(src, skip); e != nil {
			return nil, e
		}
	}
	if remaining == 0 && d.format.Channels != 0 && d.info.TotalFrames == 0 {
		return d, nil
	}
	return nil, ErrInvalidAIFF
}
func (d *integerPCM) start(original io.Reader, size int64) Decoder {
	d.left = size
	s, base := seekOrigin(original)
	if s == nil {
		return d
	}
	width := int64(d.format.Channels * d.format.BitsPerSample / 8)
	return &positioned{Decoder: d, seek: func(frame int64) error {
		if frame < 0 || frame > d.info.TotalFrames || base+frame*width < base {
			return ErrFrameRange
		}
		if _, e := s.Seek(base+frame*width, io.SeekStart); e != nil {
			return e
		}
		d.src, d.left, d.pending, d.err = s, size-frame*width, nil, nil
		return nil
	}}
}
func skipPCM(src io.Reader, n int64) error {
	if n == 0 {
		return nil
	}
	_, e := io.CopyN(io.Discard, src, n)
	if e == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return e
}
func (d *integerPCM) Read(dst []byte) (int, error) {
	if len(dst) == 0 {
		return 0, nil
	}
	if len(d.pending) == 0 {
		if d.err != nil {
			return 0, d.err
		}
		if d.left == 0 {
			return 0, io.EOF
		}
		w := d.format.BitsPerSample / 8
		// Convert in place. Never retain a caller-owned slice across reads.
		direct := len(dst) >= w
		out := dst
		if !direct {
			out = d.buf[:w]
		}
		n := len(out) / w * w
		if d.left >= 0 && int64(n) > d.left {
			n = int(d.left)
		}
		count, e := d.src.Read(out[:n])
		if count == 0 && e == nil {
			return 0, nil
		}
		if count%w != 0 && e == nil {
			m, err := io.ReadFull(d.src, out[count:count+w-count%w])
			count += m
			e = err
		}
		if d.left < 0 {
			width := w * d.format.Channels
			d.partial = (d.partial + count%width) % width
			if e == io.EOF && d.partial != 0 {
				e = io.ErrUnexpectedEOF
			}
		} else {
			d.left -= int64(count)
			if e == io.EOF && d.left != 0 {
				e = io.ErrUnexpectedEOF
			}
		}
		d.err = e
		count -= count % w
		if count == 0 {
			return 0, e
		}
		b := out[:count]
		if w == 1 && !d.unsigned8 {
			for i := range b {
				b[i] ^= 128
			}
		} else if !d.little {
			// Only whole samples reach this point. Specialize each byte width so
			// the inner loop has no variable-width reversal or per-sample branch.
			switch w {
			case 2:
				p := b
				const low = 0x00ff00ff00ff00ff
				for ; len(p) >= 8; p = p[8:] {
					x := binary.LittleEndian.Uint64(p)
					binary.LittleEndian.PutUint64(p, (x&low)<<8|(x>>8)&low)
				}
				for ; len(p) >= 2; p = p[2:] {
					p[0], p[1] = p[1], p[0]
				}
			case 3:
				for p := b; len(p) >= 3; p = p[3:] {
					p[0], p[2] = p[2], p[0]
				}
			case 4:
				for p := b; len(p) >= 4; p = p[4:] {
					binary.LittleEndian.PutUint32(p, binary.BigEndian.Uint32(p))
				}
			}
		}
		if direct {
			return count, nil
		}
		d.pending = b
	}
	n := copy(dst, d.pending)
	d.pending = d.pending[n:]
	return n, nil
}
