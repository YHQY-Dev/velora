# Track navigation

- `velora.M4ATrackCount(file, size)` counts sound handlers, not video tracks. `velora.OpenM4ATrack(file, size, i)` selects a zero-based sound index, with its own sample table and edit. The count includes unsupported codecs. At most 256 sound tracks; fragmented MP4 and DRM are unsupported.
- `cue.Parse(reader)` reads text AUDIO sheets. Treat `Track.File` as untrusted input; resolve it within the permitted library. `track.Frames(rate, total)` returns `[start,end)` in that file. Seek once to `start` and stop at `end`. For adjacent tracks on the same disc, continue reading without reopening the decoder. INDEX 00 stays with the preceding track. No virtual silence is inserted.
- `metadata.Read` returns raw lyrics, the first supported ID3 SYLT lyrics stream (millisecond timestamps), and ID3 CHAP timing with optional embedded TIT2. Use `metadata.ParseLRC(tags.Lyrics)` for text with timestamps, including USLT. Untimed lyrics remain in `tags.Lyrics`.
