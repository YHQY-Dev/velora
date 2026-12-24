# Audio decoder benchmarks

Run the codec matrix from the repository root with FFmpeg on `PATH`:

```sh
FFMPEG=ffmpeg CGO_ENABLED=0 go test -run '^$' -bench '^BenchmarkCodecMatrix$' -benchmem ./tests
```

The matrix reports `Probe` input bytes and logical `ReadAt` calls, plus `First`, `Decode`, `ColdSeek` and `WarmSeek`. `WarmSeek` alternates between 90% and 30% after a complete pass, rather than re-reading the same buffered frame. Use `-cpu=1` for comparable runs. CI checks `B/op` ceilings in [matrix.awk](matrix.awk) for 13 codec matrix inputs and six fragmented PCM startup paths. These are allocation budgets, not RSS or latency guarantees. `BenchmarkStreamStartup` measures `ProbeStream` through the first PCM frame, including prefix replay. `probe-B/op` and `first-B/op` count cumulative source bytes, not allocations. See [v2.2.0](../docs/release/v2.2.0.md).

```sh
FFMPEG=ffmpeg CGO_ENABLED=0 go test -run '^$' -cpu=1 -bench '^Benchmark(CodecMatrix|StreamStartup)$' ./tests | tee matrix.txt
awk -f benchmarks/matrix.awk matrix.txt
```

For local file throughput, run `VELORA_LIBRARY=/path/to/collection go test ./tests -run '^$' -bench '^BenchmarkLibraryDecode$' -cpu 1 -benchtime=5x -count=3`. This selects the first 16-bit FLAC, 24-bit FLAC and MP3 in walk order. It includes opening the decoder, reading from a seekable file and draining all PCM, not file discovery or FFmpeg. No input names are used in benchmark labels.

Windows AMD64, i5-14600K, Go 1.27.0, three alternating rounds (median of five-iteration runs) on one local file per row. These are warm filesystem measurements, not a library average or a measure of arithmetic alone.

| Input | Before | After | Source reads/op | Additional allocation/op |
|---|---:|---:|---:|---:|
| FLAC 16-bit | 105.23 ms | 85.96 ms | 7615 → 960 | 32864 B |
| FLAC 24-bit | 85.10 ms | 67.12 ms | 7841 → 988 | 32864 B |
| MP3 | 144.02 ms | 105.61 ms | 18349 → 1177 | 8288 B |

To exclude filesystem I/O, replace `BenchmarkLibraryDecode` with `BenchmarkLibraryMemory`. It preloads one compressed input at a time (256 MiB maximum) outside the timer, then measures decoder setup and complete PCM output to `io.Discard`. The reader still supports seeking and buffering. Compare like-for-like runs of the same benchmark; do not subtract these timings from a different file benchmark run.

The following in-memory comparison starts **after** the file buffering changes above. Same machine and inputs, five alternating runs per build, `-cpu 1 -benchtime=6x`, medians. Allocation counts were unchanged. The smaller 24-bit result has overlapping run ranges and should be treated as tentative.

| Input | Before | After | Reduction | Allocs/op |
|---|---:|---:|---:|---:|
| FLAC 16-bit | 81.25 ms | 77.16 ms | 5.0% | 19 |
| FLAC 24-bit | 61.87 ms | 61.15 ms | 1.2% | 18 |
| MP3 | 100.00 ms | 97.00 ms | 3.0% | 25 |

FLAC now integrates fixed differences, sums older low-order LPC taps first and resumes grouped AMD64 Rice decoding after an unusually long quotient. MP3 extracts direct Huffman plan fields independently on AMD64. Increasing the prefix width from 11 to 12 bits was discarded: it doubled the primary table footprint without a consistent gain.

`go test ./internal/layer3 -run '^$' -bench '^BenchmarkLongHybrid$' -cpu 1 -benchmem` isolates the native MP3 long-block transform and overlap for 32 bands. It skips when there is no native kernel. On the same AMD64 machine, expanding the nine pairs of DCT rows without changing accumulation order took 359–362 ns instead of 392–394 ns (two interleaved runs per build, zero allocations). This does not measure full MP3 decoding.

### High-depth FLAC, MP3 synthesis and index storage

A separate before/after comparison starting from the preceding algorithm changes, same AMD64 machine. Medians of three interleaved runs per build, `-cpu 1`. Run `go test ./internal/flac ./internal/layer3 -run '^$' -bench 'LPC24|Rice24|Synthesis|MP3Setup' -benchtime=100ms -count=3`. LPC includes resetting 4096 input samples. Rice uses seeded bitstreams, not a claim about the distribution of parameters in 24-bit recordings.

| Kernel | Before | After |
|---|---:|---:|
| LPC orders 9 / 13 / 17 | 16293 / 16357 / 16129 ns | 7552 / 7313 / 7739 ns |
| LPC orders 16 / 24 / 32 | 8014 / 9327 / 10729 ns | 7579 / 7858 / 8582 ns |
| Rice k=17 / 20 / 23 | 9186 / 9234 / 9305 ns | 7974 / 9223 / 9054 ns |
| MP3 synthesis 12 / 24 / 32 active bands | 647 / 706 / 704 ns | 636 / 670 / 662 ns |

`MP3Setup` opens a synthetic stereo frame and enables seeking. Integer and float open costs fell from 41648 and 49840 to 4240 B/op each, **before** synthesis. The index case includes 256 simulated checkpoint opportunities and read-ahead, without PCM synthesis: 677776 → 82384 B/op. These are cumulative allocations, not peak or retained memory. The first-frame matrix includes deferred allocations.

`BenchmarkLibraryMemory` with `-benchtime=8x`: FLAC16 76.93 → 76.89 ms, FLAC24 61.33 → 60.35 ms, MP3 97.32 → 95.62 ms. MP3 allocations fell from 678910 to 115629 B/op (25 → 20 allocations). Small whole-track timing differences on one input per format should not be extrapolated to other collections.

For seek I/O, run `FFMPEG=ffmpeg go test ./tests -run '^$' -bench '^BenchmarkColdScan$' -benchtime=3x -count=3`. Each iteration opens a 36-second file and seeks to second 35. `reads/op` counts logical source calls, not disk transactions. Encoding is outside the timer. For transform and conversion costs, run `go test ./internal/mdct ./internal/pcm -run '^$' -bench . -cpu 1 -benchmem` with and without `-tags purego`.

Historical results: [v2.1.0 measurements](../docs/release/v2.1.0.md) include the test conditions and caveats.

For focused comparisons see [audio](audio/README.md), [MP3](mp3/README.md) and [FLAC](flac/README.md). The [v2.0.0 report](../docs/release/v2.0.0.md#性能验证) compares AMD64 and ARM64 against v1.4.0.

For damage testing, run `VELORA_FUZZ_MATRIX=1 FFMPEG=ffmpeg go test ./tests -run '^$' -fuzz '^FuzzMatrix$' -fuzztime=30s`. The corpus contains mutation parameters, not audio. `VELORA_VECTORS`, `VELORA_TAK`, `VELORA_MPC_TOOLS` and `VELORA_HE` enable extra seeds; reproduce failures with the same tools and fixture versions. Use `LONG_STREAM=1 VELORA_SOAK=1 FFMPEG=ffmpeg go test -timeout=30m -run '^TestLongStream$' ./tests` for eight 15-minute passes per input.

## Historical measurements

See [v1.4.0 measurements](../docs/release/v1.4.0.md#measurements) for startup, decode, random access, peer comparisons and the scope of the Opus checks.

See [v1.3.0 measurements](../docs/release/v1.3.0.md#measurements) for the local comparison and [native Linux results](../docs/release/v1.3.0.md#native-linux-results) for amd64 and arm64, including where the scalar path was faster.

## v1.2.0 vs v1.1.0

Windows amd64, i5-14600K, Go 1.27.0, CGO disabled. Median of five 300 ms runs per case, separate runs of the two trees. The matrix uses 2.56 s generated stereo inputs; cold seek includes opening, seeking to 90% and reading four bytes. This is **not** a long-file latency bound. Times in microseconds, allocation in bytes per full decode.

| Input | Cold seek, old → new | Decode, old → new | B/op, old → new |
|---|---:|---:|---:|
| FLAC | 787 → 29 | 857 → 857 | 25357 → 25357 |
| MP3 | 619 → 22 | 711 → 681 | 46651 → 46649 |
| Vorbis | 1725 → 687 | 1816 → 2066 | 366622 → 366670 |
| Opus | 4208 → 3989 | 4660 → 4544 | 108304 → 83621 |
| ADTS | 1045 → 334 | 1155 → 1244 | 100738 → 92598 |
| AAC/M4A | 1059 → 347 | 1148 → 1171 | 104092 → 95957 |
| Ogg FLAC | — → 236 | — → 1060 | — → 84190 |

The improvements are concentrated in seeking and allocation. Full Vorbis and ADTS decode were slower in this run; do not infer a general throughput gain. Opus skips packing but still reconstructs predictive state. A separate HE-AAC microbenchmark (`go test -bench Synthesis -benchtime=300ms -count=3 ./internal/aac/he`) went from 134 to 73 µs per QMF synthesis after sharing symmetric modulation terms. This compares two development implementations, not a v1.1.0 HE decoder.

```sh
FFMPEG=ffmpeg CGO_ENABLED=0 go test -run '^$' -bench '^BenchmarkCodecMatrix$/(ADTS|M4A|Opus|FLAC|MP3|Vorbis|OggFLAC)$/(Decode|ColdSeek)$' -benchmem -count=5 -benchtime=300ms ./tests
```

## v1.1.0 codec matrix

```sh
export VELORA_VECTORS="$PWD/.git/vectors" FFMPEG=ffmpeg
bash benchmarks/vectors.sh "$VELORA_VECTORS"
go test -count=1 -v -run '^(TestCELLAR|TestCodecMatrix)$' ./tests
go test -run '^$' -bench '^BenchmarkCodecMatrix$' -benchtime=150ms -count=3 ./tests
```

The script verifies pinned SHA-256 hashes before installing external inputs. [IETF CELLAR](https://github.com/ietf-wg-cellar/flac-test-files) subset files 03, 45, 61, 63 and 64 exercise tiny blocks, unknown duration, predictor overflow and zero-width escapes through STREAMINFO PCM digest validation. The matrix compares FFmpeg file output to Velora (exact S16LE for lossless, ≥60 dB SNR for these lossy signals) and checks three seeks against uninterrupted decoding. WAVE, AIFF, AIFF-C, FLAC, MP3, Vorbis, Opus, ADTS, AAC/M4A, ALAC and WavPack use 2.56 s of generated 48 kHz stereo; APE uses the longer external recording described in the release notes. Compare throughput, not raw decode time, across different durations.

Decode includes open and drain, First includes open and the first read. ColdSeek opens then seeks to 90%; WarmSeek repeats that position after a full pass. Both read PCM. Inputs are in memory; file I/O, encoding and reference decoding are outside timing. On Windows/amd64 i5-14600K, Go 1.27.0, FFmpeg 9.0.2, individual 150 ms runs before/after the changes measured WavPack cold 7.59 → 0.137 ms and warm 7.58 → 0.063 ms. ADTS decode allocations fell from 128,757 to 100,708 B/op (24 to 23 allocations); this is not a throughput speedup claim. CI records native and scalar overlap timings separately.

## P17–P19: resource use, latency and output comparisons

Windows/amd64, i5-14600K, Go 1.27.0. Three alternating pairs against `d7cc53e` (`b3` = baseline, `end` = candidate), median `BenchmarkAudio/<format>/Velora/Full -cpu=1 -benchtime=300ms`. Each operation includes the input wrapper, signature detection, open and complete decode of the same 30 s synthetic stereo stream; output storage is reused. [Runs](audio/results/p19/paired.txt) · [Detailed metrics](audio/results/p19/default.md) · [purego](audio/results/p19/purego.md) · [Reproduce](audio/README.md#resource-reports).

| Format | Allocations before → after | Heap bytes before → after | Wall ms before → after |
|---|---:|---:|---:|
| WAVE | 10 → 4 | 272 → 192 | 0.172 → 0.172 |
| FLAC | 15 → 8 | 37,472 → 25,059 | 9.667 → 9.739 |
| MP3 | 7 → 4 | 41,132 → 41,072 | 7.286 → 7.420 |
| Vorbis | 248 → 49 | 912,552 → 373,240 | 15.676 → 15.751 |
| AAC | 33 → 13 | 183,148 → 127,296 | 16.429 → 16.664 |
| Opus | 80 → 18 | 505,872 → 157,896 | 79.522 → 77.880 |

These are allocation improvements, not a general speedup. MP3 remains 112 bytes above 40 KiB. FLAC now uses the standard 4 KiB buffered reader instead of 16 KiB. On two full-length 24-bit memory inputs the median changed from 93.35 to 94.98 ms and 162.79 to 163.61 ms. File and network I/O costs may differ.

Ogg borrows complete packets from page storage. Vorbis stores only provably integral, bounded vectors as int16, retaining double precision otherwise. Transform coefficients are initialized once per legal size, not per decoder; FFT work stays private. The Opus shell prefix array uses 2,171 uint32 values plus row descriptors instead of a 177 × 129 grid. These shared costs are not counted as per-stream allocations. The process peak includes shared tables, input, runtime and benchmark code.

### Steady state and playback

In a separate isolated worker run, five formats allocated nothing between the first nonempty read and EOF. Opus still allocated 57,376 bytes in three allocations. These observations apply to the measured streams only. A seekable reader retained approximately 825 KiB Vorbis, 593 KiB AAC and 882 KiB Opus versus 357, 124 and 115 KiB on pipes, respectively. Do not use cumulative B/op as a working-set estimate.

The repeated rewind test found that Vorbis could retain a second decoder (~357 KiB) alongside the original index. Ogg now saves a header cursor when the page permits it and preserves it through thinning. On 30 replays of each already indexed 30 s stream, post-GC heap deltas ranged from −48 to +32 bytes. This is not a test of an uninterrupted 15-minute file.

A separate 10 ms paced trial during development (before the final FLAC buffer reduction and Opus prefix compaction) measured 0.47–1.20% of a single logical CPU including timer and scheduling costs. No measured deadline misses or GCs. P99 fill times in µs: WAVE 25.7, FLAC 130.1, MP3 153.8, Vorbis 95.7, AAC 101.8, Opus 172.8. This models an in-memory consumer, not audio-device latency. The default report's `read10` is **unpaced**.

### Why Opus reference output matters

On excerpt 11, 395 of 406 frames with a central-region error over 5 S16 units also hit full scale. We compared the same Velora PCM against two FFmpeg/libopus paths: native integer output (soft clipping) and `-request_sample_fmt flt` followed by saturated S16 conversion. The latter matches Velora's conversion policy. Excerpt 11 measured **34.87 vs 80.23 dB**, peak **3,818 vs 139**. This is a change of reference, not a decoder accuracy gain. Across [all 11 excerpts](audio/results/p19/opus.csv), median SNR was 56.24 vs 83.52 dB; the aligned comparison still ranged from 75.89 to 86.07 dB and peaked at 141 units. Both measurements remain visible. Neither is a conformance test.

## P14–P16: Opus accuracy, decode speed and indexed seeks

Windows/amd64, i5-14600K, Go 1.27.0, against `6a9a46b`. Five alternating pairs of `BenchmarkStream/Stereo -cpu=1 -benchtime=250ms`, median ms per entire non-seekable stream. Same 30 s synthetic inputs and two full-length external FLAC songs as P13. [Raw timings and Opus errors](audio/results/p14-p16.txt).

| Format | Before | After | Time saved |
|---|---:|---:|---:|
| ADTS AAC-LC | 20.782 | 16.134 | 22.4% |
| Vorbis | 18.629 | 15.333 | 17.7% |
| Opus | 83.360 | 75.777 | 9.1% |

AAC decodes whole bands with 13-bit spectral prefixes and signed inverse quantization. This trades shared memory for speed: the 11 five-byte prefix arrays now total 440 KiB instead of 110 KiB. AVX2 rotates the FFT output directly into the four IMDCT quadrants and combines equal-length AAC and Vorbis windows with overlap history. CELT skips unnecessary permutations, accelerates raw-bit reads and bypasses inactive pitch filters. MP3 synthesis unrolling and alternate FLAC Rice thresholds gave no consistent benefit and were discarded. MP3 (7.38 ms) and FLAC (93.36/162.75 ms) are unchanged controls, not claimed gains.

### Seek after sequential decoding

`benchmarks/audio` synthetic `Seek50`, `-cpu=1 -benchtime=150ms -count=3`, median ms, separate batches. Each iteration seeks to 15 seconds and checks one stereo frame on an already decoded input. The index is built outside the timer. Times depend on the distance to the previous checkpoint; these are not arbitrary cold seek latencies.

| Format | Replay | Indexed | Allocated per seek, before → after |
|---|---:|---:|---:|
| Vorbis | 9.392 | 0.357 | 907,037 → 56 B |
| ADTS AAC-LC | 10.354 | 0.370 | 178,096 → 24 B |
| Opus | 40.962 | 0.099 | 382,354 → 56 B |

The [index](../docs/api.md#positioning) trades retained decoder history for less replay. These per-seek figures exclude the retained states. `TestCheckpointFFmpeg` compares partial reads across repeated seeks against sequential PCM, including M4A edits. `TestOpusLongStream` exercises five minutes of synthetic packets, index thinning and truncated final pages.

### Opus verification

Fully recombined CELT transients must not be permuted as multiple blocks. Uncoded side partitions also must not consume random noise. On the original P13 music excerpt, these fixes improved S16 signal-to-error ratio versus FFmpeg/libopus from **32.34 to 84.10 dB** and reduced peak error from **6,563 to 15**. Across 11 in-memory transcodes (seconds 30–60, 48 kHz stereo, 192 kb/s), median SNR was **56.24 dB**, range **34.87–85.14 dB**, worst peak **3,818**. Opus is not bit-exact. The 30 synthetic tone, sweep and noise streams covered SILK, CELT, hybrid and transitions (38.19–105.92 dB). No recordings are distributed.

The [previous native ARM64 run](https://github.com/YHQY-Dev/velora/actions/runs/51300163813) passed at `6a9a46b`, with paired stereo time reductions of 9.50% MP3, 3.88% FLAC, 19.39% Vorbis, 27.82% Opus and 24.87% AAC. These are P11–P13 results, not measurements of the changes above.

## P11–P13: native kernels and multi-format decoding

Windows/amd64, i5-14600K, Go 1.27.0. Median ms per complete decode; five pairs alternating order against `816c7b7`, `BenchmarkStream -cpu=1 -benchtime=200ms`. Inputs: the 30 s synthetic streams used by the codec benchmarks and the same two **full-length** external 24-bit stereo FLAC tracks described below. The FLAC rows are different songs, not controlled sample-rate comparisons. In the [raw paired timings](audio/results/paired.txt) `base` is `816c7b7`, `final` is this change, and the FLAC `Mono` slot was repurposed for the 96 kHz stereo track. See [peer comparisons, first reads, seeks and accuracy](audio/README.md) for a separate, auto-detected workload.

| Input | Before | After | Time saved | Target (ms) |
|---|---:|---:|---:|---:|
| MP3 stereo | 7.519 | 7.352 | 2.2% | 7 |
| MP3 mono | 5.396 | 5.257 | 2.6% | — |
| FLAC 44.1 kHz | 103.503 | 93.945 | 9.2% | 85 |
| FLAC 96 kHz | 203.414 | 162.759 | 20.0% | 170 |
| Vorbis stereo | 29.063 | 18.641 | 35.9% | 20 |
| ADTS AAC-LC stereo | 32.345 | 20.853 | 35.5% | 22 |
| Ogg Opus stereo | 111.889 | 82.604 | 26.2% | 60 |

MP3's small change is close to run-to-run variation. Its AVX2 synthesis now loads preordered columns. FLAC uses bounded Rice groups and order-specific prediction for orders 5–8; a vector reduction for order 8 lost to scalar unrolling. AAC caches short spectral prefixes, Vorbis uses incremental floor interpolation, and Opus specializes low-dimensional PVQ, angle decoding and overlap processing. These three formats also share the first MDCT butterfly optimization and vector stereo packing. All eleven external FLAC decodes matched the previous PCM hashes.

ARM64 now shares MP3 pair plans, uses a fused long-block path and wider NEON synthesis, and has CLZ Rice decoding, parallel LPC sums and stereo PCM packing. The [previous native job](https://github.com/YHQY-Dev/velora/actions/runs/51293038894/job/158448843380) measured **30.89/19.29 ms** for MP3 stereo/mono. Cross-compilation and emulated kernel checks do **not** establish a speedup. Native comparisons and peer reports run on the next GitHub Actions build; the 20–35% ARM64 goal is unverified.

## P10: MP3 to S16LE on amd64

Windows/amd64, i5-14600K, Go 1.27.0, `-cpu=1`. Median milliseconds per stream; lower is better. Five rounds rotated the starting decoder. Each measurement decoded the whole input eight times (once for the full song), including construction and draining a non-seekable memory stream to a reused buffer. File I/O and transcoding were outside timing. The external comparator is the **optimized go-mp3 fork**, not upstream v0.3.4.

| Input | Velora `3aa5b4b` | go-mp3 `04b83ab` | Velora P10 | Time vs `3aa5b4b` | Time vs fork |
|---|---:|---:|---:|---:|---:|
| Stereo tones, 30 s, 44.1 kHz CBR | 10.047 | 9.872 | 7.321 | −27.1% | −25.8% |
| Mono noise, 30 s, 48 kHz VBR | 7.656 | 6.048 | 5.210 | −31.9% | −13.9% |
| 11 music excerpts, 30 s each, median | 15.122 | 12.384 | 10.466 | −30.8% | −15.5% |
| Full stereo song, 9,584,893 bytes | 144.936 | 106.841 | 94.801 | −34.6% | −11.3% |

The [synthetic commands](mp3/README.md#reproduce) use FFmpeg and libmp3lame. Music excerpts used seconds 30–60 of 11 external FLAC files, encoded in memory at 44.1 kHz stereo, 192 kb/s, without Xing or ID3v2. Each decoder returned 2,649,600 samples per excerpt. P10 took 10.153–11.177 ms and beat the fork on all 11. The 11 ms goal applies to the median, not every track. The full-song median is close to the 95 ms target and can cross it between runs. No music files are distributed.

The fork expands mono to stereo and does not apply the same gapless trimming (21,134,592 samples vs Velora's 21,128,792 on the full song). These are native S16 API timings, not claims of identical output across projects. Velora's PCM matched `3aa5b4b` byte for byte on the two synthetic inputs, all 11 excerpts and the song. P10 uses BMI1/BMI2 prefix plans and AVX2/FMA when supported. The 29 primary plans use 464 KiB in total, plus secondary tables and a 16 KiB pair-value table. Shared initialization is excluded from per-stream allocations (41,024 B, 3 allocations for the synthetic streams). These figures do not predict ARM64 performance.

## P9: Vorbis

Windows/amd64, Go 1.27.0, Core i5-14600K. Five alternating pairs, single CPU, 400 ms per case. The baseline is the initial local P8 implementation (not `699dec7`, which predates Vorbis). The candidate uses an N/2 complex FFT instead of a zero-padded 2N transform, preallocated code trees and eight-bit prefix lookups. Both runs include setup and full S16 decoding of 30 seconds encoded with libvorbis quality 5.

| Input | Median before → after | Paired time change | Allocations before → after |
|---|---:|---:|---:|
| 44.1 kHz stereo, synthesized tones | 73.66 → 34.06 ms | −53.30% | 500 → 244 |
| 48 kHz mono, seeded noise | 48.92 → 21.90 ms | −55.23% | 499 → 233 |

Run `bash benchmarks/mp3/compare.sh /path/to/vorbis-capable-base /tmp/audio/vorbis Vorbis` to compare two Vorbis-capable trees. The paired percentage is the median of ratios, not the ratio of the two medians.

## P9: shared SIMD transform and ADTS buffer reuse

A separate five-pair run on the same host compares the scalar FFT above against AVX2. AAC also reuses the transport header and packet storage. Inputs are 30 seconds, using the same signal generators as above. AAC uses the FFmpeg AAC-LC encoder at 192/96 kbit/s. The baseline is the local pre-SIMD tree, not a published version. No speedup is inferred for ARM64: 55 NEON stage configurations passed a bitwise comparison under emulation, pending native timing.

| Codec | Median before → after | Paired time change | Allocations before → after |
|---|---:|---:|---:|
| Vorbis stereo | 34.03 → 29.16 ms | −14.61% | 244 → 244 |
| Vorbis mono | 21.74 → 19.42 ms | −11.12% | 233 → 233 |
| AAC stereo | 37.27 → 32.52 ms | −12.00% | 1,335 → 32 |
| AAC mono | 26.68 → 23.84 ms | −10.71% | 1,432 → 21 |

Use `bash benchmarks/mp3/compare.sh /path/to/aac-capable-base /tmp/audio/aac AAC`. CI skips comparisons when the baseline lacks the corresponding decoder.

## P9: Ogg Opus

Same host and five-pair protocol. The baseline is the first local PCM decoder before in-place radix-3/5 transform stages. The candidate also includes SILK predictor and CELT folding fixes. Each run decodes 30 seconds at 48 kHz. These high-rate inputs primarily exercise CELT; they do not measure low-rate speech throughput.

| libopus input | Median before → after | Paired time change | Allocations before → after |
|---|---:|---:|---:|
| Stereo tones, 192 kb/s | 124.89 → 111.59 ms | −10.56% | 83 → 81 |
| Mono noise, 96 kb/s | 50.40 → 43.63 ms | −13.44% | 70 → 68 |

Run `bash benchmarks/mp3/compare.sh /path/to/opus-capable-base /tmp/audio/opus Opus` with two Opus-capable checkouts.

## Local paired runs vs `699dec7`

Windows/amd64, Go 1.27.0, Core i5-14600K. Median milliseconds per entire decode, five pairs with alternating execution order, `-test.cpu=1`. Use the standalone modules under `benchmarks/mp3` and `benchmarks/flac` with `-test.bench=Decode/Velora`. Each run uses `-test.benchtime=10x` for the 30-second synthetic MP3 streams, `1x` for external files. See the module READMEs for input preparation and measurement boundaries. External audio is not distributed. These are separate runs from the earlier peer comparisons.

| Input | Bytes | Before | After | Time change |
|---|---:|---:|---:|---:|
| FLAC 44.1 kHz / 24 | 50,893,686 | 153.042 | 104.636 | −31.6% |
| FLAC 96 kHz / 24 | 76,981,140 | 278.313 | 207.195 | −25.6% |
| FLAC 44.1 kHz / 16 | 36,097,193 | 181.820 | 135.281 | −25.6% |
| MP3 stereo S16 | 721,023 | 10.124 | 10.183 | +0.6% |
| MP3 mono S16 | 325,340 | 7.637 | 7.762 | +1.6% |
| MP3 song S16 | 9,584,893 | 154.927 | 144.859 | −6.5% |
| MP3 song F32 | 9,584,893 | 158.914 | 146.403 | −7.9% |

The FLAC decoder uses BMI2/LZCNT for bounded Rice batches and PCLMULQDQ/SSSE3 for long CRC spans. The MP3 AVX2 mid/side path is specific to joint stereo without intensity coding. Neither synthetic case demonstrates a speedup. A combined Huffman/power table and a sparse synthesis variant were discarded after mixed results. The 8/6 ms MP3 targets were not met. The non-seekable MP3 harness still measures three allocations: the reader, its interface wrapper and decoder state. Changing the harness to omit the first two would not be an equivalent improvement.

A later five-pair Rice unpacking run measured 102.66, 201.93 and 132.60 ms on the three FLAC inputs in table order. The 85 and 170 ms targets for 24-bit FLAC remain unmet.

## Native ARM64 and CI

[Run 51231572786](https://github.com/YHQY-Dev/velora/actions/runs/51231572786) on Linux ARM64 measured **the preceding revision**, not the new NEON kernels. MP3 went from 44.82 to 37.40 ms stereo and 27.02 to 23.06 ms mono. The new synthesis, rotation, LPC and stereo packing routines were checked under instruction emulation, not timed there. Native performance is pending CI.

The native amd64 and arm64 jobs run paired comparisons for MP3, FLAC, Vorbis, AAC and Opus when the baseline supports them. To reproduce locally with FFmpeg on PATH:

```sh
bash benchmarks/mp3/compare.sh /path/to/base /tmp/audio/mp3
bash benchmarks/mp3/compare.sh /path/to/base /tmp/audio/flac FLAC
```

FLAC uses 15 s of synthetic 96 kHz stereo 24-bit and 44.1 kHz mono 16-bit audio. Both workflows compare output sizes, timing, bytes and allocations; timing checks are not a replacement for PCM tests.
