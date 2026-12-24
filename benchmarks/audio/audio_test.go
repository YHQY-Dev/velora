package audio

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"os"
	"os/exec"
	"testing"

	"github.com/YHQY-Dev/velora/v2"
	"github.com/YHQY-Dev/velora/v2/packets"
	"github.com/gen2brain/aac"
	"github.com/gen2brain/mp3"
	"github.com/jfreymuth/oggvorbis"
	"github.com/pion/opus"
)

type pipe struct{ io.Reader }

type format struct {
	name    string
	options []string
}

var formats = []format{
	{"WAVE", []string{"-c:a", "pcm_s16le", "-f", "wav"}},
	// Decoder workspaces scale with STREAMINFO.max_block_size. FFmpeg
	// defaults vary across versions (1024 vs 4608 at 44.1 kHz).
	{"FLAC", []string{"-c:a", "flac", "-sample_fmt", "s16", "-frame_size", "1024", "-f", "flac"}},
	{"MP3", []string{"-c:a", "libmp3lame", "-b:a", "192k", "-write_xing", "0", "-id3v2_version", "0", "-f", "mp3"}},
	{"Vorbis", []string{"-c:a", "libvorbis", "-q:a", "5", "-f", "ogg"}},
	{"AAC", []string{"-c:a", "aac", "-b:a", "192k", "-f", "adts"}},
	{"Opus", []string{"-ar", "48000", "-c:a", "libopus", "-b:a", "192k", "-f", "ogg"}},
}

func ff(t testing.TB, data []byte, args ...string) []byte {
	t.Helper()
	cmd := exec.Command(os.Getenv("FFMPEG"), append([]string{"-v", "error", "-threads", "1"}, args...)...)
	cmd.Stdin = bytes.NewReader(data)
	cmd.Stderr = os.Stderr
	out, e := cmd.Output()
	if e != nil {
		t.Fatal(e)
	}
	return out
}
func input(t testing.TB, f format) []byte {
	t.Helper()
	args := []string{"-f", "lavfi", "-i", "aevalsrc=0.2*sin(t*3240)+0.1*sin(t*t*310)|0.4*sin(t*2115)"}
	if file := os.Getenv("AUDIO_SOURCE"); file != "" {
		args = []string{"-ss", "30", "-i", file, "-ar", "44100"}
	}
	args = append(args, "-map", "0:a:0", "-ac", "2", "-t", "30")
	args = append(args, f.options...)
	data := ff(t, nil, append(args, "-")...)
	if f.name == "FLAC" && (len(data) < 12 || string(data[:4]) != "fLaC" || binary.BigEndian.Uint16(data[10:12]) != 1024) {
		t.Fatal("FLAC encoder did not honor the 1024-sample block size")
	}
	if f.name == "WAVE" {
		// FFmpeg cannot patch RIFF lengths on stdout. Close the stream here.
		if len(data) < 44 {
			t.Fatal("short RIFF header")
		}
		binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
		for i := 12; i+8 <= len(data); {
			if string(data[i:i+4]) == "data" {
				binary.LittleEndian.PutUint32(data[i+4:], uint32(len(data)-i-8))
				break
			}
			n := int(binary.LittleEndian.Uint32(data[i+4:]))
			i += 8 + n + n%2
		}
	}
	return data
}
func open(t testing.TB, src io.Reader) velora.Decoder {
	d, e := velora.Open(src)
	if e != nil {
		t.Fatal(e)
	}
	return d
}
func drain(t testing.TB, d io.Reader, buf []byte, first bool) int {
	total := 0
	for {
		n, e := d.Read(buf)
		total += n
		if e != nil && e != io.EOF {
			t.Fatal(e)
		}
		if e == io.EOF || first && n > 0 {
			return total
		}
		if n == 0 {
			t.Fatal(io.ErrNoProgress)
		}
	}
}
func BenchmarkAudio(b *testing.B) {
	if os.Getenv("FFMPEG") == "" {
		b.Skip("set FFMPEG")
	}
	for _, f := range formats {
		b.Run(f.name, func(b *testing.B) {
			data := input(b, f)
			buf := make([]byte, 4608)
			ref := open(b, bytes.NewReader(data))
			want, e := io.ReadAll(ref)
			if e != nil || len(want) < len(buf) {
				b.Fatal("decode", e)
			}
			for _, first := range []bool{false, true} {
				name := "Full"
				if first {
					name = "First"
				}
				b.Run("Velora/"+name, func(b *testing.B) {
					b.ReportAllocs()
					for i := 0; i < b.N; i++ {
						d := open(b, pipe{bytes.NewReader(data)})
						n := drain(b, d, buf, first)
						if n == 0 || !first && n != len(want) {
							b.Fatalf("length %d", n)
						}
					}
				})
				if f.name != "WAVE" && f.name != "FLAC" {
					peer(b, f.name, data, len(want)/2, first, name)
				}
			}
			if os.Getenv("BENCH_CLI") != "" {
				b.Run("FFmpegCLI/Full", func(b *testing.B) {
					args := []string{"-v", "error", "-threads", "1"}
					if f.name == "Opus" {
						args = append(args, "-c:a", "libopus")
					}
					args = append(args, "-i", "-", "-map", "0:a:0", "-c:a", "pcm_s16le", "-f", "null", "-")
					for i := 0; i < b.N; i++ {
						cmd := exec.Command(os.Getenv("FFMPEG"), args...)
						cmd.Stdin = bytes.NewReader(data)
						cmd.Stderr = os.Stderr
						if e := cmd.Run(); e != nil {
							b.Fatal(e)
						}
					}
				})
			}
			if d, ok := ref.(velora.SeekableDecoder); ok {
				target := int64(len(want) / 8)
				b.Run("Velora/Seek50", func(b *testing.B) {
					b.ReportAllocs()
					for i := 0; i < b.N; i++ {
						if e := d.SeekFrame(target); e != nil {
							b.Fatal(e)
						}
						if _, e := io.ReadFull(d, buf[:4]); e != nil {
							b.Fatal(e)
						}
					}
					b.StopTimer()
					if !bytes.Equal(buf[:4], want[target*4:target*4+4]) {
						b.Fatal("seek mismatch")
					}
				})
			}
		})
	}
}
func TestPCM(t *testing.T) {
	if os.Getenv("FFMPEG") == "" {
		t.Skip("set FFMPEG")
	}
	for _, f := range formats {
		t.Run(f.name, func(t *testing.T) {
			accuracy(t, f, input(t, f), false)
		})
	}
}

func accuracy(t *testing.T, f format, data []byte, nativeS16 bool) (int, float64, float64) {
	got, e := io.ReadAll(open(t, pipe{bytes.NewReader(data)}))
	if e != nil {
		t.Fatal(e)
	}
	args := []string{}
	if f.name == "Opus" {
		// Separate the integer decoder's soft clipping from floating decode
		// followed by saturation, which is the conversion used by Velora.
		if !nativeS16 {
			args = append(args, "-request_sample_fmt", "flt")
		}
		args = append(args, "-c:a", "libopus")
	}
	want := ff(t, data, append(args, "-i", "-", "-map", "0:a:0", "-f", "s16le", "-")...)
	if len(want) == 0 || len(want) != len(got) {
		t.Fatalf("PCM bytes %d, expected %d", len(got), len(want))
	}
	var energy, noise, peak float64
	for i := 0; i < len(got); i += 2 {
		a := float64(int16(binary.LittleEndian.Uint16(want[i:])))
		d := a - float64(int16(binary.LittleEndian.Uint16(got[i:])))
		energy += a * a
		noise += d * d
		peak = math.Max(peak, math.Abs(d))
	}
	ratio := math.Inf(1)
	if noise > 0 {
		ratio = 10 * math.Log10(energy/noise)
	}
	t.Logf("%d samples, peak %.0f, SNR %.2f dB", len(got)/2, peak, ratio)
	switch f.name {
	case "WAVE", "FLAC":
		if peak != 0 {
			t.Fatal("lossless mismatch")
		}
	case "Opus":
		threshold := 20.
		if !nativeS16 && os.Getenv("AUDIO_SOURCE") == "" {
			threshold = 70
		}
		if noise > 0 && !(ratio >= threshold) {
			t.Fatal("low SNR")
		}
	default:
		if peak > 1 {
			t.Fatal("PCM differs by more than one unit")
		}
	}
	return len(got) / 2, peak, ratio
}
func peer(b *testing.B, codec string, data []byte, samples int, first bool, name string) {
	if codec != "Opus" {
		label := "gen2brain"
		if codec == "Vorbis" {
			label = "oggvorbis"
		}
		out := make([]float32, 2304)
		b.Run(label+"/"+name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				src := pipe{bytes.NewReader(data)}
				var d interface{ Read([]float32) (int, error) }
				var e error
				switch codec {
				case "Vorbis":
					d, e = oggvorbis.NewReader(src)
				case "AAC":
					d, e = aac.NewReader(src)
				case "MP3":
					d, e = mp3.NewReader(src)
				}
				if e != nil {
					b.Fatal(e)
				}
				total := 0
				for {
					n, e := d.Read(out)
					total += n
					if e != nil && e != io.EOF {
						b.Fatal(e)
					}
					if e == io.EOF || first && n > 0 {
						break
					}
					if n == 0 {
						b.Fatal(io.ErrNoProgress)
					}
				}
				if total == 0 || !first && total != samples {
					b.Fatal(codec, "length", total, samples)
				}
			}
		})
		return
	}
	out := make([]int16, 5760*2)
	b.Run("pion/"+name, func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			src, e := packets.OpenOpus(pipe{bytes.NewReader(data)})
			if e != nil {
				b.Fatal(e)
			}
			d, e := opus.NewDecoderWithOutput(48000, src.Channels)
			if e != nil {
				b.Fatal(e)
			}
			total := 0
			for {
				p, e := src.Next()
				if e != nil {
					b.Fatal(e)
				}
				n, e := d.DecodeToInt16(p.Data, out)
				if e != nil || n != p.Samples {
					b.Fatalf("Opus packet: %d/%d: %v", n, p.Samples, e)
				}
				total += n
				if p.EOS {
					if p.Granule > int64(total) || (p.Granule-int64(src.PreSkip))*int64(src.Channels) != int64(samples) {
						b.Fatal("Opus length")
					}
					break
				}
				if first && total > int(src.PreSkip) {
					break
				}
			}
		}
	})
}
