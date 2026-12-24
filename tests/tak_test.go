package tests

import (
	"bytes"
	"github.com/YHQY-Dev/velora/v2"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func takFixture(t testing.TB, depth string) ([]byte, string) {
	t.Helper()
	tool := os.Getenv("VELORA_TAK")
	if tool == "" {
		t.Skip("set VELORA_TAK to tak-rs CLI")
	}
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
	return p, wav
}

func TestTAK(t *testing.T) {
	for _, depth := range []string{"s16le", "s24le", "u8"} {
		t.Run(depth, func(t *testing.T) {
			p, wav := takFixture(t, depth)
			checkProfile(t, p, velora.CodecTAK)
			d := matrixOpen(t, p)
			want := matrixFF(t, "-i", wav, "-f", depth, "-")
			got, e := io.ReadAll(d)
			if e != nil || !bytes.Equal(want, got) {
				t.Fatal(e, len(got), len(want))
			}
			randomSeeks(t, p, got)
			if e := velora.SeekFrame(d, 7555); e != nil {
				t.Fatal(e)
			}
			tail, e := io.ReadAll(d)
			if e != nil || !bytes.Equal(tail, got[7555*d.Format().BitsPerSample/4:]) {
				t.Fatal(e, len(tail))
			}
			// Force repeated thinning, then restore from a source with a prefix.
			for _, budget := range []int{1, 48, 4096} {
				src := bytes.NewReader(append([]byte("prefix"), p...))
				src.Seek(6, io.SeekStart)
				stream, err := velora.Open(src, velora.WithSeekPolicy(velora.SeekFast), velora.WithIndexBudget(budget))
				if err != nil {
					t.Fatal(err)
				}
				width := d.Format().BitsPerSample / 4
				for _, frame := range []int{len(got)/width - 1, 0, 42017, 12002, len(got) / width, 30000} {
					if err := velora.SeekFrame(stream, int64(frame)); err != nil {
						t.Fatal(budget, frame, err)
					}
					out, err := io.ReadAll(stream)
					if err != nil || !bytes.Equal(out, got[frame*width:]) {
						t.Fatal(budget, frame, err)
					}
				}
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
