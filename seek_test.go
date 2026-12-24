package velora_test

import (
	"bytes"
	"crypto/md5"
	"errors"
	"io"
	"testing"
	"testing/iotest"

	"github.com/YHQY-Dev/velora/v2"
)

func TestSeekFrame(t *testing.T) {
	var frames [][]byte
	var pcm []byte
	for i := 0; i < 75; i++ {
		var p packet
		p.put(2, 8)
		for j := 0; j < 16; j++ {
			v := byte(i*16 + j)
			p.put(int64(v), 8)
			pcm = append(pcm, v^128)
		}
		frames = append(frames, frame(i, 0, 16, p))
	}
	for _, data := range [][]byte{stream(1, 8, len(pcm), frames...), waveFile(1, 8, pcm)} {
		linear, err := velora.Open(iotest.OneByteReader(bytes.NewReader(data)))
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := linear.(velora.SeekableDecoder); ok {
			t.Fatal("stream should not support seeking")
		}
		src := bytes.NewReader(append([]byte("prefix"), data...))
		src.Seek(6, io.SeekStart)
		d, err := velora.Open(src)
		if err != nil {
			t.Fatal(err)
		}
		s := d.(velora.SeekableDecoder)
		for _, at := range []int{1199, 0, 16, 511, 512, 513, 1024, 1107, 1200, 14, 31, 75} {
			if err := s.SeekFrame(int64(at)); err != nil {
				t.Fatalf("seek %d: %v", at, err)
			}
			got, err := io.ReadAll(io.LimitReader(s, 37))
			if err != nil {
				t.Fatal(err)
			}
			end := at + 37
			if end > len(pcm) {
				end = len(pcm)
			}
			if !bytes.Equal(got, pcm[at:end]) {
				t.Fatalf("at %d: %x", at, got)
			}
		}
		for _, v := range []int64{-1, 1201, 1 << 62} {
			if !errors.Is(s.SeekFrame(v), velora.ErrFrameRange) {
				t.Fatalf("accepted %d", v)
			}
		}
	}
}

func TestSeekStereo(t *testing.T) {
	pcm := make([]byte, 60)
	for i := range pcm {
		pcm[i] = byte(i)
	}
	d, err := velora.OpenWAVE(bytes.NewReader(waveFile(2, 24, pcm)))
	if err != nil {
		t.Fatal(err)
	}
	s := d.(velora.SeekableDecoder)
	s.Read(make([]byte, 1))
	if err := s.SeekFrame(7); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(s)
	if err != nil || !bytes.Equal(got, pcm[42:]) {
		t.Fatalf("%x: %v", got, err)
	}
}
func TestVerifyFLAC(t *testing.T) {
	for _, depth := range []int{8, 16, 24, 32} {
		var p packet
		p.put(0, 8)
		p.put(-1, depth)
		data := stream(1, depth, 16, frame(0, 0, 16, p))
		verify := func() error { return velora.VerifyFLAC(bytes.NewReader(data)) }
		if !errors.Is(verify(), velora.ErrNoFLACDigest) {
			t.Fatal("missing digest")
		}
		sum := md5.Sum(bytes.Repeat([]byte{255}, 16*depth/8))
		copy(data[26:], sum[:])
		if err := verify(); err != nil {
			t.Fatal(depth, err)
		}
		data[26] ^= 1
		if !errors.Is(verify(), velora.ErrFLACDigestMismatch) {
			t.Fatal("wrong digest")
		}
		data[len(data)-1] ^= 1
		if !errors.Is(verify(), velora.ErrInvalidFLAC) {
			t.Fatal("CRC error should take precedence")
		}
	}
}
