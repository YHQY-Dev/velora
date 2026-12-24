package tests

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"testing/iotest"
	"time"

	v "github.com/YHQY-Dev/velora/v2"
)

func TestProbeReplay(t *testing.T) {
	for _, tc := range []struct {
		p   []byte
		err error
	}{{waveFile(2, 16, make([]byte, 400)), nil}, {[]byte("\x00\x00\x00\x18ftypM4A "), v.ErrRandomAccess}, {[]byte("fLaC"), v.ErrTruncated}, {[]byte("not audio"), v.ErrUnknownFormat}} {
		m, next, e := v.ProbeStream(iotest.OneByteReader(bytes.NewReader(tc.p)))
		if !errors.Is(e, tc.err) {
			t.Fatal(m, e)
		}
		if e == nil {
			tr := m.Tracks[0]
			if tr.TotalFrames != 100 || tr.Duration != 100*time.Second/time.Duration(tr.SampleRate) {
				t.Fatal(tr)
			}
		}
		got, e := io.ReadAll(next)
		if e != nil || !bytes.Equal(got, tc.p) {
			t.Fatal(e, len(got))
		}
	}
}
func TestProbeBudgets(t *testing.T) {
	limits := map[string]int64{"ADTS": 2048, "MP3": 4096, "WavPack": 40, "M4A": 8192, "ALAC": 8192, "WMA2": 4096, "AC3": 4104, "EAC3": 4104, "Opus": 4096, "FLAC": 64}
	for _, c := range matrix {
		limit, ok := limits[c.name]
		if !ok {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			_, data := c.input(t)
			r := &rangeCounter{src: bytes.NewReader(data)}
			m, e := v.Probe(r, int64(len(data)))
			if e != nil || r.bytes > limit {
				t.Fatal(e, r.bytes, limit)
			}
			tr := m.Tracks[0]
			if (c.name == "M4A" || c.name == "ALAC") && (tr.Duration <= 0 || tr.Name == "") {
				t.Fatal(tr)
			}
			if c.name == "ALAC" && tr.BitsPerSample != 16 {
				t.Fatal(tr)
			}
			if c.name == "WMA2" && tr.NominalBitrate == 0 {
				t.Fatal(tr)
			}
		})
	}
}
func TestBroadcastIntegrity(t *testing.T) {
	for _, c := range matrix {
		switch c.name {
		case "AC3", "EAC3", "WMA1", "WMA2":
		default:
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			_, data := c.input(t)
			d, e := v.OpenFloat32(bytes.NewReader(data))
			if e != nil {
				t.Fatal(e)
			}
			p := make([]float32, 8192)
			n, e := d.Read(p)
			if n == 0 || e != nil {
				t.Fatal(n, e)
			}
			if e = d.(v.SeekableFloatDecoder).SeekFrame(0); e != nil {
				t.Fatal(e)
			}
			q := make([]float32, n)
			if k, e := d.Read(q); e != nil || k != n {
				t.Fatal(k, e)
			}
			for i, x := range q {
				if x != p[i] || x > 2 || x < -2 {
					t.Fatal(i, x)
				}
			}
			if c.name == "AC3" || c.name == "EAC3" {
				data[100] ^= 1
				d, e := v.Open(bytes.NewReader(data))
				if e == nil {
					_, e = io.Copy(io.Discard, d)
				}
				if !errors.Is(e, v.ErrCorrupt) {
					t.Fatal(e)
				}
			} else {
				if _, e := v.Open(bytes.NewBuffer(data)); !errors.Is(e, v.ErrRandomAccess) {
					t.Fatal(e)
				}
			}
		})
	}
}
func FuzzProbeReplay(f *testing.F) {
	for _, s := range []string{"OggS", "fLaC", "\x0b\x77", "wvpk", "\x30\x26\xb2\x75", "\x1a\x45\xdf\xa3", "ID3"} {
		f.Add(append([]byte(s), make([]byte, 60)...))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1<<16 {
			return
		}
		_, _ = v.Probe(bytes.NewReader(b), int64(len(b)))
		_, replay, _ := v.ProbeStream(bytes.NewBuffer(b))
		p, e := io.ReadAll(replay)
		if e != nil || !bytes.Equal(p, b) {
			t.Fatal(e)
		}
	})
}
