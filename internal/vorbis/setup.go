package vorbis

type residue struct {
	kind, start, end, size, classes, master int
	books                                   [][8]int
}
type mapping struct {
	pairs [][2]int
	mux   []int
	sub   [][2]int
}
type mode struct {
	large   bool
	mapping int
}

func (r *residue) parse(b *cursor, books []book) bool {
	r.kind = b.read(16)
	r.start = b.read(24)
	r.end = b.read(24)
	r.size = 1 + b.read(24)
	r.classes = 1 + b.read(6)
	r.master = b.read(8)
	if r.kind > 2 || r.master >= len(books) || r.end < r.start {
		return false
	}
	var flags [64]byte
	mask := flags[:r.classes]
	r.books = make([][8]int, r.classes)
	for i := range mask {
		mask[i] = byte(b.read(3))
		if b.flag() {
			mask[i] |= byte(b.read(5)) << 3
		}
	}
	for i, m := range mask {
		for j := 0; j < 8; j++ {
			k := -1
			if m&(1<<j) != 0 {
				k = b.read(8)
				if k >= len(books) || !books[k].hasValues() {
					return false
				}
			}
			r.books[i][j] = k
		}
	}
	return !b.bad
}
func (m *mapping) parse(b *cursor, d *Decoder) bool {
	if b.read(16) != 0 {
		return false
	}
	n := 1
	if b.flag() {
		n += b.read(4)
	}
	if b.flag() {
		m.pairs = make([][2]int, 1+b.read(8))
		w := ilog(d.Channels - 1)
		for i := range m.pairs {
			a, c := b.read(w), b.read(w)
			if a == c || a >= d.Channels || c >= d.Channels {
				return false
			}
			m.pairs[i] = [2]int{a, c}
		}
	}
	if b.read(2) != 0 {
		return false
	}
	m.mux = make([]int, d.Channels)
	if n > 1 {
		for i := range m.mux {
			m.mux[i] = b.read(4)
			if m.mux[i] >= n {
				return false
			}
		}
	}
	m.sub = make([][2]int, n)
	for i := range m.sub {
		b.read(8)
		f, r := b.read(8), b.read(8)
		if f >= len(d.floors) || r >= len(d.residues) {
			return false
		}
		m.sub[i] = [2]int{f, r}
	}
	return !b.bad
}
func (d *Decoder) setup(data []byte) error {
	b := &cursor{data: data}
	budget := 4 << 20
	d.books = make([]book, b.read(8)+1)
	var storage bookStorage
	for i := range d.books {
		if !d.books[i].parse(b, &budget, &storage) {
			return ErrInvalid
		}
	}
	for i := b.read(6) + 1; i > 0; i-- {
		if b.read(16) != 0 {
			return ErrInvalid
		}
	}
	d.floors = make([]floor, b.read(6)+1)
	for i := range d.floors {
		if err := d.floors[i].parse(b, d.books); err != nil {
			return err
		}
	}
	d.residues = make([]residue, b.read(6)+1)
	for i := range d.residues {
		if !d.residues[i].parse(b, d.books) {
			return ErrInvalid
		}
	}
	d.maps = make([]mapping, b.read(6)+1)
	for i := range d.maps {
		if !d.maps[i].parse(b, d) {
			return ErrInvalid
		}
	}
	d.modes = make([]mode, b.read(6)+1)
	for i := range d.modes {
		large := b.flag()
		if b.read(32) != 0 {
			return ErrInvalid
		}
		index := b.read(8)
		if index >= len(d.maps) {
			return ErrInvalid
		}
		d.modes[i] = mode{large, index}
	}
	if !b.flag() || b.bad {
		return ErrInvalid
	}
	return nil
}
