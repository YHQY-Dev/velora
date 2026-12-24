package vorbis

import (
	"bytes"
	"sync/atomic"
)

// Setup is immutable after parsing. Share only the last ordinary setup,
// never the Ogg buffers, packet cursor, transform plans or overlap state.
type configuration struct {
	books    []book
	floors   []floor
	residues []residue
	maps     []mapping
	modes    []mode
}

type prepared struct {
	configuration
	channels int
	header   []byte
}

var recent atomic.Pointer[prepared]

func (d *Decoder) configure(data []byte) error {
	if prev := recent.Load(); prev != nil && prev.channels == d.Channels && bytes.Equal(prev.header, data) {
		d.configuration = prev.configuration
		return nil
	}
	if err := d.setup(data); err != nil {
		return err
	}
	// Tiny headers can expand to very large tables. Don't pin those in memory.
	if len(data) > 16384 || len(d.books) > 64 || len(d.floors) > 8 || len(d.residues) > 8 || len(d.maps) > 8 {
		return nil
	}
	size := 0
	for _, b := range d.books {
		size += 8*len(b.nodes) + 8*len(b.values) + 2*len(b.integers)
	}
	if size <= 384<<10 {
		recent.Store(&prepared{d.configuration, d.Channels, bytes.Clone(data)})
	}
	return nil
}
