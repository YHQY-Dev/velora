package packets

import (
	"encoding/binary"
	"io"

	"github.com/YHQY-Dev/velora/v2/internal/ogg"
)

// Speex reads one Ogg logical stream. FrameSize is per channel. The
// declared packet duration does not account for encoder delay or EOS trim.
type Speex struct {
	SampleRate, Channels             int
	Mode, FrameSize, FramesPerPacket int
	r                                *ogg.Reader
}

// SpeexPacket is a compressed packet, not decoded samples. Granule is -1
// except at a page timestamp. Data is borrowed until the next Next call.
type SpeexPacket struct {
	Data    []byte
	Granule int64
	EOS     bool
}

// OpenSpeex consumes the identification, comment and extra headers.
func OpenSpeex(src io.Reader) (*Speex, error) {
	r := ogg.New(src)
	p, err := r.Next()
	if err != nil {
		return nil, err
	}
	s, extra, err := speexHeader(p.Data)
	if err != nil {
		return nil, err
	}
	s.r = r
	for i := 0; i <= extra; i++ {
		p, err = r.Next()
		if err == io.EOF {
			return nil, io.ErrUnexpectedEOF
		}
		if err != nil {
			return nil, err
		}
		if p.EOS {
			return nil, ErrInvalid
		}
		if i == 0 && !validSpeexComment(p.Data) {
			return nil, ErrInvalid
		}
	}
	return s, nil
}
func speexHeader(h []byte) (*Speex, int, error) {
	if len(h) < 8 || string(h[:8]) != "Speex   " {
		return nil, 0, ErrUnsupported
	}
	if len(h) < 80 {
		return nil, 0, ErrInvalid
	}
	field := func(at int) int { return int(int32(binary.LittleEndian.Uint32(h[at:]))) }
	if field(32) != len(h) {
		return nil, 0, ErrInvalid
	}
	s := &Speex{SampleRate: field(36), Mode: field(40), Channels: field(48), FrameSize: field(56), FramesPerPacket: field(64)}
	extra := field(68)
	if s.Mode < 0 || s.Mode > 2 || s.Channels > 2 || extra > 64 {
		return nil, 0, ErrUnsupported
	}
	if s.SampleRate <= 0 || s.Channels < 1 || s.FrameSize != 160<<s.Mode || s.FramesPerPacket < 1 || extra < 0 {
		return nil, 0, ErrInvalid
	}
	return s, extra, nil
}
func validSpeexComment(p []byte) bool {
	// The vendor string precedes the count, with no Vorbis framing bit.
	skipString := func() bool {
		if len(p) < 4 {
			return false
		}
		n := int64(binary.LittleEndian.Uint32(p))
		p = p[4:]
		if n > int64(len(p)) {
			return false
		}
		p = p[n:]
		return true
	}
	if !skipString() || len(p) < 4 {
		return false
	}
	count := binary.LittleEndian.Uint32(p)
	p = p[4:]
	for ; count > 0; count-- {
		if !skipString() {
			return false
		}
	}
	return true
}

// Next returns the next compressed packet, or io.EOF at the link boundary.
func (s *Speex) Next() (SpeexPacket, error) {
	p, e := s.r.Next()
	if e != nil {
		return SpeexPacket{}, e
	}
	if len(p.Data) == 0 {
		return SpeexPacket{}, ErrInvalid
	}
	return SpeexPacket{p.Data, p.Granule, p.EOS}, nil
}
