package velora_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	v "github.com/YHQY-Dev/velora"
	"io"
	"testing"
)

// A single run of four zero residuals. No filter stages, just three
// initial medians and a little-endian unary length followed by two bits.
func silentWV() []byte {
	p := make([]byte, 32)
	copy(p, "wvpk")
	le := binary.LittleEndian
	le.PutUint16(p[8:], 0x410)
	le.PutUint32(p[4:], 36)
	le.PutUint32(p[12:], 4)
	le.PutUint32(p[20:], 4)
	le.PutUint32(p[24:], 0x04bc1805)
	le.PutUint32(p[28:], ^uint32(80))
	return append(p, 5, 3, 0, 0, 0, 0, 0, 0, 10, 1, 7, 0)
}
func TestWavePackBlock(t *testing.T) {
	p := silentWV()
	d, e := v.Open(bytes.NewReader(p))
	if e != nil {
		t.Fatal(e)
	}
	if d.Info().TotalFrames != 4 || d.Format() != (v.PCMFormat{SampleRate: 44100, Channels: 1, BitsPerSample: 16}) {
		t.Fatal(d.Info())
	}
	out, e := io.ReadAll(d)
	if e != nil || !bytes.Equal(out, make([]byte, 8)) {
		t.Fatal(out, e)
	}
	if e := v.SeekFrame(d, 5); !errors.Is(e, v.ErrFrameRange) {
		t.Fatal(e)
	}
	if _, e := v.Open(bytes.NewReader(p[:43])); !errors.Is(e, v.ErrTruncated) {
		t.Fatal(e)
	}
	p[28] ^= 1
	if _, e := v.Open(bytes.NewReader(p)); !errors.Is(e, v.ErrCorrupt) {
		t.Fatal(e)
	}
	p[24] |= 8
	if _, e := v.Open(bytes.NewReader(p)); !errors.Is(e, v.ErrUnsupported) {
		t.Fatal(e)
	}
}
