package metadata

import (
	"bytes"
	"testing"
	"time"
)

func TestTimedTags(t *testing.T) {
	p := tag("SYLT", []byte("\x03eng\x02\x01\x00line\x00\x00\x00\x03\xe8"))
	ch := make([]byte, 18)
	ch[0] = 'A'
	be.PutUint32(ch[6:], 1000)
	ch = append(ch, tag("TIT2", []byte("\x03intro"))...)
	p = append(p, tag("CHAP", ch)...)
	tags, e := Read(bytes.NewReader(id3Tag(3, p)))
	if e != nil || len(tags.SyncedLyrics) != 1 || tags.SyncedLyrics[0] != (Lyric{time.Second, "line"}) || len(tags.Chapters) != 1 || tags.Chapters[0].Title != "intro" || tags.Chapters[0].End != time.Second {
		t.Fatal(tags, e)
	}
	l, e := ParseLRC("[00:02.12][00:01.234]line\n[offset:+100]")
	if e != nil || len(l) != 2 || l[0].At != 1134*time.Millisecond || l[1].At != 2020*time.Millisecond {
		t.Fatal(l, e)
	}
	g := ReplayGain{TrackGain: "+6 dB", TrackPeak: "0.8"}
	if f, ok := g.Scale(false, true); !ok || f != 1.25 {
		t.Fatal(f)
	}
	if f, ok := g.Scale(true, true); ok || f != 1 {
		t.Fatal(f)
	}
}
