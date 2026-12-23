# Velora 1.0 preparation

The first candidate is `v1.0.0-rc.1`. It is a prerelease, not a stable version. See the [API contract](api.md), [format limits](containers.md) and [performance methodology](performance.md).

## Proposed scope

- Module `github.com/YHQY-Dev/velora`, Go 1.20+, no CGO, no device or external executable at runtime. The root module uses `golang.org/x/sys` for CPU feature detection. Peer decoders live only in separate benchmark modules.
- Review the contracts of `Open`, `OpenFloat32`, `Info`, `SeekFrame`, options and error categories before freezing them. Include `metadata` and `packets` in the compatibility decision: both are already importable. In particular, the pre-release `packets.AAC` result type is now `packets.Audio`. Callers that decode M4A packets themselves must check `ALAC` before assuming AAC.
- Distinguish **Go API stability** from **codec coverage**. Experimental readers can reject unsupported profiles. No blanket bit-exactness claim for lossy codecs. No network recovery, DRM, resampling, audio playback or encoding API.

## New lossless readers

| Format | Implemented boundary | Remaining validation |
|---|---|---|
| ALAC | Single-track M4A, mono/stereo, 16/24/32-bit integers, fixed block length except the last block. MP4 sample tables required. | Independent 32-bit encoder, uncommon edit lists and non-FFmpeg files. |
| WavPack | 4.x/5.x integer lossless, mono/stereo, 32-bit block positions. Checks sample CRC and extended bits where present. Replays for seeks. | More native encoder presets, 8-bit and false stereo. No hybrid/correction, DSD, multichannel groups, float or file MD5 verification. |
| Monkey's Audio | 3.99, standard descriptor and header, embedded frame table, 16/24-bit mono/stereo, below 4 GiB. Checks each decoded frame CRC. | Real-world coverage is limited to 16-bit stereo Normal. Validate other compression levels, 24-bit and pseudo-stereo separately. No legacy header, APEv2 tags or whole-file MD5 verification. |

The readers bound packet, table or block sizes, not total decode time. For untrusted streams enforce application-level input, output and time limits. Container identification does not guarantee the next block is valid.

Format references: [Apple Lossless](https://wiki.multimedia.cx/index.php/ALAC), [WavPack file format](https://www.wavpack.com/WavPack5FileFormat.pdf), [WavPack algorithm](https://www.wavpack.com/WavPack.pdf), [Monkey's Audio theory](https://monkeysaudio.com/theory.html), [APE file structure](https://wiki.multimedia.cx/index.php/Monkey%27s_Audio). Numeric range boundaries are part of the 3.98+ APE stream model. The implementation is tested against PCM, not linked to a reference decoder.

## Local evidence, not certification

Windows/amd64, Go 1.27.0 and 1.20.14, FFmpeg 9.0.2. No music files are tracked.

- Default, `purego`, AVX2/BMI2 disabled and minimum-Go tests passed. `go vet`, Linux ARM64 vet, Windows 386 build and module verification passed. The audio, MP3 and FLAC benchmark modules built and their enabled tests passed. This is not a performance comparison for the new readers.
- A separate downstream module using a local `replace` and `CGO_ENABLED=0` read metadata and packets, decoded all 42,777 frames of a generated stereo ALAC file and sought in float output under Go 1.20.14 and 1.27.0. This does not verify a published module archive.
- 10 generated 15-minute inputs passed sequential playback and nine non-monotonic seeks per file: WAVE, AIFF, FLAC, MP3, Vorbis, Opus, ADTS, AAC/M4A, ALAC and WavPack. Probes compare against uninterrupted decoding; they do not validate audio fidelity by themselves.
- ALAC and WavPack: decoded PCM matched FFmpeg for 44 external encodes (11 local FLAC sources × two codecs × two sample formats). Six seconds starting at 30 s, audio only, `asetnsamples=n=4096:p=0`, encoder input `s16p` or `s32p`. The comparison uses the encoded file's native output width, not the source FLAC width. Automated tests use generated signals instead.
- APE: [external sample](https://samples.ffmpeg.org/A-codecs/lossless/luckynight.ape), SHA-256 `6a7b79a6d530e9847c18119d627bd43c8d27dcefb3ec7ec979b9b6306e34ac15`. All 2,667,168 stereo frames (10,668,672 bytes) matched FFmpeg S16LE. 100 seeks checked, including all 37 frame starts. A synthetic two-frame stream tests range symbols, seeking, corruption and truncation in the repository.
- `FuzzOpen`: 6,489,161 executions in 60 s. `FuzzElement`: 3,836,841 in 20 s. Passing these runs does not prove parser safety.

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
- [ ] Push the reviewed candidate and require green Go checks plus native Linux amd64/arm64 audio checks, race tests and paired performance comparisons on that exact revision. The previous [audio run](https://github.com/YHQY-Dev/velora/actions/runs/51337865445) passed amd64 but failed the ARM64 rotation assertion. The local test now accounts for fused rounding and skips the dependent FLAC comparison when checkout never ran. Native confirmation is still required.
- [ ] Review the remaining fixture gaps above and obtain independent conformance results, or explicitly exclude unverified profiles from the stable guarantee.
- [ ] Validate the chosen candidate in a clean downstream module, review exported API differences and release notes, then authorize tagging and publication separately. Do not move a published tag.
