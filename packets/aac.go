package packets

import "io"

// AAC exposes unencrypted AAC-LC access units in decode order, before edits,
// priming or padding. Each access unit represents 1024 sample frames.
type AAC struct {
	header               [9]byte
	SampleRate, Channels int
	// Priming and Frames describe the playable interval of a simple M4A edit.
	// Frames is zero when no duration is signalled (including ADTS).
	Priming, Frames int64
	src             io.Reader
	file            io.ReaderAt
	units           []unit
	data            []byte
	pending         bool
}
type unit struct {
	offset int64
	size   int
}

var rates = [13]int{96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000, 7350}

func (a *AAC) config(profile, index, channels int) error {
	if profile != 2 || index >= len(rates) || channels == 0 || channels > 7 {
		return ErrUnsupported
	}
	if channels == 7 {
		channels = 8
	}
	if a.SampleRate != 0 && (a.SampleRate != rates[index] || a.Channels != channels) {
		return ErrUnsupported
	}
	a.SampleRate, a.Channels = rates[index], channels
	return nil
}

// OpenADTS reads one raw data block per frame. CRC words are skipped, not checked.
func OpenADTS(src io.Reader) (*AAC, error) {
	a := &AAC{src: src, pending: true}
	if err := a.frame(); err != nil {
		return nil, err
	}
	return a, nil
}
func (a *AAC) frame() error {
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
	if err := a.config(1+int(h[2]>>6), int(h[2]>>2&15), int(h[2]&1)<<2|int(h[3]>>6)); err != nil {
		return err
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
	return err
}
func (a *AAC) resize(n int) {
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
func (a *AAC) Checkpoint() func() {
	if a.pending {
		return nil
	}
	units := a.units
	return func() { a.units = units; a.pending = false }
}

// Next returns one raw AAC access unit without transport headers.
func (a *AAC) Next() ([]byte, error) {
	if a.file != nil {
		if len(a.units) == 0 {
			return nil, io.EOF
		}
		u := a.units[0]
		a.resize(u.size)
		if _, err := a.file.ReadAt(a.data, u.offset); err != nil {
			return nil, err
		}
		a.units = a.units[1:]
	} else if a.pending {
		a.pending = false
	} else if err := a.frame(); err != nil {
		return nil, err
	}
	return a.data, nil
}
