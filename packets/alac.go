package packets

import "io"

// SkipBlocks advances by up to n remaining M4A access units.
func (a *Audio) SkipBlocks(n int) {
	if n > len(a.units) {
		n = len(a.units)
	}
	if n > 0 {
		a.units = a.units[n:]
	}
}

// LosslessConfig contains the ALAC magic cookie fields needed for decoding.
type LosslessConfig struct {
	Block, Depth, Factor, Initial, Limit int
	Samples                              int64
}

func (a *Audio) lossless(src io.ReaderAt, b box) error {
	if b.end-b.start != 28 || a.ALAC != nil {
		return ErrUnsupported
	}
	var buf [28]byte
	if _, e := src.ReadAt(buf[:], b.start); e != nil {
		return e
	}
	p := buf[4:]
	c := &LosslessConfig{Block: int(be.Uint32(p)), Depth: int(p[5]), Factor: int(p[6]), Initial: int(p[7]), Limit: int(p[8])}
	a.SampleRate = int(be.Uint32(p[20:]))
	a.Channels = int(p[9])
	if p[4] != 0 || c.Block < 1 || c.Block > 65536 || c.Depth != 16 && c.Depth != 24 && c.Depth != 32 || c.Limit > 31 || a.SampleRate <= 0 || a.SampleRate > 768000 || a.Channels < 1 || a.Channels > 2 {
		return ErrUnsupported
	}
	a.ALAC = c
	return nil
}
func (a *Audio) durations(src io.ReaderAt, b box) error {
	p, e := payload(src, b)
	if e != nil {
		return e
	}
	if len(p) < 16 || len(p)%8 != 0 || int(be.Uint32(p[4:])) != len(p)/8-1 {
		return ErrInvalid
	}
	left := len(a.units)
	for p = p[8:]; len(p) > 0; p = p[8:] {
		n, w := int(be.Uint32(p)), int(be.Uint32(p[4:]))
		if n <= 0 || n > left || w <= 0 || w > a.ALAC.Block {
			return ErrInvalid
		}
		if w != a.ALAC.Block && (left != 1 || n != 1) {
			return ErrUnsupported
		}
		left -= n
		a.Frames += int64(n) * int64(w)
	}
	if left != 0 {
		return ErrInvalid
	}
	a.ALAC.Samples = a.Frames
	return nil
}
