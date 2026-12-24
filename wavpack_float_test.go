package velora_test

import (
	"bytes"
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestWavPackFloat(t *testing.T) {
	tool := os.Getenv("WAVPACK")
	if tool == "" {
		t.Skip("set WAVPACK")
	}
	dir := t.TempDir()
	wav := filepath.Join(dir, "float.wav")
	wv := filepath.Join(dir, "float.wv")
	matrixFF(t, "-f", "lavfi", "-i", "aevalsrc=1.2*sin(1004*t)|0.25*sin(1520*t):s=48000:d=2.56", "-c:a", "pcm_f32le", wav)
	if out, e := exec.Command(tool, "-q", wav, "-o", wv).CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	data, e := os.ReadFile(wv)
	if e != nil {
		t.Fatal(e)
	}
	ref := matrixFF(t, "-i", wav, "-f", "f32le", "-")
	d, e := velora.OpenFloat32(bytes.NewReader(data))
	if e != nil {
		t.Fatal(e)
	}
	var p [377]float32
	for _, frame := range []int64{0, 91000, 16} {
		if frame != 0 {
			if e := velora.SeekFrame(d, frame); e != nil {
				t.Fatal(e)
			}
		}
		pos := frame * 8
		for {
			n, e := d.Read(p[:])
			for _, x := range p[:n] {
				if math.Float32bits(x) != binary.LittleEndian.Uint32(ref[pos:]) {
					t.Fatal(pos, x)
				}
				pos += 4
			}
			if e == io.EOF {
				break
			}
			if e != nil {
				t.Fatal(e)
			}
		}
		if int(pos) != len(ref) {
			t.Fatal(pos)
		}
	}
	got, e := io.ReadAll(matrixOpen(t, data))
	if e != nil || !bytes.Equal(got, matrixFF(t, "-i", wav, "-f", "s32le", "-")) {
		t.Fatal("integer output", e)
	}
	hybrid := filepath.Join(dir, "hybrid.wv")
	if out, e := exec.Command(tool, "-q", "-b4", "-c", wav, "-o", hybrid).CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	base, e := os.ReadFile(hybrid)
	if e != nil {
		t.Fatal(e)
	}
	side, e := os.ReadFile(hybrid + "c")
	if e != nil {
		t.Fatal(e)
	}
	exact, e := velora.OpenWavPackCorrectedFloat32(bytes.NewReader(base), bytes.NewReader(side))
	if e != nil {
		t.Fatal("corrected", e)
	}
	lossy, e := velora.OpenFloat32(bytes.NewReader(base))
	if e != nil {
		t.Fatal("base", e)
	}
	for _, tc := range []struct {
		d    velora.FloatDecoder
		want []byte
	}{{exact, ref}, {lossy, matrixFF(t, "-i", hybrid, "-f", "f32le", "-")}} {
		pos := 0
		for {
			n, e := tc.d.Read(p[:])
			for _, x := range p[:n] {
				if pos+4 > len(tc.want) {
					t.Fatal("extra float output", pos)
				}
				if math.Float32bits(x) != binary.LittleEndian.Uint32(tc.want[pos:]) {
					t.Fatal("float hybrid", tc.d == exact, pos, x, math.Float32frombits(binary.LittleEndian.Uint32(tc.want[pos:])))
				}
				pos += 4
			}
			if e == io.EOF {
				break
			}
			if e != nil {
				t.Fatal(e)
			}
		}
		if pos != len(tc.want) {
			t.Fatal(pos)
		}
	}
}
