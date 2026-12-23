// Package packets reads compressed audio packets, not PCM. The caller owns
// the source. Packet data remains valid until the next read on that stream.
package packets

import (
	"encoding/binary"
	"github.com/YHQY-Dev/velora/internal/fault"
	"io"

	"github.com/YHQY-Dev/velora/internal/ogg"
)

var ErrInvalid = fault.Invalid("velora: invalid compressed packet stream")
var ErrUnsupported = fault.Feature("velora: unsupported compressed packet stream")

// Opus reads mapping family 0. PreSkip and all positions are at 48 kHz.
type Opus struct {
	Channels     int
	PreSkip      uint16
	OriginalRate uint32
	GainQ8       int16
	r            *ogg.Reader
}

// OpusPacket retains the TOC and all framing bytes. A negative Granule
// means this packet does not carry a page timestamp.
type OpusPacket struct {
	Data    []byte
	Samples int
	Granule int64
	EOS     bool
}

// OpenOpus reads OpusHead and OpusTags from a single Ogg logical stream.
func OpenOpus(src io.Reader) (*Opus, error) {
	r := ogg.New(src)
	p, err := r.Next()
	if err != nil {
		return nil, err
	}
	h := p.Data
	if len(h) < 19 || string(h[:8]) != "OpusHead" || h[9] == 0 || p.Granule != 0 {
		return nil, ErrInvalid
	}
	if h[8] > 15 || h[18] != 0 || h[9] > 2 {
		return nil, ErrUnsupported
	}
	le := binary.LittleEndian
	d := &Opus{int(h[9]), le.Uint16(h[10:]), le.Uint32(h[12:]), int16(le.Uint16(h[16:])), r}
	p, err = r.Next()
	if err != nil {
		return nil, err
	}
	if len(p.Data) < 16 || string(p.Data[:8]) != "OpusTags" {
		return nil, ErrInvalid
	}
	tags := p.Data[8:]
	vendor := le.Uint32(tags)
	if vendor > uint32(len(tags)-8) {
		return nil, ErrInvalid
	}
	tags = tags[4+int(vendor):]
	if len(tags) < 4 {
		return nil, ErrInvalid
	}
	count := le.Uint32(tags)
	tags = tags[4:]
	for ; count > 0; count-- {
		if len(tags) < 4 {
			return nil, ErrInvalid
		}
		n := le.Uint32(tags)
		if n > uint32(len(tags)-4) {
			return nil, ErrInvalid
		}
		tags = tags[4+int(n):]
	}
	return d, nil
}

// PageCheckpoint returns a packet cursor reset function at a complete
// non-final page boundary, or nil inside a page. Before calling it, seek
// the underlying reader back to its position at the time of the checkpoint.
func (d *Opus) PageCheckpoint() func() { return d.r.PageCheckpoint() }

// Next validates the RFC 6716 section 3 framing and reports the untrimmed duration.
func (d *Opus) Next() (OpusPacket, error) {
	p, err := d.r.Next()
	if err != nil {
		return OpusPacket{}, err
	}
	n := opusDuration(p.Data)
	if n == 0 {
		return OpusPacket{}, ErrInvalid
	}
	return OpusPacket{p.Data, n, p.Granule, p.EOS}, nil
}

// Frames appends the raw frames to dst, excluding TOC, lengths and padding.
// Returned slices borrow the packet storage and expire on the next read.
func (p OpusPacket) Frames(dst [][]byte) ([][]byte, error) {
	var frames [48][]byte
	if splitOpus(p.Data, &frames) == 0 {
		return dst, ErrInvalid
	}
	for _, frame := range frames {
		if frame == nil {
			break
		}
		dst = append(dst, frame)
	}
	return dst, nil
}

func opusDuration(p []byte) int { return splitOpus(p, nil) }

func splitOpus(p []byte, out *[48][]byte) int {
	if len(p) == 0 {
		return 0
	}
	toc := p[0]
	config := toc >> 3
	p = p[1:]
	duration := [4]int{480, 960, 1920, 2880}[config&3]
	if config >= 16 {
		duration = 120 << (config & 3)
	} else if config >= 12 {
		duration = 480 << (config & 1)
	}
	frames := 1
	vbr := false
	switch toc & 3 {
	case 1, 2:
		frames = 2
		vbr = toc&3 == 2
	case 3:
		if len(p) == 0 {
			return 0
		}
		ctrl := p[0]
		p = p[1:]
		frames = int(ctrl & 63)
		vbr = ctrl&128 != 0
		if ctrl&64 != 0 {
			for {
				if len(p) == 0 {
					return 0
				}
				v := int(p[0])
				p = p[1:]
				pad := v
				if v == 255 {
					pad--
				}
				if pad > len(p) {
					return 0
				}
				p = p[:len(p)-pad]
				if v != 255 {
					break
				}
			}
		}
	}
	if frames == 0 || duration*frames > 5760 {
		return 0
	}
	var sizes [48]int
	if !vbr {
		if len(p)%frames != 0 || len(p)/frames > 1275 {
			return 0
		}
		for i := 0; i < frames; i++ {
			sizes[i] = len(p) / frames
		}
	} else {
		total := 0
		for i := 1; i < frames; i++ {
			if len(p) == 0 {
				return 0
			}
			n := int(p[0])
			p = p[1:]
			if n >= 252 {
				if len(p) == 0 {
					return 0
				}
				n += 4 * int(p[0])
				p = p[1:]
			}
			sizes[i-1] = n
			total += n
		}
		if total > len(p) || len(p)-total > 1275 {
			return 0
		}
		sizes[frames-1] = len(p) - total
	}
	if out != nil {
		for i, n := range sizes[:frames] {
			out[i] = p[:n:n]
			p = p[n:]
		}
	}
	return frames * duration
}
