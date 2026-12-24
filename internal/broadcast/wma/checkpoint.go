package wma

// A Checkpoint belongs to one decoder configuration. Capture only at a
// successful superframe boundary, after roll cleared the second overlap half.
// Transform plans, scratch arrays and borrowed PCM planes stay in the decoder.
type Checkpoint struct {
	noise, priming, carryBits int
	prior, current, following int
	resetWindow               bool
	carry                     []byte
	channels                  [2]channelHistory
}

type channelHistory struct {
	exponents []float64
	maximum   float64
	overlap   []float32
}

// CheckpointBytes charges the maximum retained state, not just the current
// reservoir size. Fixed frames use the much smaller replay index instead.
func (d *Decoder) CheckpointBytes() int {
	if _, fixed := d.NoiseState(); fixed {
		return 0
	}
	size := 256 + len(d.channels)*(12<<d.frameBits)
	if d.flags&usesReservoir != 0 {
		size += maxCarryBytes
	}
	return size
}

func (d *Decoder) Snapshot() *Checkpoint {
	p := &Checkpoint{noise: d.noiseAt, priming: d.priming, carryBits: d.carry.size,
		prior: d.prior, current: d.current, following: d.following, resetWindow: d.resetWindow,
		carry: make([]byte, len(d.carry.data))}
	copy(p.carry, d.carry.data)
	for i, ch := range d.channels {
		h := &p.channels[i]
		h.maximum = ch.maximum
		h.exponents = make([]float64, ch.scaleSize)
		copy(h.exponents, ch.exponents)
		h.overlap = make([]float32, 1<<d.frameBits)
		copy(h.overlap, ch.overlap)
	}
	return p
}

func (d *Decoder) Restore(p *Checkpoint) {
	d.noiseAt, d.priming, d.flushed = p.noise, p.priming, false
	d.prior, d.current, d.following, d.resetWindow = p.prior, p.current, p.following, p.resetWindow
	d.carry.data = append(d.carry.data[:0], p.carry...)
	d.carry.size = p.carryBits
	for i := range d.channels {
		ch, h := &d.channels[i], &p.channels[i]
		ch.scaleSize, ch.maximum = len(h.exponents), h.maximum
		copy(ch.exponents, h.exponents)
		copy(ch.overlap, h.overlap)
		clear(ch.overlap[len(h.overlap):])
	}
}
