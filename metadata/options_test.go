package metadata

import (
	"bytes"
	"testing"
)

func TestReadOptions(t *testing.T) {
	p := tag("TXXX", []byte("\x03CUESHEET\x00TRACK 01 AUDIO"))
	p = append(p, tag("USLT", []byte("\x03eng\x00word"))...)
	p = append(p, tag("APIC", []byte("\x03image/png\x00\x04\x00back"))...)
	p = append(p, tag("APIC", []byte("\x03image/png\x00\x03\x00front"))...)
	r := bytes.NewReader(id3Tag(3, p))
	r.Seek(5, 0)
	a, e := ReadWithOptions(r, Options{AllPictures: true})
	if e != nil || len(a.Pictures) != 2 || string(a.Cover) != "front" || !a.Pictures[1].Front || a.Lyrics != "word" || a.CueSheet != "TRACK 01 AUDIO" {
		t.Fatal(a, e)
	}
	b, e := ReadWithOptions(r, Options{SkipPictures: true, SkipLyrics: true, SkipChapters: true})
	if e != nil || b.Cover != nil || b.Lyrics != "" || b.CueSheet != a.CueSheet {
		t.Fatal(b, e)
	}
	if pos, _ := r.Seek(0, 1); pos != 5 {
		t.Fatal(pos)
	}
	if _, e = ReadWithOptions(r, Options{SkipPictures: true, AllPictures: true}); e != ErrInvalid {
		t.Fatal(e)
	}
}
func TestApplePictureList(t *testing.T) {
	r := reader{Options: Options{AllPictures: true}, items: 2}
	p := []byte("\x00\x00\x00\x11data\x00\x00\x00\x0e\x00\x00\x00\x00a")
	if e := r.apple("COVER", append(p, p...)); e != nil || len(r.Pictures) != 2 || r.CoverMIME != "image/png" {
		t.Fatal(e, r.Pictures)
	}
}
