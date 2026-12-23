// Package metadata reads optional descriptive tags independently of decoding.
package metadata

import (
	"bytes"
	"encoding/binary"
	"errors"
	"github.com/YHQY-Dev/velora/internal/fault"
	"io"
	"strings"
)

var ErrInvalid = fault.Invalid("metadata: invalid tag")
var ErrUnsupported = fault.Feature("metadata: unsupported format or tag feature")
var ErrLimit = errors.New("metadata: tag budget exceeded")

const maxBytes = 32 << 20

var be = binary.BigEndian
var le = binary.LittleEndian

// Tags contains the first nonempty value of each field. Track and Disc retain
// totals such as 3/12. Cover contains encoded bytes, never decoded pixels.
type Tags struct {
	Title, Artist, Album, AlbumArtist, Track, Disc, Date, Genre, Lyrics, Comment string
	Cover                                                                        []byte
	CoverMIME                                                                    string
	ReplayGain                                                                   ReplayGain
}

// ReplayGain preserves the original text, including dB units and absent fields.
type ReplayGain struct{ TrackGain, AlbumGain, TrackPeak, AlbumPeak string }

type reader struct {
	Tags
	src           io.ReadSeeker
	size          int64
	budget, items int
	front         bool
}

func (r *reader) at(off, n int64) ([]byte, error) {
	if off < 0 || n < 0 || off > r.size || n > r.size-off {
		return nil, io.ErrUnexpectedEOF
	}
	if n > int64(r.budget) || r.items <= 0 {
		return nil, ErrLimit
	}
	r.budget -= int(n)
	r.items--
	if _, e := r.src.Seek(off, io.SeekStart); e != nil {
		return nil, e
	}
	b := make([]byte, int(n))
	_, e := io.ReadFull(r.src, b)
	if e == io.EOF {
		e = io.ErrUnexpectedEOF
	}
	return b, e
}
func (r *reader) set(key, value string) {
	var p *string
	switch strings.ToUpper(key) {
	case "TITLE":
		p = &r.Title
	case "ARTIST":
		p = &r.Artist
	case "ALBUM":
		p = &r.Album
	case "ALBUMARTIST", "ALBUM ARTIST":
		p = &r.AlbumArtist
	case "TRACK", "TRACKNUMBER":
		p = &r.Track
	case "DISC", "DISCNUMBER":
		p = &r.Disc
	case "DATE", "YEAR":
		p = &r.Date
	case "GENRE":
		p = &r.Genre
	case "LYRICS", "UNSYNCEDLYRICS":
		p = &r.Lyrics
	case "COMMENT", "DESCRIPTION":
		p = &r.Comment
	case "REPLAYGAIN_TRACK_GAIN":
		p = &r.ReplayGain.TrackGain
	case "REPLAYGAIN_ALBUM_GAIN":
		p = &r.ReplayGain.AlbumGain
	case "REPLAYGAIN_TRACK_PEAK":
		p = &r.ReplayGain.TrackPeak
	case "REPLAYGAIN_ALBUM_PEAK":
		p = &r.ReplayGain.AlbumPeak
	default:
		return
	}
	if *p == "" {
		*p = strings.Clone(strings.Trim(value, " \t\r\n\x00"))
	}
}
func (r *reader) picture(mime string, b []byte, front bool) {
	if len(b) == 0 || mime == "-->" || len(r.Cover) > 0 && (!front || r.front) {
		return
	}
	r.Cover = bytes.Clone(b)
	r.CoverMIME = mime
	r.front = front
}
