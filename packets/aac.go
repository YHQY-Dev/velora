package packets

import (
	"github.com/YHQY-Dev/velora/v2/internal/aac/pce"
	"io"
)

// Audio exposes unencrypted AAC-LC or ALAC units before priming and edits.
type Audio struct {
	ALAC                 *LosslessConfig
	header               [9]byte
	SampleRate, Channels int
	// Priming and Frames describe the playable interval of a simple M4A edit.
	// Frames is zero when no duration is signalled (including ADTS).
	Priming, Frames                        int64
	src                                    io.Reader
	file                                   io.ReaderAt
	units                                  []unit
	data                                   []byte
	window                                 []byte
	nextOffset                             int64
	doubleTicks                            bool
	pending                                bool
	sbr, downsampled, backFirst, pairFirst bool
}
type unit struct {
	offset int64
	size   int
}

var rates = pce.Rates

func (a *Audio) config(profile, index, channels int) error {
	if profile != 2 || index >= len(rates) || channels == 0 || channels > 7 && channels != 12 {
		return ErrUnsupported
	}
	if channels == 7 || channels == 12 {
		channels = 8
	}
	if a.SampleRate != 0 && (a.SampleRate != rates[index] || a.Channels != channels) {
		return ErrUnsupported
	}
	a.SampleRate, a.Channels = rates[index], channels
	return nil
}

// DownsampledSBR reports a signalled extension at the core rate.
func (a *Audio) DownsampledSBR() bool { return a.downsampled }

// BackPairFirst reports an eight-channel program with the rear pair
// coded before the side pair, rather than standard configuration order.
func (a *Audio) BackPairFirst() bool { return a.backFirst }

// FrontPairFirst reports a program already coded in output channel order.
func (a *Audio) FrontPairFirst() bool { return a.pairFirst }
func (a *Audio) program(c int) int {
	pairFirst := c&pce.PairFirst != 0
	c &^= pce.PairFirst
	if a.Channels != 0 && (a.pairFirst != pairFirst || a.backFirst != (c == pce.BackFirst)) {
		return 0
	}
	a.pairFirst = pairFirst
	if c == pce.BackFirst {
		a.backFirst = true
		return 7
	}
	return c
}

// SBR reports an extension signalled in AudioSpecificConfig.
// SampleRate, Priming and Frames always use the core clock.
func (a *Audio) SBR() bool { return a.sbr }

// OpenADTS reads one raw data block per frame. CRC words are skipped, not checked.
func OpenADTS(src io.Reader) (*Audio, error) {
	a := &Audio{src: src, pending: true}
	if err := a.frame(); err != nil {
		return nil, err
	}
	return a, nil
}
func (a *Audio) frame() error {
	h := a.header[:7]
	if _, err := io.ReadFull(a.src, h[:]); err != nil {
		return err
	}
	if h[0] != 255 || h[1]&0xf6 != 0xf0 {
		return ErrInvalid
	}
	if h[6]&3 != 0 {
		return ErrUnsupported
	}
	profile, index, config := 1+int(h[2]>>6), int(h[2]>>2&15), int(h[2]&1)<<2|int(h[3]>>6)
	if config != 0 {
		if e := a.config(profile, index, config); e != nil {
			return e
		}
	}
	n := int(h[3]&3)<<11 | int(h[4])<<3 | int(h[5]>>5)
	skip := 0
	if h[1]&1 == 0 {
		skip = 2
	}
	if n <= 7+skip {
		return ErrInvalid
	}
	if skip != 0 {
		if _, err := io.ReadFull(a.src, a.header[7:]); err != nil {
			if err == io.EOF {
				return io.ErrUnexpectedEOF
			}
			return err
		}
	}
	a.resize(n - 7 - skip)
	_, err := io.ReadFull(a.src, a.data)
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	if err == nil && config == 0 {
		config = a.Channels
		if config == 8 {
			config = 7
		}
		if a.data[0]>>5 == 5 {
			c, f, _ := pce.Parse(a.data, 3)
			if f != index {
				return ErrUnsupported
			}
			config = a.program(c)
		}
		return a.config(profile, index, config)
	}
	return err
}
func (a *Audio) resize(n int) {
	if cap(a.data) < n {
		size := n
		if size < 1024 {
			size = 1024
		}
		a.data = make([]byte, n, size)
	} else {
		a.data = a.data[:n]
	}
}

// Checkpoint saves the next access unit position without retaining packet
// buffers. Apply the result to the same stream after restoring the ADTS
// source position. M4A needs no external seek. Before the first Next on
// ADTS, the first packet is preloaded and no checkpoint is available.
func (a *Audio) Checkpoint() func() {
	if a.pending {
		return nil
	}
	units := a.units
	return func() { a.units = units; a.pending = false }
}

// Merge adjacent units after the first read. Avoid additional latency on
// startup and never cross gaps (e.g. other tracks). Fall back to the exact
// request if speculative bytes failed; don't hide or advance past an error.
func (a *Audio) readUnits(u unit) error {
	const window = 4096
	size := u.size
	if a.data != nil {
		for _, v := range a.units[1:] {
			if v.offset != u.offset+int64(size) || v.size > window-size {
				break
			}
			size += v.size
		}
	}
	a.window = nil
	if size > u.size && cap(a.data) < size {
		a.data = make([]byte, size, window)
	} else {
		a.resize(size)
	}
	n, err := a.file.ReadAt(a.data, u.offset)
	if size > u.size && (n != size || err != nil && err != io.EOF) {
		a.data = a.data[:u.size]
		n, err = a.file.ReadAt(a.data, u.offset)
	}
	if err != nil && err != io.EOF {
		return err
	}
	if n != len(a.data) {
		return io.ErrUnexpectedEOF
	}
	a.window, a.nextOffset = a.data, u.offset
	return nil
}

// Next returns one raw access unit without transport headers.
func (a *Audio) Next() ([]byte, error) {
	if a.file != nil {
		if len(a.units) == 0 {
			return nil, io.EOF
		}
		u := a.units[0]
		if a.nextOffset != u.offset || len(a.window) < u.size {
			if err := a.readUnits(u); err != nil {
				return nil, err
			}
		}
		packet := a.window[:u.size:u.size]
		a.window = a.window[u.size:]
		a.nextOffset = u.offset + int64(u.size)
		a.units = a.units[1:]
		return packet, nil
	} else if a.pending {
		a.pending = false
	} else if err := a.frame(); err != nil {
		return nil, err
	}
	return a.data, nil
}
