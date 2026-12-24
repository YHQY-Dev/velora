package velora_test

import (
	"bytes"
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2"
	"github.com/YHQY-Dev/velora/v2/metadata"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestExtendedFormats(t *testing.T) {
	for _, tc := range []struct {
		name, codec, ext string
		channels         int
	}{{"ALAC6", "alac", "m4a", 6}, {"Opus6", "libopus", "opus", 6}, {"RF64", "pcm_f32le", "wav", 2}, {"Float64", "pcm_f64le", "wav", 2}, {"APEv2", "wavpack", "wv", 2}, {"OggFLAC", "flac", "ogg", 2}} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "signal."+tc.ext)
			src := "aevalsrc=0.2*sin(1200*t)|0.3*sin(2321*t)"
			if tc.channels == 6 {
				src += "|0.1*sin(1423*t)|0.1*sin(101*t)|0.2*sin(2515*t)|0.2*sin(940*t):c=5.1"
			}
			args := []string{"-f", "lavfi", "-i", src + ":s=48000:d=1.33", "-metadata", "title=标题", "-c:a", tc.codec}
			switch tc.name {
			case "RF64":
				args = append(args, "-rf64", "always")
			case "ALAC6", "APEv2":
				args = append(args, "-sample_fmt", "s16p")
			case "Opus6":
				args = append(args, "-b:a", "384k")
			case "OggFLAC":
				args = append(args, "-sample_fmt", "s16")
			}
			matrixFF(t, append(args, path)...)
			data, e := os.ReadFile(path)
			if e != nil {
				t.Fatal(e)
			}
			if tc.channels == 2 {
				tags, e := metadata.Read(bytes.NewReader(data))
				if e != nil || tags.Title != "标题" {
					t.Fatal(tags, e)
				}
			}
			d := matrixOpen(t, data)
			if d.Format().Channels != tc.channels {
				t.Fatal(d.Format())
			}
			got, e := io.ReadAll(d)
			if e != nil {
				t.Fatal(e)
			}
			w := d.Format().BitsPerSample / 8
			fmt := map[int]string{2: "s16le", 4: "s32le"}[w]
			want := matrixFF(t, "-i", path, "-f", fmt, "-")
			if len(got) != len(want) || len(got) == 0 {
				t.Fatal(len(got), len(want))
			}
			if tc.name == "Opus6" {
				var signal, err float64
				for i := 0; i < len(got); i += 2 {
					a, b := float64(int16(binary.LittleEndian.Uint16(got[i:]))), float64(int16(binary.LittleEndian.Uint16(want[i:])))
					signal += b * b
					err += (a - b) * (a - b)
				}
				if snr := 10 * math.Log10(signal/err); !(snr >= 60) {
					t.Fatal(snr)
				}
			} else if !bytes.Equal(got, want) {
				t.Fatal("different PCM")
			}
			for _, n := range []int{11000, 1200, 61000} {
				if e := velora.SeekFrame(d, int64(n)); e != nil {
					t.Fatal(e)
				}
				b := make([]byte, 313)
				off := n * w * tc.channels
				if _, e := io.ReadFull(d, b); e != nil || !bytes.Equal(b, got[off:off+len(b)]) {
					t.Fatal(n, e)
				}
			}
		})
	}
}
