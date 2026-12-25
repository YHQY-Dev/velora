package decode

import (
	"io"
	"math"

	"github.com/YHQY-Dev/velora/v2/internal/ogg"
	"github.com/YHQY-Dev/velora/v2/internal/opus"
	"github.com/YHQY-Dev/velora/v2/internal/vorbis"
	"github.com/YHQY-Dev/velora/v2/packets"
)

var (
	ErrInvalidOgg        = ogg.ErrInvalid
	ErrUnsupportedOgg    = ogg.ErrUnsupported
	ErrInvalidVorbis     = vorbis.ErrInvalid
	ErrUnsupportedVorbis = vorbis.ErrUnsupported
)

// OpenOgg decodes sequential Vorbis, Opus or FLAC links with the same PCM format.
// Seekable inputs retain sparse page checkpoints for exact positioning.
func OpenOgg(src io.Reader) (Decoder, error) {
	s, pos := seekOrigin(src)
	return openOgg(src, s, pos)
}

type oggStream struct {
	matroska bool
	floating bool
	src      io.Reader
	link     *oggLink
	first    [1]byte
	position int64
	err      error
}

type oggLink struct {
	io.Reader
	Rate, Channels int
}

// Inspect the first signature without reading ahead into another link.
func readLink(src io.Reader) (*oggLink, error) {
	var head [27 + 255 + 8]byte
	if _, e := io.ReadFull(src, head[:27]); e != nil {
		return nil, e
	}
	n := 27 + int(head[26])
	if _, e := io.ReadFull(src, head[27:n+8]); e != nil {
		return nil, e
	}
	input := &signatureReader{head[:n+8], src}
	if string(head[n:n+8]) == "OpusHead" {
		p, e := packets.OpenOpus(input)
		if e != nil {
			return nil, e
		}
		if m, ok := p.Mapping(); ok {
			return &oggLink{opus.NewMulti(p, m), 48000, p.Channels}, nil
		}
		return &oggLink{opus.New(p), 48000, p.Channels}, nil
	}
	r := ogg.New(input)
	p, err := r.Next()
	if err != nil {
		return nil, err
	}
	if len(p.Data) >= 5 && string(p.Data[:5]) == "\x7fFLAC" {
		return flacLink(r, p.Data)
	}
	if len(p.Data) < 7 || string(p.Data[:7]) != "\x01vorbis" {
		return nil, ErrUnsupportedOgg
	}
	v, e := vorbis.Open(r, p.Data)
	if e != nil {
		return nil, e
	}
	return &oggLink{v, v.Rate, v.Channels}, nil
}
func openOgg(src io.Reader, s io.ReadSeeker, pos int64) (Decoder, error) {
	link, err := readLink(src)
	if err != nil {
		return nil, err
	}
	d := &oggStream{src: src, link: link}
	if s != nil && pos >= 0 {
		reader := &seekOgg{oggStream: d, s: s, origin: pos}
		reader.startLink()
		return reader, nil
	}
	return d, nil
}
func (d *oggStream) enableFloat() {
	if _, ok := d.link.Reader.(*oggLossless); ok {
		return
	}
	d.floating = true
	d.link.Reader.(interface{ EnableFloat() }).EnableFloat()
}
func (d *oggStream) Format() PCMFormat {
	if l, ok := d.link.Reader.(*oggLossless); ok {
		return l.Format()
	}
	depth := 16
	if d.floating {
		depth = 32
	}
	return PCMFormat{SampleRate: d.link.Rate, Channels: d.link.Channels, BitsPerSample: depth}
}
func (d *oggStream) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for d.err == nil {
		n, err := d.link.Read(p)
		d.position += int64(n)
		if err != io.EOF || d.src == nil {
			d.err = err
			return n, err
		}
		// Distinguish clean EOF between links from a truncated page header.
		if _, d.err = io.ReadFull(d.src, d.first[:]); d.err != nil {
			break
		}
		next, e := readLink(&signatureReader{d.first[:], d.src})
		if e != nil {
			d.err = e
			break
		}
		oldFLAC, oldLossless := d.link.Reader.(*oggLossless)
		newFLAC, newLossless := next.Reader.(*oggLossless)
		if oldLossless != newLossless || oldLossless && oldFLAC.Format() != newFLAC.Format() || next.Rate != d.link.Rate || next.Channels != d.link.Channels {
			d.err = ErrUnsupportedOgg
			break
		}
		d.link = next
		if d.floating {
			d.enableFloat()
		}
	}
	return 0, d.err
}

type seekOgg struct {
	webmTrack int
	*oggStream
	s           io.ReadSeeker
	origin      int64
	index       seekIndex
	indexedLink *oggLink
	options     options
	partial     [32]byte // one frame of up to eight float channels
}

// If headers end at a page boundary, rewind the packet cursor rather
// than opening a second decoder and retaining the old one via the index.
func (d *seekOgg) startLink() {
	d.index = seekIndex{}
	d.indexedLink = d.link
	restore := d.link.Reader.(interface{ Checkpoint() func() }).Checkpoint()
	d.limitHistory()
	d.index.add(0, d.s, restore)
}

func (d *seekOgg) limitHistory() {
	max, cost := 64, 8192*d.link.Channels
	if _, ok := d.link.Reader.(*opus.Decoder); ok {
		max, cost = 18, 24576
		// Replaying Opus advances the recursive filters, not just the page
		// cursor. Only use a larger history when explicitly budgeted.
		if d.options.policy == SeekFast && d.options.budget > 4*max*cost {
			max = 256 // limits applies the 4x Fast multiplier and byte cap
		}
	}
	if _, ok := d.link.Reader.(*opus.Multi); ok {
		max, cost = 4, 8*24576
	}
	if d.index.stride == 0 || d.index.limit == 0 || d.position == 0 {
		d.index.configure(d.options, max, cost, d.Format())
	}
}
func (d *seekOgg) Read(p []byte) (int, error) {
	before := d.link
	n, err := d.oggStream.Read(p)
	if before != d.link {
		// Do not retain setup tables from every link of a chained stream.
		d.index = seekIndex{}
		d.indexedLink = nil
		d.limitHistory()
	}
	if n > 0 && err == nil {
		d.recordPoint()
	}
	return n, err
}
func (d *seekOgg) recordPoint() {
	position := d.position
	// Ogg pages are commonly one second apart on the coded clock. The
	// first page falls just short of that interval after Opus pre-skip.
	if len(d.index.points) == 1 && d.index.points[0].position == 0 {
		if op, ok := d.link.Reader.(interface{ PreSkip() uint16 }); ok {
			position += int64(op.PreSkip()) * int64(d.Format().BitsPerSample/8*d.link.Channels)
		}
	}
	if d.index.due(position, d.Format()) {
		if restore := d.link.Reader.(interface{ Checkpoint() func() }).Checkpoint(); restore != nil {
			if d.indexedLink != nil && d.indexedLink != d.link {
				d.index = seekIndex{}
				d.index.due(d.position, d.Format())
			}
			d.indexedLink = d.link
			d.limitHistory()
			d.index.add(d.position, d.s, restore)
		}
	}
}

func (d *seekOgg) SeekFrame(frame int64) error {
	width := int64(d.Format().BitsPerSample / 8 * d.link.Channels)
	if frame < 0 || frame > math.MaxInt64/width {
		return ErrFrameRange
	}
	target := frame * width
	if point := d.index.before(target); point != nil && (target < d.position || d.err != nil || point.position > d.position) {
		if err := point.resume(d.s); err != nil {
			return err
		}
		d.link, d.position, d.err = d.indexedLink, point.position, nil
	} else if target < d.position || d.err != nil {
		if _, e := d.s.Seek(d.origin, io.SeekStart); e != nil {
			return e
		}
		var link *oggLink
		var e error
		input := io.Reader(d.s)
		if d.src == nil {
			input = nil
			section := d.s.(*io.SectionReader)
			link, e = webmLink(section, section.Size(), d.webmTrack)
		} else {
			link, e = readLink(d.s)
		}
		if e != nil {
			d.err = e
			return e
		}
		floating := d.floating
		*d.oggStream = oggStream{src: input, link: link}
		if floating {
			d.enableFloat()
		}
		d.startLink()
	}
	// A byte-oriented Read may have stopped mid-frame. Drain just its
	// suffix so an otherwise long seek can still use codec-level skips.
	if rem := d.position % width; rem != 0 && target > d.position {
		// A partial-frame scrub should not allocate a LimitedReader or
		// borrow an 8 KiB copy buffer for a handful of bytes.
		for left := width - rem; left > 0; {
			n := int64(len(d.partial))
			if left < n {
				n = left
			}
			read, err := d.Read(d.partial[:n])
			left -= int64(read)
			if left == 0 {
				break
			}
			if err == io.EOF {
				return ErrFrameRange
			}
			if err != nil {
				return err
			}
			if read == 0 {
				return io.ErrNoProgress
			}
		}
	}
	if target == d.position {
		return nil
	}
	if s, ok := d.link.Reader.(interface{ SkipPacket(int64) (int, error) }); ok {
		for {
			n, e := s.SkipPacket((target - d.position) / width)
			if e == io.EOF {
				break
			}
			if e != nil {
				d.err = e
				return e
			}
			if n == 0 {
				break
			}
			d.position += int64(n) * width
			d.recordPoint()
			if d.position == target {
				return nil
			}
		}
	}
	if v, ok := d.link.Reader.(*vorbis.Decoder); ok {
		start, format := d.position, d.Format()
		skipped, e := v.Skip((target-start)/width, func(n int64) bool {
			return d.index.due(start+n*width, format)
		}, func(n int64) {
			d.position = start + n*width
			d.recordPoint()
		})
		d.position = start + skipped*width
		if e != nil {
			d.err = e
			return e
		}
	}
	_, err := io.CopyN(io.Discard, d, target-d.position)
	if err == io.EOF {
		return ErrFrameRange
	}
	return err
}
