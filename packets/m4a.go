package packets

import (
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2/internal/aac/pce"
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"io"
)

var be = binary.BigEndian

type box struct {
	kind       string
	start, end int64
}

// scan does not read media payloads or allocate based on untrusted box sizes.
func scan(src io.ReaderAt, parent box, visit func(box) error) error {
	var h [16]byte
	for pos := parent.start; pos < parent.end; {
		left := parent.end - pos
		if left < 8 {
			return ErrInvalid
		}
		if _, e := src.ReadAt(h[:8], pos); e != nil {
			return e
		}
		n, header := int64(be.Uint32(h[:])), int64(8)
		switch n {
		case 0:
			n = left
		case 1:
			if left < 16 {
				return ErrInvalid
			}
			if _, e := src.ReadAt(h[8:], pos+8); e != nil {
				return e
			}
			n = int64(be.Uint64(h[8:]))
			header = 16
		}
		if n < header || n > left {
			return ErrInvalid
		}
		if err := visit(box{string(h[4:8]), pos + header, pos + n}); err != nil {
			return err
		}
		pos += n
	}
	return nil
}
func payload(src io.ReaderAt, b box) ([]byte, error) {
	if b.end-b.start > 16<<20 {
		return nil, fault.Limit
	}
	p := make([]byte, int(b.end-b.start))
	_, e := src.ReadAt(p, b.start)
	return p, e
}
func descriptor(p []byte, tag byte) []byte {
	if len(p) < 2 || p[0] != tag {
		return nil
	}
	n := 0
	for i := 1; i <= 4 && i < len(p); i++ {
		n = n<<7 | int(p[i]&127)
		if p[i]&128 == 0 {
			if n > len(p)-i-1 {
				return nil
			}
			return p[i+1 : i+1+n]
		}
	}
	return nil
}
func (a *Audio) description(src io.ReaderAt, b box) error {
	if b.end-b.start < 44 {
		return ErrInvalid
	}
	var h [44]byte
	if _, e := src.ReadAt(h[:], b.start); e != nil {
		return e
	}
	kind := string(h[12:16])
	if be.Uint32(h[4:]) != 1 || kind != "mp4a" && kind != "alac" || be.Uint16(h[24:]) != 0 {
		return ErrUnsupported
	}
	n := int64(be.Uint32(h[8:]))
	if n != b.end-b.start-8 {
		return ErrInvalid
	}
	b.start += 44
	return scan(src, b, func(child box) error {
		if kind == "alac" {
			if child.kind != "alac" {
				return nil
			}
			return a.lossless(src, child)
		}
		if child.kind != "esds" {
			return nil
		}
		p, e := payload(src, child)
		if e != nil {
			return e
		}
		if len(p) < 4 {
			return ErrInvalid
		}
		es := descriptor(p[4:], 3)
		if len(es) < 3 {
			return ErrInvalid
		}
		if es[2]&0xe0 != 0 {
			return ErrUnsupported
		}
		cfg := descriptor(es[3:], 4)
		if len(cfg) < 13 || cfg[0] != 0x40 {
			return ErrUnsupported
		}
		asc := descriptor(cfg[13:], 5)
		if len(asc) < 2 {
			return ErrInvalid
		}
		v := be.Uint16(asc)
		if v>>11 == 5 || v>>11 == 29 {
			if len(asc) < 4 || asc[2]>>2&31 != 2 || asc[2]&3 != 0 || asc[3]&128 != 0 {
				return ErrUnsupported
			}
			v = v&0x7f8 | 2<<11
			a.sbr = true
		} else if len(asc) >= 5 && be.Uint16(asc[2:]) == 0x56e5 && asc[4]&128 != 0 {
			a.sbr = true
		}
		if v&7 != 0 {
			return ErrUnsupported
		}
		config := int(v >> 3 & 15)
		if config == 0 && !a.sbr {
			c, f, _ := pce.Parse(asc, 16)
			if f != int(v>>7&15) {
				return ErrUnsupported
			}
			config = a.program(c)
		}
		if err := a.config(int(v>>11), int(v>>7&15), config); err != nil {
			return err
		}
		if a.sbr {
			var idx int
			if be.Uint16(asc)>>11 == 2 {
				idx = int(asc[4] >> 3 & 15)
			} else {
				idx = int(be.Uint16(asc[1:]) >> 7 & 15)
			}
			if idx < len(rates) && rates[idx] == a.SampleRate {
				a.downsampled = true
			} else if idx >= len(rates) || rates[idx] != 2*a.SampleRate {
				return ErrUnsupported
			}
		}
		return nil
	})
}
func (a *Audio) index(src io.ReaderAt, stbl box, media []box) error {
	var sizes, groups, offsets []byte
	var timing box
	stride := 4
	err := scan(src, stbl, func(b box) error {
		var e error
		switch b.kind {
		case "stts":
			timing = b
		case "stsd":
			return a.description(src, b)
		case "stsz":
			sizes, e = payload(src, b)
		case "stsc":
			groups, e = payload(src, b)
		case "co64", "stco":
			if b.kind == "co64" {
				stride = 8
			}
			offsets, e = payload(src, b)
		}
		return e
	})
	if err != nil {
		return err
	}
	if a.SampleRate == 0 {
		return ErrUnsupported
	}
	if len(sizes) < 12 || len(groups) < 20 || len(offsets) < 8 {
		return ErrInvalid
	}
	fixed, count := int(be.Uint32(sizes[4:])), int(be.Uint32(sizes[8:]))
	sizes = sizes[12:]
	if count < 1 || count > 1<<20 || fixed == 0 && count != len(sizes)/4 {
		return ErrInvalid
	}
	if uint64(be.Uint32(groups[4:]))*12 != uint64(len(groups)-8) || uint64(be.Uint32(offsets[4:]))*uint64(stride) != uint64(len(offsets)-8) {
		return ErrInvalid
	}
	groups = groups[8:]
	offsets = offsets[8:]
	if be.Uint32(groups) != 1 {
		return ErrInvalid
	}
	a.units = make([]unit, 0, count)
	for chunk := 1; len(offsets) > 0; chunk++ {
		if len(groups) > 12 && int(be.Uint32(groups[12:])) == chunk {
			groups = groups[12:]
		}
		if len(groups) > 12 && int(be.Uint32(groups[12:])) <= chunk {
			return ErrInvalid
		}
		per := int(be.Uint32(groups[4:]))
		if per <= 0 || per > count-len(a.units) || be.Uint32(groups[8:]) != 1 {
			return ErrInvalid
		}
		pos := int64(be.Uint32(offsets))
		if stride == 8 {
			pos = int64(be.Uint64(offsets))
		}
		offsets = offsets[stride:]
		limit := int64(0)
		for _, m := range media {
			if pos >= m.start && pos < m.end {
				limit = m.end
				break
			}
		}
		if limit == 0 {
			return ErrInvalid
		}
		for i := 0; i < per; i++ {
			n := fixed
			if n == 0 {
				n = int(be.Uint32(sizes))
				sizes = sizes[4:]
			}
			if n <= 0 || n > 1<<20 || int64(n) > limit-pos {
				return ErrInvalid
			}
			a.units = append(a.units, unit{pos, n})
			pos += int64(n)
		}
	}
	if len(groups) != 12 || len(a.units) != count {
		return ErrInvalid
	}
	if a.ALAC != nil {
		return a.durations(src, timing)
	}
	// A remux of implicit SBR can carry only the LC core in esds, but
	// timestamp each 1024-sample core unit as 2048 media ticks. Confirm
	// the constant delta and sample count; this is not an SBR signal.
	if !a.sbr && timing.end-timing.start == 16 {
		p, e := payload(src, timing)
		if e != nil {
			return e
		}
		a.doubleTicks = be.Uint32(p) == 0 && be.Uint32(p[4:]) == 1 && int(be.Uint32(p[8:])) == count && be.Uint32(p[12:]) == 2048
	}
	return nil
}

// OpenM4A opens the first audio track of a non-fragmented MP4 file.
func OpenM4A(src io.ReaderAt, size int64) (*Audio, error) {
	return OpenM4ATrack(src, size, 0)
}

// M4ATrackCount counts sound handlers in movie order, including unsupported codecs.
func M4ATrackCount(src io.ReaderAt, size int64) (int, error) {
	m, e := readMovie(src, size, -1)
	if e != nil {
		return 0, e
	}
	return m.count, nil
}

type movieIndex struct {
	tracks         []box
	media          []box
	count          int
	selected, mvhd box
}

func readMovie(src io.ReaderAt, size int64, index int) (movieIndex, error) {
	var media []box
	var movie box
	if src == nil || size < 8 {
		return movieIndex{}, ErrInvalid
	}
	err := scan(src, box{end: size}, func(b box) error {
		switch b.kind {
		case "mdat":
			if len(media) >= 64 {
				return ErrUnsupported
			}
			media = append(media, b)
		case "moov":
			if movie.end != 0 {
				return ErrInvalid
			}
			movie = b
		case "moof":
			return ErrUnsupported
		}
		return nil
	})
	if err != nil {
		return movieIndex{}, err
	}
	if len(media) == 0 || movie.end == 0 {
		return movieIndex{}, ErrInvalid
	}
	m := movieIndex{media: media}
	err = scan(src, movie, func(b box) error {
		if b.kind == "mvhd" {
			m.mvhd = b
		}
		if b.kind != "trak" {
			return nil
		}
		sound, seen := false, false
		err := scan(src, b, func(md box) error {
			if md.kind != "mdia" {
				return nil
			}
			return scan(src, md, func(h box) error {
				if h.kind != "hdlr" {
					return nil
				}
				if seen || h.end-h.start < 12 {
					return ErrInvalid
				}
				seen = true
				var name [4]byte
				if _, e := src.ReadAt(name[:], h.start+8); e != nil {
					return e
				}
				sound = string(name[:]) == "soun"
				return nil
			})
		})
		if err != nil {
			return err
		}
		if sound {
			if m.count >= 256 {
				return fault.Limit
			}
			if index == -2 {
				m.tracks = append(m.tracks, b)
			}
			if m.count == index {
				m.selected = b
			}
			m.count++
		}
		return nil
	})
	return m, err
}

// OpenM4ATrack indexes only the selected zero-based sound track.
func OpenM4ATrack(src io.ReaderAt, size int64, index int) (*Audio, error) {
	m, e := readMovie(src, size, index)
	if e != nil {
		return nil, e
	}
	if index < 0 || index >= m.count {
		return nil, fault.TrackRange
	}
	var edit, mdhd box
	parent := m.selected
	for _, kind := range []string{"mdia", "minf", "stbl"} {
		var child box
		err := scan(src, parent, func(b box) error {
			switch b.kind {
			case "edts":
				return scan(src, b, func(e box) error {
					if e.kind == "elst" {
						edit = e
					}
					return nil
				})
			case "mdhd":
				mdhd = b
			}
			if b.kind == kind {
				if child.end != 0 {
					return ErrUnsupported
				}
				child = b
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		if child.end == 0 {
			return nil, ErrInvalid
		}
		parent = child
	}
	a := &Audio{file: src}
	if err := a.index(src, parent, m.media); err != nil {
		return nil, err
	}
	if edit.end != 0 {
		if err := a.timeline(src, edit, m.mvhd, mdhd); err != nil {
			return nil, err
		}
	}
	return a, nil
}

func timescale(src io.ReaderAt, b box) (int64, error) {
	var p [24]byte
	if b.end-b.start < 24 {
		return 0, ErrInvalid
	}
	if _, err := src.ReadAt(p[:], b.start); err != nil {
		return 0, err
	}
	if p[0] > 1 {
		return 0, ErrUnsupported
	}
	scale := be.Uint32(p[12+8*int(p[0]):])
	if scale == 0 {
		return 0, ErrInvalid
	}
	return int64(scale), nil
}
func (a *Audio) timeline(src io.ReaderAt, edit, movie, media box) error {
	if edit.end-edit.start > 28 {
		return ErrUnsupported
	}
	p, err := payload(src, edit)
	if err != nil {
		return err
	}
	if len(p) < 20 {
		return ErrInvalid
	}
	if be.Uint32(p[4:]) != 1 || p[0] > 1 {
		return ErrUnsupported
	}
	duration, start := int64(be.Uint32(p[8:])), int64(int32(be.Uint32(p[12:])))
	pos := 16
	if p[0] == 1 {
		if len(p) < 28 {
			return ErrInvalid
		}
		duration, start = int64(be.Uint64(p[8:])), int64(be.Uint64(p[16:]))
		pos = 24
	}
	if start < 0 || duration <= 0 || be.Uint32(p[pos:]) != 65536 {
		return ErrUnsupported
	}
	scale, err := timescale(src, movie)
	if err != nil {
		return err
	}
	rate, err := timescale(src, media)
	if err != nil {
		return err
	}
	if (a.sbr || a.doubleTicks) && rate == 2*int64(a.SampleRate) {
		if start&1 != 0 {
			return ErrUnsupported
		}
		start /= 2
		rate /= 2
	}
	if rate != int64(a.SampleRate) {
		return ErrUnsupported
	}
	total := int64(len(a.units)) * 1024
	if a.ALAC != nil {
		total = a.Frames
	}
	if start >= total || duration > (1<<62)/rate {
		return ErrInvalid
	}
	length := (duration*rate + scale/2) / scale
	if a.ALAC != nil && start == 0 && total < (1<<62)/scale && (duration == (total*scale+rate-1)/rate || duration == total*scale/rate) {
		length = total
	}
	if length > total-start {
		length = total - start
	}
	if length == 0 {
		return ErrInvalid
	}
	a.Priming, a.Frames = start, length
	return nil
}
