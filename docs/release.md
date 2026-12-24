# Velora v1.4.0

Install with `go get github.com/YHQY-Dev/velora@v1.4.0` (Go 1.20+, no CGO).

- Correct SILK synthesis, stereo transitions and CELT folding/anti-collapse. Add optional full-stream Opus PCM comparison.
- Reduce repeated Vorbis setup, AAC working storage and Ogg CRC cost. Speed up common stereo ALAC/WavPack paths and avoid DSDIFF per-block scratch allocations.
- Add bounded TAK indexing, Musepack preroll, adjacent M4A reads and implicit HE-AAC double-clock edit handling. Improve stereo resampling and album peak fallback.
- See [measurements, reference provenance and release checks](v1.4.0.md). No new runtime dependencies or changes to format stability guarantees. The [TAK source obligations](../internal/tak/NOTICE) apply to the new seek implementation too.

## Historical release: v1.3.0

Install with `go get github.com/YHQY-Dev/velora@v1.3.0` (Go 1.20+, no CGO). This release focuses on read-only music playback, not editing, encoding or device management.

- Select M4A tracks, play multichannel AAC-LC and downsampled HE-AAC, and restore supported WavPack hybrid streams with a matching `.wvc` file.
- New experimental inputs: TTA1, TAK codec 2, Musepack SV8, WebM Opus/Vorbis, raw DSF/DSDIFF and integer PCM in CAF, AU and Wave64.
- Use `cue`, `metadata` and [optional playback adapters](playback.md) for navigation, lyrics, gapless resampling, channel mixing, ReplayGain, waveform bins and integrated loudness. Existing entry points retain their default output behavior.
- See [validation, measurements and profile limits](v1.3.0.md). Standard 16-bit mono/stereo lossless WavPack is supported; this does not promote all WavPack modes.

## Distribution

Velora's own code is [Apache-2.0](../LICENSE). Retain applicable third-party notices. In particular, distributors of binaries containing the MPL-2.0 TAK implementation must make the covered source, including changes, available and tell recipients how to obtain it. See [TAK notice](../internal/tak/NOTICE), [MPL-2.0](../internal/tak/LICENSE) and [v1.4.0 TAK source](https://github.com/YHQY-Dev/velora/tree/v1.4.0/internal/tak) or [v1.3.0 TAK source](https://github.com/YHQY-Dev/velora/tree/v1.3.0/internal/tak). Also see [Musepack MIT and BSD notices](../internal/musepack/NOTICE), [Opus](../internal/opus/COPYING) and [HE-AAC provenance and licenses](../internal/aac/he/PROVENANCE.md).

## Historical release: v1.2.0

The following sections describe v1.2.0 and earlier releases; their limits and validation results are historical.

- Adds IEEE float and RF64 WAVE, Ogg FLAC, 4–32-bit FLAC and APEv2 metadata.
- Expands experimental decoding to multichannel ALAC and Opus, double-rate HE-AAC v1/v2 and WavPack hybrid base streams.
- Reduces cold seek times on several formats and allocations for AAC and Opus. Full decode throughput varies; see the [measurements](performance.md#v120-vs-v110) and the validation notes below.

## Historical changes: v1.1.0

- The stable API check now rejects incompatible changes relative to `v1.0.0`, not compatible additions. Experimental codec boundaries below still apply.
- WavPack uses a bounded block index and scans headers on cold seeks. Only decoded blocks have their payload CRC checked. M4A packet short reads now report `io.ErrUnexpectedEOF` rather than clean EOF.
- AAC shares quantization and synthesis scratch between serial channels. ARM64 uses NEON for MDCT overlap in AAC and Vorbis; `purego` retains scalar execution.
- [Compatibility matrix and benchmarks](performance.md#v110-codec-matrix): twelve paths, five IETF CELLAR FLAC vectors and one external APE file. This is not full codec certification.

## Historical validation: v1.0.0

The first stable release keeps the public API and decoder implementations of `v1.0.0-rc.1`. It adds compatibility tests and an automated API comparison. See the [API contract](api.md), [format limits](containers.md) and [performance methodology](performance.md).

## Frozen API and experimental coverage

- Module `github.com/YHQY-Dev/velora`, Go 1.20+, no CGO, no device or external executable at runtime. The root module uses `golang.org/x/sys` for CPU feature detection. Peer decoders live only in separate benchmark modules.
- The API freeze covers the root package, `metadata` and `packets`. Go checks compare module exports against `08e375bb654218b48af84a942fb6ece49c37eaa0` (`v1.0.0-rc.1`) using `apidiff`. During the freeze both additions and incompatible changes require review. Behavioral compatibility still requires tests. In particular, the pre-release `packets.AAC` result type is now `packets.Audio`. Callers that decode M4A packets themselves must check `ALAC` before assuming AAC.
- Distinguish **Go API stability** from **codec coverage**. Experimental readers can reject unsupported profiles. No blanket bit-exactness claim for lossy codecs. No network recovery, DRM, resampling, audio playback or encoding API.

## New lossless readers

| Format | Implemented boundary | Remaining validation |
|---|---|---|
| ALAC | Single-track M4A, 1–8 channels, 16/24/32-bit integers, fixed block length except the last block. MP4 sample tables required. | Independent 32-bit encoder, uncommon edit lists and non-FFmpeg files. |
| WavPack | 4.x/5.x integer lossless or hybrid base, mono/stereo, 32-bit block positions. Checks sample CRC and extended bits where present. Header-based seeks since v1.1.0. | More native encoder presets beyond FFmpeg. No correction files, DSD, multichannel groups, float or file MD5 verification. |
| Monkey's Audio | 3.99, standard descriptor and header, embedded frame table, 16/24-bit mono/stereo, below 4 GiB. Checks each decoded frame CRC. | Real-world coverage is limited to 16-bit stereo Normal. Validate other compression levels, 24-bit and pseudo-stereo separately. No legacy header, APEv2 tags or whole-file MD5 verification. |

The readers bound packet, table or block sizes, not total decode time. For untrusted streams enforce application-level input, output and time limits. Container identification does not guarantee the next block is valid.

### v1.2.0 validation

- `go test -run 'TestRFC9639|TestFLACChannels|TestRF64LargeOffset|TestWaveFloatBoundaries' .` checks the three RFC 9639 Appendix D digests, FLAC depths 4–32 in four stereo assignments, RF64 addressing past 4 GiB without allocating a large file, and float saturation versus native output.
- `FFMPEG=ffmpeg WAVPACK=wavpack go test -run 'TestExtendedFormats|TestHybrid' .` generates 5.1 ALAC and Opus, floating-point WAVE, RF64, WavPack APEv2 and Ogg FLAC fixtures and checks hybrid base decoding with the WavPack CLI (`-b3`, mono and stereo). No `.wvc` reconstruction. RF64 supports a large `data` chunk, not other chunks requiring size-table substitution.
- `VELORA_HE=/path/to/testdata go test -run '^TestHE$' -v .` uses nine local ADTS/M4A inputs and matching `.ffmpeg.s16` references from CloudBurrow `aa9d97fa88beeae51bd40280621767963dc02bcc`, `third_party/aac-go/testdata`. The M4A probes account for the 2112-frame edit. These checks are not ISO certification. See [third-party provenance](../internal/aac/he/PROVENANCE.md).
- `FFMPEG=ffmpeg LONG_STREAM=1 go test -timeout=15m -run '^TestLongStream$' .` checks eleven 15-minute files, reopening each before seeking. This tests exact positioning, not speed. Skipped payloads are not necessarily decoded or checksum-verified; use sequential playback for validation.

Format references: [Apple Lossless](https://wiki.multimedia.cx/index.php/ALAC), [WavPack file format](https://www.wavpack.com/WavPack5FileFormat.pdf), [WavPack algorithm](https://www.wavpack.com/WavPack.pdf), [Monkey's Audio theory](https://monkeysaudio.com/theory.html), [APE file structure](https://wiki.multimedia.cx/index.php/Monkey%27s_Audio). Numeric range boundaries are part of the 3.98+ APE stream model. The implementation is tested against PCM, not linked to a reference decoder.

## Local evidence, not certification

Windows/amd64, Go 1.27.0 and 1.20.14, FFmpeg 9.0.2. No music files are tracked.

- Default, `purego`, AVX2/BMI2 disabled and minimum-Go tests passed. `go vet`, Linux ARM64 vet, Windows 386 build and module verification passed. The audio, MP3 and FLAC benchmark modules built and their enabled tests passed. This is not a performance comparison for the new readers.
- A separate downstream module using a local `replace` and `CGO_ENABLED=0` read metadata and packets, decoded all 42,777 frames of a generated stereo ALAC file and sought in float output under Go 1.20.14 and 1.27.0. This does not verify a published module archive.
- 10 generated 15-minute inputs passed sequential playback and nine non-monotonic seeks per file: WAVE, AIFF, FLAC, MP3, Vorbis, Opus, ADTS, AAC/M4A, ALAC and WavPack. Probes compare against uninterrupted decoding; they do not validate audio fidelity by themselves.
- ALAC and WavPack: decoded PCM matched FFmpeg for 44 external encodes (11 local FLAC sources × two codecs × two sample formats). Six seconds starting at 30 s, audio only, `asetnsamples=n=4096:p=0`, encoder input `s16p` or `s32p`. The comparison uses the encoded file's native output width, not the source FLAC width. Automated tests use generated signals instead.
- APE: [external sample](https://samples.ffmpeg.org/A-codecs/lossless/luckynight.ape), SHA-256 `6a7b79a6d530e9847c18119d627bd43c8d27dcefb3ec7ec979b9b6306e34ac15`. All 2,667,168 stereo frames (10,668,672 bytes) matched FFmpeg S16LE. 100 seeks checked, including all 37 frame starts. A synthetic two-frame stream tests range symbols, seeking, corruption and truncation in the repository.
- `FuzzOpen`: 6,489,161 executions in 60 s. `FuzzElement`: 3,836,841 in 20 s. Passing these runs does not prove parser safety.

## RC.1 downstream validation

- A Windows/amd64 player built against the published module without a local replacement. Its file-backed playback path decoded 11 FLAC files and one MP3 (2,888.48 seconds total). All 240 post-EOF seek probes matched sequential float samples. No recordings are distributed. This tests the decoder and player adapter, not audible device output.
- Generated MP3/FLAC input: 100 replacements with independent loop readers, 1,000 exact seeks and 20 Windows decode-ring replacements with 50 rapid seek requests each. Mono expansion, final partial reads, rewind and seeking before download completion passed. All ten 15-minute long-stream cases passed again.
- The FFmpeg matrix adds ALAC compression level 0 and order 12 at 96 kHz, plus WavPack unsigned 8-bit, false stereo, joint and independent stereo. APE checks two one-sample frames for each of 20 combinations (levels 1000–5000, 16/24-bit, mono/pseudo-stereo) against known PCM and FFmpeg. These do **not** test sustained adaptive prediction at every level. The experimental profiles remain outside the stable coverage guarantee.

## Recheck from a clean candidate

```sh
export FFMPEG=ffmpeg
export CGO_ENABLED=0
go mod verify
go vet ./...
go test -count=1 ./...
go test -count=1 -tags purego ./...
GODEBUG=cpu.avx2=off,cpu.bmi2=off go test -count=1 ./...
LONG_STREAM=1 go test -timeout=15m -count=1 -run '^TestLongStream$' .
go test -run '^$' -fuzz '^FuzzOpen$' -fuzztime=60s .
go test -run '^$' -fuzz '^FuzzElement$' -fuzztime=20s ./internal/alac
```

Use FFmpeg with libmp3lame, libvorbis, libopus, AAC, ALAC and WavPack encoders. Run the minimum-version job separately. The benchmark modules use newer Go toolchains. On a platform with a C compiler, also run `CGO_ENABLED=1 go test -race ./...`; only the race detector needs CGO.

## Decisions and gates before tagging

- [x] Adopt [Apache-2.0](../LICENSE) for Velora. The RFC 6716 [Opus notice](../internal/opus/COPYING) continues to apply to its covered material and must accompany redistributions as required. Review third-party terms when packaging binaries.
- [x] Use a release candidate for downstream testing. Freeze the public Go API for review, including `metadata` and `packets`. Experimental codec coverage is not a guarantee of support for every profile.
- [x] RC.1 passed [Go checks](https://github.com/YHQY-Dev/velora/actions/runs/51347373104) and [native Linux amd64/arm64 audio, race and performance checks](https://github.com/YHQY-Dev/velora/actions/runs/51347372903). A clean downstream module installed the tag under Go 1.20.14 and 1.27.0.
- [x] Exclude unverified experimental profiles from the stable guarantee.
- Publish only after the final revision passes all checks, including the API comparison. Use the [release page](https://github.com/YHQY-Dev/velora/releases/tag/v1.0.0) to identify the published revision. Do not move a published tag.
