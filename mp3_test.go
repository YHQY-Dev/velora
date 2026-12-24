package velora_test

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"testing"
	"testing/iotest"

	"github.com/YHQY-Dev/velora/v2"
)

// Construct one mono frame at 128 kbit/s. Book 1 encodes a single +1
// coefficient at the requested line, with global gain 178 (1/256).
func impulse(line int) []byte {
	frame := make([]byte, 417)
	copy(frame, []byte{0xff, 0xfb, 0x90, 0xc0})
	if line < 0 {
		return frame
	}
	var data, side packet
	data.put(-1, line/2)
	data.put(2, 3+line%2)
	side.put(0, 18)
	side.put(int64(data.used), 12)
	side.put(int64(line/2+1), 9)
	side.put(178, 8)
	side.put(0, 5)
	for i := 0; i < 3; i++ {
		side.put(1, 5)
	}
	copy(frame[4:], side.data)
	copy(frame[21:], data.data)
	return frame
}

func TestMP3Impulses(t *testing.T) {
	silence := impulse(-1)
	stream := append([]byte("ID3\x04\x00\x00\x00\x00\x00\x03abc"), bytes.Repeat(silence, 2)...)
	for i := 0; i < 18; i++ {
		stream = append(stream, impulse(i)...)
		stream = append(stream, silence...)
	}
	stream = append(stream, silence...)
	d, err := velora.Open(iotest.OneByteReader(bytes.NewReader(stream)))
	if err != nil {
		t.Fatal(err)
	}
	if d.Format() != (velora.PCMFormat{SampleRate: 44100, Channels: 1, BitsPerSample: 16}) {
		t.Fatal(d.Format())
	}
	pcm, err := io.ReadAll(d)
	if err != nil {
		t.Fatal(err)
	}
	// Independent FFmpeg 9.0.2 mp3float -> s16le reference for these 39 frames.
	if got := fmt.Sprintf("%x", sha256.Sum256(pcm)); got != "c4c84ea62492ef45fd95f83f7bf52fbca5c7daa7aec3a27e09984648b18b64d3" {
		t.Fatal(got)
	}
}

func TestMP3Reservoir(t *testing.T) {
	lead, next := impulse(-1), impulse(0)
	lead[len(lead)-1] = next[21]
	next[21] = 0
	next[5] = 128
	decode := func(src []byte) []byte {
		d, err := velora.OpenMP3(bytes.NewReader(src))
		if err != nil {
			t.Fatal(err)
		}
		pcm, err := io.ReadAll(d)
		if err != nil {
			t.Fatal(err)
		}
		return pcm
	}
	if !bytes.Equal(decode(append(lead, next...)), decode(append(impulse(-1), impulse(0)...))) {
		t.Fatal("reservoir changed samples")
	}
}

func TestMP3Errors(t *testing.T) {
	bad := impulse(0)
	bad[4] = 1
	for _, tc := range []struct {
		data []byte
		want error
	}{{bad, velora.ErrInvalidMP3}, {impulse(0)[:416], io.ErrUnexpectedEOF}, {[]byte{255, 235, 144, 192}, velora.ErrUnsupportedMP3}, {[]byte{255, 251, 0, 80}, velora.ErrUnsupportedMP3}} {
		d, err := velora.OpenMP3(bytes.NewReader(tc.data))
		if err == nil {
			var n int64
			n, err = io.Copy(io.Discard, d)
			if n != 0 {
				t.Fatal("invalid frame produced PCM")
			}
		}
		if !errors.Is(err, tc.want) {
			t.Fatalf("got %v, want %v", err, tc.want)
		}
	}
}
