package metadata

import "io"

func (r *reader) aiff() error {
	h, e := r.at(0, 12)
	if e != nil {
		return e
	}
	if string(h[8:]) != "AIFF" && string(h[8:]) != "AIFC" {
		return ErrUnsupported
	}
	end := int64(be.Uint32(h[4:])) + 8
	if end > r.size {
		return io.ErrUnexpectedEOF
	}
	for i := int64(12); i < end; {
		h, e = r.at(i, 8)
		if e != nil {
			return e
		}
		n := int64(be.Uint32(h[4:]))
		i += 8
		if n > end-i {
			return ErrInvalid
		}
		key := string(h[:4])
		switch key {
		case "NAME", "AUTH", "ANNO", "ID3 ":
			p, e := r.at(i, n)
			if e != nil {
				return e
			}
			if key == "ID3 " {
				if len(p) < 10 {
					return ErrInvalid
				}
				size := syncSize(p[6:])
				if size < 0 || size > len(p)-10 {
					return ErrInvalid
				}
				if e = r.id3(p[:10], p[10:10+size]); e != nil {
					return e
				}
			} else {
				r.set(map[string]string{"NAME": "TITLE", "AUTH": "ARTIST", "ANNO": "COMMENT"}[key], string(p))
			}
		}
		i += n + n%2
	}
	return nil
}
