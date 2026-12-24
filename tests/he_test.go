package tests

import (
	"bytes"
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Rewrap implicit SBR without changing the coded access units. The movie
// uses a different packet table and seek path from the ADTS original.
func TestHERemux(t *testing.T) {
	dir := os.Getenv("VELORA_HE")
	if dir == "" {
		t.Skip("set VELORA_HE")
	}
	for _, name := range []string{"he-implicit-44k.aac", "hev2-implicit-48k.aac", "he-lim0-44k.aac", "he-lim1-44k.aac", "he-lim3-44k.aac"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(dir, name)
			out := filepath.Join(t.TempDir(), "remux.m4a")
			matrixFF(t, "-i", path, "-c:a", "copy", "-bsf:a", "aac_adtstoasc", out)
			read := func(file string) []byte {
				p, e := os.ReadFile(file)
				if e != nil {
					t.Fatal(e)
				}
				pcm, e := io.ReadAll(matrixOpen(t, p))
				if e != nil {
					t.Fatal(e)
				}
				return pcm
			}
			original, remux := read(path), read(out)
			if !bytes.Equal(original, remux) {
				t.Fatal(len(original), len(remux))
			}
		})
	}
}

func TestHE(t *testing.T) {
	dir := os.Getenv("VELORA_HE")
	if dir == "" {
		t.Skip("set VELORA_HE")
	}
	for _, name := range []string{"he-ds-22k.m4a", "he-stereo-48k.m4a", "he-mono-44k.m4a", "hev2-44k.m4a", "hev2-speech-44k.m4a", "hev2-implicit-48k.aac", "he-implicit-44k.aac", "he-lim0-44k.aac", "he-lim1-44k.aac", "he-lim3-44k.aac"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(dir, name)
			data, e := os.ReadFile(path)
			if e != nil {
				t.Fatal(e)
			}
			checkProfile(t, data, velora.CodecAAC)
			d := matrixOpen(t, data)
			got, e := io.ReadAll(d)
			if e != nil {
				t.Fatal(d.Format(), e, len(got))
			}
			randomSeeks(t, data, got)
			want, e := os.ReadFile(strings.TrimSuffix(path, filepath.Ext(path)) + ".ffmpeg.s16")
			if e != nil {
				t.Fatal(e)
			}
			if strings.HasSuffix(name, "m4a") {
				trim := 2112
				if name == "he-ds-22k.m4a" {
					trim = 1056
				}
				want = want[trim*4:]
			}
			if len(got) != len(want) {
				t.Fatal(d.Format(), len(got), len(want))
			}
			var sig, noise float64
			for i := 0; i < len(got); i += 2 {
				a, b := float64(int16(binary.LittleEndian.Uint16(got[i:]))), float64(int16(binary.LittleEndian.Uint16(want[i:])))
				sig += b * b
				noise += (a - b) * (a - b)
			}
			snr := 10 * math.Log10(sig/noise)
			t.Log(d.Format(), snr)
			if !(snr > 40) {
				t.Fail()
			}
			// Probe exact access unit boundaries and neighboring samples as
			// well as backward seeks after exhausting the stream.
			for _, frame := range []int{len(got) / 5, 3210, 2047, 2048, 2049, 0, len(got)/4 - 1, len(got) / 5} {
				if e = velora.SeekFrame(d, int64(frame)); e != nil {
					t.Fatal(e)
				}
				p, e := io.ReadAll(d)
				if e != nil || !bytes.Equal(p, got[frame*4:]) {
					t.Fatal(frame, e)
				}
			}
		})
	}
}
