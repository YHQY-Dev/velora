// Package cue reads text CUE sheets for album navigation. File names are
// untrusted references, never opened or resolved by this package.
package cue

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

var ErrInvalid = errors.New("cue: invalid or unsupported audio sheet")

type Sheet struct {
	Title, Performer string
	Tracks           []Track
}

// Track boundaries use 75 ticks per second relative to File. Start is INDEX
// 01, End is the next INDEX 01 in that file, or -1 at the file boundary.
type Track struct {
	Number                 int
	File, Title, Performer string
	Start, End             int64
}

// Frames returns a half-open PCM interval, rounding both boundaries down.
func (t Track) Frames(rate int, total int64) (int64, int64, error) {
	if rate <= 0 || rate > 1<<30 || t.Start < 0 || t.Start > 1<<32 || t.End < -1 || t.End > 1<<32 {
		return 0, 0, ErrInvalid
	}
	start, end := t.Start*int64(rate)/75, total
	if t.End != -1 {
		end = t.End * int64(rate) / 75
	}
	if start >= end || end > total {
		return 0, 0, ErrInvalid
	}
	return start, end, nil
}

func ticks(s string) (int64, error) {
	p := strings.Split(s, ":")
	if len(p) != 3 {
		return 0, ErrInvalid
	}
	m, a := strconv.ParseUint(p[0], 10, 16)
	sec, b := strconv.ParseUint(p[1], 10, 8)
	f, c := strconv.ParseUint(p[2], 10, 8)
	if a != nil || b != nil || c != nil || sec >= 60 || f >= 75 {
		return 0, ErrInvalid
	}
	return int64((m*60+sec)*75 + f), nil
}

// Parse accepts single- and multi-file AUDIO sheets. INDEX 00 pregaps remain
// on the preceding track. It never creates or modifies audio files.
func Parse(src io.Reader) (Sheet, error) {
	var s Sheet
	var file string
	var cur *Track
	const limit = 4 << 20
	r := &io.LimitedReader{R: src, N: limit + 1}
	scan := bufio.NewScanner(r)
	for line := 1; scan.Scan(); line++ {
		bad := fmt.Errorf("%w at line %d", ErrInvalid, line)
		raw := strings.TrimSpace(strings.TrimPrefix(scan.Text(), "\ufeff"))
		p := strings.Fields(raw)
		if len(p) == 0 {
			continue
		}
		value := strings.TrimSpace(raw[len(p[0]):])
		key := strings.ToUpper(p[0])
		switch key {
		case "FILE":
			if len(p) < 3 || file != "" && (cur == nil || cur.Start < 0) {
				return Sheet{}, bad
			}
			file = strings.Trim(strings.TrimSpace(value[:len(value)-len(p[len(p)-1])]), "\"")
			if file == "" {
				return Sheet{}, bad
			}
			cur = nil
		case "TRACK":
			if file == "" || len(p) != 3 || !strings.EqualFold(p[2], "AUDIO") || cur != nil && cur.Start < 0 {
				return Sheet{}, bad
			}
			n, e := strconv.Atoi(p[1])
			i := len(s.Tracks)
			if e != nil || n < 1 || n > 99 || i > 0 && n <= s.Tracks[i-1].Number {
				return Sheet{}, bad
			}
			s.Tracks = append(s.Tracks, Track{Number: n, File: file, Start: -1, End: -1})
			cur = &s.Tracks[i]
		case "TITLE", "PERFORMER":
			title, artist := &s.Title, &s.Performer
			if cur != nil {
				title, artist = &cur.Title, &cur.Performer
			}
			value = strings.Trim(value, "\"")
			if key == "TITLE" {
				*title = value
			} else {
				*artist = value
			}
		case "INDEX":
			if cur == nil || len(p) != 3 {
				return Sheet{}, bad
			}
			idx, e := strconv.ParseUint(p[1], 10, 8)
			at, err := ticks(p[2])
			if e != nil || err != nil {
				return Sheet{}, bad
			}
			if idx != 1 {
				continue
			}
			if cur.Start >= 0 {
				return Sheet{}, bad
			}
			cur.Start = at
			if i := len(s.Tracks) - 2; i >= 0 && s.Tracks[i].File == file {
				if s.Tracks[i].Start >= at {
					return Sheet{}, bad
				}
				s.Tracks[i].End = at
			}
		}
	}
	if e := scan.Err(); e != nil {
		return Sheet{}, e
	}
	if r.N == 0 || cur == nil || cur.Start < 0 {
		return Sheet{}, ErrInvalid
	}
	return s, nil
}
