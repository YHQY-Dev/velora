# Native FLAC → interleaved PCM

Windows/amd64, Intel Core i5-14600K, Go 1.27.0, AVX2. Median elapsed milliseconds per complete stereo stream, three runs, lower is better. The baseline is Velora `8b11b3d`; the optimized build batches Rice codes, uses AVX2 for longer LPC filters and combines stereo restoration with 16/24-bit packing. Files are external and not distributed.

| Rate / depth | Input bytes | Baseline | Optimized | Speedup | tphakala/go-flac v1.5.0 | mewkiz/flac v1.0.14 | FFmpeg CLI 9.0.2¹ |
|---|---:|---:|---:|---:|---:|---:|---:|
| 44.1 kHz / 24 | 50,893,686 | 197.20 | 149.54 | 1.32× | 246.31 | 800.14 | 239.33 |
| 96 kHz / 24 | 76,981,140 | 349.55 | 276.00 | 1.27× | 406.03 | 1338.37 | 420.98 |
| 44.1 kHz / 16 | 36,097,193 | 232.48 | 180.57 | 1.29× | 253.75 | 871.31 | 315.13 |

Go timings include decoder creation, decoding from a non-seekable in-memory input, integer PCM packing, and draining to `io.Discard` using a reusable 64 KiB buffer. Input loading and the SHA-256 comparison of complete PCM outputs are outside timing. Optional whole-stream MD5 is off. The mewkiz adapter packs planar samples into the same output format. The baseline, optimized suite and CLI rotated starting positions; Go peers within each suite ran in fixed order. Results describe these inputs, not a universal ranking.

¹ FFmpeg used one decoding thread, compressed input piped from memory and raw PCM redirected to the null device. Its elapsed time **includes process startup and pipe overhead**. It is an end-to-end reference, not a library benchmark.

Run with your own file from this directory (isolated Go 1.27 module; the library itself requires Go 1.20):

```sh
export FLAC_FILE=/absolute/path/to/stereo.flac
go test -run '^$' -bench Decode -cpu 1 -benchtime=1x -benchmem -count=3
# For the CLI reference use s16le or s24le to match the source.
ffmpeg -v error -threads 1 -i pipe:0 -map 0:a:0 -f s24le - < "$FLAC_FILE" > /dev/null
```

For a baseline comparison, copy this benchmark module to a temporary directory and point its `replace` directive at a separate checkout of `8b11b3d`. Run `-bench 'Decode/Velora'` there. Shell redirection alone does not replicate the in-memory pipe timing.
