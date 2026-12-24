# Playback helpers (v1.3.0)

These APIs are read-only. The decoder does not apply gain, change rate or mix channels by default. Device management and scheduling remain the player's responsibility.

## Select and navigate

- `velora.M4ATrackCount(file, size)` counts sound handlers, not video tracks. `velora.OpenM4ATrack(file, size, i)` selects a zero-based sound index, with its own sample table and edit. The count includes unsupported codecs. At most 256 sound tracks; fragmented MP4 and DRM are unsupported.
- `cue.Parse(reader)` reads text AUDIO sheets. Treat `Track.File` as untrusted input; resolve it within the permitted library. `track.Frames(rate, total)` returns `[start,end)` in that file. Seek once to `start` and stop at `end`. For adjacent tracks on the same disc, continue reading without reopening the decoder. INDEX 00 stays with the preceding track. No virtual silence is inserted.
- `metadata.Read` returns raw lyrics, the first supported ID3 SYLT lyrics stream (millisecond timestamps), and ID3 CHAP timing with optional embedded TIT2. Use `metadata.ParseLRC(tags.Lyrics)` for text with timestamps, including USLT. Untimed lyrics remain in `tags.Lyrics`.

## Gapless albums

`playback.NewGapless(tracks, deviceRate, matrix, gain)` shares the filter history and exact rate-conversion clock across consecutive `velora.FloatDecoder` inputs. All tracks must have the same sample rate and layout. The player must check layout, manage input lifetimes and keep the device fed. This helper does not guess missing encoder delay or remove intentional silence. A truncated channel frame is an error, not a sample to borrow from the next track.

## Adapt float samples

```go
// src is a velora.FloatDecoder. Set matrix explicitly for the source layout.
gain, _ := tags.ReplayGain.Scale(false, true) // track gain, cap by tagged peak
out, err := playback.New(src, 48000, nil, gain)
if err != nil { return err }
// Read interleaved samples from out. Process n > 0 even when err == io.EOF.
```

`nil` keeps channels; `[][]float64{{0.5, 0.5}}` averages stereo into mono. The adapter uses bounded lookahead, a windowed-sinc filter, and integer phase stepping. It emits ceil(input frames × target rate / source rate) frames. Recreate it after a seek. Missing gain yields unity. `Scale(true, true)` caps album gain by album peak, falling back to track peak only if album peak is absent. For a uniform album level pass a single common gain to `NewGapless`; per-track caps can differ. With no usable peak there is no clipping protection. Tags do not predict post-mix or intersample peaks. The output is not limited.

`playback.NewMeter(rate, weights, binFrames, emit)` measures integrated loudness with K weighting and absolute/relative gating. Specify energy weights in decoded channel order, not matrix coefficients. Supply `0, nil` to skip waveform collection. Pass complete audio through `Add`, then `Flush` the final partial bin and query `Integrated`. This is not full EBU certification or a true-peak meter.

## Experimental input profiles

`velora.Open` recognizes fixed-length AU, CAF and Wave64 integer PCM. CAF requires an initial `desc` and packed interleaved `lpcm` with one frame per packet. No codecs inside CAF, unknown-length streaming chunks, AU companding or floating PCM in these three containers. TTA1 accepts unencrypted integer streams beginning with `TTA1`, up to eight channels, 384 kHz, 1,048,576 frames of compressed data and 32 MiB per compressed frame. It validates the header, table and decoded frame CRCs; seeking skips verification of unrelated frames.

## Validation

Set `FFMPEG` to a test executable for codec comparison. `LONG_STREAM=1 go test -timeout=15m -run '^TestLongStream$' .` additionally checks generated 15-minute files. `VELORA_LIBRARY=/path/to/authorized/test/files go test -timeout=2h -v -run '^TestLocalLibrary$' .` checks sequential decoding, declared duration and a seek against a fresh linear pass. Run locally: failure messages may include paths. These checks are not a reference-decoder comparison or an official conformance suite.
