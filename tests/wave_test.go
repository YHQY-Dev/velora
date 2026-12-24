package tests

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"testing"
	"testing/iotest"

	"github.com/YHQY-Dev/velora/v2"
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

func TestWaveFloatBoundaries(t *testing.T) {
	le := binary.LittleEndian
	for _, bits := range []int{32, 64} {
		var data []byte
		for _, v := range []float64{-1.5, 0.25, 1.5, math.NaN()} {
			if bits == 32 {
				data = le.AppendUint32(data, math.Float32bits(float32(v)))
			} else {
				data = le.AppendUint64(data, math.Float64bits(v))
			}
		}
		file := waveFile(1, bits, data)
		le.PutUint16(file[bytes.Index(file, []byte("fmt "))+8:], 3)
		d, err := velora.Open(bytes.NewReader(file))
		if err != nil {
			t.Fatal(err)
		}
		if d.Info().BitsPerSample != bits || d.Format().BitsPerSample != 32 {
			t.Fatal(d.Info(), d.Format())
		}
		for _, want := range []uint32{0x80000000, 0x20000000, 0x7fffffff, 0} {
			var b [4]byte
			for i := range b {
				if _, err = io.ReadFull(d, b[i:i+1]); err != nil {
					t.Fatal(err)
				}
			}
			if le.Uint32(b[:]) != want {
				t.Fatal(b, want)
			}
		}
		f, err := velora.OpenFloat32(bytes.NewReader(file))
		if err != nil {
			t.Fatal(err)
		}
		var out [4]float32
		if n, e := f.Read(out[:]); n != 4 || e != nil || out[0] != -1.5 || out[1] != 0.25 || out[2] != 1.5 || !math.IsNaN(float64(out[3])) {
			t.Fatal(n, e, out)
		}
	}
}

func TestRF64LargeOffset(t *testing.T) {
	// A seek beyond the physical header needs no 4 GiB allocation.
	const size = int64(1<<32 + 16)
	file := waveFile(2, 16, nil)
	body := file[12 : bytes.Index(file, []byte("data"))+8]
	le := binary.LittleEndian
	le.PutUint32(body[len(body)-4:], math.MaxUint32)
	h := []byte("RF64\xff\xff\xff\xffWAVEds64\x1c\x00\x00\x00")
	h = le.AppendUint64(h, uint64(size)+40+uint64(len(body)))
	h = le.AppendUint64(h, uint64(size))
	h = le.AppendUint64(h, uint64(size/4))
	h = le.AppendUint32(h, 0)
	h = append(h, body...)
	src := bytes.NewReader(h)
	d, e := velora.Open(src)
	if e != nil {
		t.Fatal(e)
	}
	if d.Info().TotalFrames != size/4 {
		t.Fatal(d.Info())
	}
	if e = velora.SeekFrame(d, size/4-1); e != nil {
		t.Fatal(e)
	}
	if pos, _ := src.Seek(0, io.SeekCurrent); pos != int64(len(h))+size-4 {
		t.Fatal(pos)
	}
	if e = velora.SeekFrame(d, size/4+1); !errors.Is(e, velora.ErrFrameRange) {
		t.Fatal(e)
	}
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
	if d.Info().Layout.String() != "FL FR" {
		t.Fatal(d.Info())
	}
	for _, mask := range []byte{0, 12} {
		raw := bytes.Clone(data)
		raw[start+20] = mask
		f, err := velora.OpenFloat32(bytes.NewReader(raw))
		if err != nil || f.Info().Layout != velora.ChannelLayout(mask) {
			t.Fatal(mask, err)
		}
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
