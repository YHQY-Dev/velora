package velora_test

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/YHQY-Dev/velora/v2"
)

func BenchmarkHESeek(b *testing.B) {
	dir := os.Getenv("VELORA_HE")
	if dir == "" {
		b.Skip("set VELORA_HE")
	}
	for _, name := range []string{"he-stereo-48k.m4a", "hev2-44k.m4a"} {
		data, e := os.ReadFile(filepath.Join(dir, name))
		if e != nil {
			b.Fatal(e)
		}
		d := matrixOpen(b, data)
		n, e := io.Copy(io.Discard, d)
		if e != nil {
			b.Fatal(e)
		}
		frame := n / 4 * 9 / 10
		for _, mode := range []string{"Cold", "Warm"} {
			b.Run(name+"/"+mode, func(b *testing.B) {
				b.ReportAllocs()
				var buf [4]byte
				for i := 0; i < b.N; i++ {
					src := d
					if mode == "Cold" {
						src = matrixOpen(b, data)
					}
					if e := velora.SeekFrame(src, frame); e != nil {
						b.Fatal(e)
					}
					if _, e := io.ReadFull(src, buf[:]); e != nil {
						b.Fatal(e)
					}
				}
			})
		}
	}
}
