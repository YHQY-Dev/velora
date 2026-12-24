package tests

import (
	"bytes"
	"github.com/YHQY-Dev/velora/v2"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestM4ATrackSelection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracks.m4a")
	matrixFF(t, "-f", "lavfi", "-i", "anullsrc=r=44100:cl=mono:d=1", "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo:d=2", "-map", "0:a", "-map", "1:a", "-c:a:0", "aac", "-c:a:1", "alac", "-sample_fmt:a:1", "s16p", path)
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	src := bytes.NewReader(b)
	size := int64(len(b))
	if n, e := velora.M4ATrackCount(src, size); e != nil || n != 2 {
		t.Fatal(n, e)
	}
	media, err := velora.Probe(src, size)
	if err != nil || len(media.Tracks) != 2 || media.Tracks[0].Codec != velora.CodecAAC || media.Tracks[1].Codec != velora.CodecALAC {
		t.Fatal(media, err)
	}
	for i, want := range []int{44100, 96000} {
		f, e := velora.OpenFloat32(bytes.NewReader(b), velora.WithTrack(i))
		if e != nil || f.Info().Channels != i+1 || f.Info().Codec != media.Tracks[i].Codec {
			t.Fatal(i, e)
		}
		d, e := velora.OpenM4ATrack(src, size, i)
		if e != nil {
			t.Fatal(e)
		}
		if d.Format().Channels != i+1 {
			t.Fatal(d.Format())
		}
		if e := velora.SeekFrame(d, 123); e != nil {
			t.Fatal(e)
		}
		n, e := io.Copy(io.Discard, d)
		if e != nil || n != int64((want-123)*(i+1)*2) {
			t.Fatal(i, n, e, d.Info())
		}
	}
	for _, i := range []int{-1, 2} {
		if _, e := velora.OpenM4ATrack(src, size, i); e == nil {
			t.Fatal(i)
		}
	}
}
