package opus

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/YHQY-Dev/velora/v2/packets"
)

// The .bit record header contains big-endian packet size and final entropy
// range. Range agreement is necessary but does not certify PCM accuracy.
func TestOpusFinalRange(t *testing.T) {
	dir := os.Getenv("VELORA_OPUS_VECTORS")
	if dir == "" {
		t.Skip("set VELORA_OPUS_VECTORS to an authorized RFC vector directory")
	}
	for i := 1; i <= 12; i++ {
		name := fmt.Sprintf("testvector%02d.bit", i)
		t.Run(name, func(t *testing.T) {
			f, e := os.Open(filepath.Join(dir, name))
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			compare := os.Getenv("VELORA_OPUS_COMPARE")
			var pcm *os.File
			if compare != "" {
				pcm, e = os.Create(filepath.Join(t.TempDir(), "actual.s16"))
				if e != nil {
					t.Fatal(e)
				}
				defer pcm.Close()
			}
			d := New(&packets.Opus{Channels: 2})
			var h [8]byte
			var data [1500]byte
			for index := 0; ; index++ {
				_, e := io.ReadFull(f, h[:])
				if e == io.EOF && index > 0 {
					if pcm != nil {
						if err := pcm.Close(); err != nil {
							t.Fatal(err)
						}
						ref := filepath.Join(dir, strings.TrimSuffix(name, ".bit")+".dec")
						out, err := exec.Command(compare, "-s", ref, pcm.Name()).CombinedOutput()
						t.Log(string(out))
						if err != nil {
							t.Fatal(err)
						}
					}
					return
				}
				if e != nil {
					t.Fatal(index, e)
				}
				size := binary.BigEndian.Uint32(h[:])
				want := binary.BigEndian.Uint32(h[4:])
				if size == 0 || size > uint32(len(data)) {
					t.Fatal(index, size)
				}
				p := packets.OpusPacket{Data: data[:size]}
				if _, e = io.ReadFull(f, p.Data); e != nil {
					t.Fatal(index, e)
				}
				frames, e := p.Frames(d.frames[:0])
				if e != nil || len(frames) == 0 {
					t.Fatal(index, e)
				}
				cfg := int(data[0] >> 3)
				n := [4]int{480, 960, 1920, 2880}[cfg&3]
				if cfg >= 16 {
					n = 120 << (cfg & 3)
				} else if cfg >= 12 {
					n = 480 << (cfg & 1)
				}
				p.Samples, p.Granule = n*len(frames), -1
				if e := d.decodeFrames(p, int(data[0]), frames, nil); e != nil {
					t.Fatal(index, e)
				}
				if pcm != nil {
					if _, e := pcm.Write(d.pending); e != nil {
						t.Fatal(e)
					}
				}
				if d.finalRange != want {
					t.Fatalf("packet %d: final range %08x; want %08x", index, d.finalRange, want)
				}
			}
		})
	}
}
