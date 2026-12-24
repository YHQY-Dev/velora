package velora_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
	"testing/iotest"

	"github.com/YHQY-Dev/velora/v2"
)

// Test packets are assembled from field values, not external recordings.
type packet struct {
	data []byte
	used int
}

func (p *packet) put(v int64, n int) {
	for i := n - 1; i >= 0; i-- {
		if p.used%8 == 0 {
			p.data = append(p.data, 0)
		}
		p.data[p.used/8] |= byte((v>>i)&1) << (7 - p.used%8)
		p.used++
	}
}
func checksum(data []byte, width int, polynomial uint32) uint32 {
	var c uint32
	for _, v := range data {
		for mask := byte(128); mask != 0; mask >>= 1 {
			carry := c&(1<<(width-1)) != 0
			c <<= 1
			if carry != (v&mask != 0) {
				c ^= polynomial
			}
		}
	}
	return c & ((1 << width) - 1)
}
func frame(index, layout, n int, p packet) []byte {
	h := []byte{0xff, 0xf8, 0x60, byte(layout << 4), byte(index), byte(n - 1)}
	h = append(h, byte(checksum(h, 8, 7)))
	body := append(h, p.data...)
	return binary.BigEndian.AppendUint16(body, uint16(checksum(body, 16, 0x8005)))
}
func stream(channels, depth, total int, frames ...[]byte) []byte {
	s := make([]byte, 42)
	copy(s, "fLaC")
	s[7] = 34
	s[9] = 16
	s[11] = 16
	info := uint64(44100)<<44 | uint64(channels-1)<<41 | uint64(depth-1)<<36 | uint64(total)
	binary.BigEndian.PutUint64(s[18:], info)
	s = append(s, 0x81, 0, 0, 2, 0, 0) // last metadata block: padding
	for _, f := range frames {
		s = append(s, f...)
	}
	return s
}
func constant() []byte {
	var p packet
	p.put(0, 8)
	p.put(-17, 16)
	return stream(1, 16, 16, frame(0, 0, 16, p))
}
func TestOpen(t *testing.T) {
	pcm := bytes.Repeat([]byte{239, 255}, 16)
	for _, data := range [][]byte{waveFile(1, 16, pcm), constant()} {
		d, err := velora.Open(iotest.OneByteReader(bytes.NewReader(data)))
		if err != nil {
			t.Fatal(err)
		}
		if d.Format().Channels != 1 || d.Format().BitsPerSample != 16 {
			t.Fatal(d.Format())
		}
		got, err := io.ReadAll(iotest.OneByteReader(d))
		if err != nil || !bytes.Equal(got, pcm) {
			t.Fatalf("%x: %v", got, err)
		}
	}
	if d, err := velora.Open(bytes.NewBufferString("OggS")); d != nil || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("%v %v", d, err)
	}
	if d, err := velora.Open(bytes.NewBufferString("junk")); d != nil || !errors.Is(err, velora.ErrUnknownFormat) {
		t.Fatalf("%v %v", d, err)
	}
}

func TestFLACPredictions(t *testing.T) {
	// A ramp with first-order fixed prediction, Rice parameter 1 and residual +1.
	var ramp packet
	ramp.put(8+1, 7)
	ramp.put(0, 1)
	ramp.put(-8, 16)
	ramp.put(0, 6)
	ramp.put(1, 4)
	for i := 1; i < 16; i++ {
		ramp.put(2, 3)
	}
	// One LPC coefficient +1, Rice2 escape with zero-bit residuals.
	var hold packet
	hold.put(64, 8)
	hold.put(123, 16)
	hold.put(1, 4)
	hold.put(0, 5)
	hold.put(1, 2)
	hold.put(1, 2)
	hold.put(0, 4)
	hold.put(31, 5)
	hold.put(0, 5)
	src := stream(1, 16, 19, frame(0, 0, 16, ramp), frame(1, 0, 3, hold))
	d, err := velora.OpenFLAC(bytes.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	var want []byte
	for i := -8; i < 8; i++ {
		want = binary.LittleEndian.AppendUint16(want, uint16(i))
	}
	want = append(want, 123, 0, 123, 0, 123, 0)
	got, err := io.ReadAll(d)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("%x != %x: %v", got, want, err)
	}
}

func TestFLACChannels(t *testing.T) {
	for depth := 4; depth <= 32; depth++ {
		for _, layout := range []int{1, 8, 9, 10} {
			var p packet
			l, r := int64(1)<<(depth-1)-1, -(int64(1) << (depth - 1))
			switch layout {
			case 1:
				p.put(2, 8)
				p.put(l, depth)
				p.put(2, 8)
				p.put(r, depth)
			case 8:
				p.put(0, 8)
				p.put(l, depth)
				p.put(0, 8)
				p.put(l-r, depth+1)
			case 9:
				p.put(0, 8)
				p.put(l-r, depth+1)
				p.put(0, 8)
				p.put(r, depth)
			case 10:
				p.put(0, 8)
				p.put(-1, depth)
				p.put(0, 8)
				p.put(l-r, depth+1)
			}
			d, err := velora.Open(bytes.NewReader(stream(2, depth, 1, frame(0, layout, 1, p))))
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(d)
			width := (depth + 7) / 8
			l <<= width*8 - depth
			r <<= width*8 - depth
			if width == 1 {
				l += 128
				r += 128
			}
			a := binary.LittleEndian.AppendUint32(nil, uint32(l))
			b := binary.LittleEndian.AppendUint32(nil, uint32(r))
			want := append(a[:width], b[:width]...)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("depth=%d layout=%d %x != %x: %v", depth, layout, got, want, err)
			}
		}
	}
}
func TestFLACCorruption(t *testing.T) {
	src := constant()
	for i := 0; i < len(src); i++ {
		d, err := velora.Open(bytes.NewReader(src[:i]))
		if err == nil {
			_, err = io.ReadAll(d)
		}
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("cut %d: %v", i, err)
		}
	}
	for _, i := range []int{48, 54, len(src) - 1} {
		bad := bytes.Clone(src)
		bad[i] ^= 1
		d, err := velora.Open(bytes.NewReader(bad))
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(d)
		if len(got) != 0 || !errors.Is(err, velora.ErrInvalidFLAC) {
			t.Fatalf("byte %d: %x %v", i, got, err)
		}
	}
}
func FuzzOpen(f *testing.F) {
	for _, magic := range []string{"tBaK", "MPCK", "TTA1", "DSD ", "FRM8", "caff", ".snd", "riff", "\x1a\x45\xdf\xa3"} {
		f.Add(append([]byte(magic), make([]byte, 64)...))
	}
	f.Add(tinyAPE())
	f.Add(silentWV())
	f.Add(silentVorbis())
	f.Add(aiffFile(24, "NONE", []byte{1, 2, 3, 4, 5, 6}))
	f.Add([]byte{0xff, 0xf1, 0x50, 0x80, 1, 0x1f, 0xfc, 0xe0})
	f.Add([]byte("\x00\x00\x00\x10ftypM4A \x00\x00\x00\x00"))
	f.Add(constant())
	f.Add(impulse(0))
	f.Add(waveFile(1, 8, []byte{1, 2, 3}))
	f.Fuzz(func(t *testing.T, data []byte) {
		if d, e := velora.OpenFloat32(bytes.NewReader(data), velora.WithIndexBudget(1)); e == nil {
			var samples [509]float32
			for j := 0; j < 32; j++ {
				n, e := d.Read(samples[:])
				if n == 0 || e != nil {
					break
				}
			}
			if velora.SeekFrame(d, 0) == nil {
				d.Read(samples[:])
			}
		}
		if d, err := velora.Open(bytes.NewReader(data)); err == nil {
			n, _ := io.CopyN(io.Discard, d, 1<<16)
			if s, ok := d.(velora.SeekableDecoder); ok && n > 0 {
				if s.SeekFrame(n/int64(8*d.Format().Channels)) == nil {
					_, _ = io.CopyN(io.Discard, s, 1024)
				}
			}
		}
	})
}
