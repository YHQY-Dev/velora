package velora_test

import (
	"bytes"
	"github.com/YHQY-Dev/velora"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestTAK(t *testing.T) {
	tool := os.Getenv("VELORA_TAK")
	if tool == "" {
		t.Skip("set VELORA_TAK to tak-rs CLI")
	}
	for _, depth := range []string{"s16le", "s24le", "u8"} {
		t.Run(depth, func(t *testing.T) {
			dir := t.TempDir()
			wav := filepath.Join(dir, "source.wav")
			file := filepath.Join(dir, "stream.tak")
			matrixFF(t, "-f", "lavfi", "-i", "anoisesrc=amplitude=0.05:seed=27:d=1.3:r=44100", "-ac", "2", "-c:a", "pcm_"+depth, wav)
			if b, e := exec.Command(tool, "encode", "--high", wav, "-o", file).CombinedOutput(); e != nil {
				t.Fatal(e, string(b))
			}
			p, e := os.ReadFile(file)
			if e != nil {
				t.Fatal(e)
			}
			d := matrixOpen(t, p)
			want := matrixFF(t, "-i", wav, "-f", depth, "-")
			got, e := io.ReadAll(d)
			if e != nil || !bytes.Equal(want, got) {
				t.Fatal(e, len(got), len(want))
			}
			if e := velora.SeekFrame(d, 7555); e != nil {
				t.Fatal(e)
			}
			tail, e := io.ReadAll(d)
			if e != nil || !bytes.Equal(tail, got[7555*d.Format().BitsPerSample/4:]) {
				t.Fatal(e, len(tail))
			}
			p[len(p)-1] ^= 1
			bad, e := velora.OpenTAK(bytes.NewReader(p))
			if e == nil {
				_, e = io.Copy(io.Discard, bad)
			}
			if e == nil {
				t.Fatal("accepted bad CRC")
			}
		})
	}
}
