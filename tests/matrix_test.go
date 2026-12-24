package tests

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/YHQY-Dev/velora/v2"
)

type matrixCase struct {
	name, encoder, ext string
	lossless           bool
}

var matrix = []matrixCase{
	{"AC3", "ac3", "ac3", false}, {"EAC3", "eac3", "eac3", false}, {"WMA1", "wmav1", "asf", false}, {"WMA2", "wmav2", "wma", false}, {"MatroskaOpus", "libopus", "mka", false}, {"MatroskaVorbis", "libvorbis", "mka", false},
	{"CAF", "pcm_s16le", "caf", true}, {"CAFBE", "pcm_s16be", "caf", true},
	{"TTA", "tta", "tta", true}, {"AU", "pcm_s16be", "au", true}, {"Wave64", "pcm_s16le", "w64", true},
	{"WAVE", "pcm_s16le", "wav", true}, {"AIFF", "pcm_s16be", "aiff", true},
	{"AIFF-C", "pcm_s16le", "aiff", true}, {"FLAC", "flac", "flac", true},
	{"MP3", "libmp3lame", "mp3", false}, {"Vorbis", "libvorbis", "ogg", false},
	{"Opus", "libopus", "opus", false}, {"ADTS", "aac", "aac", false},
	{"M4A", "aac", "m4a", false}, {"ALAC", "alac", "m4a", true},
	{"OggFLAC", "flac", "ogg", true}, {"WavPack", "wavpack", "wv", true}, {"APE", "", "ape", true},
}

func matrixFF(t testing.TB, args ...string) []byte {
	t.Helper()
	ff := os.Getenv("FFMPEG")
	if ff == "" {
		t.Skip("set FFMPEG")
	}
	cmd := exec.Command(ff, append([]string{"-v", "error"}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	p, err := cmd.Output()
	if err != nil {
		t.Fatal(err, stderr.String())
	}
	return p
}
func (c matrixCase) input(t testing.TB) (string, []byte) {
	path := filepath.Join(t.TempDir(), "signal."+c.ext)
	if c.encoder == "" {
		dir := os.Getenv("VELORA_VECTORS")
		if dir == "" {
			t.Skip("set VELORA_VECTORS for APE")
		}
		path = filepath.Join(dir, "luckynight.ape")
	} else {
		args := []string{"-f", "lavfi", "-i", "aevalsrc=0.3*sin(1234*t+130*t*t)|0.25*sin(2043*t):s=48000:d=2.56", "-c:a", c.encoder}
		if c.encoder == "tta" {
			args = append(args, "-sample_fmt", "s16")
		}
		if c.encoder == "wavpack" {
			// FFmpeg versions differ in default WavPack block length. The
			// first read must decode a whole block, so keep this workload fixed.
			args = append(args, "-sample_fmt", "s16p", "-frame_size", "4096")
		}
		if c.encoder == "flac" || c.encoder == "alac" {
			args = append(args, "-sample_fmt", map[string]string{"flac": "s16", "alac": "s16p"}[c.encoder])
		}
		matrixFF(t, append(args, path)...)
	}
	data, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	if c.encoder == "wavpack" && (len(data) < 32 || binary.LittleEndian.Uint32(data[20:]) != 4096) {
		t.Fatal("unexpected WavPack fixture block size; expected 4096 frames")
	}
	return path, data
}
func matrixOpen(t testing.TB, data []byte) velora.Decoder {
	d, e := velora.Open(bytes.NewReader(data))
	if e != nil {
		t.Fatal(e)
	}
	return d
}
func TestCodecMatrix(t *testing.T) {
	for _, c := range matrix {
		t.Run(c.name, func(t *testing.T) {
			path, data := c.input(t)
			d := matrixOpen(t, data)
			checkProfile(t, data, d.Info().Codec)
			m, err := velora.Probe(bytes.NewReader(data), int64(len(data)))
			s := d.Info()
			if err != nil || m.Container != s.Container || len(m.Tracks) != 1 || !m.Tracks[0].Supported || m.Tracks[0].Codec != s.Codec || m.Tracks[0].Channels != s.Channels || m.Tracks[0].SampleRate != s.SampleRate {
				t.Fatalf("probe %+v %v vs %+v", m, err, s)
			}
			want := matrixFF(t, "-i", path, "-map", "0:a:0", "-f", "s16le", "-")
			got, e := io.ReadAll(d)
			if e != nil {
				t.Fatal(e)
			}
			f := d.Format()
			if f.Channels != 2 || f.BitsPerSample != 16 || len(got) != len(want) || len(got) < 4096 || len(got)%4 != 0 {
				t.Fatalf("%+v PCM bytes %d, reference %d", f, len(got), len(want))
			}
			if c.lossless {
				if !bytes.Equal(got, want) {
					t.Fatal("PCM mismatch")
				}
			} else {
				var energy, noise float64
				for i := 0; i < len(got); i += 2 {
					x := float64(int16(binary.LittleEndian.Uint16(want[i:])))
					delta := x - float64(int16(binary.LittleEndian.Uint16(got[i:])))
					energy += x * x
					noise += delta * delta
				}
				snr := 10 * math.Log10(energy/noise)
				t.Logf("SNR %.2f dB", snr)
				if !(snr >= 60) {
					t.Fatal("low SNR")
				}
			}
			for _, n := range []int{len(got)/4 - 1024, 0, len(got)/8 + 1} {
				if e := velora.SeekFrame(d, int64(n)); e != nil {
					t.Fatal(n, e)
				}
				var p [2047]byte
				if _, e := io.ReadFull(d, p[:]); e != nil || !bytes.Equal(p[:], got[n*4:n*4+len(p)]) {
					t.Fatal("seek", n, e)
				}
			}
		})
	}
}

func BenchmarkCodecMatrix(b *testing.B) {
	for _, c := range matrix {
		b.Run(c.name, func(b *testing.B) {
			_, data := c.input(b)
			size, e := io.Copy(io.Discard, matrixOpen(b, data))
			if e != nil || size < 4096 {
				b.Fatal(size, e)
			}
			b.Run("Probe", func(b *testing.B) {
				r := &rangeCounter{src: bytes.NewReader(data)}
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if _, e := velora.Probe(r, int64(len(data))); e != nil {
						b.Fatal(e)
					}
				}
				b.ReportMetric(float64(r.calls)/float64(b.N), "reads/op")
				b.ReportMetric(float64(r.bytes)/float64(b.N), "input-B/op")
			})
			for _, mode := range []string{"Decode", "First", "ColdSeek", "WarmSeek"} {
				b.Run(mode, func(b *testing.B) {
					buf := make([]byte, 32768)
					var d velora.Decoder
					if mode == "Decode" {
						b.SetBytes(size)
					}
					if mode == "WarmSeek" {
						d = matrixOpen(b, data)
						if _, e := io.CopyBuffer(io.Discard, d, buf); e != nil {
							b.Fatal(e)
						}
					}
					b.ReportAllocs()
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						if mode != "WarmSeek" {
							d = matrixOpen(b, data)
						}
						if mode == "Decode" {
							if n, e := io.CopyBuffer(io.Discard, d, buf); e != nil || n != size {
								b.Fatal(n, e)
							}
							continue
						}
						if mode != "First" {
							frame := size / 4 * 9 / 10
							// Alternate distinct frames so a last-buffer hit cannot hide
							// the cost of actually moving between indexed positions.
							if mode == "WarmSeek" && i%2 != 0 {
								frame = size / 4 * 3 / 10
							}
							if e := velora.SeekFrame(d, frame); e != nil {
								b.Fatal(e)
							}
						}
						if n, e := d.Read(buf[:4]); n == 0 || e != nil {
							b.Fatal(n, e)
						}
					}
				})
			}
		})
	}
}
