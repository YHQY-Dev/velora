package cue

import (
	"strings"
	"testing"
)

func TestBoundaries(t *testing.T) {
	s, e := Parse(strings.NewReader(`TITLE "Album"
FILE "Disc 1.flac" WAVE
 TRACK 01 AUDIO
 INDEX 01 00:00:00
 TRACK 02 AUDIO
 INDEX 00 00:01:00
 INDEX 01 00:01:01
FILE "Disc 2.flac" WAVE
 TRACK 03 AUDIO
 INDEX 01 00:00:00`))
	if e != nil || len(s.Tracks) != 3 || s.Title != "Album" || s.Tracks[0].File != "Disc 1.flac" {
		t.Fatal(s, e)
	}
	_, end, e := s.Tracks[0].Frames(44100, 90000)
	if e != nil || end != 44688 {
		t.Fatal(end, e)
	}
	a, b, e := s.Tracks[1].Frames(44100, 90000)
	if e != nil || a != end || b != 90000 {
		t.Fatal(a, b, e)
	}
	for _, p := range []string{"", "INDEX 01 00:00:75", "INDEX 01 00:60:00", "INDEX 01 00:00:01\nINDEX 01 00:00:01"} {
		if _, e := Parse(strings.NewReader("FILE a WAVE\nTRACK 01 AUDIO\n" + p)); e == nil {
			t.Fatal(p)
		}
	}
}
