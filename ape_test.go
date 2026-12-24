package velora_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	v "github.com/YHQY-Dev/velora/v2"
	"hash/crc32"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Two independently coded one-sample frames. Select the midpoint of the
// desired bin of the initial 512-way remainder distribution.
func tinyAPE() []byte {
	p := make([]byte, 108)
	le := binary.LittleEndian
	copy(p, "MAC ")
	for i, x := range map[int]uint32{8: 52, 12: 24, 16: 8, 24: 24, 56: 1, 60: 1, 64: 2, 72: 44100, 76: 84, 80: 96} {
		le.PutUint32(p[i:], x)
	}
	for i, x := range map[int]uint16{4: 3990, 52: 1000, 54: 32, 68: 16, 70: 1} {
		le.PutUint16(p[i:], x)
	}
	for i, sample := range []int16{53, -71} {
		q := p[84+12*i:]
		var raw [2]byte
		le.PutUint16(raw[:], uint16(sample))
		le.PutUint32(q, crc32.ChecksumIEEE(raw[:])>>1)
		z := uint32(-sample<<1) ^ uint32(-sample>>15)
		lo := (2*z + 1) * (19578 * 32768 / 512)
		le.PutUint32(q[4:], lo>>8)
		q[11] = byte(lo)
	}
	return p
}
func TestAPE(t *testing.T) {
	p := tinyAPE()
	want := []byte{53, 0, 185, 255}
	d, e := v.Open(bytes.NewReader(p))
	if e != nil {
		t.Fatal(e)
	}
	fd, err := v.OpenFloat32(bytes.NewReader(p))
	if err != nil {
		t.Fatal(err)
	}
	var sample [1]float32
	if n, err := fd.Read(sample[:]); n != 1 || err != nil || sample[0] != 53.0/32768 {
		t.Fatal(n, err, sample)
	}
	if d.Info().Codec != v.CodecAPE || d.Info().BitsPerSample != 16 {
		t.Fatal(d.Info())
	}
	for _, n := range []int{0, 2, 1, 0} {
		if e = v.SeekFrame(d, int64(n)); e != nil {
			t.Fatal(e)
		}
		out, e := io.ReadAll(d)
		if e != nil || !bytes.Equal(out, want[n*2:]) {
			t.Fatal(n, out, e)
		}
	}
	d, e = v.Open(io.LimitReader(bytes.NewReader(p), int64(len(p))))
	if e != nil {
		t.Fatal(e)
	}
	p[96] ^= 1
	out, e := io.ReadAll(d)
	if e == nil || !bytes.Equal(out, want[:2]) {
		t.Fatal(out, e)
	}
	p[96] ^= 1
	d, e = v.Open(bytes.NewReader(p[:107]))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = io.ReadAll(d); !errors.Is(e, io.ErrUnexpectedEOF) {
		t.Fatal(e)
	}
	if ff := os.Getenv("FFMPEG"); ff != "" {
		path := filepath.Join(t.TempDir(), "tiny.ape")
		if e = os.WriteFile(path, p, 0600); e != nil {
			t.Fatal(e)
		}
		out, e = exec.Command(ff, "-v", "error", "-i", path, "-f", "s16le", "-").CombinedOutput()
		if e != nil || !bytes.Equal(out, want) {
			t.Fatalf("%v %q", e, out)
		}
	}
}
