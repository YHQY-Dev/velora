package tests

import (
	"bytes"
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func musepackFixture(t testing.TB) ([]byte, string) {
	t.Helper()
	dir := os.Getenv("VELORA_MPC_TOOLS")
	if dir == "" {
		t.Skip("set VELORA_MPC_TOOLS to the Musepack tools directory")
	}
	temp := t.TempDir()
	wav := filepath.Join(temp, "source.wav")
	mpc := filepath.Join(temp, "stream.mpc")
	ref := filepath.Join(temp, "ref.wav")
	matrixFF(t, "-f", "lavfi", "-i", "anoisesrc=amplitude=0.05:seed=27:d=2.7:s=44100", "-ac", "2", "-c:a", "pcm_s16le", wav)
	for _, args := range [][]string{{"mpcenc", "--silent", wav, mpc}, {"mpcdec", mpc, ref}} {
		if b, e := exec.Command(filepath.Join(dir, args[0]), args[1:]...).CombinedOutput(); e != nil {
			t.Fatal(e, string(b))
		}
	}
	p, e := os.ReadFile(mpc)
	if e != nil {
		t.Fatal(e)
	}
	return p, ref
}

func TestMusepackSV8(t *testing.T) {
	p, ref := musepackFixture(t)
	checkProfile(t, p, velora.CodecMusepack)
	d := matrixOpen(t, p)
	got, e := io.ReadAll(d)
	if e != nil {
		t.Fatal(e, len(got))
	}
	want := matrixFF(t, "-i", ref, "-f", "s16le", "-")
	if len(want) != len(got) {
		t.Fatal(len(want), len(got))
	}
	for i := 0; i < len(got); i += 2 {
		delta := int(int16(binary.LittleEndian.Uint16(got[i:]))) - int(int16(binary.LittleEndian.Uint16(want[i:])))
		if delta < -1 || delta > 1 {
			t.Fatal(i, delta)
		}
	}
	randomSeeks(t, p, got)
	if e := velora.SeekFrame(d, 21111); e != nil {
		t.Fatal(e)
	}
	tail, e := io.ReadAll(d)
	if e != nil || !bytes.Equal(tail, got[21111*4:]) {
		t.Fatal(e, len(tail))
	}
	p[8] ^= 1
	if _, e := velora.OpenMusepack(bytes.NewReader(p)); e == nil {
		t.Fatal("accepted SH corruption")
	}
}
