package packets

import (
	"bytes"
	"io"
	"testing"
)

func TestM4AShortPacket(t *testing.T) {
	for _, length := range []int{0, 2, 4} {
		a := Audio{file: bytes.NewReader(make([]byte, length)), units: []unit{{0, 4}}}
		p, err := a.Next()
		if length < 4 {
			if err != io.ErrUnexpectedEOF || p != nil {
				t.Fatalf("length %d: %v, %v", length, p, err)
			}
			continue
		}
		if len(p) != 4 || err != nil {
			t.Fatal(p, err)
		}
		if _, err := a.Next(); err != io.EOF {
			t.Fatal(err)
		}
	}
}

func TestFrames(t *testing.T) {
	p := OpusPacket{Data: []byte{0x83, 0xc3, 2, 1, 2, 12, 13, 14, 15, 16, 17, 0, 0}}
	frames, e := p.Frames(nil)
	if e != nil || len(frames) != 3 {
		t.Fatal(frames, e)
	}
	for i, want := range [][]byte{{12}, {13, 14}, {15, 16, 17}} {
		if !bytes.Equal(frames[i], want) || cap(frames[i]) != len(want) {
			t.Fatal(i, frames[i])
		}
	}
}

func TestDuration(t *testing.T) {
	for _, tc := range []struct {
		p    []byte
		want int
	}{
		{nil, 0}, {[]byte{24}, 2880}, {[]byte{0x81, 1, 1}, 240}, {[]byte{0x81, 1}, 0}, {[]byte{0x82, 1, 1, 2, 3}, 240}, {[]byte{0x82, 252}, 0}, {[]byte{0x83, 0}, 0}, {[]byte{0x83, 48}, 5760}, {[]byte{0x83, 49}, 0}, {[]byte{0x83, 0xc2, 1, 1, 1, 2, 0}, 240}, {[]byte{0x83, 0xc2, 255}, 0},
	} {
		if n := opusDuration(tc.p); n != tc.want {
			t.Fatal(tc.p, n, tc.want)
		}
	}
}
func TestADTS(t *testing.T) {
	p := []byte{255, 241, 80, 128, 1, 31, 252, 224}
	a, e := OpenADTS(bytes.NewReader(p))
	if e != nil {
		t.Fatal(e)
	}
	x, e := a.Next()
	if e != nil || len(x) != 1 || x[0] != 224 || a.Channels != 2 || a.SampleRate != 44100 {
		t.Fatal(x, e)
	}
	if _, e = a.Next(); e != io.EOF {
		t.Fatal(e)
	}
	if _, e = OpenADTS(bytes.NewReader(p[:7])); e != io.ErrUnexpectedEOF {
		t.Fatal(e)
	}
}
func FuzzPackets(f *testing.F) {
	f.Add([]byte("\x00\x00\x00\x08moov"))
	f.Add([]byte{255, 241, 80, 128, 1, 31, 252, 224})
	f.Fuzz(func(t *testing.T, p []byte) {
		_ = opusDuration(p)
		_, _, _ = speexHeader(p)
		_ = validSpeexComment(p)
		_, _ = OpenSpeex(bytes.NewReader(p))
		_, _ = OpenADTS(bytes.NewReader(p))
		_, _ = OpenM4A(bytes.NewReader(p), int64(len(p)))
	})
}
