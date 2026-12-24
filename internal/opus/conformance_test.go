package opus

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/YHQY-Dev/velora/packets"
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
			var d Decoder
			var h [8]byte
			var data [1500]byte
			for index := 0; ; index++ {
				_, e := io.ReadFull(f, h[:])
				if e == io.EOF && index > 0 {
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
				cfg, ch := int(data[0]>>3), 1+int(data[0]>>2&1)
				n := [4]int{480, 960, 1920, 2880}[cfg&3]
				if cfg >= 16 {
					n = 120 << (cfg & 3)
				} else if cfg >= 12 {
					n = 480 << (cfg & 1)
				}
				for _, frame := range frames {
					var out [2][2880]float64
					if e := d.frame(frame, cfg, ch, n, &out); e != nil {
						t.Fatal(index, e)
					}
				}
				if d.finalRange != want {
					t.Fatalf("packet %d: final range %08x; want %08x", index, d.finalRange, want)
				}
			}
		})
	}
}
