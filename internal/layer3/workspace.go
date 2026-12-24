package layer3

import "sync"

// A forward-only reader cannot seek after a terminal Read. Recycle just
// its pointer-free synthesis storage, never the reader or its source.
type monoPCM struct {
	history [1]filter
	output  [2304]byte
}
type stereoPCM struct {
	history [2]filter
	output  [4608]byte
}

var monoBuffers = sync.Pool{New: func() any { return new(monoPCM) }}
var stereoBuffers = sync.Pool{New: func() any { return new(stereoPCM) }}

func (r *Reader) acquirePCM() {
	if r.Channels == 1 {
		w := monoBuffers.Get().(*monoPCM)
		r.workspace, r.filters, r.pcm = w, w.history[:], w.output[:]
	} else {
		w := stereoBuffers.Get().(*stereoPCM)
		r.workspace, r.filters, r.pcm = w, w.history[:], w.output[:]
	}
}

func (r *Reader) releasePCM() {
	// Reset the overlap and window before handing the storage to another
	// stream. Every exposed output sample is overwritten by pack.
	for i := range r.filters {
		r.filters[i] = filter{}
	}
	w := r.workspace
	r.workspace, r.filters, r.pcm, r.ready = nil, nil, nil, nil
	if r.Channels == 1 {
		monoBuffers.Put(w)
	} else {
		stereoBuffers.Put(w)
	}
}
