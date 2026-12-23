package opus

// All rate accounting is in eighths of a bit. A band below its shape
// threshold can still receive one energy bit for each channel.
func (l *layout) allocate() {
	r, ch, lm := l.r, l.ch, l.lm
	budget := 64 * len(r.data)
	logp := 6
	floor := l.start
	for i := l.start; i < l.end; i++ {
		b := &l.bands[i]
		b.width = (eband5ms[i+1] - eband5ms[i]) << lm
		w := ch * b.width
		b.cap = (cacheCaps50[21*(2*lm+ch-1)+i] + 64) * w >> 2
		step := min(w*8, max(48, w))
		cost := logp
		for b.boost < b.cap && r.frac()+cost*8 < budget && r.Bit(uint(cost)) {
			b.boost += step
			budget -= step
			cost = 1
		}
		if b.boost > 0 {
			floor = i
			logp = max(2, logp-1)
		}
	}
	trim := 5
	if r.frac()+48 <= budget {
		trim = r.model(trimIcdf, 128)
	}
	total := 64*len(r.data) - r.frac() - 1
	l.anti = l.short && lm >= 2 && total >= 8*(lm+2)
	total = max(0, total-8*flag(l.anti))
	skip := 8 * flag(total >= 8)
	total -= skip
	stereo, dual := 0, 0
	if ch == 2 && total >= log2FracTable[l.end-l.start] {
		stereo = log2FracTable[l.end-l.start]
		total -= stereo
		dual = 8 * flag(total >= 8)
		total -= dual
	}
	for i := l.start; i < l.end; i++ {
		b := &l.bands[i]
		b.threshold = max(ch*8, 3*b.width>>1)
		b.trim = (ch * b.width * (trim - 5 - lm) * (l.end - i - 1) * 8 >> 6) - 8*ch*flag(b.width == 1)
	}
	// Bracket the budget by adjacent rate curves and interpolate in 1/64 steps.
	lo, hi := 0, 11
	for hi-lo > 1 {
		mid := (hi + lo) / 2
		if l.curve(mid, 0) <= total {
			lo = mid
		} else {
			hi = mid
		}
	}
	fraction := 0
	for bit := 32; bit != 0; bit >>= 1 {
		if l.curve(lo, fraction+bit) <= total {
			fraction += bit
		}
	}
	spent := l.curve(lo, fraction)
	l.coded = l.end
	for l.coded > l.start {
		j := l.coded - 1
		if j <= floor {
			total += skip
			break
		}
		b := &l.bands[j]
		bins := eband5ms[l.coded] - eband5ms[l.start]
		left := max(0, total-spent)
		width := eband5ms[j+1] - eband5ms[j]
		share := b.bits + left/bins*width + max(0, left%bins-bins+width)
		if share >= max(b.threshold, 8*(ch+1)) {
			if r.Bit(1) {
				break
			}
			spent += 8
			share -= 8
		}
		spent -= b.bits
		if stereo != 0 {
			spent -= stereo
			stereo = log2FracTable[j-l.start]
			spent += stereo
		}
		b.bits = 8 * ch * flag(share >= 8*ch)
		spent += b.bits
		l.coded--
	}
	if stereo > 0 {
		l.intensity = l.start + int(r.Uniform(uint32(l.coded-l.start+1)))
	}
	if l.intensity <= l.start {
		total += dual
	} else if dual != 0 {
		l.dual = r.Bit(1)
	}
	left := max(0, total-spent)
	n := eband5ms[l.coded] - eband5ms[l.start]
	for i := l.start; i < l.coded; i++ {
		w := eband5ms[i+1] - eband5ms[i]
		l.bands[i].bits += w*(left/n) + clamp(left%n-(eband5ms[i]-eband5ms[l.start]), 0, w)
	}
	l.divide()

}
func (l *layout) point(i, row int) int {
	b := l.bands[i]
	if row > 10 {
		return max(0, b.cap+b.trim) + b.boost
	}
	x := l.ch * b.width * bandAllocation[row*21+i] >> 2
	if x > 0 {
		x = max(0, x+b.trim)
	}
	if row != 0 {
		x += b.boost
	}
	return x
}
func (l *layout) curve(row, f int) int {
	sum := 0
	above := false
	for i := l.end - 1; i >= l.start; i-- {
		b := &l.bands[i]
		x := l.point(i, row)
		x += max(0, l.point(i, row+1)-x) * f >> 6
		if above || x >= b.threshold {
			above = true
			b.bits = min(x, b.cap)
		} else {
			b.bits = l.ch * 8 * flag(x >= l.ch*8)
		}
		sum += b.bits
	}
	return sum
}
func (l *layout) divide() {
	ch := l.ch
	carry := 0
	for i := l.start; i < l.coded; i++ {
		b := &l.bands[i]
		size := b.bits + carry
		extra := max(0, size-b.cap)
		size -= extra
		if b.width == 1 {
			extra += max(0, size-ch*8)
			size = min(size, ch*8)
			b.priority = 1
		} else {
			d := ch*b.width + flag(ch == 2 && b.width > 2 && !l.dual && i < l.intensity)
			log := logn400[i] + l.lm*8
			offset := (d * log >> 1) - d*21
			if b.width == 2 {
				offset += d * 2
			}
			if size+offset < d*16 {
				offset += d * log >> 2
			} else if size+offset < d*24 {
				offset += d * log >> 3
			}
			b.fine = min(8, min(size/(ch*8), max(0, (size+offset+d*4)/(d*8))))
			b.priority = flag(b.fine*d*8 >= size+offset)
			size -= b.fine * ch * 8
		}
		if extra > 0 {
			more := min(extra/(ch*8), 8-b.fine)
			b.fine += more
			b.priority = flag(more*8*ch >= extra-carry)
			extra -= more * 8 * ch
		}
		carry = extra
		b.bits = size
	}
	l.balance = carry
	for i := l.coded; i < l.end; i++ {
		b := &l.bands[i]
		b.fine = b.bits / (ch * 8)
		b.bits = 0
		b.priority = flag(b.fine < 1)
	}
}
