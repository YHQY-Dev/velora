package velora_test

import (
	"bytes"
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestTTAChecksums(t *testing.T) {
	// One silent mono sample: unary terminator, ten zero bits and byte padding.
	block := func(p []byte) []byte { return binary.LittleEndian.AppendUint32(p, crc32.ChecksumIEEE(p)) }
	input := block([]byte{'T', 'T', 'A', '1', 1, 0, 1, 0, 16, 0, 0x44, 0xac, 0, 0, 1, 0, 0, 0})
	input = append(input, block([]byte{6, 0, 0, 0})...)
	input = append(input, block([]byte{0, 0})...)
	d := matrixOpen(t, input)
	p, e := io.ReadAll(d)
	if e != nil || !bytes.Equal(p, []byte{0, 0}) {
		t.Fatal(p, e)
	}
	if e := velora.SeekFrame(d, 1); e != nil {
		t.Fatal(e)
	}
	if _, e := d.Read(p); e != io.EOF {
		t.Fatal(e)
	}
	for i := range input {
		bad := bytes.Clone(input)
		bad[i] ^= 1
		for _, b := range [][]byte{bad, input[:i]} {
			d, e := velora.Open(bytes.NewReader(b))
			if e == nil {
				_, e = io.Copy(io.Discard, d)
			}
			if e == nil {
				t.Fatal("accepted damage", i)
			}
		}
	}
}
func TestTTAWidths(t *testing.T) {
	for _, c := range []struct{ sample, format string }{{"u8", "u8"}, {"s32", "s24le"}} {
		t.Run(c.sample, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "test.tta")
			matrixFF(t, "-f", "lavfi", "-i", "aevalsrc=0.4*sin(2345*t):s=44100:d=1.1", "-sample_fmt", c.sample, "-c:a", "tta", path)
			data, e := os.ReadFile(path)
			if e != nil {
				t.Fatal(e)
			}
			want := matrixFF(t, "-i", path, "-f", c.format, "-")
			got, e := io.ReadAll(matrixOpen(t, data))
			if e != nil || !bytes.Equal(got, want) {
				t.Fatal(len(got), len(want), e)
			}
		})
	}
}
