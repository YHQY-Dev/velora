# Six-format comparison

This is a separate Go 1.27 benchmark module. Its peer decoders and FFmpeg are not library dependencies. Run here with a full FFmpeg build including libvorbis, libmp3lame and libopus:

```sh
export FFMPEG=ffmpeg
BENCH_CLI=1 go test -v -cpu=1 -bench=Audio -benchtime=100ms -count=3
AUDIO_SOURCE=/path/to/song.flac BENCH_CLI=1 go test -v -cpu=1 -bench=Audio -benchtime=100ms -count=3
```

`AUDIO_SOURCE` selects the 30–60 s interval of an external recording. Otherwise `audio_test.go` generates a stereo sine/chirp. Both runs encode in memory outside the timers. Stereo at 44.1 kHz except 48 kHz Opus; WAVE and FLAC are 16-bit (FLAC block size fixed at 1024 samples to keep workspace budgets comparable across FFmpeg versions), Vorbis q5, MP3 without Xing, AAC-LC ADTS and Opus at 192 kb/s. No music is distributed. The published music run uses the 50,893,686-byte FLAC from [the paired tests](../../docs/reference/performance.md).

## Resource reports

Run in `benchmarks/audio` with Go 1.27 and `FFMPEG` set. The worker uses OS process counters on Linux, macOS and Windows. The parent encodes inputs and checks PCM outside the worker. Each command writes `metrics.json`, `metrics.csv` and `metrics.md` in the chosen directory.

```sh
METRICS=/tmp/velora/default LONG_PLAY=1 go test -count=1 -run '^TestMetrics$'
METRICS=/tmp/velora/scalar go test -tags purego -count=1 -run '^TestMetrics$'
PACE=10 METRICS=/tmp/velora/rt go test -count=1 -timeout=20m -run '^TestMetrics$'
```

- `cold_full` includes lazy initialization. `open`, `first_read`, `remaining` and `full` are warm process-wide MemStats deltas. `100seeks` totals a separate untimed pass of 100 indexed seeks with a one-frame read. For stable allocation comparisons use repeated `-benchmem` runs. `pipe_live_bytes` and `indexed_live_bytes` estimate the post-GC heap change per decoder across four retained instances sharing one input; small and even negative deltas can reflect runtime noise.
- `peak_process_bytes` is the worker high-water mark through the throughput batch (RSS or Windows peak working set), not heap or per-instance memory. `cpu_ms` is total process user + kernel time divided by the number of decodes in a ≥350 ms batch. Windows CPU accounting is coarse. `workers{1,2,4}` measures aggregate PCM MiB/s across independent instances. CPU time and wall time are different quantities.
- `first` times open through first nonempty read. `seek` uses a deterministic permutation of 100 positions after indexing. `read{5,10,20,50}` measures unpaced buffer fills, rounded up to whole frames. Percentiles are nearest rank; P100 is maximum. `PACE=5|10|20|50|all` additionally sleeps to absolute frame deadlines and reports missed fills, GC and percent of one logical core. `all` takes about 12 minutes. `LONG_PLAY=1` checks 30 replays and post-GC heap drift.
- `peak_error` and SNR compare with FFmpeg. No finite SNR is reported for a perfect match. For Opus the main reference requests float output before S16 saturation; `native_s16` retains the earlier integer-path comparison. [Why the distinction matters](../../docs/reference/performance.md#why-opus-reference-output-matters).
- CI records default and purego reports on Linux amd64/arm64 and enforces synthetic allocation budgets and PCM checks. The existing paired benchmarks gate speed and allocation changes; scheduler-sensitive latency and process metrics are diagnostic. Peer and CLI timings remain separate because output types and process boundaries differ.

## P23 synthetic comparison

[Raw runs](results/p23.txt) on Windows/amd64, i5-14600K, Go 1.27.0, FFmpeg 9.0.2 at `95e6107`. Median of three `-cpu=1 -benchtime=200ms` runs. Times are **Velora / peer**, milliseconds for the complete 30 s stream, microseconds for open plus first read. `B/op` counts cumulative allocations for the full decode.

| Format | Peer | Full ms | First µs | B/op | allocs/op |
|---|---|---:|---:|---:|---:|
| WAVE | — | 0.174 | 0.25 | 192 | 4 |
| FLAC | tphakala | 9.67 / 18.53 | — | 25,012 / 89,688 | 7 / 20 |
| MP3 | gen2brain | 7.52 / 11.11 | 15.4 / 18.0 | 41,072 / 10,042,944 | 4 / 41,419 |
| Vorbis | oggvorbis | 16.98 / 41.03 | 446 / 694 | 373,272 / 1,499,898 | 49 / 9,638 |
| AAC | gen2brain | 16.98 / 11.24 | 21.3 / 41.1 | 127,296 / 238,760 | 13 / 55 |
| Opus | pion | 74.99 / 92.02 | 98.2 / 121.8 | 115,976 / 310,328 | 15 / 23 |

FLAC uses `BenchmarkDecode` from the FLAC module (direct open, 1024-sample blocks); mewkiz took 69.42 ms. The other rows use `BenchmarkAudio`. MP3, Vorbis and AAC peers output float32 instead of S16. Pion uses our demuxer and does not copy trimmed PCM. First reads may produce different amounts. These measurements compare workloads, not bit-equivalent output. `Seek50` in the logs can hit a checkpoint directly; use the [random seek distribution](results/p20.md) for latency.

## Windows/amd64, Core i5-14600K, Go 1.27.0, FFmpeg 9.0.2

Medians of three runs. `Full` includes detection, open and reading to EOF on a non-seekable memory reader with reusable output space. `First` includes open and the first nonempty read (not a fixed number of samples). `Seek50` uses an already decoded seekable input, repeatedly seeks to the midpoint and reads one stereo frame, checked against linear PCM. This is not cold random access. These P13 results predate the [bounded AAC and Ogg checkpoints](../../docs/reference/performance.md); that version replayed from the beginning. Allocations are cumulative Go heap allocations, not peak memory.

| Format | Full ms synth / music | First µs synth / music | Seek50 ms synth / music | Synthetic B/op | allocs/op |
|---|---:|---:|---:|---:|---:|
| WAVE | 0.175 / 0.172 | 0.35 / 0.35 | 0.000011 / 0.000011 | 272 | 10 |
| FLAC | 9.73 / 9.91 | 10.2 / 37.1 | 0.039 / 0.059 | 37,479 | 15 |
| MP3 | 7.43 / 10.44 | 15.7 / 16.2 | 0.197 / 0.267 | 41,132 | 7 |
| Vorbis | 18.78 / 31.94 | 502 / 502 | 9.72 / 15.49 | 912,560 | 249 |
| AAC-LC | 21.28 / 25.68 | 50.2 / 48.9 | 10.51 / 12.59 | 183,102 | 32 |
| Opus | 83.88 / 68.62 | 102 / 113 | 41.12 / 35.41 | 505,880 | 81 |

### Other decoders on the same compressed bytes

| Peer | Full ms synth / music | First µs synth / music | Synthetic B/op | allocs/op |
|---|---:|---:|---:|---:|
| gen2brain/mp3 v0.1.2 | 10.95 / 17.83 | 16.9 / 18.8 | 10,042,944 | 41,419 |
| jfreymuth/oggvorbis v1.0.5 | 37.06 / 60.59 | 703 / 740 | 1,499,898 | 9,638 |
| gen2brain/aac v0.2.1 | 11.05 / 13.59 | 39.3 / 39.8 | 238,760 | 55 |
| pion/opus v0.2.0 | 91.11 / 77.39 | 125.6 / 134.8 | 666,752 | 73 |

Velora returns S16. The first three peers return float32. Pion returns S16 with Velora's packet reader; the harness validates packet sizes and the final granule but does not copy out trimmed samples. Peer output lengths are checked, **not** waveform equivalence. No uniform peer seek API was assumed. AAC takes about 1.9× the time of gen2brain/aac here. Do not compare CLI wall time to library CPU performance: `BENCH_CLI` includes spawning FFmpeg, stdin transport, decoding to S16 and a null muxer. The Opus CLI explicitly selects libopus. See [synthetic](results/synth.txt) and [music](results/real.txt) logs for all runs, including the CLI.

`TestPCM` compares Velora to FFmpeg, using libopus for Opus. Both sources matched sample counts. WAVE and FLAC were byte-exact; MP3, Vorbis and AAC differed by at most one S16 unit. Opus measured **95.71 dB** synthetic and **32.34 dB** music SNR, with peaks of 1 and **6,563** units respectively. After correcting CELT block ordering and side-channel noise fill, the same music case reached **84.10 dB**, peak **15**. Other excerpts still differ; see the [P14–P16 results](../../docs/reference/performance.md). The smoke-test threshold is not a conformance guarantee.

### Separate format-specific runs

- [MP3](results/mppeer.txt): standalone isolated comparison with the old `04b83ab` fork, no signature detection, 30 s CBR, three runs of five decodes. Velora S16 7.29 ms, fork S16 9.91 ms, Velora float32 7.32 ms, gen2brain 10.79 ms and tphakala/go-mp3 v0.5.0 13.59 ms. The fork is not included in this module. See [MP3 methodology](../mp3/README.md).
- [FLAC](results/fl.txt): the [FLAC module](../flac/README.md) decoded the **entire original** 44.1 kHz 24-bit song, three single decodes each. Velora 92.97 ms, tphakala/go-flac v1.5.0 244.90 ms, mewkiz/flac v1.0.14 800.86 ms. Not the 30 s re-encode above.
