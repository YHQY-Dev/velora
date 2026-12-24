package velora

import (
	"encoding/binary"
	"errors"
	"io"
	"time"

	"github.com/YHQY-Dev/velora/v2/internal/decode"
	"github.com/YHQY-Dev/velora/v2/internal/layer3"
	"github.com/YHQY-Dev/velora/v2/internal/wv"

	"github.com/YHQY-Dev/velora/v2/internal/ogg"
	"github.com/YHQY-Dev/velora/v2/internal/vorbis"
	"github.com/YHQY-Dev/velora/v2/internal/webm"
	"github.com/YHQY-Dev/velora/v2/packets"
)

// TrackInfo describes a header, not a guarantee of successful decoding. Index
// counts audio tracks only. CodecID preserves unrecognized container identifiers.
// Default is WebM FlagDefault; Enabled is the separate MP4 tkhd flag.
type TrackInfo struct {
	Index                          int
	Codec                          Codec
	CodecID, Language, Name        string
	BitsPerSample                  int
	Layout                         ChannelLayout
	NominalBitrate, AverageBitrate int64
	// Duration uses the media clock, before container edit lists where applicable.
	Duration time.Duration
	// FramesKnown distinguishes an empty stream from an unknown duration.
	FramesKnown                 bool
	TotalFrames                 int64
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
	for i := range m.Tracks {
		t := &m.Tracks[i]
		if t.Layout == 0 && t.Supported {
			t.Layout = decode.Layout(t.Codec, t.Channels)
		}
		if !t.FramesKnown {
			t.TotalFrames = -1
		} else if t.SampleRate > 0 {
			t.Duration = clockDuration(uint64(t.TotalFrames), uint64(t.SampleRate))
		}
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
	case h[0] == 255 && h[1]&0xf6 == 0xf0:
		// Inspect the first unit for an in-band program config without constructing
		// the filterbank. Implicit extensions may change the output clock at Open.
		a, e := packets.OpenADTS(io.NewSectionReader(r, 0, size))
		if e != nil {
			return m, e
		}
		m.Container = ContainerADTS
		m.Tracks = []TrackInfo{{Codec: CodecAAC, SampleRate: a.SampleRate, Channels: a.Channels, Supported: true}}
	case string(h[:4]) == "wvpk":
		s, ok, e := wv.Inspect(io.NewSectionReader(r, 0, size))
		if e != nil {
			return m, e
		}
		if !ok {
			return probeSingle(r, size)
		}
		m.Container = ContainerWavPack
		m.Tracks = []TrackInfo{{Codec: CodecWavPack, SampleRate: s.Rate, Channels: s.Channels, BitsPerSample: s.Depth, Supported: true, TotalFrames: s.Frames, FramesKnown: s.Frames >= 0}}
	case string(h[:4]) == "\x30\x26\xb2\x75" || string(h[:2]) == "\x0b\x77":
		s, e := decode.InspectBroadcast(r, size, h[0] == 0x30)
		if e != nil {
			return m, e
		}
		m.Container = s.Container
		m.Tracks = []TrackInfo{{Codec: s.Codec, SampleRate: s.SampleRate, Channels: s.Channels, Layout: s.Layout, NominalBitrate: s.NominalBitrate, Supported: true}}
	case string(h[:3]) == "ID3" || h[0] == 255 && h[1]&0xe6 == 0xe2:
		rate, ch, n, avg, e := layer3.Inspect(io.NewSectionReader(r, 0, size))
		if e != nil {
			return m, e
		}
		m.Container = ContainerMP3
		m.Tracks = []TrackInfo{{Codec: CodecMP3, SampleRate: rate, Channels: ch, Supported: true, FramesKnown: n >= 0, TotalFrames: n, AverageBitrate: avg}}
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
			v := TrackInfo{Index: i, CodecID: t.Entry, Language: t.Language, Name: t.Name, Duration: clockDuration(t.MediaDuration, t.TimeScale), BitsPerSample: t.BitsPerSample, Enabled: t.Enabled, Supported: t.Supported, SampleRate: t.SampleRate, Channels: t.Channels}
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
			if t.Matroska {
				m.Container = ContainerMatroska
			}
			v := TrackInfo{Index: i, CodecID: t.Codec, Name: t.Name, Language: t.Language, Default: t.Default, Supported: t.Supported, SampleRate: t.SampleRate, Channels: t.Channels}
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
		if len(id) >= 8 && string(id[:8]) == "OpusHead" {
			ch, e := packets.OpusChannels(id)
			if e != nil {
				return m, e
			}
			return MediaInfo{Container: ContainerOgg, Tracks: []TrackInfo{{Codec: CodecOpus, SampleRate: 48000, Channels: ch, Supported: true}}}, nil
		}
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
		m.Tracks = []TrackInfo{{Codec: CodecFLAC, SampleRate: rate, Channels: int(v>>9&7) + 1, BitsPerSample: int(v>>4&31) + 1, TotalFrames: int64(binary.BigEndian.Uint64(p[10:]) & 0xfffffffff), FramesKnown: binary.BigEndian.Uint64(p[10:])&0xfffffffff != 0, Supported: true}}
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
	m.Tracks = []TrackInfo{{Codec: s.Codec, SampleRate: s.SampleRate, Channels: s.Channels, BitsPerSample: s.BitsPerSample, Layout: s.Layout, NominalBitrate: s.NominalBitrate, AverageBitrate: s.AverageBitrate, TotalFrames: s.TotalFrames, FramesKnown: s.TotalFrames >= 0, Supported: true}}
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
