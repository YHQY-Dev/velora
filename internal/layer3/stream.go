package layer3

import (
	"errors"
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"io"
)

var ErrInvalid = fault.Invalid("velora: invalid MP3 frame")
var ErrUnsupported = fault.Feature("velora: unsupported MP3 feature")
var ErrRange = errors.New("velora: MP3 sample frame out of range")

type Reader struct {
	frameHeader
	filters       []filter
	workspace     any
	storage       [511 + 1441]byte
	saved         int
	pcm           []byte
	ready         []byte
	floats        []float32
	floating      bool
	pending       []float32
	err           error
	position      int64
	bufferedFrame bool
	index         *seekIndex
}

// Keep the first-frame parser independent of synthesis state.
type frameHeader struct {
	src                        io.Reader
	Rate, Channels             int
	table                      *bands
	mode, size, side, granules int
	header                     [10]byte
	packet                     [1441]byte
	Info                       Metadata
	skip, stop                 int64
}

func Open(src io.Reader) (*Reader, error) {
	return new(Reader).start(src)
}

// EnableFloat selects native samples before the first audio frame.
func (r *Reader) EnableFloat() { r.floating = true }
func OpenFloat(src io.Reader) (*Reader, error) {
	return (&Reader{floating: true}).start(src)
}

// Delay the channel histories and output until the first synthesized frame.
// load rejects changes of channel count or rate for subsequent frames.
func (r *Reader) initSynthesis() {
	if r.index == nil && !r.floating {
		r.acquirePCM()
		return
	}
	r.filters = make([]filter, r.Channels)
	n := r.granules * 576 * r.Channels
	if r.floating {
		r.floats = make([]float32, n)
	} else {
		r.pcm = make([]byte, 2*n)
	}
}
func (r *Reader) start(src io.Reader) (*Reader, error) {
	r.src = src
	if err := r.load(true); err != nil {
		return nil, err
	}
	if r.metadata() {
		r.size = 0
	}
	return r, nil
}

// Like io.ReadFull, but a stalled pipe must not spin indefinitely.
func readBlock(src io.Reader, p []byte) error {
	for used, idle := 0, 0; used < len(p); {
		n, err := src.Read(p[used:])
		used += n
		if used == len(p) {
			return nil
		}
		if err != nil {
			if used != 0 && err == io.EOF {
				return io.ErrUnexpectedEOF
			}
			return err
		}
		if n > 0 {
			idle = 0
		} else if idle++; idle >= 100 {
			return io.ErrNoProgress
		}
	}
	return nil
}

func full(src io.Reader, p []byte) error {
	err := readBlock(src, p)
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

func Inspect(src io.Reader) (rate, channels int, frames, average int64, err error) {
	h := frameHeader{src: src}
	if e := h.load(true); e != nil {
		return 0, 0, 0, 0, e
	}
	h.metadata()
	m := h.Info
	if m.Bytes != 0 && m.Frames != 0 {
		average = int64(m.Bytes) * 8 * int64(h.Rate) / (int64(m.Frames) * int64(h.granules*576))
	}
	return h.Rate, h.Channels, h.TotalFrames(), average, nil
}
func (r *frameHeader) load(first bool) error {
	h := r.header[:]
	if err := readBlock(r.src, h[:4]); err != nil {
		if first && err == io.EOF {
			return io.ErrUnexpectedEOF
		}
		return err
	}
	if first && string(h[:3]) == "ID3" {
		if err := full(r.src, h[4:]); err != nil {
			return err
		}
		n := 0
		for _, x := range h[6:] {
			if x >= 128 {
				return ErrInvalid
			}
			n = n*128 + int(x)
		}
		if h[3] == 4 && h[5]&16 != 0 {
			n += 10
		}
		for n > 0 {
			chunk := n
			if chunk > len(r.packet) {
				chunk = len(r.packet)
			}
			if err := full(r.src, r.packet[:chunk]); err != nil {
				return err
			}
			n -= chunk
		}
		if err := full(r.src, h[:4]); err != nil {
			return err
		}
	}
	if !first && string(h[:3]) == "TAG" {
		if err := full(r.src, r.packet[:124]); err != nil {
			return err
		}
		return io.EOF
	}
	if h[0] != 255 || h[1]&0xe0 != 0xe0 {
		return ErrInvalid
	}
	version := h[1] >> 3 & 3
	if version == 1 || h[1]&6 != 2 {
		return ErrUnsupported
	}
	i := int(h[2] >> 2 & 3)
	br := h[2] >> 4
	if i == 3 || br == 15 {
		return ErrInvalid
	}
	if br == 0 {
		return ErrUnsupported
	}
	channels := 2
	if h[3]>>6 == 3 {
		channels = 1
	}
	rate := [3]int{44100, 48000, 32000}[i]
	granules := 2
	side := 32
	if channels == 1 {
		side = 17
	}
	table := &layout[i]
	kbps := [15]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}[br]
	if version != 3 {
		granules = 1
		rate /= 2
		side = 17
		if channels == 1 {
			side = 9
		}
		kbps = [15]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160}[br]
		table = &lowBands[i]
		if version == 0 {
			rate /= 2
			table = &lowBands[2]
			if rate == 8000 {
				table = &lowBands[3]
			}
		}
	}
	if !first && (r.Rate != rate || r.Channels != channels) {
		return ErrUnsupported
	}
	r.Rate, r.Channels, r.granules, r.table = rate, channels, granules, table
	r.mode = 0
	if h[3]>>6 == 1 {
		r.mode = int(h[3] >> 4 & 3)
	}
	if h[1]&1 == 0 {
		side += 2
	}
	r.side = side
	size := 72000*granules*kbps/rate + int(h[2]>>1&1)
	if size < 4+side || size > len(r.packet) {
		return ErrInvalid
	}
	if err := full(r.src, r.packet[:size-4]); err != nil {
		return err
	}
	r.size = size
	return nil
}
func (r *Reader) Read(dst []byte) (int, error) {
	if len(dst) == 0 {
		return 0, nil
	}
	for len(r.ready) == 0 && r.err == nil {
		r.err = r.next()
	}
	if r.err != nil {
		if r.workspace != nil {
			r.releasePCM()
		}
		return 0, r.err
	}
	n := copy(dst, r.ready)
	r.ready = r.ready[n:]
	return n, nil
}
func (r *Reader) ReadFloat(dst []float32) (int, error) {
	if len(dst) == 0 {
		return 0, nil
	}
	for len(r.pending) == 0 && r.err == nil {
		r.err = r.next()
	}
	if r.err != nil {
		return 0, r.err
	}
	n := copy(dst, r.pending)
	r.pending = r.pending[n:]
	return n, nil
}

func (r *Reader) next() error {
	if r.stop > 0 && r.position >= r.stop {
		return io.EOF
	}
	if r.size == 0 {
		if err := r.load(false); err != nil {
			if err == io.EOF && r.stop > r.position {
				return io.ErrUnexpectedEOF
			}
			return err
		}
	}
	if err := r.frame(); err != nil {
		return err
	}
	n := int64(576 * r.granules)
	lo, hi := int64(0), n
	if r.position < r.skip {
		lo = r.skip - r.position
		if lo > n {
			lo = n
		}
	}
	if r.stop > 0 && r.position+n > r.stop {
		hi = r.stop - r.position
	}
	stride := int64(r.Channels)
	if r.floats != nil {
		r.pending = r.floats[lo*stride : hi*stride]
	} else {
		r.ready = r.pcm[lo*stride*2 : hi*stride*2]
	}
	r.position += n
	r.bufferedFrame = true
	r.size = 0
	return nil
}
func (r *Reader) frame() error {
	lsf := r.granules == 1
	b := cursor{data: r.packet[:r.side], end: r.side * 8}
	if r.header[1]&1 == 0 {
		b.take(16)
	}
	var back int
	var reuse [2]int
	if lsf {
		back = b.take(8)
		b.take(r.Channels)
	} else {
		back = b.take(9)
		b.take(7 - 2*r.Channels)
		for c := 0; c < r.Channels; c++ {
			reuse[c] = b.take(4)
		}
	}
	if back > r.saved {
		return ErrInvalid
	}
	var parts [2][2]part
	for g := 0; g < r.granules; g++ {
		for c := 0; c < r.Channels; c++ {
			parts[g][c] = parse(&b, r.table, lsf)
		}
	}
	if b.bad {
		return ErrInvalid
	}
	if r.filters == nil {
		r.initSynthesis()
	}
	// Capture the reservoir before appending this frame's main data.
	if r.index != nil {
		r.record()
	}
	n := r.saved + copy(r.storage[r.saved:], r.packet[r.side:r.size-4])
	main := r.storage[r.saved-back : n]
	pos := 0
	var sf [2]factors
	for g := 0; g < r.granules; g++ {
		var x [2][576]float64
		for c := 0; c < r.Channels; c++ {
			p := &parts[g][c]
			end := pos + p.length
			if end > 8*len(main) {
				return ErrInvalid
			}
			bits := cursor{data: main, pos: pos, end: end}
			if !p.decode(&bits, r.table, g*reuse[c], &sf[c], &x[c], lsf, c == 1 && r.mode&1 != 0) {
				return ErrInvalid
			}
			pos = end
		}
		if r.mode != 0 {
			stereo(&x, parts[g][1], r.table, &sf[1], r.mode, lsf)
			// Joint stereo can populate either channel up to the larger bound.
			n := parts[g][0].lines
			if parts[g][1].lines > n {
				n = parts[g][1].lines
			}
			parts[g][0].lines, parts[g][1].lines = n, n
		}
		// Reuse the spectral planes after the hybrid stage has consumed them.
		for c := 0; c < r.Channels; c++ {
			r.filters[c].render(parts[g][c], &x[c])
		}
		off := g * 576 * r.Channels
		if r.floats != nil {
			packFloat(&x, r.Channels, r.floats[off:])
		} else {
			pack(&x, r.Channels, r.pcm[2*off:])
		}
	}
	r.saveReservoir(n)
	return nil
}
func (r *Reader) saveReservoir(n int) {
	r.saved = n
	if n > 511 {
		r.saved = 511
		copy(r.storage[:511], r.storage[n-511:n])
	}
}
