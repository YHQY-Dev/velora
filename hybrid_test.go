package velora_test

import (
	"bytes"
	"github.com/YHQY-Dev/velora/v2"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestHybrid(t *testing.T) {
	tool := os.Getenv("WAVPACK")
	if tool == "" {
		t.Skip("set WAVPACK")
	}
	for _, ch := range []string{"1", "2", "6", "8"} {
		t.Run(ch, func(t *testing.T) {
			dir := t.TempDir()
			wav := filepath.Join(dir, "test.wav")
			wv := filepath.Join(dir, "test.wv")
			matrixFF(t, "-f", "lavfi", "-i", "aevalsrc=0.3*sin(1234*t+130*t*t)|0.25*sin(2043*t):s=48000:d=2.56", "-ac", ch, "-c:a", "pcm_s16le", wav)
			if out, e := exec.Command(tool, "-q", "-b3", "-c", wav, "-o", wv).CombinedOutput(); e != nil {
				t.Fatal(e, string(out))
			}
			want := matrixFF(t, "-i", wv, "-f", "s16le", "-")
			data, e := os.ReadFile(wv)
			if e != nil {
				t.Fatal(e)
			}
			d := matrixOpen(t, data)
			if d.Format().Channels != int(ch[0]-'0') {
				t.Fatal(d.Format())
			}
			got, e := io.ReadAll(d)
			if e != nil || !bytes.Equal(got, want) {
				t.Fatal(e, len(got), len(want))
			}
			if e := velora.SeekFrame(d, 99232); e != nil {
				t.Fatal(e)
			}
			got, e = io.ReadAll(d)
			if e != nil || !bytes.Equal(got, want[99232*d.Format().Channels*2:]) {
				t.Fatal("seek", e)
			}
			side, e := os.ReadFile(wv + "c")
			if e != nil {
				t.Fatal(e)
			}
			exact, e := velora.OpenWavPackCorrected(bytes.NewReader(data), bytes.NewReader(side))
			if e != nil {
				t.Fatal("correction", e)
			}
			original := matrixFF(t, "-i", wav, "-f", "s16le", "-")
			for _, frame := range []int64{0, 99232, 10} {
				if frame != 0 {
					if e := velora.SeekFrame(exact, frame); e != nil {
						t.Fatal(e)
					}
				}
				pcm, e := io.ReadAll(exact)
				if e != nil || !bytes.Equal(pcm, original[frame*int64(d.Format().Channels)*2:]) {
					t.Fatal("restored", frame, len(pcm), e)
				}
			}
			side[16] ^= 1
			if _, e := velora.OpenWavPackCorrected(bytes.NewReader(data), bytes.NewReader(side)); e == nil {
				t.Fatal("accepted mismatched sidecar")
			}
		})
	}
}
