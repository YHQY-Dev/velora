package tests

import (
	"bytes"
	"errors"
	"io"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
	"github.com/YHQY-Dev/velora/v2/cue"
)

func TestGaplessJoin(t *testing.T) {
	var want []byte
	var tracks []io.Reader
	for i, tag := range []string{"Xing", "Info", "Xing"} {
		raw := taggedMP3(tag, 9+i)
		ref, err := v.OpenMP3(bytes.NewReader(raw[417:]))
		if err != nil {
			t.Fatal(err)
		}
		pcm, err := io.ReadAll(ref)
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, pcm[2*(576+529):len(pcm)-2*(768-529)]...)
		d, err := v.Open(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		tracks = append(tracks, d)
	}
	joined := io.MultiReader(tracks...)
	for at := 0; at < len(want); {
		var buf [317]byte
		n, err := io.ReadFull(joined, buf[:])
		if err != nil && err != io.ErrUnexpectedEOF || at+n > len(want) || !bytes.Equal(buf[:n], want[at:at+n]) {
			t.Fatal(at, n, err)
		}
		at += n
	}
	if n, err := joined.Read(make([]byte, 1)); n != 0 || err != io.EOF {
		t.Fatal(n, err)
	}
}
func TestCuePlayback(t *testing.T) {
	pcm := make([]byte, 48000*6)
	for i := range pcm {
		pcm[i] = byte(i * 7)
	}
	d, err := v.Open(bytes.NewReader(waveFile(2, 24, pcm)))
	if err != nil {
		t.Fatal(err)
	}
	src := d.(v.SeekableDecoder)
	var album []byte
	for _, tr := range []cue.Track{{Start: 0, End: 11}, {Start: 11, End: 50}, {Start: 50, End: -1}} {
		r, err := tr.Open(src)
		if err != nil {
			t.Fatal(err)
		}
		frames := r.Info().TotalFrames
		if err := r.SeekFrame(frames - 1); err != nil {
			t.Fatal(err)
		}
		if n, err := r.Read(make([]byte, 23)); n != 6 || err != nil {
			t.Fatal(n, err)
		}
		if err := r.SeekFrame(frames + 1); !errors.Is(err, cue.ErrInvalid) {
			t.Fatal(err)
		}
		if err := r.SeekFrame(0); err != nil {
			t.Fatal(err)
		}
		var p [5]byte
		if _, err := io.ReadFull(r, p[:]); err != nil {
			t.Fatal(err)
		}
		rest, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		album = append(append(album, p[:]...), rest...)
	}
	if !bytes.Equal(album, pcm) {
		t.Fatal(len(album))
	}
}
func TestDecodeDiagnostic(t *testing.T) {
	raw := waveFile(2, 16, make([]byte, 128))
	if err := v.Check(bytes.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
	var failure *v.DecodeError
	err := v.Check(nil)
	if !errors.As(err, &failure) || failure.Frame != -1 || !errors.Is(err, v.ErrInvalidOption) {
		t.Fatal(err)
	}
	// Remove the trailing LIST and seven bytes of the PCM payload.
	end := bytes.Index(raw, []byte("data")) + 8 + 128 - 7
	err = v.Check(struct{ io.Reader }{bytes.NewReader(raw[:end])})
	if !errors.As(err, &failure) || failure.Info.Container != v.ContainerWAVE || failure.Frame != 30 || !errors.Is(err, v.ErrTruncated) {
		t.Fatal(err)
	}
}
