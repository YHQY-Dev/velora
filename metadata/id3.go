package metadata

import (
	"bytes"
	"io"
	"strconv"
	"strings"
	"unicode/utf16"
)

func syncSize(b []byte) int {
	n := 0
	for _, x := range b[:4] {
		if x >= 128 {
			return -1
		}
		n = n*128 + int(x)
	}
	return n
}
func latin(b []byte) string {
	var s strings.Builder
	for _, v := range b {
		s.WriteRune(rune(v))
	}
	return s.String()
}
func (r *reader) v1(p []byte) {
	r.set("TITLE", latin(p[3:33]))
	r.set("ARTIST", latin(p[33:63]))
	r.set("ALBUM", latin(p[63:93]))
	r.set("DATE", latin(p[93:97]))
	end := 127
	if p[125] == 0 && p[126] != 0 {
		end = 125
		r.set("TRACK", strconv.Itoa(int(p[126])))
	}
	r.set("COMMENT", latin(p[97:end]))
}
func unstuff(b []byte) []byte {
	n := 0
	for i := 0; i < len(b); i++ {
		b[n] = b[i]
		n++
		if b[i] == 255 && i+1 < len(b) && b[i+1] == 0 {
			i++
		}
	}
	return b[:n]
}
func (r *reader) id3(h, b []byte) error {
	v, flags := h[3], h[5]
	if v < 2 || v > 4 || v == 2 && flags&64 != 0 {
		return ErrUnsupported
	}
	if v < 4 && flags&128 != 0 {
		b = unstuff(b)
	}
	if flags&64 != 0 {
		if len(b) < 4 {
			return ErrInvalid
		}
		n := int64(be.Uint32(b)) + 4
		if v == 4 {
			n = int64(syncSize(b))
		}
		if n < 4 || n > int64(len(b)) {
			return ErrInvalid
		}
		b = b[n:]
	}
	for len(b) > 0 && b[0] != 0 {
		r.items--
		if r.items < 0 {
			return ErrLimit
		}
		var id string
		var size int64
		var mode byte
		if v == 2 {
			if len(b) < 6 {
				return ErrInvalid
			}
			id = string(b[:3])
			size = int64(be.Uint32(b[2:]) & 0xffffff)
			b = b[6:]
		} else {
			if len(b) < 10 {
				return ErrInvalid
			}
			id = string(b[:4])
			size = int64(be.Uint32(b[4:]))
			if v == 4 {
				size = int64(syncSize(b[4:]))
			}
			mode = b[9]
			b = b[10:]
		}
		if size < 0 || size > int64(len(b)) {
			return ErrInvalid
		}
		p := b[:size]
		b = b[size:]
		if !r.skipID3(id, v, mode) {
			if e := r.id3Payload(id, v, flags, mode, p); e != nil {
				return e
			}
		}
	}
	return nil
}

func (r *reader) skipID3(id string, v, mode byte) bool {
	return r.SkipChapters && id == "CHAP" || r.SkipPictures && (id == "APIC" || id == "PIC") || r.SkipLyrics && (id == "SYLT" || id == "SLT" || id == "ULT" || id == "USLT") || v == 3 && mode&0xe0 != 0 || v == 4 && mode&0x4c != 0
}

// Plain ID3v2.3/4 frame sizes refer directly to file offsets. Seek past
// ignored frames rather than copying a whole tag just to discard artwork.
func (r *reader) sparseID3(v byte, n int64) error {
	if n > r.size-10 {
		return io.ErrUnexpectedEOF
	}
	for at, end := int64(10), 10+n; at < end; {
		size := end - at
		if size > 10 {
			size = 10
		}
		h, e := r.at(at, size)
		if e != nil {
			return e
		}
		if h[0] == 0 {
			return nil
		}
		if size < 10 {
			return ErrInvalid
		}
		at += 10
		id := string(h[:4])
		length := int64(be.Uint32(h[4:]))
		if v == 4 {
			length = int64(syncSize(h[4:]))
		}
		if length < 0 || length > end-at {
			return ErrInvalid
		}
		if r.art != nil {
			if id == "APIC" {
				if h[9] != 0 {
					return ErrUnsupported
				}
				if err := r.pictureFrame(at, length); err != nil || r.front {
					return err
				}
			}
		} else if !r.skipID3(id, v, h[9]) && length > 0 {
			p, e := r.at(at, length)
			if e != nil {
				return e
			}
			if e = r.id3Payload(id, v, 0, h[9], p); e != nil {
				return e
			}
		}
		at += length
	}
	return nil
}

func (r *reader) id3Payload(id string, v, flags, mode byte, p []byte) error {
	if v == 4 {
		if mode&2 != 0 || flags&128 != 0 {
			p = unstuff(p)
		}
		if mode&1 != 0 {
			if len(p) < 4 {
				return ErrInvalid
			}
			p = p[4:]
		}
	}
	if len(p) > 0 {
		if id == "CHAP" {
			return r.chapter(v, p)
		}
		return r.frame(id, p[0], p[1:])
	}
	return nil
}

var fields = map[string]string{"TIT2": "TITLE", "TT2": "TITLE", "TPE1": "ARTIST", "TP1": "ARTIST", "TPE2": "ALBUMARTIST", "TP2": "ALBUMARTIST", "TALB": "ALBUM", "TAL": "ALBUM", "TRCK": "TRACK", "TRK": "TRACK", "TPOS": "DISC", "TPA": "DISC", "TYER": "DATE", "TYE": "DATE", "TDRC": "DATE", "TCON": "GENRE", "TCO": "GENRE"}

func splitText(enc byte, b []byte) ([]byte, []byte) {
	if enc == 1 || enc == 2 {
		for i := 0; i+1 < len(b); i += 2 {
			if b[i] == 0 && b[i+1] == 0 {
				return b[:i], b[i+2:]
			}
		}
	} else if i := bytes.IndexByte(b, 0); i >= 0 {
		return b[:i], b[i+1:]
	}
	return b, nil
}
func text(enc byte, b []byte) string {
	b, _ = splitText(enc, b)
	switch enc {
	case 0:
		return latin(b)
	case 3:
		return string(b)
	case 1, 2:
		little := enc == 1
		if len(b) >= 2 {
			switch be.Uint16(b) {
			case 0xfeff:
				little = false
				b = b[2:]
			case 0xfffe:
				little = true
				b = b[2:]
			}
		}
		u := make([]uint16, len(b)/2)
		for i := range u {
			if little {
				u[i] = le.Uint16(b[2*i:])
			} else {
				u[i] = be.Uint16(b[2*i:])
			}
		}
		return string(utf16.Decode(u))
	}
	return ""
}
func (r *reader) frame(id string, enc byte, b []byte) error {
	if key := fields[id]; key != "" {
		if key == "ARTIST" || key == "GENRE" {
			for len(b) > 0 {
				if r.items <= 0 {
					return ErrLimit
				}
				r.items--
				value, rest := splitText(enc, b)
				r.set(key, text(enc, value))
				if enc == 1 && len(value) >= 2 && be.Uint16(value) == 0xfeff {
					enc = 2
				}
				b = rest
			}
			return nil
		}
		r.set(key, text(enc, b))
		return nil
	}
	switch id {
	case "APIC", "PIC":
		var mime []byte
		if id == "PIC" {
			if len(b) < 4 {
				return ErrInvalid
			}
			mime, b = b[:3], b[3:]
			switch string(mime) {
			case "PNG":
				mime = []byte("image/png")
			case "JPG":
				mime = []byte("image/jpeg")
			}
		} else {
			mime, b = splitText(0, b)
		}
		if len(b) == 0 {
			return ErrInvalid
		}
		_, data := splitText(enc, b[1:])
		r.picture(string(mime), data, b[0] == 3)
	case "SYLT", "SLT":
		return r.synced(enc, b)
	case "USLT", "ULT", "COMM", "COM":
		if len(b) < 3 {
			return ErrInvalid
		}
		_, value := splitText(enc, b[3:])
		key := "COMMENT"
		if id[0] == 'U' {
			key = "LYRICS"
		}
		r.set(key, text(enc, value))
	case "TXXX", "TXX":
		key, value := splitText(enc, b)
		r.set(text(enc, key), text(enc, value))
	}
	return nil
}
