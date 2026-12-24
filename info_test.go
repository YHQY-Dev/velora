package velora_test

import (
	"bytes"
	"errors"
	v "github.com/YHQY-Dev/velora/v2"
	"io"
	"math"
	"testing"
	"time"
)

func TestStreamInfo(t *testing.T) {
	for _, n := range []int{0, 37} {
		d, e := v.Open(bytes.NewBuffer(waveFile(1, 16, make([]byte, n*2))))
		if e != nil {
			t.Fatal(e)
		}
		i := d.Info()
		dur, ok := i.Duration()
		if !ok || i.Codec != v.CodecPCM || i.Container != v.ContainerWAVE || i.TotalFrames != int64(n) || dur != time.Second*time.Duration(n)/time.Duration(i.SampleRate) {
			t.Fatal(i, dur)
		}
		if v.SeekFrame(d, 0) != v.ErrNotSeekable {
			t.Fatal("seek")
		}
	}
	for _, n := range []int64{-1, math.MaxInt64} {
		if _, ok := (v.StreamInfo{TotalFrames: n, SampleRate: 44100}).Duration(); ok {
			t.Fatal(n)
		}
	}
	for _, e := range []error{v.ErrInvalidAAC, v.ErrInvalidFLAC, v.ErrInvalidMP3, v.ErrInvalidWAVE, v.ErrInvalidOgg} {
		if !errors.Is(e, v.ErrCorrupt) {
			t.Fatal(e)
		}
	}
	if !errors.Is(v.ErrUnsupportedAAC, v.ErrUnsupported) || !errors.Is(io.ErrUnexpectedEOF, v.ErrTruncated) {
		t.Fatal("categories")
	}
}
