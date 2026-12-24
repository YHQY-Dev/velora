package decode

import (
	"bytes"
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2/internal/ogg"
)

// Mapping 1.0 removes only the nine-byte identification prefix. Preserve
// the native FLAC frame CRCs as well as ogg.Reader's page checksums.
type flacPackets struct {
	src      *ogg.Reader
	pending  []byte
	headers  int
	metadata bool
}

func (r *flacPackets) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for len(r.pending) == 0 {
		q, e := r.src.Next()
		if e != nil {
			return 0, e
		}
		if r.metadata {
			if len(q.Data) < 4 || int(binary.BigEndian.Uint32(q.Data)&0xffffff) != len(q.Data)-4 {
				return 0, ErrInvalidOgg
			}
			r.metadata = q.Data[0]&128 == 0
			if r.headers > 0 {
				r.headers--
				if (r.headers == 0) == r.metadata {
					return 0, ErrInvalidOgg
				}
			}
		}
		r.pending = q.Data
	}
	n := copy(p, r.pending)
	r.pending = r.pending[n:]
	return n, nil
}

type oggLossless struct {
	flacStream
	packets *flacPackets
	probe   bytes.Reader
}

func (d *oggLossless) SkipPacket(remaining int64) (int, error) {
	if len(d.packets.pending) != 0 || !d.r.CanSkipPacket(remaining) {
		return 0, nil
	}
	q, err := d.packets.src.Next()
	if err != nil {
		return 0, err
	}
	if len(q.Data) == 0 {
		return 0, nil
	}
	d.probe.Reset(q.Data)
	return d.r.SkipPacket(&d.probe, d.packets)
}

func (d *oggLossless) Checkpoint() func() {
	if len(d.packets.pending) != 0 {
		return nil
	}
	reset := d.packets.src.PageCheckpoint()
	if reset == nil {
		return nil
	}
	return d.r.PageCheckpoint(d.packets, func() { reset(); d.packets.pending = nil })
}
func flacLink(r *ogg.Reader, h []byte) (*oggLink, error) {
	if len(h) != 51 || h[5] != 1 || h[6] != 0 || h[13] != 0 {
		return nil, ErrInvalidOgg
	}
	p := &flacPackets{r, h[9:], int(binary.BigEndian.Uint16(h[7:])), true}
	d, e := OpenFLAC(p)
	if e != nil {
		return nil, e
	}
	return &oggLink{&oggLossless{flacStream: d.(flacStream), packets: p}, d.Format().SampleRate, d.Format().Channels}, nil
}
