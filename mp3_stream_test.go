package velora_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"github.com/YHQY-Dev/velora/v2"
	"io"
	"testing"
	"testing/iotest"
)

func taggedMP3(tag string, frames int) []byte {
	data := impulse(-1)
	p := data[21:]
	copy(p, tag)
	binary.BigEndian.PutUint32(p[4:], 15)
	binary.BigEndian.PutUint32(p[8:], uint32(frames))
	binary.BigEndian.PutUint32(p[12:], uint32(417*(frames+1)))
	ext := p[120:]
	copy(ext, "LAME3.100")
	ext[21], ext[22], ext[23] = 36, 3, 0 // delay 576, padding 768
	for i := 0; i < frames; i++ {
		data = append(data, impulse(i%18)...)
	}
	return data
}
func TestMP3GaplessSeek(t *testing.T) {
	for _, tag := range []string{"Xing", "Info"} {
		data := taggedMP3(tag, 76)
		raw, err := velora.OpenMP3(bytes.NewReader(data[417:]))
		if err != nil {
			t.Fatal(err)
		}
		pcm, err := io.ReadAll(raw)
		if err != nil {
			t.Fatal(err)
		}
		want := pcm[2*(576+529) : len(pcm)-2*(768-529)]
		stream, err := velora.OpenMP3(iotest.OneByteReader(bytes.NewReader(data)))
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := stream.(velora.SeekableDecoder); ok {
			t.Fatal("seekable pipe")
		}
		m := stream.Metadata()
		if !m.Gapless || m.Tag != tag || m.Frames != 76 || m.Encoder != "LAME3.100" || m.Bytes != uint32(len(data)) {
			t.Fatal(m)
		}
		got, err := io.ReadAll(stream)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatal(tag, len(got), err)
		}
		src := bytes.NewReader(append([]byte("offset"), data...))
		src.Seek(6, io.SeekStart)
		d, err := velora.Open(src)
		if err != nil {
			t.Fatal(err)
		}
		s := d.(velora.SeekableDecoder)
		end := int64(len(want) / 2)
		for _, at := range []int64{end, 0, 1, 47, 46, 32 * 1152, 33*1152 + 49, 65 * 1152, 64*1152 - 1, end - 1, 3} {
			if err := s.SeekFrame(at); err != nil {
				t.Fatal(at, err)
			}
			got, err := io.ReadAll(io.LimitReader(s, 3501))
			hi := at*2 + 3501
			if hi > end*2 {
				hi = end * 2
			}
			if err != nil || !bytes.Equal(got, want[at*2:hi]) {
				t.Fatal(at, err)
			}
		}
		for _, at := range []int64{-1, end + 1, 1<<63 - 1} {
			if !errors.Is(s.SeekFrame(at), velora.ErrFrameRange) {
				t.Fatal(at)
			}
		}
		cut, err := velora.OpenMP3(bytes.NewReader(data[:len(data)-417]))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.Copy(io.Discard, cut); err != io.ErrUnexpectedEOF {
			t.Fatal(err)
		}
	}
}
func TestMP3VBRI(t *testing.T) {
	tag := impulse(-1)
	p := tag[36:]
	copy(p, "VBRI")
	p[5] = 1
	binary.BigEndian.PutUint32(p[10:], 834)
	binary.BigEndian.PutUint32(p[14:], 1)
	d, err := velora.OpenMP3(bytes.NewReader(append(tag, impulse(1)...)))
	if err != nil {
		t.Fatal(err)
	}
	if m := d.Metadata(); m.Tag != "VBRI" || m.Bytes != 834 || m.Frames != 1 || m.Gapless {
		t.Fatal(m)
	}
	if n, err := io.Copy(io.Discard, d); err != nil || n != 2304 {
		t.Fatal(n, err)
	}
}

func TestMP3LowRates(t *testing.T) {
	for _, v := range []byte{0, 2} {
		for i, rate := range []int{22050, 24000, 16000} {
			if v == 0 {
				rate /= 2
			}
			for _, channels := range []int{1, 2} {
				frame := make([]byte, 72000*80/rate)
				copy(frame, []byte{255, 0xe3 | v<<3, 144 | byte(i)<<2, 0})
				if channels == 1 {
					frame[3] = 192
				}
				d, err := velora.OpenMP3(bytes.NewReader(frame))
				if err != nil {
					t.Fatal(err)
				}
				if d.Format().SampleRate != rate || d.Format().Channels != channels {
					t.Fatal(d.Format())
				}
				pcm, err := io.ReadAll(d)
				if err != nil || !bytes.Equal(pcm, make([]byte, 1152*channels)) {
					t.Fatal(rate, err)
				}
			}
		}
	}
}
