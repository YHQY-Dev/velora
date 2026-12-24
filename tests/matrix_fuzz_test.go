package tests

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
)

// Fuzz descriptors rather than files. Only the case number and mutation are
// persisted in crash reproducers, never third-party recordings.
func FuzzMatrix(f *testing.F) {
	if os.Getenv("VELORA_FUZZ_MATRIX") != "1" {
		f.Skip("set VELORA_FUZZ_MATRIX=1 and FFMPEG")
	}
	// Reserve stable slots even if optional tools are unavailable.
	sources := make([][]byte, len(matrix))
	for i, c := range matrix {
		if c.encoder == "" && os.Getenv("VELORA_VECTORS") == "" {
			continue
		}
		_, p := c.input(f)
		sources[i] = p
	}
	sources = append(sources, dsdFixtures()...)
	_, webm := (matrixCase{name: "WebM", encoder: "libopus", ext: "webm"}).input(f)
	sources = append(sources, webm)
	var tak, mpc, he []byte
	if os.Getenv("VELORA_TAK") != "" {
		tak, _ = takFixture(f, "s24le")
	}
	if os.Getenv("VELORA_MPC_TOOLS") != "" {
		mpc, _ = musepackFixture(f)
	}
	if dir := os.Getenv("VELORA_HE"); dir != "" {
		var e error
		he, e = os.ReadFile(filepath.Join(dir, "hev2-implicit-48k.aac"))
		if e != nil {
			f.Fatal(e)
		}
	}
	sources = append(sources, tak, mpc, he)
	for i, p := range sources {
		if len(p) == 0 {
			continue
		}
		for _, at := range []int{0, 8, len(p) / 2, len(p) - 1} {
			f.Add(uint8(i), uint32(at), byte(255), false)
			f.Add(uint8(i), uint32(at), byte(0), true)
		}
	}
	f.Fuzz(func(t *testing.T, index uint8, pos uint32, mask byte, cut bool) {
		p := sources[int(index)%len(sources)]
		if len(p) == 0 {
			return
		}
		at := int(uint64(pos) % uint64(len(p)))
		if cut {
			p = p[:at]
		} else {
			p = bytes.Clone(p)
			p[at] ^= mask
		}
		exerciseDamaged(t, p)
	})
}
func exerciseDamaged(t *testing.T, p []byte) {
	t.Helper()
	v.Probe(bytes.NewReader(p), int64(len(p)))
	d, e := v.Open(bytes.NewReader(p), v.WithIndexBudget(704))
	if e != nil {
		return
	}
	var buf [4093]byte
	for _, frame := range []int64{-1, 8179, 0} {
		if frame >= 0 && v.SeekFrame(d, frame) != nil {
			continue
		}
		for i := 0; i < 12; i++ {
			n, e := d.Read(buf[:])
			if n < 0 || n > len(buf) || n == 0 && e == nil {
				t.Fatalf("invalid Read: %d %v", n, e)
			}
			if e != nil {
				break
			}
		}
	}
}
func TestMatrixDamage(t *testing.T) {
	for _, c := range matrix {
		t.Run(c.name, func(t *testing.T) {
			_, p := c.input(t)
			for _, at := range []int{4, 25, len(p) / 2, len(p) - 1} {
				exerciseDamaged(t, p[:at])
				p[at] ^= 255
				exerciseDamaged(t, p)
				p[at] ^= 255
			}
		})
	}
}

// Truncation inside the final frame must not masquerade as clean EOF.
func TestDolbyTruncatedFrame(t *testing.T) {
	for _, c := range matrix {
		if c.name != "AC3" && c.name != "EAC3" {
			continue
		}
		_, p := c.input(t)
		d := matrixOpen(t, p[:len(p)-1])
		if _, err := io.Copy(io.Discard, d); err == nil {
			t.Fatal(c.name, "accepted partial frame")
		}
	}
}
