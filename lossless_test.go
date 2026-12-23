package velora_test

import (
	"bytes"
	v "github.com/YHQY-Dev/velora"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestLosslessFiles(t *testing.T) {
	ff := os.Getenv("FFMPEG")
	if ff == "" {
		t.Skip("set FFMPEG")
	}
	for _, tc := range []struct {
		ext, encoder string
		codec        v.Codec
	}{{"m4a", "alac", v.CodecALAC}, {"wv", "wavpack", v.CodecWavPack}} {
		for _, fmt := range []string{"s16p", "s32p"} {
			for _, src := range []string{"sine=frequency=400", "aevalsrc=0.2*sin(t*t*654)|0.25*cos(532*t)", "anullsrc", "anoisesrc=seed=73"} {
				t.Run(tc.encoder+fmt+src, func(t *testing.T) {
					path := filepath.Join(t.TempDir(), "test."+tc.ext)
					if log, e := exec.Command(ff, "-v", "error", "-f", "lavfi", "-i", src, "-t", "0.97", "-c:a", tc.encoder, "-sample_fmt", fmt, path).CombinedOutput(); e != nil {
						t.Fatal(e, string(log))
					}
					raw, e := os.ReadFile(path)
					if e != nil {
						t.Fatal(e)
					}
					d, e := v.Open(bytes.NewReader(raw))
					if e != nil {
						t.Fatal(e)
					}
					f := d.Format()
					if d.Info().Codec != tc.codec || d.Info().BitsPerSample != f.BitsPerSample {
						t.Fatal(d.Info())
					}
					format := map[int]string{16: "s16le", 24: "s24le", 32: "s32le"}[f.BitsPerSample]
					want, e := exec.Command(ff, "-v", "error", "-i", path, "-f", format, "-").Output()
					if e != nil {
						t.Fatal(e)
					}
					width := f.Channels * f.BitsPerSample / 8
					frames := len(want) / width
					for _, pos := range []int{-1, frames, frames - 1, 4096, 4095, 0} {
						if pos >= 0 {
							if e := v.SeekFrame(d, int64(pos)); e != nil {
								t.Fatal(e)
							}
						} else {
							pos = 0
						}
						out, e := io.ReadAll(d)
						if e != nil || !bytes.Equal(out, want[pos*width:]) {
							t.Fatalf("at %d: %v, got %d bytes, expected %d", pos, e, len(out), len(want)-pos*width)
						}
					}
				})
			}
		}
	}
}
