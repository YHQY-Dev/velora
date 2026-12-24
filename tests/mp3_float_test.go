package tests

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"testing"
	"testing/iotest"

	"github.com/YHQY-Dev/velora/v2"
)

func TestFloatMP3(t *testing.T) {
	input := taggedMP3("Xing", 73)
	d, e := velora.OpenMP3Float32(bytes.NewReader(input))
	if e != nil {
		t.Fatal(e)
	}
	if d.Info().SampleRate != 44100 || d.Info().Channels != 1 || !d.Metadata().Gapless {
		t.Fatal(d.Metadata())
	}
	if n, e := d.Read(nil); n != 0 || e != nil {
		t.Fatal(n, e)
	}
	var samples []float32
	var buf [173]float32
	for {
		n, e := d.Read(buf[:])
		samples = append(samples, buf[:n]...)
		if e == io.EOF {
			break
		}
		if e != nil || n == 0 {
			t.Fatal(n, e)
		}
	}
	raw, e := velora.OpenMP3(bytes.NewReader(input))
	if e != nil {
		t.Fatal(e)
	}
	pcm, e := io.ReadAll(raw)
	if e != nil || len(pcm) != 2*len(samples) {
		t.Fatal(len(samples), e)
	}
	fractional := false
	for i, v := range samples {
		x := float64(v) * 32768
		delta := math.Abs(x - float64(int16(binary.LittleEndian.Uint16(pcm[2*i:]))))
		if delta > .501 {
			t.Fatalf("sample %d error %g", i, delta)
		}
		if delta > .01 {
			fractional = true
		}
	}
	if !fractional {
		t.Fatal("output was quantized")
	}
	s := d.(velora.SeekableFloatDecoder)
	for _, at := range []int{len(samples), 0, 38000, len(samples) - 1, 42} {
		if err := s.SeekFrame(int64(at)); err != nil {
			t.Fatal(err)
		}
		n, e := d.Read(buf[:])
		if at == len(samples) {
			if n != 0 || e != io.EOF {
				t.Fatal(n, e)
			}
			continue
		}
		if n == 0 || e != nil {
			t.Fatal(n, e)
		}
		for i, v := range buf[:n] {
			if v != samples[at+i] {
				t.Fatalf("seek %d", at)
			}
		}
	}
	pipe, e := velora.OpenMP3Float32(iotest.OneByteReader(bytes.NewReader(input)))
	if e != nil {
		t.Fatal(e)
	}
	if _, ok := pipe.(velora.SeekableFloatDecoder); ok {
		t.Fatal("seekable pipe")
	}
}
func TestMP3Truncation(t *testing.T) {
	data := taggedMP3("Info", 4)
	for _, n := range []int{0, 1, 2, 3, 4, 20, 36, 416, 417, 418, 420, 834, len(data) - 1} {
		d, err := velora.OpenMP3(bytes.NewReader(data[:n]))
		if err == nil {
			_, err = io.Copy(io.Discard, d)
		}
		if err != io.ErrUnexpectedEOF {
			t.Fatalf("cut at %d: %v", n, err)
		}
	}
}
