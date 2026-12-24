package packets

import (
	"encoding/binary"
	"testing"
)

func TestSpeexHeaderLimits(t *testing.T) {
	var header [80]byte
	copy(header[:], "Speex   ")
	put := func(at int, n uint32) { binary.LittleEndian.PutUint32(header[at:], n) }
	put(32, 80)
	put(36, 8000)
	put(48, 1)
	put(56, 160)
	put(64, 2)
	put(68, 1)
	for i := 0; i < len(header); i++ {
		if _, _, e := speexHeader(header[:i]); e == nil {
			t.Fatal(i)
		}
	}
	s, n, e := speexHeader(header[:])
	if e != nil || s.FramesPerPacket != 2 || n != 1 {
		t.Fatal(s, n, e)
	}
	for _, tc := range []struct {
		at    int
		value uint32
	}{{32, 81}, {36, 0}, {40, 3}, {48, 0}, {48, 3}, {56, 320}, {64, 0}, {68, 65}, {68, ^uint32(0)}} {
		old := binary.LittleEndian.Uint32(header[tc.at:])
		put(tc.at, tc.value)
		if _, _, e := speexHeader(header[:]); e == nil {
			t.Fatal(tc)
		}
		put(tc.at, old)
	}
}
func TestSpeexCommentLimits(t *testing.T) {
	p := []byte("\x01\x00\x00\x00v\x01\x00\x00\x00\x03\x00\x00\x00a=b")
	for i := 0; i < len(p); i++ {
		if validSpeexComment(p[:i]) {
			t.Fatal(i)
		}
	}
	if !validSpeexComment(p) {
		t.Fatal("complete comment")
	}
	for _, off := range []int{0, 5, 9} {
		bad := append([]byte(nil), p...)
		binary.LittleEndian.PutUint32(bad[off:], ^uint32(0))
		if validSpeexComment(bad) {
			t.Fatal(off)
		}
	}
}
