package tests

import (
	"bytes"
	"errors"
	"io"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
)

func requiresExtent(name string) bool {
	switch name {
	case "M4A", "ALAC", "MatroskaOpus", "MatroskaVorbis", "WMA1", "WMA2":
		return true
	}
	return false
}

// Probe must not change what a sequential decoder sees, even on failure.
func TestProbeStreamMatrix(t *testing.T) {
	for _, c := range matrix {
		t.Run(c.name, func(t *testing.T) {
			_, data := c.input(t)
			src := &fragmented{src: bytes.NewReader(data)}
			m, replay, err := v.ProbeStream(src)
			if requiresExtent(c.name) {
				if !errors.Is(err, v.ErrRandomAccess) {
					t.Fatalf("expected random access requirement, got %v", err)
				}
				got, err := io.ReadAll(replay)
				if err != nil || !bytes.Equal(got, data) {
					t.Fatal("invalid replay", err)
				}
				return
			}
			d := matrixOpen(t, data)
			info := d.Info()
			if err != nil || len(m.Tracks) != 1 || m.Tracks[0].Codec != info.Codec || m.Tracks[0].Channels != info.Channels || m.Tracks[0].SampleRate != info.SampleRate {
				t.Fatalf("probe %+v %v vs %+v", m, err, info)
			}
			want, err := io.ReadAll(d)
			if err != nil {
				t.Fatal(err)
			}
			if err := compareStream(replay, want); err != nil {
				t.Fatal(err)
			}
			first, probeBytes, firstBytes, calls := streamStartup(t, data)
			if !bytes.Equal(first, want[:len(first)]) {
				t.Fatal("startup PCM mismatch")
			}
			if info.Codec == v.CodecPCM && firstBytes > probeBytes+len(first) {
				t.Fatalf("read beyond first PCM frame: probe=%d first=%d", probeBytes, firstBytes)
			}
			t.Logf("probe=%d first=%d reads=%d", probeBytes, firstBytes, calls)
		})
	}
}
