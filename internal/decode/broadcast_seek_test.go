package decode

import (
	"encoding/binary"
	"io"
	"math"
	"testing"
)

// A reservoir may emit several blocks in one call. Use distinct samples so
// a skipped block exposed by a backward buffered seek cannot pass as silence.
func TestBroadcastSkipSuperframe(t *testing.T) {
	for _, native := range []bool{false, true} {
		b := &broadcastStream{s: StreamInfo{Codec: CodecWMA, Channels: 1, SampleRate: 8000}, native: native}
		b.output = b.emit
		calls := 0
		b.next = func(emit func([][]float32) error) error {
			if calls != 0 {
				return io.EOF
			}
			calls++
			for i := 0; i < 4; i++ {
				if err := emit([][]float32{{float32(2*i+1) / 16, float32(2*i+2) / 16}}); err != nil {
					return err
				}
			}
			return nil
		}
		b.restart = func(p broadcastPoint) error { calls = 0; return nil }
		for _, frame := range []int64{5, 4, 2, 7, 0, 8} {
			if err := b.seek(frame); err != nil {
				t.Fatal(frame, err)
			}
			width := b.Format().BitsPerSample / 8
			if frame == 5 && len(b.buf) != 4*width {
				t.Fatal("retained discarded prefix", len(b.buf))
			}
			p := make([]byte, int(8-frame)*width)
			if _, err := io.ReadFull(b, p); err != nil {
				t.Fatal(frame, err)
			}
			for i := int(frame); i < 8; i++ {
				var x float32
				if native {
					x = math.Float32frombits(binary.LittleEndian.Uint32(p))
				} else {
					x = float32(binary.LittleEndian.Uint16(p)) / 32768
				}
				if x != float32(i+1)/16 {
					t.Fatal(native, frame, i, x)
				}
				p = p[width:]
			}
		}
	}
}
