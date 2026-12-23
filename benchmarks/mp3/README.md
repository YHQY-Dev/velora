# MP3 decoding benchmarks

Windows/amd64 · Intel Core i5-14600K · Go 1.27.0 · `-cpu=1`. Median of five runs, three full decodes per run. The order of the baseline, default and purego binaries alternated. Inputs are 30-second synthetic MP3s encoded with FFmpeg 9.0.2 and libmp3lame without Xing tags. Times include decoder construction and decoding from memory, not file I/O, encoding or playback.

| Decoder / native output | Stereo 44.1 kHz CBR (ms) | B/op | allocs/op | Mono 48 kHz VBR (ms) | B/op | allocs/op |
|---|---:|---:|---:|---:|---:|---:|
| Velora `35e47af` S16 | 223.10 | 106565 | 2306 | 127.30 | 113029 | 2508 |
| Velora purego S16 | 59.70 | 41210 | 6 | 37.49 | 41210 | 6 |
| Velora AVX2 S16 | **26.91** | **41210** | **6** | **19.58** | **41210** | **6** |
| gen2brain/mp3 v0.1.2 F32 | 11.12 | 10042944 | 41419 | 12.42 | 10906368 | 45055 |
| tphakala/go-mp3 v0.5.0 F32 | 13.62 | 0 | 0 | 12.45 | 0 | 0 |

Velora was 8.29× and 6.50× faster than its own baseline. Both peers were faster on these inputs. This compares native APIs, **not identical output or memory models**: Velora and gen2brain read non-seekable streams, tphakala takes an in-memory byte slice frame by frame. Velora also rounds, clips and interleaves S16LE output. The harness reuses output buffers and checks sample counts, not PCM equivalence. B/op counts cumulative heap allocation, not peak memory. Seekable input additionally allocates a sparse index. No ARM64 timing is inferred from x86 results.

## Reproduce

Run in this separate Go module. Peer dependencies are not linked into Velora. Use a temporary directory outside the repository.

```sh
tmp=$(mktemp -d)
ffmpeg -v error -f lavfi -i 'aevalsrc=0.2*sin(t*3240)+0.1*sin(t*t*310)|0.4*sin(t*2115)' -t 30 -c:a libmp3lame -b:a 192k -write_xing 0 "$tmp/stereo.mp3"
ffmpeg -v error -f lavfi -i 'anoisesrc=seed=223:amplitude=0.3' -ar 48000 -t 30 -c:a libmp3lame -q:a 3 -write_xing 0 "$tmp/mono.mp3"
for input in "$tmp"/*.mp3; do
  MP3_FILE="$input" go test -run '^$' -bench Decode -cpu=1 -benchmem -benchtime=3x -count=5
  MP3_FILE="$input" go test -tags purego -run '^$' -bench Decode/Velora -cpu=1 -benchmem -benchtime=3x -count=5
done
```

For the baseline, check out `35e47af` separately, copy only `go.mod`, `go.sum` and `decode_test.go` into its `benchmarks/mp3/`, then run the Velora sub-benchmark there. For profiling, use `-bench Decode/Velora -benchtime=2s -cpuprofile=cpu.out` and `go tool pprof -top cpu.out`. On stereo the original `filter.render` accounted for 93.42% cumulative CPU time, motivating the transform and synthesis changes.

## PCM and seeking

`FFMPEG=ffmpeg go test -run TestFFmpeg -count=1` generates temporary inputs. The matrix covers nine rates, four signals (sine, seeded noise, different and identical stereo channels), CBR 64 kbit/s and VBR quality 3. All 72 streams matched the length of FFmpeg `mp3float` converted to S16LE, with a maximum absolute difference of one quantization step. Seeks are compared byte for byte against sequential Velora output. One additional local song (21,128,792 interleaved samples) met the same PCM bound; no music is distributed here.

This is not a universal error bound. In a separate hand-built MPEG-2 intensity-stereo probe, position 7 in a three-bit partition differed from FFmpeg 9.0.2 by up to 261 S16 units (77 with M/S). Velora treats the all-ones position as reserved under ISO/IEC 13818-3, falling back to independent channels or M/S. See `TestIntensityReservedPosition`. The ordinary encoder matrix does not exercise every intensity-stereo mode.
