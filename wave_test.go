package velora_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
	"testing/iotest"

	"github.com/YHQY-Dev/velora"
)

func waveFile(channels, bits int, pcm []byte) []byte {
	le := binary.LittleEndian
	var body bytes.Buffer
	body.WriteString("WAVE")
	chunk := func(id string, p []byte) {
		body.WriteString(id)
		binary.Write(&body, le, uint32(len(p)))
		body.Write(p)
		if len(p)%2 == 1 {
			body.WriteByte(0)
		}
	}
	chunk("JUNK", []byte{1, 2, 3})
	width := channels * bits / 8
	var fmtChunk bytes.Buffer
	for _, v := range []any{uint16(1), uint16(channels), uint32(48000), uint32(48000 * width), uint16(width), uint16(bits), uint16(0)} {
		binary.Write(&fmtChunk, le, v)
	}
	chunk("fmt ", fmtChunk.Bytes())
	chunk("data", pcm)
	chunk("LIST", []byte("INFO"))
	var file bytes.Buffer
	file.WriteString("RIFF")
	binary.Write(&file, le, uint32(body.Len()))
	file.Write(body.Bytes())
	return file.Bytes()
}

func TestWAVEStreaming(t *testing.T) {
	for _, bits := range []int{8, 16, 24, 32} {
		for _, channels := range []int{1, 2} {
			pcm := make([]byte, 3*channels*bits/8)
			for i := range pcm {
				pcm[i] = byte(i * 37)
			}
			src := bytes.NewReader(waveFile(channels, bits, pcm))
			r, err := velora.OpenWAVE(iotest.OneByteReader(src))
			if err != nil {
				t.Fatal(err)
			}
			want := velora.PCMFormat{SampleRate: 48000, Channels: channels, BitsPerSample: bits}
			if r.Format() != want {
				t.Fatalf("got %+v, want %+v", r.Format(), want)
			}
			if src.Len() != len(pcm)+len(pcm)%2+12 {
				t.Fatal("read ahead into audio")
			}
			got, err := io.ReadAll(r)
			if err != nil || !bytes.Equal(got, pcm) || src.Len() != 12+len(pcm)%2 {
				t.Fatalf("%+v: %x, %v", want, got, err)
			}
		}
	}
}

func TestWAVEExtensible(t *testing.T) {
	pcm := []byte{0, 1, 2, 0, 3, 4, 0, 5, 6, 0, 7, 8}
	raw := waveFile(2, 24, pcm)
	start := bytes.Index(raw, []byte("fmt ")) + 8
	ext := []byte{20, 0, 3, 0, 0, 0, 1, 0, 0, 0, 0, 0, 16, 0, 128, 0, 0, 170, 0, 56, 155, 113}
	data := append(append(append([]byte{}, raw[:start+18]...), ext...), raw[start+18:]...)
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	data[start-4] = 40
	data[start] = 254
	data[start+1] = 255
	data[start+16] = 22
	d, e := velora.Open(bytes.NewReader(data))
	if e != nil {
		t.Fatal(e)
	}
	if d.Format().BitsPerSample != 24 {
		t.Fatal(d.Format())
	}
	if e := d.(velora.SeekableDecoder).SeekFrame(1); e != nil {
		t.Fatal(e)
	}
	out, e := io.ReadAll(d)
	if e != nil || !bytes.Equal(out, pcm[6:]) {
		t.Fatal(out, e)
	}
	for _, tc := range []struct {
		at    int
		value byte
		want  error
	}{{16, 21, velora.ErrInvalidWAVE}, {16, 23, velora.ErrInvalidWAVE}, {18, 25, velora.ErrInvalidWAVE}, {20, 7, velora.ErrInvalidWAVE}, {24, 3, velora.ErrUnsupportedWAVE}, {39, 0, velora.ErrUnsupportedWAVE}} {
		bad := bytes.Clone(data)
		bad[start+tc.at] = tc.value
		if _, e := velora.Open(bytes.NewReader(bad)); !errors.Is(e, tc.want) {
			t.Fatal(tc.at, e)
		}
	}
}

func TestWAVEFailures(t *testing.T) {
	valid := waveFile(2, 16, []byte{1, 2, 3, 4})
	data := bytes.Index(valid, []byte("data"))
	format := bytes.Index(valid, []byte("fmt "))
	for i := 0; i < data+12; i++ {
		r, err := velora.OpenWAVE(bytes.NewReader(valid[:i]))
		if err == nil {
			_, err = io.ReadAll(r)
		}
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("cut at %d: %v", i, err)
		}
	}
	for _, tc := range []struct {
		offset int
		value  byte
		want   error
	}{
		{0, 'X', velora.ErrInvalidWAVE}, {4, 4, velora.ErrInvalidWAVE},
		{format, 'X', velora.ErrInvalidWAVE}, {format + 8, 3, velora.ErrUnsupportedWAVE},
		{format + 10, 0, velora.ErrInvalidWAVE}, {format + 16, 1, velora.ErrInvalidWAVE},
		{format + 20, 6, velora.ErrInvalidWAVE}, {data + 4, 3, velora.ErrInvalidWAVE},
		{data + 7, 255, velora.ErrInvalidWAVE},
	} {
		p := bytes.Clone(valid)
		p[tc.offset] = tc.value
		if _, err := velora.OpenWAVE(bytes.NewReader(p)); !errors.Is(err, tc.want) {
			t.Fatalf("offset %d: got %v, want %v", tc.offset, err, tc.want)
		}
	}
}
