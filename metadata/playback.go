package metadata

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/YHQY-Dev/velora/v2/cue"
)

// Trim holds iTunSMPB encoder delay and trailing padding in sample frames.
type Trim struct{ Delay, Padding uint32 }

func parseTrim(s string) *Trim {
	var fields [3]uint32
	for i := range fields {
		s = strings.TrimLeft(s, " \t")
		j := strings.IndexAny(s, " \t")
		if j < 0 {
			j = len(s)
		}
		if j != 8 {
			return nil
		}
		x, e := strconv.ParseUint(s[:j], 16, 32)
		if e != nil {
			return nil
		}
		fields[i] = uint32(x)
		s = s[j:]
	}
	return &Trim{fields[1], fields[2]}
}

// ParseCue parses the embedded text sheet without opening referenced files.
func (t Tags) ParseCue() (cue.Sheet, error) { return cue.Parse(strings.NewReader(t.CueSheet)) }

// GainDB returns the requested gain without falling back between track and
// album. Missing or non-finite values return false, unlike an explicit 0 dB.
func (g ReplayGain) GainDB(album bool) (float64, bool) {
	s := g.TrackGain
	if album {
		s = g.AlbumGain
	}
	s = strings.TrimSpace(s)
	if len(s) >= 2 && strings.EqualFold(s[len(s)-2:], "db") {
		s = strings.TrimSpace(s[:len(s)-2])
	}
	x, e := strconv.ParseFloat(s, 64)
	if e != nil || math.IsNaN(x) || math.IsInf(x, 0) {
		return 0, false
	}
	return x, true
}

func (r *reader) neroChapters(b []byte) error {
	if len(b) < 5 {
		return ErrInvalid
	}
	switch b[0] {
	case 0:
		b = b[4:]
	case 1:
		if len(b) < 9 {
			return ErrInvalid
		}
		b = b[8:]
	default:
		return ErrUnsupported
	}
	count := int(b[0])
	b = b[1:]
	if count > r.items {
		return ErrLimit
	}
	r.items -= count
	for i := 0; i < count; i++ {
		if len(b) < 9 || len(b)-9 < int(b[8]) {
			return ErrInvalid
		}
		ticks := be.Uint64(b)
		if ticks > math.MaxInt64/100 {
			return ErrInvalid
		}
		at := time.Duration(ticks * 100)
		n := int(b[8])
		if i > 0 {
			prev := &r.Chapters[len(r.Chapters)-1]
			if at < prev.Start {
				return ErrInvalid
			}
			prev.End = at
		}
		r.Chapters = append(r.Chapters, Chapter{ID: strconv.Itoa(i + 1), Title: string(b[9 : 9+n]), Start: at, End: -1})
		b = b[9+n:]
	}
	return nil
}
