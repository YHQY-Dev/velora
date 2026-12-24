package metadata

import (
	"bufio"
	"bytes"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Lyric is one timestamped line or syllable.
type Lyric struct {
	At   time.Duration
	Text string
}

// Chapter holds ID3 chapter timing. End is -1 for an unspecified end.
type Chapter struct {
	ID, Title  string
	Start, End time.Duration
}

func (r *reader) chapter(v byte, b []byte) error {
	i := bytes.IndexByte(b, 0)
	if i <= 0 || len(b)-i < 17 {
		return ErrInvalid
	}
	c := Chapter{ID: string(b[:i])}
	b = b[i+1:]
	c.Start = time.Duration(be.Uint32(b)) * time.Millisecond
	end := be.Uint32(b[4:])
	c.End = time.Duration(end) * time.Millisecond
	if end == math.MaxUint32 {
		c.End = -1
	} else if c.End < c.Start {
		return ErrInvalid
	}
	// Only inspect the local title; never recurse into nested CHAP frames.
	for p := b[16:]; len(p) >= 10 && p[0] != 0; {
		n := int64(be.Uint32(p[4:]))
		if v == 4 {
			n = int64(syncSize(p[4:]))
		}
		if n < 0 || n > int64(len(p)-10) {
			return ErrInvalid
		}
		if string(p[:4]) == "TIT2" && n > 0 && p[9] == 0 {
			c.Title = text(p[10], p[11:10+n])
			break
		}
		p = p[10+n:]
	}
	r.Chapters = append(r.Chapters, c)
	return nil
}

func (r *reader) synced(enc byte, b []byte) error {
	if len(b) < 5 {
		return ErrInvalid
	}
	if b[3] != 2 || b[4] != 1 || len(r.SyncedLyrics) != 0 {
		return nil
	}
	_, b = splitText(enc, b[5:])
	if b == nil {
		return ErrInvalid
	}
	for len(b) > 0 {
		if len(r.SyncedLyrics) >= 65536 {
			return ErrLimit
		}
		s, rest := splitText(enc, b)
		if len(rest) < 4 {
			return ErrInvalid
		}
		r.SyncedLyrics = append(r.SyncedLyrics, Lyric{time.Duration(be.Uint32(rest)) * time.Millisecond, text(enc, s)})
		b = rest[4:]
	}
	return nil
}

// ParseLRC parses UTF-8 lyrics including repeated timestamps and the global
// millisecond offset (positive advances display). Untimed lines are ignored.
func ParseLRC(raw string) ([]Lyric, error) {
	if len(raw) > maxBytes {
		return nil, ErrLimit
	}
	var lines []Lyric
	var offset time.Duration
	sc := bufio.NewScanner(strings.NewReader(strings.TrimPrefix(raw, "\ufeff")))
	for sc.Scan() {
		s := strings.TrimSpace(sc.Text())
		start := len(lines)
		for strings.HasPrefix(s, "[") {
			tag, rest, ok := strings.Cut(s[1:], "]")
			if !ok {
				break
			}
			a, b, ok := strings.Cut(tag, ":")
			if !ok {
				break
			}
			if strings.EqualFold(a, "offset") {
				x, e := strconv.ParseInt(strings.TrimSpace(b), 10, 32)
				if e != nil {
					return nil, ErrInvalid
				}
				offset = time.Duration(x) * time.Millisecond
				break
			}
			m, e := strconv.ParseUint(a, 10, 24)
			if e != nil {
				break
			}
			sec, frac, _ := strings.Cut(b, ".")
			n, e := strconv.ParseUint(sec, 10, 8)
			if e != nil || n >= 60 || len(frac) > 3 {
				return nil, ErrInvalid
			}
			ms, e := strconv.ParseUint((frac + "000")[:3], 10, 16)
			if e != nil {
				return nil, ErrInvalid
			}
			if len(lines) >= 65536 {
				return nil, ErrLimit
			}
			lines = append(lines, Lyric{At: time.Duration((60*m+n)*1000+ms) * time.Millisecond})
			s = rest
		}
		for i := start; i < len(lines); i++ {
			lines[i].Text = s
		}
	}
	if sc.Err() != nil {
		return nil, ErrLimit
	}
	for i := range lines {
		lines[i].At -= offset
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].At < lines[j].At })
	return lines, nil
}

// Scale returns a linear playback multiplier, optionally capped by the
// corresponding peak (track peak if album peak is absent). For a constant
// album multiplier supply the same measured album peak on every track.
// Missing or invalid gain returns unity and false.
func (g ReplayGain) Scale(album, preventClipping bool) (float64, bool) {
	gain, peak := g.TrackGain, g.TrackPeak
	if album {
		gain, peak = g.AlbumGain, g.AlbumPeak
		// A missing album peak need not leave the current track unprotected.
		if strings.TrimSpace(peak) == "" {
			peak = g.TrackPeak
		}
	}
	gain = strings.TrimSpace(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(gain)), "db"))
	db, e := strconv.ParseFloat(gain, 64)
	if e != nil || !(db >= -120 && db <= 120) {
		return 1, false
	}
	scale := math.Pow(10, db/20)
	if preventClipping {
		if p, e := strconv.ParseFloat(strings.TrimSpace(peak), 64); e == nil && p > 0 && !math.IsInf(p, 0) {
			scale = math.Min(scale, 1/p)
		}
	}
	return scale, true
}
