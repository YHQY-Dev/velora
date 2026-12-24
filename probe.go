package velora

import (
	"encoding/binary"
	"errors"
	"io"

	"github.com/YHQY-Dev/velora/v2/internal/ogg"
	"github.com/YHQY-Dev/velora/v2/internal/vorbis"
	"github.com/YHQY-Dev/velora/v2/internal/webm"
	"github.com/YHQY-Dev/velora/v2/packets"
)

// TrackInfo describes a header, not a guarantee of successful decoding. Index
// counts audio tracks only. CodecID preserves unrecognized container identifiers.
// Default is WebM FlagDefault; Enabled is the separate MP4 tkhd flag.
type TrackInfo struct {
	Index                       int
	Codec                       Codec
	CodecID, Language           string
	Default, Enabled, Supported bool
	SampleRate, Channels        int
}
type MediaInfo struct {
	Container Container
	Tracks    []TrackInfo
}

// Probe borrows [0,size) without moving the caller's cursor. It inspects
// container headers, not all payloads. Total header reads are capped at 8 MiB.
func Probe(src io.ReaderAt, size int64) (MediaInfo, error) {
	if src == nil || size < 0 {
		return MediaInfo{}, ErrInvalidOption
	}
	r := &headerReader{src: io.NewSectionReader(src, 0, size), left: 8 << 20}
	m, e := probe(r, size)
	if e == io.EOF {
		e = io.ErrUnexpectedEOF
	}
	if e != nil {
		return MediaInfo{}, e
	}
	return m, nil
}

type headerReader struct {
	src  io.ReaderAt
	left int
}

func (r *headerReader) ReadAt(p []byte, off int64) (int, error) {
	if len(p) > r.left {
		return 0, ErrLimit
	}
	r.left -= len(p)
	return r.src.ReadAt(p, off)
}
func probe(r io.ReaderAt, size int64) (MediaInfo, error) {
	var h [8]byte
	var m MediaInfo
	if _, e := r.ReadAt(h[:], 0); e != nil {
		return m, e
	}
	switch {
	case string(h[4:]) == "ftyp" && h[0] == 0 && h[1] == 0:
		m.Container = ContainerM4A
		tracks, e := packets.M4ATracks(r, size)
		if e != nil {
			return m, e
		}
		if len(tracks) == 0 {
			return m, ErrUnsupported
		}
		for i, t := range tracks {
			v := TrackInfo{Index: i, CodecID: t.Entry, Language: t.Language, Enabled: t.Enabled, Supported: t.Supported, SampleRate: t.SampleRate, Channels: t.Channels}
			switch t.Entry {
			case "alac":
				v.Codec = CodecALAC
			case "mp4a":
				if t.Supported {
					v.Codec = CodecAAC
				}
			}
			m.Tracks = append(m.Tracks, v)
		}
	case string(h[:4]) == "\x1a\x45\xdf\xa3":
		m.Container = ContainerWebM
		tracks, e := webm.Tracks(r, size)
		if e != nil {
			return m, e
		}
		for i, t := range tracks {
			v := TrackInfo{Index: i, CodecID: t.Codec, Language: t.Language, Default: t.Default, Supported: t.Supported, SampleRate: t.SampleRate, Channels: t.Channels}
			switch t.Codec {
			case "A_OPUS":
				v.Codec = CodecOpus
				v.SampleRate = 48000
			case "A_VORBIS":
				v.Codec = CodecVorbis
			}
			m.Tracks = append(m.Tracks, v)
		}
	case string(h[:4]) == "OggS":
		p, err := ogg.New(io.NewSectionReader(r, 0, size)).Next()
		if err != nil {
			return m, err
		}
		id := p.Data
		if len(id) >= 7 && string(id[:7]) == "\x01vorbis" {
			rate, ch, e := vorbis.Identify(id)
			if e != nil {
				return m, e
			}
			return MediaInfo{Container: ContainerOgg, Tracks: []TrackInfo{{Codec: CodecVorbis, SampleRate: rate, Channels: ch, Supported: true}}}, nil
		}
		return probeSingle(r, size)
	case string(h[:4]) == "fLaC":
		var p [34]byte
		if binary.BigEndian.Uint32(h[4:])&0x7fffffff != 34 {
			return m, ErrInvalidFLAC
		}
		if _, e := r.ReadAt(p[:], 8); e != nil {
			return m, e
		}
		v := binary.BigEndian.Uint32(p[10:])
		rate := int(v >> 12)
		min, max := binary.BigEndian.Uint16(p[:]), binary.BigEndian.Uint16(p[2:])
		if min < 16 || max < min || (v>>4)&31 < 3 {
			return m, ErrInvalidFLAC
		}
		if rate == 0 {
			return m, ErrUnsupportedFLAC
		}
		m.Container = ContainerFLAC
		m.Tracks = []TrackInfo{{Codec: CodecFLAC, SampleRate: rate, Channels: int(v>>9&7) + 1, Supported: true}}
	default:
		return probeSingle(r, size)
	}
	return m, nil
}

// Reuse streaming parsers without scanning for duration.
func probeSingle(r io.ReaderAt, size int64) (MediaInfo, error) {
	var m MediaInfo
	d, e := Open(io.NewSectionReader(r, 0, size), WithSeekPolicy(SeekDisabled))
	if e != nil {
		return m, e
	}
	s := d.Info()
	m.Container = s.Container
	m.Tracks = []TrackInfo{{Codec: s.Codec, SampleRate: s.SampleRate, Channels: s.Channels, Supported: true}}
	return m, nil
}

// IsInputError reports whether an error is outside the decoder's known
// categories. This does not imply that retrying is safe.
func IsInputError(err error) bool {
	if err == nil {
		return false
	}
	for _, known := range []error{io.EOF, ErrTruncated, ErrCorrupt, ErrUnsupported, ErrUnknownFormat, ErrLimit, ErrFrameRange, ErrTrackRange, ErrNotSeekable, ErrInvalidOption, ErrRandomAccess, ErrNoFLACDigest, ErrFLACDigestMismatch} {
		if errors.Is(err, known) {
			return false
		}
	}
	return true
}
