package metadata

import (
	"io"
	"strconv"
)

var riffKeys = map[string]string{"INAM": "TITLE", "IART": "ARTIST", "IPRD": "ALBUM", "ITRK": "TRACK", "IPRT": "TRACK", "ICMT": "COMMENT", "ICRD": "DATE", "IGNR": "GENRE"}

func (r *reader) wave() error {
	h, e := r.at(0, 12)
	if e != nil {
		return e
	}
	if string(h[8:]) != "WAVE" {
		return ErrUnsupported
	}
	end := int64(le.Uint32(h[4:])) + 8
	var dataSize int64
	rf := string(h[:4]) == "RF64"
	if rf {
		ds, e := r.at(12, 36)
		if e != nil {
			return e
		}
		if string(ds[:4]) != "ds64" || le.Uint32(ds[4:]) < 28 {
			return ErrInvalid
		}
		end = int64(le.Uint64(ds[8:])) + 8
		dataSize = int64(le.Uint64(ds[16:]))
		if end < 48 || dataSize < 0 {
			return ErrInvalid
		}
	}
	if end > r.size {
		return io.ErrUnexpectedEOF
	}
	for pos := int64(12); pos < end; {
		h, e := r.at(pos, 8)
		if e != nil {
			return e
		}
		n := int64(le.Uint32(h[4:]))
		pos += 8
		if rf && string(h[:4]) == "data" && n == 0xffffffff {
			n = dataSize
		}
		if n > end-pos {
			return ErrInvalid
		}
		switch string(h[:4]) {
		case "LIST":
			if n < 4 {
				return ErrInvalid
			}
			kind, e := r.at(pos, 4)
			if e != nil {
				return e
			}
			if string(kind) == "INFO" {
				for i := pos + 4; i < pos+n; {
					tag, e := r.at(i, 8)
					if e != nil {
						return e
					}
					i += 8
					size := int64(le.Uint32(tag[4:]))
					if size > pos+n-i {
						return ErrInvalid
					}
					if key := riffKeys[string(tag[:4])]; key != "" {
						value, e := r.at(i, size)
						if e != nil {
							return e
						}
						r.set(key, string(value))
					}
					i += size + size%2
				}
			}
		case "id3 ", "ID3 ":
			if n < 10 {
				return ErrInvalid
			}
			data, e := r.at(pos, n)
			if e != nil {
				return e
			}
			size := syncSize(data[6:])
			if size < 0 || size > len(data)-10 {
				return ErrInvalid
			}
			if e = r.id3(data[:10], data[10:10+size]); e != nil {
				return e
			}
		}
		pos += n + n%2
	}
	return nil
}

var appleKeys = map[string]string{"\xa9nam": "TITLE", "\xa9ART": "ARTIST", "aART": "ALBUMARTIST", "\xa9alb": "ALBUM", "\xa9day": "DATE", "\xa9gen": "GENRE", "\xa9lyr": "LYRICS", "\xa9cmt": "COMMENT", "trkn": "TRACK", "disk": "DISC", "covr": "COVER", "----": "CUSTOM"}

// Walk the moov/[udta/]meta/ilst hierarchy, skipping mdat and track tables.
func (r *reader) mp4(pos, end int64, level int) error {
	for pos < end {
		if end-pos < 8 {
			return ErrInvalid
		}
		h, e := r.at(pos, 8)
		if e != nil {
			return e
		}
		kind := string(h[4:])
		size, header := int64(be.Uint32(h)), int64(8)
		if size == 0 {
			size = end - pos
		} else if size == 1 {
			ext, e := r.at(pos+8, 8)
			if e != nil {
				return e
			}
			size = int64(be.Uint64(ext))
			header = 16
		}
		if size < header || size > end-pos {
			return ErrInvalid
		}
		start, limit := pos+header, pos+size
		switch {
		case level == 0 && kind == "moov", level == 1 && kind == "udta":
			e = r.mp4(start, limit, level+1)
		case (level == 1 || level == 2) && kind == "meta":
			if limit-start < 4 {
				return ErrInvalid
			}
			e = r.mp4(start+4, limit, 3)
		case level == 2 && kind == "chpl" && !r.SkipChapters:
			var b []byte
			b, e = r.at(start, limit-start)
			if e == nil {
				e = r.neroChapters(b)
			}
		case level == 3 && kind == "ilst":
			e = r.mp4(start, limit, 4)
		case level == 4 && appleKeys[kind] != "" && !(r.SkipPictures && kind == "covr") && !(r.SkipLyrics && appleKeys[kind] == "LYRICS"):
			var b []byte
			b, e = r.at(start, limit-start)
			if e == nil {
				e = r.apple(appleKeys[kind], b)
			}
		}
		if e != nil {
			return e
		}
		pos = limit
	}
	return nil
}
func (r *reader) apple(key string, b []byte) error {
	var name string
	var p []byte
	for len(b) > 0 {
		if len(b) < 8 {
			return ErrInvalid
		}
		n := int64(be.Uint32(b))
		if n < 8 || n > int64(len(b)) {
			return ErrInvalid
		}
		switch string(b[4:8]) {
		case "name":
			if n >= 12 {
				name = string(b[12:n])
			}
		case "data":
			p = b[8:n]
			if key == "COVER" {
				if len(p) < 8 {
					return ErrInvalid
				}
				if r.items <= 0 {
					return ErrLimit
				}
				r.items--
				r.picture(map[uint32]string{13: "image/jpeg", 14: "image/png"}[be.Uint32(p)], p[8:], true)
			}
		}
		b = b[n:]
	}
	if len(p) < 8 {
		return ErrInvalid
	}
	kind := be.Uint32(p)
	p = p[8:]
	switch key {
	case "TRACK", "DISC":
		if len(p) < 6 {
			return ErrInvalid
		}
		v := strconv.Itoa(int(be.Uint16(p[2:])))
		if total := be.Uint16(p[4:]); total != 0 {
			v += "/" + strconv.Itoa(int(total))
		}
		r.set(key, v)
	case "COVER":
		return nil
	case "CUSTOM":
		r.set(name, string(p))
	default:
		if kind == 2 {
			r.set(key, text(2, p))
		} else {
			r.set(key, string(p))
		}
	}
	return nil
}
