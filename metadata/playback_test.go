package metadata

import (
	"bytes"
	"testing"
	"time"
)

func TestSparseArtwork(t *testing.T) {
	p := append(tag("APIC", make([]byte, 8192)), tag("TIT2", []byte("\x03after"))...)
	raw := id3Tag(3, p)
	r := reader{src: bytes.NewReader(raw), size: int64(len(raw)), budget: 256, items: 64, Options: Options{SkipPictures: true}}
	if err := r.scan(); err != nil || r.Title != "after" || len(r.Cover) != 0 {
		t.Fatal(err, r.Title)
	}
}

func TestPlaybackTags(t *testing.T) {
	r := reader{items: 20}
	if err := r.frame("TPE1", 3, []byte("one\x00two")); err != nil {
		t.Fatal(err)
	}
	r.set("Genre", "folk")
	r.set("genre", "pop")
	r.set("iTunSMPB", " 00000000 00000840 00000021 0000000000000000")
	r.set("REPLAYGAIN_TRACK_GAIN", "-4.75 dB")
	r.set("CUESHEET", "FILE \"a.wav\" WAVE\n TRACK 01 AUDIO\n INDEX 01 00:00:00\n")
	if r.Artist != "one" || len(r.Artists) != 2 || r.Artists[1] != "two" || len(r.Genres) != 2 || r.Gapless == nil || *r.Gapless != (Trim{2112, 33}) {
		t.Fatal(r.Tags)
	}
	if x, ok := r.ReplayGain.GainDB(false); !ok || x != -4.75 {
		t.Fatal(x, ok)
	}
	if _, ok := r.ReplayGain.GainDB(true); ok {
		t.Fatal("missing album gain")
	}
	if _, err := r.ParseCue(); err != nil {
		t.Fatal(err)
	}
}
func TestNeroChapters(t *testing.T) {
	atom := func(k string, b []byte) []byte {
		h := make([]byte, 8)
		be.PutUint32(h, uint32(8+len(b)))
		copy(h[4:], k)
		return append(h, b...)
	}
	b := make([]byte, 29)
	b[0] = 1
	b[8] = 2
	b[17] = 1
	b[18] = 'A'
	be.PutUint64(b[19:], 15000000)
	b[27] = 1
	b[28] = 'B'
	file := func(b []byte) *bytes.Reader {
		return bytes.NewReader(append(atom("ftyp", nil), atom("moov", atom("udta", atom("chpl", b)))...))
	}
	tags, err := Read(file(b))
	if err != nil || len(tags.Chapters) != 2 || tags.Chapters[0].End != 1500*time.Millisecond || tags.Chapters[1].Title != "B" || tags.Chapters[1].End != -1 {
		t.Fatal(tags, err)
	}
	for i := range b {
		if _, err := Read(file(b[:i])); err == nil {
			t.Fatal(i)
		}
	}
	if _, err := ReadWithOptions(file(nil), Options{SkipChapters: true}); err != nil {
		t.Fatal(err)
	}
}
