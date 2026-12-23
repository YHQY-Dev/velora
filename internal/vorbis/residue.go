package vorbis

// Type 2 shares a single interleaved vector across all bundled channels.
// Types 0 and 1 skip channels whose floors and coupling are inactive.
func (r *residue) decode(b *cursor, books []book, planes [][]float64, live []bool, scratch []byte) {
	if len(planes) == 0 {
		return
	}
	n := len(planes[0])
	streams := len(planes)
	if r.kind == 2 {
		any := false
		for _, v := range live {
			any = any || v
		}
		if !any {
			return
		}
		n *= streams
		streams = 1
	}
	end := r.end
	if end > n {
		end = n
	}
	if end <= r.start {
		return
	}
	parts := (end - r.start) / r.size
	master := &books[r.master]
	step := master.dim
	for pass := 0; pass < 8; pass++ {
		for group := 0; group < parts; group += step {
			if pass == 0 {
				for c := 0; c < streams; c++ {
					if r.kind != 2 && !live[c] {
						continue
					}
					v := master.symbol(b)
					if b.bad {
						return
					}
					for j := step - 1; j >= 0; j-- {
						if group+j < parts {
							scratch[c*parts+group+j] = byte(v % r.classes)
						}
						v /= r.classes
						if v == 0 && group+j >= parts {
							j = parts - group
						}
					}
				}
			}
			for i := group; i < group+step && i < parts; i++ {
				for c := 0; c < streams; c++ {
					if r.kind != 2 && !live[c] {
						continue
					}
					k := r.books[scratch[c*parts+i]][pass]
					if k < 0 {
						continue
					}
					code := &books[k]
					offset := r.start + i*r.size
					vectors := (r.size + code.dim - 1) / code.dim
					if r.kind == 0 {
						vectors = r.size / code.dim
					}
					for j := 0; j < vectors; j++ {
						entry := code.symbol(b)
						if b.bad {
							return
						}
						for l := 0; l < code.dim; l++ {
							value := code.value(entry*code.dim + l)
							index := j*code.dim + l
							if r.kind == 0 {
								index = j + l*vectors
							}
							if index >= r.size {
								break
							}
							index += offset
							if r.kind == 2 {
								planes[index%len(planes)][index/len(planes)] += value
							} else {
								planes[c][index] += value
							}
						}
					}
				}
			}
		}
	}
}
func uncouple(m, a []float64) {
	for i, v := range m {
		w := a[i]
		if v <= 0 {
			w = -w
		}
		if a[i] > 0 {
			a[i] = v - w
		} else {
			m[i], a[i] = v+w, v
		}
	}
}
