package alac

import (
	"bytes"
	"github.com/YHQY-Dev/velora/v2/packets"
	"testing"
)

// A mono element, no shift or predictors, two verbatim samples and END.
var raw = []byte{0, 0, 2, 0x24, 0x69, 0x00, 0x01, 0xc0}

func TestVerbatim(t *testing.T) {
	c := packets.LosslessConfig{Block: 2, Depth: 16}
	var out [4]byte
	var work [2]int64
	for i := 0; i < len(raw); i++ {
		if Decode(raw[:i], out[:], &c, 1, 2, work[:]) == nil {
			t.Fatalf("accepted %d bytes", i)
		}
	}
	if err := Decode(raw, out[:], &c, 1, 2, work[:]); err != nil || !bytes.Equal(out[:], []byte{0x34, 0x12, 0, 0x80}) {
		t.Fatal(err, out)
	}
}
func FuzzElement(f *testing.F) {
	f.Add(raw, false, byte(2))
	f.Add([]byte{32, 0, 0, 0, 0, 15, 8, 1}, true, byte(32))
	f.Fuzz(func(t *testing.T, p []byte, stereo bool, size byte) {
		ch := 1
		if stereo {
			ch = 2
		}
		n := int(size) + 1
		c := packets.LosslessConfig{Block: n, Depth: 16, Limit: 14, Initial: 10, Factor: 40}
		var work [512]int64
		var dst [1024]byte
		_ = Decode(p, dst[:], &c, ch, n, work[:])
	})
}
