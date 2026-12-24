package tests

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"testing/iotest"

	"github.com/YHQY-Dev/velora/v2"
	"github.com/YHQY-Dev/velora/v2/packets"
)

// Use bit-at-a-time CRC here, independent of the reader's table.
func page(seq uint32, flags byte, granule uint64, packets ...[]byte) []byte {
	h := make([]byte, 27)
	copy(h, "OggS")
	h[5] = flags
	binary.LittleEndian.PutUint64(h[6:], granule)
	binary.LittleEndian.PutUint32(h[18:], seq)
	for _, p := range packets {
		n := len(p)
		for n >= 255 {
			h = append(h, 255)
			n -= 255
		}
		h = append(h, byte(n))
	}
	h[26] = byte(len(h) - 27)
	for _, p := range packets {
		h = append(h, p...)
	}
	var crc uint32
	for _, v := range h {
		crc ^= uint32(v) << 24
		for i := 0; i < 8; i++ {
			top := crc >> 31
			crc = crc<<1 ^ top*0x04c11db7
		}
	}
	binary.LittleEndian.PutUint32(h[22:], crc)
	return h
}

type lsb struct {
	data []byte
	n    int
}

func (w *lsb) put(v, n int) {
	for i := 0; i < n; i++ {
		if w.n%8 == 0 {
			w.data = append(w.data, 0)
		}
		w.data[w.n/8] |= byte(v>>i&1) << (w.n % 8)
		w.n++
	}
}
func silentVorbis() []byte {
	id := make([]byte, 30)
	copy(id, "\x01vorbis")
	id[11] = 1
	binary.LittleEndian.PutUint32(id[12:], 44100)
	id[28], id[29] = 0x66, 1
	var w lsb
	w.put(0, 8)
	w.put(0x564342, 24)
	w.put(1, 16)
	w.put(2, 24)
	w.put(0, 2+10+4) // two 1-bit codes, no lookup
	w.put(0, 6+16)
	w.put(0, 6)
	w.put(1, 16)
	w.put(0, 5+2+4) // floor 1 without partitions
	w.put(0, 6+16+24*3+6+8+4)
	w.put(0, 6+16+1+1+2+24)
	w.put(0, 6+1+32+8)
	w.put(1, 1)
	setup := append([]byte("\x05vorbis"), w.data...)
	comment := append([]byte("\x03vorbis"), make([]byte, 8)...)
	comment = append(comment, 1)
	return bytes.Join([][]byte{page(0, 2, 0, id), page(1, 0, 0, comment, setup), page(2, 4, 59, []byte{0}, []byte{0}, []byte{0})}, nil)
}
func TestOggVorbis(t *testing.T) {
	data := silentVorbis()
	d, err := velora.Open(iotest.OneByteReader(bytes.NewReader(data)))
	if err != nil {
		t.Fatal(err)
	}
	if d.Format() != (velora.PCMFormat{SampleRate: 44100, Channels: 1, BitsPerSample: 16}) {
		t.Fatal(d.Format())
	}
	p, err := io.ReadAll(iotest.OneByteReader(d))
	if err != nil || !bytes.Equal(p, make([]byte, 118)) {
		t.Fatalf("%d: %v", len(p), err)
	}
	data[len(data)-1] ^= 4
	d, err = velora.OpenOgg(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if n, e := io.Copy(io.Discard, d); n != 0 || !errors.Is(e, velora.ErrInvalidOgg) {
		t.Fatal(n, e)
	}
}
func autoOpen(src io.Reader) (velora.Decoder, error) { return velora.Open(src) }
func TestOggSeekLinks(t *testing.T) {
	data := silentVorbis()
	joined := append(append([]byte("prefix"), data...), data...)
	for _, open := range []func(io.Reader) (velora.Decoder, error){autoOpen, velora.OpenOgg} {
		src := bytes.NewReader(joined)
		src.Seek(6, io.SeekStart)
		d, e := open(src)
		if e != nil {
			t.Fatal(e)
		}
		s := d.(velora.SeekableDecoder)
		for _, i := range []int64{58, 59, 60, 117, 118, 0, 42} {
			if e = s.SeekFrame(i); e != nil {
				t.Fatal(i, e)
			}
			n, e := io.Copy(io.Discard, s)
			if e != nil || n != (118-i)*2 {
				t.Fatal(i, n, e)
			}
		}
		for _, i := range []int64{-1, 119, 1 << 62} {
			if e = s.SeekFrame(i); e != velora.ErrFrameRange {
				t.Fatal(i, e)
			}
		}
	}
}

func TestOpusTrimAndReplay(t *testing.T) {
	head := append([]byte("OpusHead"), 1, 2, 56, 1, 128, 187, 0, 0, 0, 0, 0)
	tags := append([]byte("OpusTags"), make([]byte, 8)...)
	link := bytes.Join([][]byte{page(0, 2, 0, head), page(1, 0, 0, tags), page(2, 4, 900, []byte{248, 255, 254})}, nil)
	for _, open := range []func(io.Reader) (velora.Decoder, error){autoOpen, velora.OpenOgg} {
		d, e := open(bytes.NewReader(bytes.Repeat(link, 2)))
		if e != nil {
			t.Fatal(e)
		}
		if d.Format() != (velora.PCMFormat{SampleRate: 48000, Channels: 2, BitsPerSample: 16}) {
			t.Fatal(d.Format())
		}
		for _, target := range []int64{0, 600, 1, 1176} {
			if e = d.(velora.SeekableDecoder).SeekFrame(target); e != nil {
				t.Fatal(e)
			}
			v, e := io.ReadAll(d)
			if e != nil || !bytes.Equal(v, make([]byte, (1176-target)*4)) {
				t.Fatal(target, len(v), e)
			}
		}
	}
}
func TestOpusLongStream(t *testing.T) {
	if testing.Short() {
		t.Skip("five-minute stream")
	}
	var input bytes.Buffer
	head := append([]byte("OpusHead"), 1, 2, 0, 0, 128, 187, 0, 0, 0, 0, 0)
	input.Write(page(0, 2, 0, head))
	input.Write(page(1, 0, 0, append([]byte("OpusTags"), make([]byte, 8)...)))
	const seconds = 300
	var frames [50][]byte
	for i := range frames {
		frames[i] = []byte{248, 255, 254}
	}
	for second := 1; second <= seconds; second++ {
		flags := byte(0)
		if second == seconds {
			flags = 4
		}
		input.Write(page(uint32(second+1), flags, uint64(second*48000), frames[:]...))
	}
	data := input.Bytes()
	d, err := velora.Open(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []int64{0, seconds*48000 - 123, 119*48000 + 1, 3*48000 - 2} {
		if err := d.(velora.SeekableDecoder).SeekFrame(target); err != nil {
			t.Fatal(target, err)
		}
		n, err := io.Copy(io.Discard, d)
		if err != nil || n != 4*(seconds*48000-target) {
			t.Fatal(target, n, err)
		}
	}
	for _, cut := range []int{1, 27, 100} {
		d, err := velora.Open(bytes.NewReader(data[:len(data)-cut]))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.Copy(io.Discard, d); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatal(cut, err)
		}
	}
}

func TestOpusPackets(t *testing.T) {
	head := append([]byte("OpusHead"), 1, 2, 56, 1, 128, 187, 0, 0, 0, 0, 0)
	tags := append([]byte("OpusTags"), make([]byte, 8)...)
	r, e := packets.OpenOpus(io.MultiReader(bytes.NewReader(page(0, 2, 0, head)), bytes.NewReader(page(1, 0, 0, tags)), bytes.NewReader(page(2, 4, 960, []byte{248, 255, 254}))))
	if e != nil {
		t.Fatal(e)
	}
	p, e := r.Next()
	if e != nil || p.Samples != 960 || !p.EOS || p.Granule != 960 || r.PreSkip != 312 {
		t.Fatal(p, r, e)
	}
}
func FuzzOgg(f *testing.F) {
	f.Add(silentVorbis())
	f.Fuzz(func(t *testing.T, p []byte) {
		d, e := velora.OpenOgg(bytes.NewReader(p))
		if e == nil {
			_, _ = io.CopyN(io.Discard, d, 65536)
		}
	})
}

func checkOpusPCM(t *testing.T, decoded, want []byte, minRatio float64) {
	t.Helper()
	if len(decoded) != len(want) {
		t.Fatalf("Opus PCM length %d, want %d", len(decoded), len(want))
	}
	var energy, noise float64
	for i := 0; i < len(want); i += 2 {
		a := float64(int16(binary.LittleEndian.Uint16(want[i:])))
		b := float64(int16(binary.LittleEndian.Uint16(decoded[i:])))
		energy += a * a
		noise += (a - b) * (a - b)
	}
	if energy == 0 || noise*minRatio > energy {
		t.Fatal("Opus signal/error energy ratio below", minRatio, energy, noise)
	}
}

func TestContainerFFmpeg(t *testing.T) {
	ff := os.Getenv("FFMPEG")
	if ff == "" {
		t.Skip("set FFMPEG for container checks")
	}
	run := func(data []byte, args ...string) []byte {
		t.Helper()
		cmd := exec.Command(ff, append([]string{"-v", "error"}, args...)...)
		cmd.Stdin = bytes.NewReader(data)
		cmd.Stderr = os.Stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	input := []string{"-f", "lavfi", "-i", "aevalsrc=0.3*sin(t*3721)+0.2*sin(t*t*2800)|0.3*sin(t*932):s=44100", "-t", "1.3", "-c:a"}
	data := run(nil, append(input, "libvorbis", "-f", "ogg", "-")...)
	ref := run(data, "-i", "-", "-f", "s16le", "-")
	d, err := velora.Open(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	pcm, err := io.ReadAll(d)
	if err != nil || len(pcm) != len(ref) {
		t.Fatal(len(pcm), len(ref), err)
	}
	for i := 0; i < len(pcm); i += 2 {
		delta := int(int16(binary.LittleEndian.Uint16(pcm[i:]))) - int(int16(binary.LittleEndian.Uint16(ref[i:])))
		if delta > 1 || delta < -1 {
			t.Fatalf("sample %d delta %d", i/2, delta)
		}
	}
	for _, i := range []int64{123, 0, 56182, 57299, 1} {
		if err = d.(velora.SeekableDecoder).SeekFrame(i); err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, 33)
		if _, err = io.ReadFull(d, buf); err != nil || !bytes.Equal(buf, pcm[i*4:i*4+33]) {
			t.Fatal(i, err)
		}
	}
	// Low-rate sweeps exercise SILK feedback and CELT noise filling in
	// hybrid frames. A length check alone misses both failure modes.
	const bursts = `0.5*sin(t*4832)*lt(mod(t\,0.053)\,0.024)`
	for _, tc := range []struct {
		signal, rate string
		ratio        float64
	}{
		{"0.42*sin(18000*t*t)", "12k", 100},
		{"0.42*sin(18000*t*t)|0.42*sin(18000*t*t+500*t)", "24k", 100},
		// Correlated transients exercise full time-frequency recombination
		// and zero-pulse stereo side partitions in CELT.
		{bursts + "|" + bursts + "+0.02*sin(8981*t)", "192k", 1e6},
		// Over-range peaks distinguish saturation from decoder soft clipping.
		{"1.1*sin(t*911)|1.1*sin(t*923)", "160k", 1e6},
	} {
		t.Run("OpusSweep"+tc.rate, func(t *testing.T) {
			stream := run(nil, "-f", "lavfi", "-i", "aevalsrc="+tc.signal+":s=48000", "-t", "2", "-c:a", "libopus", "-b:a", tc.rate, "-f", "ogg", "-")
			dec, err := velora.Open(bytes.NewReader(stream))
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(dec)
			if err != nil {
				t.Fatal(err)
			}
			checkOpusPCM(t, got, run(stream, "-request_sample_fmt", "flt", "-c:a", "libopus", "-i", "-", "-f", "s16le", "-"), tc.ratio)
		})
	}
	opus := run(nil, append(input, "libopus", "-f", "ogg", "-")...)
	od, err := velora.Open(bytes.NewReader(opus))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := io.ReadAll(od)
	want := run(opus, "-i", "-", "-f", "s16le", "-")
	if err != nil || len(decoded) != len(want) {
		t.Fatal(len(decoded), len(want), err)
	}
	checkOpusPCM(t, decoded, want, 100)
	if err = od.(velora.SeekableDecoder).SeekFrame(32000); err != nil {
		t.Fatal(err)
	}
	suffix, err := io.ReadAll(od)
	if err != nil || !bytes.Equal(suffix, decoded[128000:]) {
		t.Fatal("Opus replay mismatch", err)
	}
	o, err := packets.OpenOpus(bytes.NewReader(opus))
	if err != nil {
		t.Fatal(err)
	}
	var end int64
	for {
		p, e := o.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
		if p.EOS {
			end = p.Granule
		}
	}
	if end-int64(o.PreSkip) != 62400 {
		t.Fatal(end, o.PreSkip)
	}
	path := filepath.Join(t.TempDir(), "synth.m4a")
	run(nil, append(input, "aac", path)...)
	m, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	a, err := packets.OpenM4A(bytes.NewReader(m), int64(len(m)))
	if err != nil {
		t.Fatal(err)
	}
	adts := run(nil, "-i", path, "-c:a", "copy", "-f", "adts", "-")
	reference := run(adts, "-f", "aac", "-i", "-", "-f", "s16le", "-")
	for _, file := range []struct {
		name      string
		raw, want []byte
	}{{"adts", adts, reference}, {"m4a", m, reference[4096 : 4096+57330*4]}} {
		t.Run(file.name, func(t *testing.T) {
			d, err := velora.Open(bytes.NewReader(file.raw))
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(d)
			if err != nil || len(got) != len(file.want) {
				t.Fatal(len(got), len(file.want), err)
			}
			for i := 0; i < len(got); i += 2 {
				x := int(int16(binary.LittleEndian.Uint16(got[i:]))) - int(int16(binary.LittleEndian.Uint16(file.want[i:])))
				if x > 1 || x < -1 {
					t.Fatalf("sample %d delta %d", i/2, x)
				}
			}
			for _, frame := range []int64{33000, 0, 57310} {
				if err := d.(velora.SeekableDecoder).SeekFrame(frame); err != nil {
					t.Fatal(err)
				}
				var p [43]byte
				if _, err := io.ReadFull(d, p[:]); err != nil || !bytes.Equal(p[:], got[4*frame:4*frame+43]) {
					t.Fatal(frame, err)
				}
			}
		})
	}
	b, err := packets.OpenADTS(bytes.NewReader(adts))
	if err != nil {
		t.Fatal(err)
	}
	if a.Channels != 2 || a.SampleRate != 44100 {
		t.Fatal(a.Channels, a.SampleRate)
	}
	for i := 0; ; i++ {
		x, e := a.Next()
		y, f := b.Next()
		if e == io.EOF && f == io.EOF && i > 0 {
			break
		}
		if e != nil || f != nil || !bytes.Equal(x, y) {
			t.Fatal(i, e, f)
		}
	}
}
