package metadata

import (
	"bytes"
	"io"
	"testing"
)

type artCounter struct {
	*bytes.Reader
	read int
}

func (a *artCounter) ReadAt(p []byte, off int64) (int, error) {
	n, e := a.Reader.ReadAt(p, off)
	a.read += n
	return n, e
}
func TestOpenCover(t *testing.T) {
	image := bytes.Repeat([]byte{0x94, 0x67}, 1<<20)
	b := be.AppendUint32(nil, 3)
	b = be.AppendUint32(b, 9)
	b = append(b, "image/png"...)
	b = append(b, make([]byte, 20)...)
	b = be.AppendUint32(b, uint32(len(image)))
	b = append(b, image...)
	flac := append(be.AppendUint32([]byte("fLaC"), 0x86000000|uint32(len(b))), b...)
	back := tag("APIC", []byte("\x00image/jpeg\x00\x04\x00other"))
	header := append([]byte("\x01image/png\x00\x03"), bytes.Repeat([]byte{'a', 0}, 250)...)
	front := tag("APIC", append(append(header, 0, 0), image...))
	id3 := id3Tag(3, append(back, front...))
	for i := 0; i < 4; i++ {
		id3[9-i] = byte((len(id3) - 10) >> (7 * i) & 127)
	}
	for _, raw := range [][]byte{flac, id3, id3Tag(4, tag("APIC", []byte("\x03image/png\x00\x03\x00ok")))} {
		r := &artCounter{Reader: bytes.NewReader(raw)}
		r.Seek(4, 0)
		cover, mime, err := OpenCover(r, r.Size())
		if err != nil || cover == nil || mime != "image/png" || r.read > 2048 {
			t.Fatal(err, mime, r.read)
		}
		got, err := io.ReadAll(cover)
		want := image
		if len(raw) < 100 {
			want = []byte("ok")
		}
		if err != nil || !bytes.Equal(got, want) {
			t.Fatal(err, len(got))
		}
		if pos, _ := r.Seek(0, 1); pos != 4 {
			t.Fatal(pos)
		}
		if _, _, err := OpenCover(r, r.Size()-1); err == nil {
			t.Fatal("truncated")
		}
	}
}
func TestGainAliases(t *testing.T) {
	var body []byte
	for _, value := range []string{"rg_radio\x00+6,0 DB", "ReplayGain Track Peak\x001.25", "REPLAYGAIN-ALBUM-GAIN\x000 dB", "rg_peak\x002"} {
		body = append(body, tag("TXXX", append([]byte{3}, value...))...)
	}
	tags, err := Read(bytes.NewReader(id3Tag(3, body)))
	if err != nil {
		t.Fatal(err)
	}
	g := tags.ReplayGain
	if v, ok := g.Scale(false, true); !ok || v != 0.8 {
		t.Fatal(g, v)
	}
	if v, ok := g.Scale(true, true); !ok || v != 1 {
		t.Fatal(g, v)
	}
	if v, ok := g.Scale(false, false); !ok || v < 1.99 || v > 2 {
		t.Fatal(g, v)
	}
	for _, s := range []string{"NaN", "+Inf", "-1", "1,2.3", "1 dB", ""} {
		if _, ok := (ReplayGain{TrackPeak: s}).Peak(false); ok {
			t.Fatal(s)
		}
	}
}
