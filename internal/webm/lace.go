package webm

import "github.com/YHQY-Dev/velora/v2/internal/ogg"

// Frame data aliases the current block. Checkpoints are only taken at block
// boundaries, so decoder snapshots never retain a potentially large payload.
type lacing struct {
	data        []byte
	sizes       [256]int
	next, count int
	pad         int64
}

func (l *lacing) parse(p []byte, kind byte, pad int64) error {
	if len(p) == 0 {
		return invalid
	}
	n := 1
	if kind != 0 {
		n = int(p[0]) + 1
		p = p[1:]
		if n < 2 {
			return invalid
		}
	}
	sum := 0
	for i := 0; i < n-1; i++ {
		var size int
		switch kind {
		case 2:
			for {
				if len(p) == 0 {
					return invalid
				}
				v := p[0]
				p = p[1:]
				size += int(v)
				if size > len(p) {
					return invalid
				}
				if v != 255 {
					break
				}
			}
		case 4:
			if len(p)%n != 0 {
				return invalid
			}
			size = len(p) / n
		case 6:
			v, k := vint(p, false)
			if k == 0 {
				return invalid
			}
			p = p[k:]
			s := int64(v)
			if i != 0 {
				s += int64(l.sizes[i-1]) - ((1 << (7*k - 1)) - 1)
			}
			if s < 1 || s > int64(len(p)) {
				return invalid
			}
			size = int(s)
		default:
			return invalid
		}
		if size < 1 || size >= len(p)-sum {
			return invalid
		}
		sum += size
		l.sizes[i] = size
	}
	if sum >= len(p) {
		return invalid
	}
	l.sizes[n-1] = len(p) - sum
	l.data = p
	l.next = 0
	l.count = n
	l.pad = pad
	return nil
}
func (r *Reader) pop() ogg.Packet {
	l := &r.lace
	n := l.sizes[l.next]
	p := l.data[:n:n]
	l.next++
	l.count--
	l.data = l.data[n:]
	r.Padding = 0
	if l.count == 0 {
		r.Padding = l.pad
		l.data = nil
	}
	return ogg.Packet{Data: p, Granule: -1}
}
