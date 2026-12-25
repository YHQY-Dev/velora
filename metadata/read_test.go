package metadata

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"os/exec"
	"testing"
)

func tag(id string, p []byte) []byte {
	h := make([]byte, 10)
	copy(h, id)
	be.PutUint32(h[4:], uint32(len(p)))
	return append(h, p...)
}
func id3Tag(v byte, p []byte) []byte {
	h := []byte{'I', 'D', '3', v, 0, 0, 0, 0, byte(len(p) >> 7), byte(len(p) & 127)}
	return append(h, p...)
}
func TestID3(t *testing.T) {
	p := tag("TIT2", []byte{1, 255, 254, 0xf3, 0x97, 0x50, 0x4e})
	p = append(p, tag("USLT", []byte("\x03eng\x00歌词"))...)
	p = append(p, tag("TXXX", []byte("\x03REPLAYGAIN_TRACK_GAIN\x00-3.5 dB"))...)
	p = append(p, tag("APIC", []byte("\x03image/png\x00\x03\x00image"))...)
	tail := make([]byte, 128)
	copy(tail, "TAGfallback")
	copy(tail[33:], "artist")
	tail[126] = 7
	for _, v := range []byte{3, 4} {
		b := bytes.NewReader(append(id3Tag(v, p), tail...))
		b.Seek(7, 0)
		x, e := Read(b)
		pos, _ := b.Seek(0, 1)
		if e != nil || pos != 7 || x.Title != "音乐" || x.Lyrics != "歌词" || x.Track != "7" || x.Artist != "artist" || x.CoverMIME != "image/png" || string(x.Cover) != "image" || x.ReplayGain.TrackGain != "-3.5 dB" {
			t.Fatal(v, x, e, pos)
		}
	}
	x, e := Read(bytes.NewReader(id3Tag(2, []byte("TT2\x00\x00\x03\x00Hi"))))
	if e != nil || x.Title != "Hi" {
		t.Fatal(x, e)
	}
}
func TestLegacyVorbisCover(t *testing.T) {
	for _, pair := range [][2]string{{"COVERART=YWJj", "coverartmime=image/png"}, {"COVERARTMIME=image/png", "COVERART=YWJj"}} {
		b := le.AppendUint32(make([]byte, 4), 2)
		for _, v := range pair {
			b = le.AppendUint32(b, uint32(len(v)))
			b = append(b, v...)
		}
		r := reader{items: 2}
		if e := r.comments(b); e != nil || string(r.Cover) != "abc" || r.CoverMIME != "image/png" {
			t.Fatal(e, r.Cover, r.CoverMIME)
		}
	}
}
func TestPictures(t *testing.T) {
	pic := be.AppendUint32(nil, 3)
	pic = append(be.AppendUint32(pic, 9), "image/png"...)
	pic = append(pic, make([]byte, 20)...)
	pic = append(be.AppendUint32(pic, 3), 1, 2, 3)
	comment := "METADATA_BLOCK_PICTURE=" + base64.StdEncoding.EncodeToString(pic)
	c := le.AppendUint32(make([]byte, 4), 1)
	c = append(le.AppendUint32(c, uint32(len(comment))), comment...)
	for kind, p := range map[byte][]byte{4: c, 6: pic} {
		b := append([]byte("fLaC"), be.AppendUint32(nil, uint32(len(p))|uint32(128+kind)<<24)...)
		x, e := Read(bytes.NewReader(append(b, p...)))
		if e != nil || x.CoverMIME != "image/png" || !bytes.Equal(x.Cover, []byte{1, 2, 3}) {
			t.Fatal(kind, x, e)
		}
	}
}
func TestErrors(t *testing.T) {
	for _, b := range [][]byte{[]byte("ID3\x04\x00\x00\x00\x00\x00\x23"), []byte("fLaC\x84\x00\x00\x02ab"), []byte("\x00\x00\x00\x04ftypxx")} {
		r := bytes.NewReader(b)
		r.Seek(3, 0)
		_, e := Read(r)
		pos, _ := r.Seek(0, 1)
		if pos != 3 || !errors.Is(e, io.ErrUnexpectedEOF) && !errors.Is(e, ErrInvalid) {
			t.Fatal(e, pos)
		}
	}
}
func FuzzRead(f *testing.F) {
	f.Add(id3Tag(3, tag("APIC", []byte("\x03image/jpeg\x00\x03\x00abc"))))
	f.Add(append([]byte("fLaC\x86\x00\x00\x20"), make([]byte, 32)...))
	for _, b := range [][]byte{id3Tag(4, tag("TIT2", []byte("\x03ok"))), []byte("fLaC\x84\x00\x00\x08abcdefgh"), []byte("RIFF\x04\x00\x00\x00WAVE"), []byte("OggS123456789"), []byte("\x00\x00\x00\x0cftypM4A ")} {
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		r := bytes.NewReader(b)
		Read(r)
		if cover, _, err := OpenCover(r, r.Size()); err == nil && cover != nil {
			if cover.Size() <= 0 || cover.Size() > r.Size() {
				t.Fatal(cover.Size())
			}
			if _, err := cover.ReadAt(make([]byte, 1), cover.Size()-1); err != nil {
				t.Fatal(err)
			}
		}
		if pos, _ := r.Seek(0, 1); pos != 0 {
			t.Fatal(pos)
		}
	})
}
func TestFFmpegTags(t *testing.T) {
	ff := os.Getenv("FFMPEG")
	if ff == "" {
		t.Skip("set FFMPEG")
	}
	for _, ext := range []string{"flac", "mp3", "wav", "m4a", "ogg", "opus"} {
		t.Run(ext, func(t *testing.T) {
			path := t.TempDir() + "/x." + ext
			cmd := exec.Command(ff, "-v", "error", "-f", "lavfi", "-i", "sine=d=0.25", "-metadata", "title=音乐", "-metadata", "artist=Artist", "-metadata", "album=Album", "-metadata", "track=7", path)
			if b, e := cmd.CombinedOutput(); e != nil {
				t.Fatal(e, string(b))
			}
			f, e := os.Open(path)
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			x, e := Read(f)
			if e != nil || x.Title != "音乐" || x.Artist != "Artist" || x.Album != "Album" || x.Track != "7" {
				t.Fatal(x, e)
			}
		})
	}
}
