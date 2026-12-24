package tests

import (
	"bytes"
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestAACSurround(t *testing.T) {
	for _, layout := range []string{"3.0", "4.0", "5.0", "5.1", "7.1"} {
		for _, ext := range []string{"aac", "m4a"} {
			for _, pce := range []string{"0", "1"} {
				if layout == "7.1" && ext == "aac" && pce == "0" {
					continue
				}
				t.Run(layout+ext+"/pce"+pce, func(t *testing.T) {
					path := filepath.Join(t.TempDir(), "check."+ext)
					extra := map[string]string{"4.0": "|BC=0.5*c0", "5.0": "|BL=0.5*c0|BR=0.7*c0", "5.1": "|BL=0.5*c0|BR=0.7*c0|LFE=0.1*c0", "7.1": "|BL=0.5*c0|BR=0.7*c0|LFE=0.1*c0|SL=0.3*c0|SR=0.8*c0"}
					matrixFF(t, "-f", "lavfi", "-i", "anoisesrc=amplitude=0.07:seed=71:d=1.5:s=48000", "-af", "pan="+layout+"|FL=c0|FR=0.4*c0|FC=0.2*c0"+extra[layout], "-c:a", "aac", "-aac_pce", pce, path)
					data, e := os.ReadFile(path)
					if e != nil {
						t.Fatal(e)
					}
					checkProfile(t, data, velora.CodecAAC)
					d := matrixOpen(t, data)
					pcm, e := io.ReadAll(d)
					if e != nil {
						t.Fatal(e)
					}
					randomSeeks(t, data, pcm)
					ref := matrixFF(t, "-i", path, "-f", "s16le", "-")
					if len(pcm) > len(ref) || len(pcm) < 48000*2*d.Format().Channels {
						t.Fatal(len(pcm), len(ref))
					}
					var power, noise float64
					for i := 0; i < len(pcm); i += 2 {
						x := float64(int16(binary.LittleEndian.Uint16(ref[i:])))
						delta := x - float64(int16(binary.LittleEndian.Uint16(pcm[i:])))
						power += x * x
						noise += delta * delta
					}
					if snr := 10 * math.Log10(power/noise); !(snr > 55) {
						t.Fatal(snr)
					}
					if e := velora.SeekFrame(d, 32123); e != nil {
						t.Fatal(e)
					}
					tail, e := io.ReadAll(d)
					if e != nil || !bytes.Equal(tail, pcm[32123*d.Format().Channels*2:]) {
						t.Fatal("seek", e)
					}
				})
			}
		}
	}
}
