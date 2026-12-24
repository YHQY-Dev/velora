package velora_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	v "github.com/YHQY-Dev/velora/v2"
	"io"
	"testing"
	"testing/iotest"
)

func aiffFile(depth int, codec string, data []byte) []byte {
	be := binary.BigEndian
	kind := "AIFF"
	c := be.AppendUint16(nil, 1)
	c = be.AppendUint32(c, 2)
	c = be.AppendUint16(c, uint16(depth))
	c = append(c, 0x40, 0x0e, 0xac, 0x44, 0, 0, 0, 0, 0, 0)
	if codec != "" {
		kind = "AIFC"
		c = append(c, codec...)
		c = append(c, 0, 0)
	}
	body := be.AppendUint32([]byte(kind+"COMM"), uint32(len(c)))
	body = append(body, c...)
	body = append(body, "SSND"...)
	body = be.AppendUint32(body, uint32(10+len(data)))
	body = append(be.AppendUint32(body, 2), 0, 0, 0, 0, 9, 9)
	body = append(body, data...)
	return append(be.AppendUint32([]byte("FORM"), uint32(len(body))), body...)
}
func TestAIFF(t *testing.T) {
	for _, tc := range []struct {
		depth     int
		codec     string
		src, want []byte
	}{{8, "", []byte{0, 255}, []byte{128, 127}}, {16, "sowt", []byte{1, 2, 3, 4}, []byte{1, 2, 3, 4}}, {20, "NONE", []byte{1, 2, 16, 4, 5, 32}, []byte{16, 2, 1, 32, 5, 4}}, {32, "", []byte{1, 2, 3, 4, 5, 6, 7, 8}, []byte{4, 3, 2, 1, 8, 7, 6, 5}}} {
		b := aiffFile(tc.depth, tc.codec, tc.src)
		d, e := v.Open(iotest.OneByteReader(bytes.NewReader(b)))
		if e != nil {
			t.Fatal(e)
		}
		got, e := io.ReadAll(d)
		if e != nil || !bytes.Equal(got, tc.want) || d.Info().BitsPerSample != tc.depth || d.Info().SampleRate != 44100 {
			t.Fatal(d.Info(), got, e)
		}
		s, e := v.OpenAIFF(bytes.NewReader(b))
		if e != nil {
			t.Fatal(e)
		}
		s.Read(make([]byte, 1))
		if e = v.SeekFrame(s, 1); e != nil {
			t.Fatal(e)
		}
		got, e = io.ReadAll(s)
		if e != nil || !bytes.Equal(got, tc.want[len(tc.want)/2:]) {
			t.Fatal(got, e)
		}
		d, e = v.Open(bytes.NewReader(b[:len(b)-1]))
		if e != nil {
			t.Fatal(e)
		}
		if _, e = io.ReadAll(d); !errors.Is(e, v.ErrTruncated) {
			t.Fatal(e)
		}
	}
}
