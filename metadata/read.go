// Package metadata reads optional descriptive tags independently of decoding.
package metadata

import (
	"bytes"
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"io"
	"strings"
)

var ErrInvalid = fault.Invalid("metadata: invalid tag")
var ErrUnsupported = fault.Feature("metadata: unsupported format or tag feature")
var ErrLimit = fault.Limit

const maxBytes = 32 << 20

var be = binary.BigEndian
var le = binary.LittleEndian

// Tags contains the first nonempty value of each field. Track and Disc retain
// totals such as 3/12. Cover contains encoded bytes, never decoded pixels.
type Tags struct {
	// Artists and Genres retain repeated values in tag order.
	Artists, Genres []string
	// Gapless is descriptive only; decoding never applies this trim again.
	Gapless                                                                      *Trim
	Pictures                                                                     []Picture
	CueSheet                                                                     string
	Title, Artist, Album, AlbumArtist, Track, Disc, Date, Genre, Lyrics, Comment string
	Cover                                                                        []byte
	CoverMIME                                                                    string
	ReplayGain                                                                   ReplayGain
	SyncedLyrics                                                                 []Lyric
	Chapters                                                                     []Chapter
}

// ReplayGain preserves the original text, including dB units and absent fields.
type ReplayGain struct{ TrackGain, AlbumGain, TrackPeak, AlbumPeak string }

// Picture holds one encoded attachment in tag order. Cover aliases the preferred picture.
type Picture struct {
	MIME  string
	Data  []byte
	Front bool
}

// Options controls optional metadata. A zero value preserves Read behavior.
type Options struct{ SkipPictures, AllPictures, SkipLyrics, SkipChapters bool }
type reader struct {
	Tags
	Options
	src           io.ReadSeeker
	size          int64
	budget, items int
	front         bool
	art           *coverScan // non-nil only during OpenCover
}

// Read scans a complete seekable file from byte zero, restoring its cursor
// even on failure. An untagged supported file returns empty Tags.
func Read(src io.ReadSeeker) (Tags, error) { return ReadWithOptions(src, Options{}) }

// ReadWithOptions restores the caller's position. SkipPictures bypasses standalone
// FLAC and MP4 image blocks; inline attachments may still require reading the tag.
func ReadWithOptions(src io.ReadSeeker, opt Options) (tags Tags, err error) {
	if src == nil || opt.SkipPictures && opt.AllPictures {
		return tags, ErrInvalid
	}
	pos, e := src.Seek(0, io.SeekCurrent)
	if e != nil {
		return tags, e
	}
	defer func() {
		_, e := src.Seek(pos, io.SeekStart)
		if err == nil {
			err = e
		}
	}()
	size, e := src.Seek(0, io.SeekEnd)
	if e != nil {
		return tags, e
	}
	r := reader{Options: opt, src: src, size: size, budget: maxBytes, items: 65536}
	if e = r.scan(); e != nil {
		return tags, e
	}
	return r.Tags, nil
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
func (r *reader) scan() error {
	h, e := r.at(0, 10)
	if e != nil {
		return e
	}
	switch string(h[:4]) {
	case "fLaC":
		return r.flac()
	case "OggS":
		return r.ogg()
	case "FORM":
		return r.aiff()
	case "wvpk", "MAC ":
		return r.tail()
	case "RIFF", "RF64":
		return r.wave()
	}
	if string(h[4:8]) == "ftyp" {
		return r.mp4(0, r.size, 0)
	}
	if string(h[:3]) == "ID3" {
		n := syncSize(h[6:])
		if n < 0 {
			return ErrInvalid
		}
		if (r.SkipPictures || r.SkipChapters || r.SkipLyrics) && (h[3] == 3 || h[3] == 4) && h[5] == 0 {
			if e := r.sparseID3(h[3], int64(n)); e != nil {
				return e
			}
			return r.tail()
		}
		b, e := r.at(10, int64(n))
		if e != nil {
			return e
		}
		if e = r.id3(h, b); e != nil {
			return e
		}
	} else if h[0] != 255 || h[1]&224 != 224 {
		return ErrUnsupported
	}
	return r.tail()
}
func (r *reader) tail() error {
	end := r.size
	var id3 []byte
	if r.size >= 128 {
		tail, e := r.at(r.size-128, 128)
		if e != nil {
			return e
		}
		if string(tail[:3]) == "TAG" {
			id3 = tail
			end -= 128
		}
	}
	if e := r.ape(end); e != nil {
		return e
	}
	if id3 != nil {
		r.v1(id3)
	}
	return nil
}
func (r *reader) set(key, value string) {
	var p *string
	value = strings.Trim(value, " \t\r\n\x00")
	if value == "" {
		return
	}
	key = strings.ToUpper(strings.TrimSpace(key))
	if strings.HasPrefix(key, "REPLAYGAIN") {
		key = strings.ReplaceAll(strings.ReplaceAll(key, " ", "_"), "-", "_")
	}
	switch key {
	case "ITUNSMPB":
		if r.Gapless == nil {
			r.Gapless = parseTrim(value)
		}
		return
	case "TITLE":
		p = &r.Title
	case "ARTIST":
		r.Artists = append(r.Artists, strings.Clone(value))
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
		r.Genres = append(r.Genres, strings.Clone(value))
		p = &r.Genre
	case "CUESHEET":
		p = &r.CueSheet
	case "LYRICS", "UNSYNCEDLYRICS":
		if r.SkipLyrics {
			return
		}
		p = &r.Lyrics
	case "COMMENT", "DESCRIPTION":
		p = &r.Comment
	case "REPLAYGAIN_TRACK_GAIN", "RG_RADIO":
		p = &r.ReplayGain.TrackGain
	case "REPLAYGAIN_ALBUM_GAIN", "RG_AUDIOPHILE":
		p = &r.ReplayGain.AlbumGain
	case "REPLAYGAIN_TRACK_PEAK", "RG_PEAK":
		p = &r.ReplayGain.TrackPeak
	case "REPLAYGAIN_ALBUM_PEAK":
		p = &r.ReplayGain.AlbumPeak
	default:
		return
	}
	if *p == "" {
		*p = strings.Clone(value)
	}
}
func (r *reader) picture(mime string, b []byte, front bool) {
	if r.SkipPictures || len(b) == 0 || mime == "-->" {
		return
	}
	prefer := len(r.Cover) == 0 || front && !r.front
	if !prefer && !r.AllPictures {
		return
	}
	data := bytes.Clone(b)
	if r.AllPictures {
		r.Pictures = append(r.Pictures, Picture{mime, data, front})
	}
	if !prefer {
		return
	}
	r.Cover = data
	r.CoverMIME = mime
	r.front = front
}
