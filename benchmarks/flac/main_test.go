// Package compare measures interleaved integer PCM from the same input.
package compare

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"testing"

	"github.com/YHQY-Dev/velora/v2"
	"github.com/mewkiz/flac"
	"github.com/tphakala/go-flac/pcm"
)

type stream struct{ io.Reader }

type decode func(io.Reader, io.Writer, []byte) error

func copyPCM(src io.Reader, dst io.Writer, buf []byte) error {
	for {
		n, err := src.Read(buf)
		if n > 0 {
			if _, e := dst.Write(buf[:n]); e != nil {
				return e
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrNoProgress
		}
	}
}

func vel(src io.Reader, dst io.Writer, buf []byte) error {
	d, err := velora.OpenFLAC(src)
	if err != nil {
		return err
	}
	return copyPCM(d, dst, buf)
}
func tph(src io.Reader, dst io.Writer, buf []byte) error {
	d, err := pcm.NewDecoder(src, pcm.SkipMD5Verification())
	if err != nil {
		return err
	}
	return copyPCM(d, dst, buf)
}
func mew(src io.Reader, dst io.Writer, buf []byte) error {
	d, err := flac.New(src)
	if err != nil {
		return err
	}
	width := int(d.Info.BitsPerSample) / 8
	for {
		f, err := d.ParseNext()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		n := 0
		for i := range f.Subframes[0].Samples {
			for _, ch := range f.Subframes {
				if n+width > len(buf) {
					if _, err := dst.Write(buf[:n]); err != nil {
						return err
					}
					n = 0
				}
				v := ch.Samples[i]
				for j := 0; j < width; j++ {
					buf[n] = byte(v)
					n++
					v >>= 8
				}
			}
		}
		if _, err := dst.Write(buf[:n]); err != nil {
			return err
		}
	}
}

func BenchmarkDecode(b *testing.B) {
	path := os.Getenv("FLAC_FILE")
	if path == "" {
		b.Skip("set FLAC_FILE to a 16- or 24-bit native FLAC file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		b.Fatal(err)
	}
	reference, err := velora.OpenFLAC(bytes.NewReader(data))
	if err != nil {
		b.Fatal(err)
	}
	if bits := reference.Format().BitsPerSample; bits != 16 && bits != 24 {
		b.Fatal("use 16- or 24-bit PCM")
	}
	buf := make([]byte, 65536)
	h := sha256.New()
	size, err := io.Copy(h, reference)
	if err != nil {
		b.Fatal(err)
	}
	want := h.Sum(nil)
	fmt.Printf("PCM bytes=%d sha256=%x\n", size, want)
	for _, tc := range []struct {
		name string
		run  decode
	}{{"Velora", vel}, {"tphakala", tph}, {"mewkiz", mew}} {
		b.Run(tc.name, func(b *testing.B) {
			h := sha256.New()
			if err := tc.run(stream{bytes.NewReader(data)}, h, buf); err != nil {
				b.Fatal(err)
			}
			if !bytes.Equal(h.Sum(nil), want) {
				b.Fatal("PCM mismatch")
			}
			b.SetBytes(size)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := tc.run(stream{bytes.NewReader(data)}, io.Discard, buf); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
