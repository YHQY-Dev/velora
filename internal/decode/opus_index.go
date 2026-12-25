package decode

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"runtime"
	"strconv"

	"github.com/YHQY-Dev/velora/v2/internal/mdct"
	"github.com/YHQY-Dev/velora/v2/internal/opus"
	"github.com/YHQY-Dev/velora/v2/packets"
)

var ErrOpusIndex = errors.New("velora: invalid or mismatched Opus index")

// Bump this when changing synthesis math or the serialized state. This is
// a disposable local cache, not a cross-platform interchange format.
var opusIndexMagic = "VOPI\x01" + runtime.GOARCH + "/" + runtime.Version() + "/" + strconv.FormatBool(mdct.Accelerated()) + "\x00"

const maxHistories = 1024
const historyCost = 24 << 10

type opusPoint struct {
	Offset, Frame int64
	State         opus.History
}

var pointSize = binary.Size(opusPoint{})

func indexDecoder(src io.Reader) (*opus.Decoder, int, error) {
	p, err := packets.OpenOpus(src)
	if err != nil {
		return nil, 0, err
	}
	if _, multi := p.Mapping(); multi {
		return nil, 0, ErrUnsupportedOgg
	}
	if _, ok := p.PageSequence(); !ok {
		return nil, 0, ErrUnsupportedOgg
	}
	return opus.New(p), p.Channels, nil
}

func BuildOpusIndex(src io.ReaderAt, size int64, budget int) ([]byte, error) {
	if src == nil || size <= 0 || budget < historyCost {
		return nil, ErrInvalidOption
	}
	limit := budget / historyCost
	if limit > maxHistories {
		limit = maxHistories
	}
	input := io.NewSectionReader(src, 0, size)
	digest := sha256.New()
	op, _, err := indexDecoder(io.TeeReader(input, digest))
	if err != nil {
		return nil, err
	}
	points := make([]*opusPoint, 0, limit)
	var frame, offset int64
	last := -int64(op.PreSkip())
	stride := int64(48000)
	var history opus.History
	for {
		n, e := op.SkipPacket(math.MaxInt64)
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, e
		}
		frame += int64(n)
		if frame-last < stride || !op.SaveHistory(&history) {
			continue
		}
		if len(points) == limit {
			// Retain every second entry, just as in the in-memory seek index.
			for i := 0; i < limit/2; i++ {
				points[i], points[2*i+1] = points[2*i+1], points[i]
			}
			points = points[:limit/2]
			stride *= 2
		}
		offset, _ = input.Seek(0, io.SeekCurrent)
		// Reuse the vacated storage instead of allocating another 19 KiB.
		i := len(points)
		points = points[:i+1]
		if points[i] == nil {
			points[i] = new(opusPoint)
		}
		*points[i] = opusPoint{offset, frame, history}
		last = frame
	}
	offset, _ = input.Seek(0, io.SeekCurrent)
	if offset != size || len(points) == 0 {
		return nil, ErrUnsupportedOgg
	}
	var out bytes.Buffer
	out.Grow(len(opusIndexMagic) + pointSize*len(points) + sha256.Size)
	out.WriteString(opusIndexMagic)
	for _, p := range points {
		if err := binary.Write(&out, binary.LittleEndian, p); err != nil {
			return nil, err
		}
	}
	digest.Write(out.Bytes())
	return digest.Sum(out.Bytes()), nil
}

func OpenIndexedOpus(src io.ReaderAt, size int64, index []byte) (SeekableDecoder, error) {
	if src == nil || size <= 0 {
		return nil, ErrInvalidOption
	}
	n := len(index) - len(opusIndexMagic) - sha256.Size
	if n <= 0 || n%pointSize != 0 || n/pointSize > maxHistories || !bytes.HasPrefix(index, []byte(opusIndexMagic)) {
		return nil, ErrOpusIndex
	}
	input := io.NewSectionReader(src, 0, size)
	digest := sha256.New()
	count, err := io.Copy(digest, input)
	if err != nil {
		return nil, err
	}
	if count != size {
		return nil, io.ErrUnexpectedEOF
	}
	body := index[:len(index)-sha256.Size]
	digest.Write(body)
	if !bytes.Equal(digest.Sum(nil), index[len(body):]) {
		return nil, ErrOpusIndex
	}
	input.Seek(0, io.SeekStart)
	op, ch, err := indexDecoder(input)
	if err != nil {
		return nil, err
	}
	d := &seekOgg{oggStream: &oggStream{src: input, link: &oggLink{op, 48000, ch}}, s: input}
	d.startLink()
	d.index.limit = 1 // immutable after loading; do not grow it during replay
	entries := bytes.NewReader(body[len(opusIndexMagic):])
	for entries.Len() != 0 {
		p := new(opusPoint)
		if err := binary.Read(entries, binary.LittleEndian, p); err != nil {
			return nil, ErrOpusIndex
		}
		prev := d.index.points[len(d.index.points)-1]
		if p.Frame <= prev.position/int64(2*ch) || p.Frame > math.MaxInt64/int64(2*ch) ||
			p.Offset <= prev.offset || p.Offset >= size || p.State.Clock < p.Frame || p.State.Clock > math.MaxInt64-5760 {
			return nil, ErrOpusIndex
		}
		restore := op.BindHistory(&p.State)
		if restore == nil {
			return nil, ErrOpusIndex
		}
		d.index.points = append(d.index.points, checkpoint{position: p.Frame * int64(2*ch), offset: p.Offset, restore: restore})
	}
	return d, nil
}
