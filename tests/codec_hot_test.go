package tests

import (
	"bytes"
	"encoding/binary"
	"io"
	"math/rand"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
)

func BenchmarkVoiceDSD(b *testing.B) {
	ima := make([]byte, 48+32*1024)
	copy(ima, "RIFF\x00\x00\x00\x00WAVEfmt \x14\x00\x00\x00\x11\x00\x02\x00\x40\x1f\x00\x00\x00\x00\x00\x00\x00\x04\x04\x00\x02\x00\xf9\x03data")
	binary.LittleEndian.PutUint32(ima[4:], uint32(len(ima)-8))
	binary.LittleEndian.PutUint32(ima[44:], uint32(len(ima)-48))
	rng := rand.New(rand.NewSource(431))
	for i := 48; i < len(ima); i += 1024 {
		rng.Read(ima[i+8 : i+1024])
	}
	for _, tc := range []struct {
		name string
		raw  []byte
	}{{"IMA", ima}, {"DSF", dsdFixtures()[0]}} {
		b.Run(tc.name, func(b *testing.B) {
			d, e := v.Open(bytes.NewReader(tc.raw))
			if e != nil {
				b.Fatal(e)
			}
			buf := make([]byte, 16384)
			n, e := io.CopyBuffer(io.Discard, d, buf)
			if e != nil {
				b.Fatal(e)
			}
			b.SetBytes(n)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if e = v.SeekFrame(d, 0); e != nil {
					b.Fatal(e)
				}
				if got, e := io.CopyBuffer(io.Discard, d, buf); e != nil || got != n {
					b.Fatal(got, e)
				}
			}
		})
	}
}
