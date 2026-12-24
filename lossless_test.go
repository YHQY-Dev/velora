package velora_test

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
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
		var profiles []losslessProfile
		for _, fmt := range []string{"s16p", "s32p"} {
			for _, src := range []string{"sine=frequency=400", "aevalsrc=0.2*sin(t*t*654)|0.25*cos(532*t)", "anullsrc", "anoisesrc=seed=73"} {
				profiles = append(profiles, losslessProfile{fmt + src, fmt, src, nil})
			}
		}
		if tc.codec == v.CodecALAC {
			profiles = append(profiles,
				losslessProfile{"verbatim", "s16p", stereo96, []string{"-compression_level", "0"}},
				losslessProfile{"order12", "s32p", stereo96, []string{"-min_prediction_order", "12", "-max_prediction_order", "12"}},
			)
		} else {
			profiles = append(profiles,
				losslessProfile{"unsigned8", "u8p", "sine=frequency=832:sample_rate=22050", nil},
				losslessProfile{"falseStereo", "s16p", "aevalsrc=sin(111*t)|sin(111*t)", []string{"-optimize_mono", "1"}},
				losslessProfile{"independent", "s32p", stereo96, []string{"-joint_stereo", "0"}},
				losslessProfile{"joint", "s16p", stereo96, []string{"-joint_stereo", "1"}},
			)
		}
		for _, p := range profiles {
			t.Run(tc.encoder+"/"+p.name, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "test."+tc.ext)
				args := []string{"-v", "error", "-f", "lavfi", "-i", p.source, "-t", "0.97", "-c:a", tc.encoder, "-sample_fmt", p.format}
				args = append(args, p.options...)
				if log, e := exec.Command(ff, append(args, path)...).CombinedOutput(); e != nil {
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
				if tc.codec == v.CodecWavPack {
					flags := binary.LittleEndian.Uint32(raw[24:])
					if p.format == "u8p" && f.BitsPerSample != 8 ||
						p.name == "falseStereo" && flags&(1<<30) == 0 ||
						p.name == "joint" && flags&16 == 0 ||
						p.name == "independent" && flags&16 != 0 {
						t.Fatalf("encoder did not produce %s: flags=%08x, format=%v", p.name, flags, f)
					}
				}
				format := map[int]string{8: "u8", 16: "s16le", 24: "s24le", 32: "s32le"}[f.BitsPerSample]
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

type losslessProfile struct {
	name, format, source string
	options              []string
}

const stereo96 = "aevalsrc=0.4*sin(712*t+t*t*180)|0.3*cos(901*t):s=96000"
