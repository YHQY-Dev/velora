package vorbis

import "testing"

func FuzzCursor(f *testing.F) {
	f.Add([]byte{1, 2, 3, 4, 5, 6, 7, 8}, byte(5), byte(32))
	f.Fuzz(func(t *testing.T, p []byte, offset, width byte) {
		start, n := int(offset%8), int(width%33)
		if start+n > 8*len(p) {
			return
		}
		b := cursor{data: p}
		b.read(start)
		want := 0
		for i := 0; i < n; i++ {
			j := i + start
			want |= int((p[j/8]>>(j%8))&1) << i
		}
		if got := b.read(n); b.bad || got != want {
			t.Fatal(start, n, got, want)
		}
	})
}
