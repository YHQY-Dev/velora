package opus

import "math"

// History is the pointer-free state at a CELT page boundary. Do not encode
// transform directly: its plans belong to a particular decoder instance.
type History struct {
	Clock          int64
	Sequence, Seed uint32
	Energy         [2][21]float64
	History        [2][2][21]float64
	Overlap        [2][120]float64
	Memory         [2]float64
	Past           [2][1024]float64
	Filters        [2]pitchState
}
type pitchState struct {
	Period, Tap uint16
	Gain        float64
}

func (d *Decoder) SaveHistory(h *History) bool {
	if d.first || d.mode != 3 || len(d.pending) != 0 {
		return false
	}
	seq, ok := d.src.PageSequence()
	if !ok {
		return false
	}
	s := &d.transform
	h.Clock, h.Sequence, h.Seed = d.position, seq, s.seed
	h.Energy, h.History, h.Overlap, h.Memory, h.Past = s.energy, s.history, s.overlap, s.memory, s.past
	for i, f := range [2]comb{s.prev, s.current} {
		h.Filters[i] = pitchState{uint16(f.period), uint16(f.tap), f.gain}
	}
	return true
}

// BindHistory validates every array index before exposing the reset function.
func (d *Decoder) BindHistory(h *History) func() {
	var filters [2]comb
	for i, f := range h.Filters {
		if int(f.Tap) >= len(pitchTaps) || f.Period > 1022 || f.Gain != 0 && f.Period < 15 || math.IsNaN(f.Gain) || f.Gain < 0 || f.Gain > 0.75 {
			return nil
		}
		filters[i] = comb{int(f.Period), int(f.Tap), f.Gain}
	}
	reset := d.src.PageCheckpointAt(h.Sequence)
	if reset == nil {
		return nil
	}
	return func() {
		reset()
		d.position, d.first, d.mode = h.Clock, false, 3
		d.pending, d.speech = nil, nil
		s := &d.transform
		s.energy, s.history, s.overlap, s.memory, s.past = h.Energy, h.History, h.Overlap, h.Memory, h.Past
		s.prev, s.current, s.seed = filters[0], filters[1], h.Seed
	}
}
