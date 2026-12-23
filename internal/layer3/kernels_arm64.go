//go:build !purego

package layer3

//go:noescape
func rotateNEON(x *[576]float64, n int, m *[2][8]float64)

func antiAlias(x *[576]float64, n int) { rotateNEON(x, n, &rotation) }

//go:noescape
func floatNEON(x *[2][576]float64, channels int, dst *float32)

func packFloat(x *[2][576]float64, channels int, dst []float32) { floatNEON(x, channels, &dst[0]) }

//go:noescape
func packNEON(x *[2][576]float64, channels int, dst *byte)

//go:noescape
func foldedNEON(a, b *[9]float64, y *[19]float64, m *[9][16]float64)

func pack(x *[2][576]float64, channels int, dst []byte) { packNEON(x, channels, &dst[0]) }
func dct16(a, b *[9]float64, y *[19]float64)            { foldedNEON(a, b, y, &folded) }

//go:noescape
func matrix(m *[16][16]float64, x, y *[16]float64)

//go:noescape
func windowNEON(h *[16][64]float64, head int, y *[32]float64, w *[16][32]float64)

// Route the reflected transform directly to the slot matrix. Read both
// old overlap values before replacing them with the next reversed pair.
func renderLong(x *[576]float64, prev *[32][18]float64, slots *[18][32]float64, block, bands int) bool {
	w := &window[block]
	for s := 0; s < bands; s++ {
		var y [19]float64
		longCoefficients(x[18*s:18*s+18], &y)
		p := &prev[s]
		for i := 0; i < 9; i++ {
			a, b := y[8-i]+y[9-i], y[9+i]+y[10+i]
			l, r := b*w[i]+p[i], -b*w[17-i]+p[17-i]
			if s&1 != 0 {
				if i&1 != 0 {
					l = -l
				} else {
					r = -r
				}
			}
			slots[i][s], slots[17-i][s] = l, r
			p[i], p[17-i] = -a*w[18+i], -a*w[35-i]
		}
	}
	return true
}

func accumulate(h *[16][64]float64, head int, y *[32]float64) {
	windowNEON(h, head, y, &synthesisWindow)
}
