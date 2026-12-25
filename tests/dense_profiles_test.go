package tests

import (
	"bytes"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
)

func TestFLAC32Stereo(t *testing.T) {
	// Include independent full-range samples and an odd-length tail.
	want := make([]byte, 8*12013)
	rand.New(rand.NewSource(612)).Read(want)
	copy(want, []byte{0, 0, 0, 128, 255, 255, 255, 127})
	input := filepath.Join(t.TempDir(), "samples.bin")
	if err := os.WriteFile(input, want, 0600); err != nil {
		t.Fatal(err)
	}
	raw := matrixFF(t, "-f", "s32le", "-ar", "48000", "-ac", "2", "-i", input, "-c:a", "flac", "-sample_fmt", "s32", "-bits_per_raw_sample", "32", "-strict", "experimental", "-f", "flac", "-")
	if len(raw) < 42 {
		t.Fatal("missing STREAMINFO")
	}
	if (raw[20]&1)<<4|raw[21]>>4 != 31 {
		t.Skip("FFmpeg does not encode 32-bit FLAC")
	}
	d := matrixOpen(t, raw)
	got, err := io.ReadAll(d)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatal(len(got), err)
	}
	for _, at := range []int{8193, 1, 12012, 0} {
		if err := v.SeekFrame(d, int64(at)); err != nil {
			t.Fatal(at, err)
		}
		got, err := io.ReadAll(d)
		if err != nil || !bytes.Equal(got, want[at*8:]) {
			t.Fatal(at, len(got), err)
		}
	}
}

func TestHighRateSurround(t *testing.T) {
	for _, tc := range []struct {
		enc, ext, fmt string
		bits          int
	}{{"flac", "flac", "s32", 24}, {"alac", "m4a", "s32p", 24}, {"wavpack", "wv", "s32p", 32}} {
		t.Run(tc.enc, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "dense."+tc.ext)
			// Compare to the exact encoder input. Older FFmpeg demuxers can
			// return success with no output for short high-rate FLAC files.
			pcm := map[int]string{24: "s24le", 32: "s32le"}[tc.bits]
			input := filepath.Join(t.TempDir(), "source.pcm")
			matrixFF(t, "-f", "lavfi", "-i", "anoisesrc=seed=271:r=192000:d=0.31", "-af", "pan=5.1|c0=c0|c1=0.5*c0|c2=-0.25*c0|c3=0.125*c0|c4=0.6*c0|c5=0.8*c0", "-f", pcm, input)
			want, err := os.ReadFile(input)
			if err != nil || len(want) != 59520*6*tc.bits/8 {
				t.Fatal(len(want), err)
			}
			matrixFF(t, "-f", pcm, "-ar", "192000", "-ac", "6", "-channel_layout", "5.1", "-i", input, "-c:a", tc.enc, "-sample_fmt", tc.fmt, path)
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			d := matrixOpen(t, raw)
			f := d.Format()
			if f.Channels != 6 || f.SampleRate != 192000 || f.BitsPerSample != tc.bits {
				t.Fatal(f)
			}
			got, err := io.ReadAll(d)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatal(len(got), len(want), err)
			}
			for _, pos := range []int64{4095, 50000, 4096, 0} {
				if err := v.SeekFrame(d, pos); err != nil {
					t.Fatal(err)
				}
				var buf [301]byte
				at := int(pos) * 6 * tc.bits / 8
				if _, err := io.ReadFull(d, buf[:]); err != nil || !bytes.Equal(buf[:], want[at:at+len(buf)]) {
					t.Fatal(pos, err)
				}
			}
		})
	}
}
