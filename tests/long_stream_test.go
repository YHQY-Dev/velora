package tests

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"runtime"
	"testing"

	"github.com/YHQY-Dev/velora/v2"
)

// TestLongStream uses a generated seekable file and its uninterrupted
// first pass as the positioning oracle. Keep only small PCM probes, not 15 minutes of PCM.
func TestLongStream(t *testing.T) {
	ff := os.Getenv("FFMPEG")
	if os.Getenv("LONG_STREAM") != "1" || ff == "" {
		t.Skip("set LONG_STREAM=1 and FFMPEG")
	}
	for _, tc := range []struct{ name, codec, format string }{{"AC3", "ac3", "ac3"}, {"EAC3", "eac3", "eac3"}, {"WMA2", "wmav2", "asf"}, {"Matroska", "libopus", "matroska"}, {"TTA", "tta", "tta"}, {"CAF", "pcm_s24le", "caf"}, {"Wave64", "pcm_s24le", "w64"}, {"AU", "pcm_s24be", "au"}, {"WAVE", "pcm_s24le", "wav"}, {"FLAC", "flac", "flac"}, {"OggFLAC", "flac", "ogg"}, {"MP3", "libmp3lame", "mp3"}, {"Vorbis", "libvorbis", "ogg"}, {"Opus", "libopus", "ogg"}, {"AAC", "aac", "adts"}, {"M4A", "aac", "ipod"}, {"ALAC", "alac", "ipod"}, {"WavPack", "wavpack", "wv"}, {"AIFF", "pcm_s24be", "aiff"}} {
		t.Run(tc.name, func(t *testing.T) {
			path := t.TempDir() + "/long." + tc.format
			args := []string{"-v", "error", "-f", "lavfi", "-i", "aevalsrc=0.3*sin(t*t*130+400*t)|0.25*sin(1043*t):s=48000:d=900", "-c:a", tc.codec}
			if tc.codec == "wavpack" {
				args = append(args, "-sample_fmt", "s32p")
			}
			cmd := exec.Command(ff, append(args, "-f", tc.format, path)...)
			if out, e := cmd.CombinedOutput(); e != nil {
				t.Fatal(e, string(out))
			}
			f, e := os.Open(path)
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			d, e := velora.Open(f)
			if e != nil {
				t.Fatal(e)
			}
			s, ok := d.(velora.SeekableDecoder)
			if !ok {
				t.Fatal("missing seek")
			}
			format := d.Format()
			width := int64(format.Channels * format.BitsPerSample / 8)
			const rate = 48000
			if format.SampleRate != rate || width == 0 {
				t.Fatal(format)
			}
			var offsets []int64
			var probes [][]byte
			var pos int64
			for _, frame := range []int64{0, rate*2 + 1, rate*63 - 1, rate*129 + 13, rate*311 + 122, rate * 450, rate*721 + 99, rate*899 - 123} {
				at := frame * width
				if _, e := io.CopyN(io.Discard, d, at-pos); e != nil {
					t.Fatal(frame, e)
				}
				p := make([]byte, 16381)
				if _, e := io.ReadFull(d, p); e != nil {
					t.Fatal(frame, e)
				}
				probes = append(probes, p)
				offsets = append(offsets, frame)
				pos = at + int64(len(p))
			}
			n, e := io.Copy(io.Discard, d)
			if e != nil {
				t.Fatal(e)
			}
			pos += n
			if pos%width != 0 || pos/width < rate*899 || pos/width > rate*901 {
				t.Fatal("bad total", pos, width)
			}
			if os.Getenv("VELORA_SOAK") == "1" {
				// Reuse the live decoder across eight album-length passes. Compare
				// retained heap after forced collections, not cumulative allocations.
				var before, after runtime.MemStats
				runtime.GC()
				runtime.ReadMemStats(&before)
				for pass := 2; pass <= 8; pass++ {
					if e := s.SeekFrame(0); e != nil {
						t.Fatal(pass, e)
					}
					if n, e := io.Copy(io.Discard, d); e != nil || n != pos {
						t.Fatal(pass, n, e)
					}
				}
				runtime.ReadMemStats(&after)
				t.Logf("7 replay passes: allocated %d bytes, %d objects, %d automatic collections, %d ns total GC pause", after.TotalAlloc-before.TotalAlloc, after.Mallocs-before.Mallocs, after.NumGC-before.NumGC, after.PauseTotalNs-before.PauseTotalNs)
				runtime.GC()
				runtime.ReadMemStats(&after)
				runtime.KeepAlive(d)
				delta := int64(after.HeapAlloc) - int64(before.HeapAlloc)
				t.Logf("8 passes; retained heap delta %d bytes", delta)
				if delta > 16<<20 {
					t.Fatal("unexpected heap growth", delta)
				}
			}
			// Discard every checkpoint to exercise the cold forward path too.
			if _, e = f.Seek(0, io.SeekStart); e != nil {
				t.Fatal(e)
			}
			d, e = velora.Open(f)
			if e != nil {
				t.Fatal(e)
			}
			s = d.(velora.SeekableDecoder)
			for _, i := range []int{7, 0, 5, 3, 6, 1, 4, 2, 7} {
				if e := s.SeekFrame(offsets[i]); e != nil {
					t.Fatal(offsets[i], e)
				}
				got := make([]byte, len(probes[i]))
				if _, e := io.ReadFull(s, got); e != nil || !bytes.Equal(got, probes[i]) {
					t.Fatal("seek mismatch", offsets[i], e)
				}
			}
			t.Logf("%d frames, %d probes", pos/width, len(probes))
		})
	}
}
