// Package packets reads compressed audio packets, not PCM. The caller owns
// the source. Packet data remains valid until the next read on that stream.
package packets

import (
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"io"

	"github.com/YHQY-Dev/velora/v2/internal/ogg"
	"github.com/YHQY-Dev/velora/v2/internal/webm"
)

var ErrInvalid = fault.Invalid("velora: invalid compressed packet stream")
var ErrUnsupported = fault.Feature("velora: unsupported compressed packet stream")

// Opus reads mapping families 0 and 1. PreSkip and all positions are at 48 kHz.
type Opus struct {
	Channels     int
	PreSkip      uint16
	OriginalRate uint32
	GainQ8       int16
	r            ogg.Source
	layout       *Mapping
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
	if p.Granule != 0 {
		return nil, ErrInvalid
	}
	d, err := opusHeader(r, p.Data)
	if err != nil {
		return nil, err
	}
	return d.readTags()
}

// OpenWebMOpus reads the first supported audio track if it is Opus.
func OpenWebMOpus(src io.ReaderAt, size int64) (*Opus, error) {
	return OpenWebMOpusTrack(src, size, -1)
}

// OpenWebMOpusTrack selects an audio index; -1 selects the first supported track.
func OpenWebMOpusTrack(src io.ReaderAt, size int64, index int) (*Opus, error) {
	r, e := webm.OpenTrack(src, size, index)
	if e != nil {
		return nil, e
	}
	if r.Codec != "A_OPUS" {
		return nil, ErrUnsupported
	}
	return opusHeader(r, r.Private)
}

// OpusChannels validates an identification packet without reading tags or payloads.
func OpusChannels(h []byte) (int, error) {
	p, e := opusHeader(nil, h)
	if e != nil {
		return 0, e
	}
	return p.Channels, nil
}
func opusHeader(r ogg.Source, h []byte) (*Opus, error) {
	if len(h) < 19 || string(h[:8]) != "OpusHead" || h[9] == 0 {
		return nil, ErrInvalid
	}
	if h[8] > 15 || h[18] > 1 || h[9] > 8 || h[18] == 0 && h[9] > 2 {
		return nil, ErrUnsupported
	}
	le := binary.LittleEndian
	d := &Opus{int(h[9]), le.Uint16(h[10:]), le.Uint32(h[12:]), int16(le.Uint16(h[16:])), r, nil}
	if h[18] == 1 {
		if len(h) < 21+d.Channels {
			return nil, ErrInvalid
		}
		m := &Mapping{Streams: int(h[19]), Coupled: int(h[20])}
		if m.Streams < 1 || m.Streams > 8 || m.Coupled > m.Streams {
			return nil, ErrUnsupported
		}
		copy(m.Map[:], h[21:21+d.Channels])
		for _, v := range m.Map[:d.Channels] {
			if v != 255 && int(v) >= m.Streams+m.Coupled {
				return nil, ErrInvalid
			}
		}
		d.layout = m
	}
	return d, nil
}
func (d *Opus) readTags() (*Opus, error) {
	le := binary.LittleEndian
	p, err := d.r.Next()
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

// PageSequence reports the next Ogg page number at a resumable boundary.
// It returns false for WebM, partial pages and the end of a stream.
func (d *Opus) PageSequence() (uint32, bool) {
	if r, ok := d.r.(*ogg.Reader); ok {
		return r.PageSequence()
	}
	return 0, false
}

// PageCheckpointAt creates a packet cursor reset for a saved PageSequence
// from this same logical stream. Seek the source to the corresponding page
// offset before invoking it. WebM returns nil. No synthesis state is restored.
func (d *Opus) PageCheckpointAt(sequence uint32) func() {
	if r, ok := d.r.(*ogg.Reader); ok {
		return r.PageCheckpointAt(sequence)
	}
	return nil
}

// Next validates the RFC 6716 section 3 framing and reports the untrimmed duration.
func (d *Opus) Next() (OpusPacket, error) {
	p, err := d.r.Next()
	if err != nil {
		return OpusPacket{}, err
	}
	n := 0
	if d.layout != nil {
		rest := p.Data
		for i := 0; i < d.layout.Streams; i++ {
			var used *int
			var length int
			if i+1 < d.layout.Streams {
				used = &length
			}
			samples := parseOpus(rest, nil, used)
			if samples == 0 || i > 0 && samples != n {
				return OpusPacket{}, ErrInvalid
			}
			n = samples
			rest = rest[length:]
		}
	} else {
		n = opusDuration(p.Data)
	}
	if n == 0 {
		return OpusPacket{}, ErrInvalid
	}
	if w, ok := d.r.(*webm.Reader); ok {
		w.Samples += int64(n)
		if w.Padding > 0 {
			p.EOS = true
			p.Granule = w.Samples - (w.Padding*48000+500000000)/1000000000
		}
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

func splitOpus(p []byte, out *[48][]byte) int { return parseOpus(p, out, nil) }

// For all but the final stream RFC 6716 Appendix B codes the final
// frame length explicitly, after the regular VBR length fields.
func parseOpus(p []byte, out *[48][]byte, used *int) int {
	original := len(p)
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
		if used != nil {
			var ok bool
			p, ok = delimited(p, original, frames, 0, used)
			if !ok {
				return 0
			}
		}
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
		if used != nil {
			var ok bool
			p, ok = delimited(p, original, 1, total, used)
			if !ok {
				return 0
			}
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
