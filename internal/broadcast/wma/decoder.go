// Package wma decodes Windows Media Audio 1 and 2.
package wma

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"math/bits"

	"github.com/YHQY-Dev/velora/v2/internal/broadcast"
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"github.com/YHQY-Dev/velora/v2/internal/mdct"
)

const (
	usesVLC       = 1
	usesReservoir = 2
	variableBlock = 4
)

type band struct {
	start int
	end   int
}

type blockShape struct {
	size   int
	bands  []band
	high   []band
	window []float32
	plan   *mdct.Plan
}

type channelState struct {
	exponents []float64
	scaleSize int
	maximum   float64
	codes     []int
	noisy     []bool
	gains     []int
	spectrum  []float64
	overlap   []float32
}

// Decoder accepts one complete WMA superframe at a time.
type Decoder struct {
	format     audio.Format
	version    int
	frameBits  int
	align      int
	flags      uint16
	offsetBits int
	bookPair   int
	noiseTop   float64
	noiseGain  float64
	noiseAt    int
	carry      carryBits

	shapes                    []blockShape
	selector                  int
	prior, current, following int
	resetWindow               bool
	channels                  []channelState
	pcm                       [][]float32
	wave                      []float64
	priming                   int
	flushed                   bool
}

func malformed(message string, args ...any) error {
	return fmt.Errorf("WMA: "+message, args...)
}

func unsupported(message string, args ...any) error {
	return fmt.Errorf("%w: WMA: %s", fault.Unsupported, fmt.Sprintf(message, args...))
}

// Open configures a decoder from a WAVEFORMATEX and its codec-specific bytes.
func Open(config []byte) (*Decoder, error) { return parse(config, true) }
func Inspect(config []byte) (audio.Format, error) {
	d, e := parse(config, false)
	if e != nil {
		return audio.Format{}, e
	}
	return d.format, nil
}
func parse(config []byte, decode bool) (*Decoder, error) {
	if len(config) < 18 {
		return nil, io.ErrUnexpectedEOF
	}
	le := binary.LittleEndian
	version := int(le.Uint16(config)) - 0x015f
	channels := int(le.Uint16(config[2:]))
	rate := le.Uint32(config[4:])
	byteRate := le.Uint32(config[8:])
	align := int(le.Uint16(config[12:]))
	if (version != 1 && version != 2) || channels < 1 || channels > 2 ||
		rate < 8000 || rate > 48000 {
		return nil, unsupported("format 0x%04x at %d Hz with %d channels", le.Uint16(config), rate, channels)
	}
	if align == 0 || byteRate == 0 {
		return nil, malformed("invalid WAVEFORMATEX byte rate or block alignment")
	}
	extra := int(le.Uint16(config[16:]))
	if extra > len(config)-18 {
		return nil, io.ErrUnexpectedEOF
	}
	var flags uint16
	if extra >= 2+2*version {
		flags = le.Uint16(config[18+2*version:])
		if version == 2 && flags == 0x000d {
			flags &^= variableBlock
		}
	}
	if version == 1 && flags&variableBlock != 0 {
		return nil, unsupported("variable block lengths in version 1")
	}

	frameBits := 11
	switch {
	case rate <= 16000:
		frameBits = 9
	case rate <= 22050 || version == 1 && rate <= 32000:
		frameBits = 10
	}
	n := 1 << frameBits
	baseRate := float64(byteRate) * 8 / (float64(rate) * float64(channels))
	stereoRate := baseRate
	if channels == 2 {
		stereoRate *= 1.6
	}
	pair := 2
	if rate >= 32000 {
		switch {
		case stereoRate < 0.72:
			pair = 0
		case stereoRate < 1.16:
			pair = 1
		}
	}
	shapeCount := 1
	if flags&variableBlock != 0 {
		shorter := int(flags>>3&3) + 1
		if uint64(byteRate)*8 >= uint64(32000*channels) {
			shorter += 2
		}
		shapeCount += min(shorter, frameBits-7)
	}
	offsetBits := bits.Len64(uint64(math.Round(baseRate*float64(n)/8))) + 4
	if flags&usesReservoir != 0 && offsetBits > 27 {
		return nil, unsupported("bit reservoir offset width %d", offsetBits)
	}

	format := audio.Format{RateHz: int(rate), Layout: audio.Layout(channels)}
	if !decode {
		return &Decoder{format: format}, nil
	}
	d := &Decoder{
		format:  format,
		version: version, flags: flags, align: align, frameBits: frameBits,
		offsetBits: offsetBits, bookPair: pair,
		noiseTop:  noiseBoundary(version, int(rate), baseRate, stereoRate),
		noiseGain: 0.04,
		shapes:    make([]blockShape, shapeCount), selector: bits.Len(uint(shapeCount - 1)),
		resetWindow: true, channels: make([]channelState, channels),
		pcm: make([][]float32, channels), wave: make([]float64, 2*n),
	}
	if flags&usesVLC != 0 {
		d.noiseGain = 0.02
	}
	for i := range d.shapes {
		d.shapes[i] = d.makeShape(i)
		d.shapes[i].plan = mdct.New(d.shapes[i].size)
	}
	for i := range d.channels {
		d.channels[i] = channelState{
			exponents: make([]float64, n), codes: make([]int, n),
			spectrum: make([]float64, n), overlap: make([]float32, 2*n),
			noisy: make([]bool, 25), gains: make([]int, 25),
		}
	}
	return d, nil
}

// PCMFormat describes the native decoded stream.
func (d *Decoder) PCMFormat() audio.Format { return d.format }

// Fixed frames refresh their exponents and need only one frame of overlap.
// Reservoir and variable-window streams require more history; replay those.
func (d *Decoder) NoiseState() (uint64, bool) {
	return uint64(d.noiseAt), d.flags&usesReservoir == 0 && d.selector == 0
}
func (d *Decoder) ResetFixed(noise uint64, preroll bool) {
	d.noiseAt = int(noise)
	d.flushed = false
	d.priming = 0
	if preroll {
		d.priming = 1
	}
	for _, ch := range d.channels {
		clear(ch.overlap)
	}
}

// Decode decodes one ASF media object and emits every complete PCM frame.
// The planes are borrowed for the duration of the callback.
func (d *Decoder) Decode(data []byte, emit func([][]float32) error) error {
	if len(data) != d.align {
		return malformed("superframe has %d bytes, expected %d", len(data), d.align)
	}
	r := packetBits(data)
	if d.flags&usesReservoir == 0 {
		return d.decodeFrame(&r, emit)
	}

	r.Int(4)
	frames := r.Int(4)
	offset := r.Int(d.offsetBits)
	if r.Err != nil || offset > r.End-r.Pos {
		return io.ErrUnexpectedEOF
	}
	if d.carry.size != 0 {
		if frames == 0 {
			return d.carry.append(&r, r.End-r.Pos)
		}
		if err := d.carry.append(&r, offset); err != nil {
			return err
		}
		joined := bitReader{Data: d.carry.data, End: d.carry.size}
		if err := d.decodeFrame(&joined, emit); err != nil {
			return err
		}
		d.carry.clear()
	} else {
		if frames == 0 {
			return malformed("continuation without a preceding superframe")
		}
		r.Pos += offset
	}
	d.resetWindow = true
	for i := 1; i < frames; i++ {
		if err := d.decodeFrame(&r, emit); err != nil {
			return err
		}
	}
	return d.carry.append(&r, r.End-r.Pos)
}

// Drain emits the last completed overlap. The final bit reservoir fragment
// carries no complete frame.
func (d *Decoder) Drain(emit func([][]float32) error) error {
	if d.priming < 2 || d.flushed {
		return nil
	}
	d.flushed = true
	return d.emit(emit)
}

func (d *Decoder) decodeFrame(r *bitReader, emit func([][]float32) error) error {
	n := 1 << d.frameBits
	for pos := 0; pos < n; {
		if err := d.readWindowSizes(r); err != nil {
			return err
		}
		shape := d.shapes[d.current]
		if shape.size > n-pos {
			return malformed("block lengths exceed the frame size")
		}
		if err := d.decodeBlock(r, shape, pos); err != nil {
			return err
		}
		pos += shape.size
	}
	// Skip transform priming and the WMA Standard encoder delay. Drain
	// returns the final overlap, matching the ASF presentation timeline.
	if d.priming < 2 {
		d.priming++
		d.roll()
		return nil
	}
	return d.emit(emit)
}

func (d *Decoder) emit(emit func([][]float32) error) error {
	n := 1 << d.frameBits
	for i, channel := range d.channels {
		d.pcm[i] = channel.overlap[:n:n]
	}
	err := emit(d.pcm)
	d.roll()
	return err
}

func (d *Decoder) roll() {
	n := 1 << d.frameBits
	for _, channel := range d.channels {
		copy(channel.overlap[:n], channel.overlap[n:])
		clear(channel.overlap[n:])
	}
}

func (d *Decoder) readWindowSizes(r *bitReader) error {
	if d.selector == 0 {
		return nil
	}
	if d.resetWindow {
		d.prior = r.Int(d.selector)
		d.current = r.Int(d.selector)
		d.resetWindow = false
	} else {
		d.prior, d.current = d.current, d.following
	}
	d.following = r.Int(d.selector)
	if max(max(d.prior, d.current), d.following) >= len(d.shapes) {
		return malformed("invalid window size selector")
	}
	return r.Err
}

func (d *Decoder) decodeBlock(r *bitReader, shape blockShape, pos int) error {
	midSide := len(d.channels) == 2 && r.Int(1) != 0
	var coded [2]bool
	for c := range d.channels {
		coded[c] = r.Int(1) != 0
		clear(d.channels[c].spectrum[:shape.size])
	}
	if !coded[0] && !coded[1] {
		if r.Err != nil {
			return r.Err
		}
		d.synthesize(shape, pos)
		return nil
	}
	total := 1
	for {
		part := r.Int(7)
		total += part
		if total > 512 {
			return malformed("block gain exceeds 512")
		}
		if part != 127 {
			break
		}
	}
	d.readNoise(r, shape, coded)
	if err := d.readExponents(r, shape, coded); err != nil {
		return err
	}
	for i := range d.channels {
		if coded[i] {
			book := 2 * d.bookPair
			if midSide && i == 1 {
				book++
			}
			if err := d.readCoefficients(r, shape, &d.channels[i], book, total); err != nil {
				return err
			}
			d.reconstruct(shape, &d.channels[i], total)
		}
		if d.version == 1 && len(d.channels) == 2 {
			r.Align()
		}
	}
	if r.Err != nil {
		return r.Err
	}
	if midSide {
		left, right := d.channels[0].spectrum, d.channels[1].spectrum
		for i := 0; i < int(shape.size); i++ {
			left[i], right[i] = left[i]+right[i], left[i]-right[i]
		}
	}
	d.synthesize(shape, pos)
	return nil
}

func (d *Decoder) synthesize(shape blockShape, pos int) {
	previous, next := d.shapes[d.prior], d.shapes[d.following]
	n := shape.size
	at := (1<<d.frameBits-n)/2 + pos
	wave := d.wave[:2*n]
	left, right := min(n, previous.size), min(n, next.size)
	leftEdge, rightEdge := (n-left)/2, (n-right)/2
	leftWindow, rightWindow := shape.window, shape.window
	if previous.size < n {
		leftWindow = previous.window
	}
	if next.size < n {
		rightWindow = next.window
	}
	for _, channel := range d.channels {
		shape.plan.Inverse(channel.spectrum[:n], wave)
		for i := leftEdge; i < leftEdge+left; i++ {
			sample := timeSample(wave[i])
			channel.overlap[at+i] += sample * leftWindow[i-leftEdge]
		}
		for i := leftEdge + left; i < n; i++ {
			channel.overlap[at+i] = timeSample(wave[i])
		}
		for i := 0; i < int(rightEdge); i++ {
			channel.overlap[at+n+i] = timeSample(wave[n+i])
		}
		for i := rightEdge; i < rightEdge+right; i++ {
			sample := timeSample(wave[n+i])
			channel.overlap[at+n+i] = sample * rightWindow[right-1-i+rightEdge]
		}
		clear(channel.overlap[at+n+rightEdge+right : at+2*n])
	}
}

// WMA spectra use inverted polarity and signed 16-bit units.
func timeSample(x float64) float32 { return float32(x * (-1.0 / 32768)) }
