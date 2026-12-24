package flac

import (
	"bufio"
	"bytes"
	"io"
)

// CanSkipPacket requires an exact frame boundary and enough headroom for
// the largest possible next frame. Ogg supplies one FLAC frame per packet.
func (r *Reader) CanSkipPacket(remaining int64) bool {
	return remaining >= int64(r.maxBlock) && len(r.pending) == 0 && r.src.Buffered() == 0 && r.terminal == nil && !r.short
}

// SkipPacket trusts the enclosing Ogg page CRC for skipped payloads.
func (r *Reader) SkipPacket(packet, src io.Reader) (int, error) {
	r.src.Reset(packet)
	defer r.src.Reset(src)
	n, _, err := r.header(&bitReader{src: &r.src})
	if err != nil {
		return 0, err
	}
	if n > r.maxBlock || r.total != 0 && r.decoded+uint64(n) > r.total {
		return 0, ErrInvalid
	}
	r.decoded += uint64(n)
	r.frames++
	r.short = n < r.minBlock || (!r.variable && n < r.maxBlock)
	return n, nil
}

// PageCheckpoint is used only when an Ogg packet and a FLAC frame end
// together. No decoded samples or buffered input are retained.
func (r *Reader) PageCheckpoint(src io.Reader, reset func()) func() {
	if len(r.pending) != 0 || r.src.Buffered() != 0 || r.terminal != nil {
		return nil
	}
	frames, decoded, variable, short := r.frames, r.decoded, r.variable, r.short
	return func() {
		reset()
		r.src.Reset(src)
		r.frames, r.decoded, r.variable, r.short = frames, decoded, variable, short
		r.pending = nil
		r.terminal = nil
	}
}

// locate narrows a fixed-block stream by byte offset. A sync word is only
// a hint: validate its frame number, format and CRC-8 before using it.
// The normal decoder still verifies CRC-16 before returning any PCM.
func (r *Reader) locate(best checkpoint, target uint64, end int64) checkpoint {
	src := r.index.source
	if end == 0 {
		var err error
		end, err = src.Seek(0, io.SeekEnd)
		if err != nil {
			return best
		}
	}
	if end <= best.offset {
		return best
	}
	scan := &r.index.probe
	if scan.Size() == 0 {
		scan = &r.src
	}
	// A fixed-block header is at most 15 bytes. Parse a bounded view
	// without disturbing the scan on false syncs or rereading the file.
	var view bytes.Reader
	scratch := bufio.NewReaderSize(&view, 16)
	low := best.offset
	for tries := 0; tries < 32 && end-low > 4096; tries++ {
		mid := low + (end-low)/2
		if _, err := src.Seek(mid, io.SeekStart); err != nil {
			break
		}
		scan.Reset(src)
		pos := mid
		found := false
		for pos-mid < 1<<20 && pos < end {
			part, e := scan.ReadSlice(255)
			pos += int64(len(part))
			if e != nil {
				if len(part) > 0 {
					continue
				}
				break
			}
			peek, _ := scan.Peek(14)
			if len(peek) < 5 || peek[0] != 0xf8 {
				continue
			}
			at := pos - 1
			view.Reset(peek)
			scratch.Reset(&view)
			b := bitReader{src: scratch, cache: 255, left: 8}
			h := frameHeader{b: &b}
			h.word()
			h.word()
			num, ok := h.number(false)
			if ok && b.err == nil && num > best.frame {
				view.Reset(peek)
				scratch.Reset(&view)
				probe := Reader{Rate: r.Rate, Channels: r.Channels, Depth: r.Depth, frames: num}
				n, _, e := probe.header(&bitReader{src: scratch, cache: 255, left: 8})
				sample := num * uint64(r.maxBlock)
				if e == nil && n <= r.maxBlock && (r.total == 0 || sample+uint64(n) <= r.total) {
					if sample <= target {
						best = checkpoint{at, num, sample}
						low = at
						if target-sample < uint64(r.maxBlock) {
							return best
						}
					} else {
						end = mid
					}
					found = true
					break
				}
			}
		}
		if !found {
			end = mid
		}
	}
	return best
}
