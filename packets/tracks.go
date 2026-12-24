package packets

import (
	"errors"
	"io"
	"strings"
)

// M4ATrack describes one sound handler without building its sample table.
// Enabled is tkhd's enabled flag, not a unique default-track designation.
type M4ATrack struct {
	Entry, Language, Name    string
	BitsPerSample            int
	MediaDuration, TimeScale uint64
	Enabled, Supported       bool
	SampleRate, Channels     int
}

// M4ATracks returns all audio entries in movie order, including unsupported ones.
func M4ATracks(src io.ReaderAt, size int64) ([]M4ATrack, error) {
	m, err := readMovie(src, size, -2)
	if err != nil {
		return nil, err
	}
	out := make([]M4ATrack, len(m.tracks))
	for i, b := range m.tracks {
		if err := out[i].read(src, b); err != nil {
			return nil, err
		}
	}
	return out, nil
}
func (t *M4ATrack) read(src io.ReaderAt, parent box) error {
	for _, name := range []string{"mdia", "minf", "stbl", "stsd"} {
		var next box
		err := scan(src, parent, func(b box) error {
			switch b.kind {
			case name:
				if next.end != 0 {
					return ErrInvalid
				}
				next = b
			case "tkhd":
				var data [4]byte
				if b.end-b.start < 4 {
					return ErrInvalid
				}
				if _, e := src.ReadAt(data[:], b.start); e != nil {
					return e
				}
				t.Enabled = data[3]&1 != 0
			case "hdlr":
				if name == "minf" && b.end-b.start > 24 && b.end-b.start <= 4120 {
					v := make([]byte, b.end-b.start-24)
					if _, e := src.ReadAt(v, b.start+24); e != nil {
						return e
					}
					t.Name = strings.TrimRight(string(v), "\x00")
				}
			case "mdhd":
				var data [36]byte
				n := b.end - b.start
				if n < 24 {
					return ErrInvalid
				}
				if n > 36 {
					n = 36
				}
				if _, e := src.ReadAt(data[:n], b.start); e != nil {
					return e
				}
				off := 20
				switch data[0] {
				case 0:
					t.TimeScale = uint64(be.Uint32(data[12:]))
					if ticks := be.Uint32(data[16:]); ticks != ^uint32(0) {
						t.MediaDuration = uint64(ticks)
					}
				case 1:
					if n < 36 {
						return ErrInvalid
					}
					off = 32
					t.TimeScale = uint64(be.Uint32(data[20:]))
					if ticks := be.Uint64(data[24:]); ticks != ^uint64(0) {
						t.MediaDuration = ticks
					}
				default:
					return ErrUnsupported
				}
				v := be.Uint16(data[off:])
				var lang [3]byte
				for i := range lang {
					c := byte(v >> (10 - 5*i) & 31)
					if c < 1 || c > 26 {
						return nil
					}
					lang[i] = c + 96
				}
				t.Language = string(lang[:])
			}
			return nil
		})
		if err != nil {
			return err
		}
		if next.end == 0 {
			return ErrInvalid
		}
		parent = next
	}
	var h [16]byte
	if parent.end-parent.start < 16 {
		return ErrInvalid
	}
	if _, e := src.ReadAt(h[:], parent.start); e != nil {
		return e
	}
	t.Entry = string(h[12:])
	if t.Entry != "mp4a" && t.Entry != "alac" {
		return nil
	}
	var a Audio
	err := a.description(src, parent)
	if errors.Is(err, ErrUnsupported) {
		return nil
	}
	if err != nil {
		return err
	}
	t.Supported = a.SampleRate > 0 && (t.Entry != "alac" || a.ALAC != nil)
	t.SampleRate, t.Channels = a.SampleRate, a.Channels
	if a.ALAC != nil {
		t.BitsPerSample = a.ALAC.Depth
	}
	if a.SBR() {
		if !a.DownsampledSBR() {
			t.SampleRate *= 2
		}
		t.Channels = 2
	}
	return nil
}
