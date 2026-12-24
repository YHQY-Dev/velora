package velora_test

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/YHQY-Dev/velora/v2"
)

func checkWV16(t *testing.T, source, encoded string) {
	t.Helper()
	raw, e := os.ReadFile(source)
	if e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile(encoded)
	if e != nil {
		t.Fatal(e)
	}
	ref, e := velora.OpenWAVE(bytes.NewReader(raw))
	if e != nil {
		t.Fatal(source, e)
	}
	want, e := io.ReadAll(ref)
	if e != nil {
		t.Fatal(e)
	}
	d, e := velora.OpenWavPack(bytes.NewReader(data))
	if e != nil {
		t.Fatal(encoded, e)
	}
	if d.Format() != ref.Format() || d.Format().BitsPerSample != 16 {
		t.Fatal(encoded, d.Format(), ref.Format())
	}
	width := d.Format().Channels * 2
	for _, frame := range []int{0, len(want) / width * 3 / 4, 1} {
		if frame != 0 {
			if e := velora.SeekFrame(d, int64(frame)); e != nil {
				t.Fatal(encoded, e)
			}
		}
		got, e := io.ReadAll(d)
		if e != nil || !bytes.Equal(got, want[frame*width:]) {
			t.Fatal(encoded, frame, len(got), e)
		}
	}
	// Check both payload truncation and PCM CRC failures, not just bad magic.
	for _, bad := range [][]byte{data[:31], data[:len(data)/2], data} {
		if len(bad) == len(data) {
			bad[28] ^= 1
		}
		d, e := velora.OpenWavPack(bytes.NewReader(bad))
		if e == nil {
			_, e = io.Copy(io.Discard, d)
		}
		if e == nil {
			t.Fatal(encoded, "accepted damaged stream", len(bad))
		}
	}
}
func TestWavPackPresets(t *testing.T) {
	tool := os.Getenv("WAVPACK")
	if tool == "" {
		t.Skip("set WAVPACK")
	}
	for _, channels := range []string{"1", "2"} {
		dir := t.TempDir()
		src := filepath.Join(dir, "in.wav")
		matrixFF(t, "-f", "lavfi", "-i", "anoisesrc=seed=1771:s=44100:d=2.56", "-af", "pan=stereo|c0=c0|c1=0.35*c0", "-ac", channels, "-c:a", "pcm_s16le", src)
		for _, mode := range []string{"", "-f", "-h", "-hh", "-hx3"} {
			t.Run(channels+mode, func(t *testing.T) {
				dst := filepath.Join(dir, "test"+mode+".wv")
				args := []string{"-q"}
				if mode != "" {
					args = append(args, mode)
				}
				args = append(args, src, "-o", dst)
				if p, e := exec.Command(tool, args...).CombinedOutput(); e != nil {
					t.Fatal(string(p), e)
				}
				checkWV16(t, src, dst)
			})
		}
	}
}

// TestWavPackPairs compares a flat directory of WAV originals with matching
// WavPack files. Only use this on a local, authorized 16-bit test collection.
func TestWavPackPairs(t *testing.T) {
	src, dst := os.Getenv("VELORA_PAIR_WAV"), os.Getenv("VELORA_PAIR_WV")
	if src == "" || dst == "" {
		t.Skip("set VELORA_PAIR_WAV and VELORA_PAIR_WV")
	}
	files, e := os.ReadDir(src)
	if e != nil {
		t.Fatal(e)
	}
	count := 0
	for _, f := range files {
		if !f.Type().IsRegular() || !strings.EqualFold(filepath.Ext(f.Name()), ".wav") {
			continue
		}
		checkWV16(t, filepath.Join(src, f.Name()), filepath.Join(dst, strings.TrimSuffix(f.Name(), filepath.Ext(f.Name()))+".wv"))
		count++
	}
	if count == 0 {
		t.Fatal("no WAV inputs")
	}
	t.Logf("%d matched pairs", count)
}
