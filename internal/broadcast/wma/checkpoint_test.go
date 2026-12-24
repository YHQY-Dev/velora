package wma

import (
	"reflect"
	"testing"
)

func TestCheckpointReusable(t *testing.T) {
	d := Decoder{frameBits: 9, flags: usesReservoir | variableBlock, selector: 1,
		prior: 1, following: 1, priming: 2, noiseAt: 719,
		carry: carryBits{data: []byte{0x81, 0xa0}, size: 11}, channels: make([]channelState, 2)}
	for i := range d.channels {
		c := &d.channels[i]
		c.overlap = make([]float32, 1024)
		c.overlap[511] = float32(i + 1)
		c.scaleSize = 256 << i
		c.exponents = make([]float64, 512)
		c.maximum = float64(i + 2)
		c.exponents[c.scaleSize-1] = c.maximum
	}
	want, p := d.Snapshot(), d.Snapshot()
	for i := 0; i < 3; i++ {
		d.carry.data[1], d.carry.size = 0, 16
		d.noiseAt, d.priming, d.flushed = 0, 0, true
		d.prior, d.current, d.following, d.resetWindow = 0, 1, 0, true
		for j := range d.channels {
			c := &d.channels[j]
			c.overlap[511], c.overlap[512] = -1, -2
			c.exponents[c.scaleSize-1] = -3
			c.maximum, c.scaleSize = 0, 0
		}
		d.Restore(p)
		if d.flushed || d.channels[0].overlap[512] != 0 || !reflect.DeepEqual(d.Snapshot(), want) {
			t.Fatal("checkpoint changed during replay", i)
		}
	}
}
