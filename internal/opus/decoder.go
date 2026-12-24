package opus

import (
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2/internal/mdct"
	"github.com/YHQY-Dev/velora/v2/internal/pcm"
	"github.com/YHQY-Dev/velora/v2/packets"
	"math"
)

// Decoder consumes one mapping-family-zero Ogg link. Position includes
// encoder lookahead: both pre-skip and EOS granules use the 48 kHz clock.
type Decoder struct {
	src        *packets.Opus
	speech     *speech // CELT-only music never needs SILK history
	transform  transform
	position   int64
	first      bool
	finalRange uint32 // RFC 6716 test-vector entropy state of the last frame
	gain       float64
	mode       int
	frames     [48][]byte
	inline     [960 * 2 * 2]byte // 20 ms of stereo S16 without a separate allocation
	pcm        []byte
	floating   bool
	pending    []byte
}

func (d *Decoder) PreSkip() uint16 { return d.src.PreSkip }

func New(src *packets.Opus) *Decoder {
	return &Decoder{src: src, first: true, gain: math.Exp2(float64(src.GainQ8) * math.Log2(10) / 5120)}
}
func (d *Decoder) EnableFloat() { d.floating = true }
func (d *Decoder) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for len(d.pending) == 0 {
		packet, err := d.src.Next()
		if err != nil {
			return 0, err
		}
		if err = d.packet(packet); err != nil {
			return 0, err
		}
	}
	n := copy(p, d.pending)
	d.pending = d.pending[n:]
	return n, nil
}

// Checkpoint keeps the synthesis histories, not the packet or PCM buffers.
func (d *Decoder) Checkpoint() func() {
	if len(d.pending) != 0 {
		return nil
	}
	reset := d.src.PageCheckpoint()
	if reset == nil {
		return nil
	}
	if d.first && d.position == 0 {
		// No history to copy at the boundary immediately after OpusTags.
		return func() {
			reset()
			d.pending = nil
			d.first = true
			d.position = 0
			d.mode = 0
			d.speech = nil
			d.transform = transform{plans: d.transform.plans}
		}
	}
	// Leaving CELT resets SILK before it can be used again.
	var voice *speech
	if d.mode != 3 && d.speech != nil {
		v := *d.speech
		voice = &v
	}
	state := d.transform
	state.plans = [4]*mdct.Plan{}
	position, first, mode := d.position, d.first, d.mode
	return func() {
		reset()
		d.pending = nil
		if voice != nil {
			if d.speech == nil {
				d.speech = new(speech)
			}
			*d.speech = *voice
		} else {
			d.speech = nil
		}
		plans := d.transform.plans
		d.transform = state
		d.transform.plans = plans
		d.position, d.first, d.mode = position, first, mode
	}
}

func (d *Decoder) packet(p packets.OpusPacket) error {
	frames, err := p.Frames(d.frames[:0])
	if err != nil || len(frames) == 0 {
		return packets.ErrInvalid
	}
	return d.decodeFrames(p, int(p.Data[0]), frames, nil)
}

// SkipPacket advances predictive state without packing whole discarded
// packets. Keep the suffix of a packet containing the destination.
func (d *Decoder) SkipPacket(remaining int64) (int, error) {
	if remaining <= 0 {
		return 0, nil
	}
	if len(d.pending) != 0 {
		return d.skipPending(remaining), nil
	}
	p, err := d.src.Next()
	if err != nil {
		return 0, err
	}
	if int64(p.Samples) > remaining {
		if err := d.packet(p); err != nil {
			return 0, err
		}
		return d.skipPending(remaining), nil
	}
	frames, err := p.Frames(d.frames[:0])
	if err != nil || len(frames) == 0 {
		return 0, packets.ErrInvalid
	}
	var skipped int
	err = d.decodeFrames(p, int(p.Data[0]), frames, &skipped)
	return skipped, err
}

func (d *Decoder) skipPending(remaining int64) int {
	width := 2 * d.src.Channels
	if d.floating {
		width *= 2
	}
	return skipPCM(&d.pending, width, remaining)
}

func skipPCM(pending *[]byte, width int, remaining int64) int {
	n := len(*pending) / width
	if remaining < int64(n) {
		n = int(remaining)
	}
	*pending = (*pending)[n*width:]
	return n
}

func (d *Decoder) decodeFrames(p packets.OpusPacket, toc int, frames [][]byte, discard *int) error {
	n := p.Samples / len(frames)
	ch := d.src.Channels
	step := 2 * ch
	if d.floating {
		step *= 2
	}
	size := step * p.Samples
	var dst []byte
	if discard == nil {
		if cap(d.pcm) < size {
			if size <= len(d.inline) {
				d.pcm = d.inline[:]
			} else {
				d.pcm = make([]byte, size)
			}
		}
		dst = d.pcm[:size]
	}

	coded := 1 + ((toc >> 2) & 1)
	end := d.position + int64(p.Samples)
	skip := 0
	if d.position < int64(d.src.PreSkip) {
		skip = min(int(int64(d.src.PreSkip)-d.position), p.Samples)
	}
	limit := p.Samples
	if p.Granule >= 0 {
		if d.first && p.Granule > end {
			end = p.Granule
		}
		d.first = false
		if p.EOS {
			if p.Granule > end || end-p.Granule > int64(limit) {
				return packets.ErrInvalid
			}
			limit -= int(end - p.Granule)
		} else if end != p.Granule {
			return packets.ErrInvalid
		}
	}
	for j, f := range frames {
		// CELT-only frames have no SILK or transition output to mix. Keep
		// the transform state but avoid clearing a 46 KiB PCM buffer per frame.
		if discard != nil && toc>>3 >= 16 {
			if err := d.frame(f, toc>>3, coded, n, nil); err != nil {
				return err
			}
			continue
		}
		var out [2][2880]float64
		if err := d.frame(f, toc>>3, coded, n, &out); err != nil {
			return err
		}
		if discard != nil {
			continue
		}
		if ch == 2 {
			if d.floating {
				pcm.FloatStereo(dst[j*n*step:], out[0][:n], out[1][:n], d.gain/32768)
			} else {
				pcm.Stereo(dst[j*n*step:], out[0][:n], out[1][:n], d.gain, false)
			}
			continue
		}
		for i := 0; i < n; i++ {
			v := out[0][i]
			if coded == 2 {
				v = (v + out[1][i]) * .5
			}
			if d.floating {
				binary.LittleEndian.PutUint32(dst[(j*n+i)*step:], math.Float32bits(float32(v*d.gain/32768)))
			} else {
				binary.LittleEndian.PutUint16(dst[(j*n+i)*step:], uint16(int16(math.Round(clip(v*d.gain)))))
			}
		}
	}
	d.position = end
	if discard != nil {
		*discard = limit - min(skip, limit)
	} else {
		d.pending = dst[min(skip, limit)*step : limit*step]
	}
	return nil
}

// A mono coded frame may still have distinct stereo overlap histories.
func (d *Decoder) renderChannels(coded int) int {
	if d.src != nil && d.src.Channels == 2 {
		return 2
	}
	return coded
}

// A redundant CELT frame bridges a mode switch (RFC 6716 §4.5.1.4).
func (d *Decoder) transition(data []byte, cfg, ch, n int, leading bool, out *[2][2880]float64) {
	var y [2][2880]float64
	r := NewRange(data)
	bw := [8]int{17, 17, 21, 21, 21, 21, 25, 29}[cfg/2]
	d.transform.decode(&r, bw, ch, 240, d.renderChannels(ch), &y)
	ch = d.renderChannels(ch)
	d.finalRange ^= r.span
	for c := 0; c < ch; c++ {
		start := n - 120
		if leading {
			copy(out[c][:120], y[c][:120])
			start = 120
		}
		for j, w := range window {
			v := w * w
			if leading {
				v = 1 - v
			}
			out[c][start+j] += v * (y[c][120+j] - out[c][start+j])
		}
	}
}
func (d *Decoder) frame(f []byte, config, ch, n int, out *[2][2880]float64) error {
	d.finalRange = 0
	if len(f) < 2 {
		return nil
	}
	r := NewRange(f)
	render := d.renderChannels(ch)
	mode := 1 + flag(config >= 12) + flag(config >= 16)
	if mode != 3 && (d.mode == 3 || d.speech == nil) {
		if d.speech == nil {
			d.speech = new(speech)
		} else {
			*d.speech = speech{}
		}
	}
	var extra []byte
	leading := false
	if config < 16 {
		d.speech.decode(&r, [4]int{8, 12, 16, 16}[config/4], ch, n, out)
		if render > ch {
			copy(out[1][:n], out[0][:n])
		}
		// Exclude redundant transition data from the shared CELT bit budget.
		if mode == 1 && r.Tell()+17 <= len(f)*8 || mode == 2 && r.Tell()+37 <= len(f)*8 && r.Bit(12) {
			leading = r.Bit(1)
			bytes := len(f) - (r.Tell()+7)/8
			if mode == 2 {
				bytes = 2 + int(r.Uniform(256))
			}
			if r.Tell() > 8*(len(f)-bytes) {
				return packets.ErrInvalid
			}
			r.data = f[:len(f)-bytes]
			extra = f[len(r.data):]
		}
	}
	var prefix [2][240]float64
	if leading {
		d.transition(extra, config, ch, n, true, out)
		for c := 0; c < render; c++ {
			copy(prefix[c][:], out[c][:240])
		}
	}
	if config >= 12 {
		if d.mode != mode {
			d.transform = transform{plans: d.transform.plans}
		}
		d.transform.decode(&r, config, ch, n, render, out)
	}
	if leading && mode == 2 {
		for c := 0; c < render; c++ {
			copy(out[c][:120], prefix[c][:120])
			for j, w := range window {
				out[c][120+j] = prefix[c][120+j] + w*w*(out[c][120+j]-prefix[c][120+j])
			}
		}
	}
	d.mode = mode
	if len(extra) > 0 && !leading {
		d.transform = transform{plans: d.transform.plans}
		d.transition(extra, config, ch, n, false, out)
		d.mode = 3
	}
	d.finalRange ^= r.span
	// SILK-only packets may omit trailing zero octets. Only CELT has
	// a backwards raw-bit stream whose budget must not be exceeded.
	if r.bad || config >= 12 && r.Invalid() {
		return packets.ErrInvalid
	}
	return nil
}
