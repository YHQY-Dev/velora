package ogg

import "testing"

func FuzzChecksum(f *testing.F) {
	f.Add([]byte("OggS0123456789"), uint32(1))
	f.Add([]byte{}, uint32(0))
	f.Fuzz(func(t *testing.T, p []byte, initial uint32) {
		want := initial
		for _, v := range p {
			want = want<<8 ^ table[byte(want>>24)^v]
		}
		if got := checksum(initial, p); got != want {
			t.Fatalf("%x != %x", got, want)
		}
	})
}
