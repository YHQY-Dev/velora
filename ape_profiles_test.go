package velora_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
)

// Expand the independent residuals in tinyAPE to signed 24-bit samples and
// optionally duplicate them via the pseudo-stereo flag. These short frames
// exercise the format and initial predictor state, not adaptive convergence.
func apeProfile(level, depth, channels int) ([]byte, []byte) {
	base := tinyAPE()
	le := binary.LittleEndian
	p := append([]byte(nil), base[:84]...)
	le.PutUint16(p[52:], uint16(level))
	le.PutUint16(p[68:], uint16(depth))
	le.PutUint16(p[70:], uint16(channels))
	var pcm []byte
	for i, sample := range []int32{53, -71} {
		le.PutUint32(p[76+4*i:], uint32(len(p)))
		var x [4]byte
		le.PutUint32(x[:], uint32(sample))
		frame := bytes.Repeat(x[:depth/8], channels)
		pcm = append(pcm, frame...)
		sum := crc32.ChecksumIEEE(frame) >> 1
		if channels == 2 {
			sum |= 1 << 31
		}
		p = le.AppendUint32(p, sum)
		if channels == 2 {
			p = le.AppendUint32(p, 4)
		}
		p = append(p, base[88+12*i:96+12*i]...)
	}
	le.PutUint32(p[24:], uint32(len(p)-84))
	return p, pcm
}

func TestAPEProfiles(t *testing.T) {
	for level := 1000; level <= 5000; level += 1000 {
		for _, depth := range []int{16, 24} {
			for _, channels := range []int{1, 2} {
				t.Run(fmt.Sprintf("%d/%d/%d", level, depth, channels), func(t *testing.T) {
					p, want := apeProfile(level, depth, channels)
					d, err := v.Open(bytes.NewReader(p))
					if err != nil {
						t.Fatal(err)
					}
					if d.Info().Channels != channels || d.Info().BitsPerSample != depth {
						t.Fatal(d.Info())
					}
					for _, pos := range []int{0, 1, 0} {
						if err := v.SeekFrame(d, int64(pos)); err != nil {
							t.Fatal(err)
						}
						out, err := io.ReadAll(d)
						if err != nil || !bytes.Equal(out, want[pos*channels*depth/8:]) {
							t.Fatal(out, err)
						}
					}
					if ff := os.Getenv("FFMPEG"); ff != "" {
						path := filepath.Join(t.TempDir(), "profile.ape")
						if err := os.WriteFile(path, p, 0600); err != nil {
							t.Fatal(err)
						}
						out, err := exec.Command(ff, "-v", "error", "-i", path, "-f", fmt.Sprintf("s%dle", depth), "-").CombinedOutput()
						if err != nil || !bytes.Equal(out, want) {
							t.Fatalf("reference: %v %q", err, out)
						}
					}
				})
			}
		}
	}
}
