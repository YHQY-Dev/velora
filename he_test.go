package velora_test

import (
	"bytes"
	"encoding/binary"
	"github.com/YHQY-Dev/velora"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
			d := matrixOpen(t, data)
			got, e := io.ReadAll(d)
			if e != nil {
				t.Fatal(d.Format(), e, len(got))
			}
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
			for _, frame := range []int{len(got) / 5, 3210, len(got) / 5} {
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
