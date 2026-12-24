#!/usr/bin/env bash
set -euo pipefail
# Run from either checkout; build identical benchmark source against both.
base=$(cd "${1:?baseline checkout required}" && pwd)
out=${2:?output directory required}
mkdir -p "$out"
out=$(cd "$out" && pwd)
root=$(cd "$(dirname "$0")/../.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
ff=${FFMPEG:-ffmpeg}
export BENCH_CODEC=${3:-MP3}
if [[ $BENCH_CODEC == FLAC ]]; then
  export FLAC_Stereo="$tmp/stereo.flac" FLAC_Mono="$tmp/mono.flac"
  "$ff" -v error -f lavfi -i 'aevalsrc=0.2*sin(t*3240)+0.1*sin(t*t*310)|0.4*sin(t*2115):s=96000' -t 15 -c:a flac -sample_fmt s32 "$FLAC_Stereo"
  "$ff" -v error -f lavfi -i 'aevalsrc=0.3*sin(t*t*840):s=44100' -t 15 -c:a flac -sample_fmt s16 "$FLAC_Mono"
  if [[ $OSTYPE == msys* ]]; then
    FLAC_Stereo=$(cygpath -m "$FLAC_Stereo")
    FLAC_Mono=$(cygpath -m "$FLAC_Mono")
  fi
elif [[ $BENCH_CODEC == AAC ]]; then
  export AAC_Stereo="$tmp/stereo.aac" AAC_Mono="$tmp/mono.aac"
  "$ff" -v error -f lavfi -i 'aevalsrc=0.2*sin(t*3240)+0.1*sin(t*t*310)|0.4*sin(t*2115)' -t 30 -c:a aac -b:a 192k -f adts "$AAC_Stereo"
  "$ff" -v error -f lavfi -i 'anoisesrc=seed=223:amplitude=0.3' -ar 48000 -t 30 -c:a aac -b:a 96k -f adts "$AAC_Mono"
  if [[ $OSTYPE == msys* ]]; then
    AAC_Stereo=$(cygpath -m "$AAC_Stereo")
    AAC_Mono=$(cygpath -m "$AAC_Mono")
  fi
elif [[ $BENCH_CODEC == Opus ]]; then
  export Opus_Stereo="$tmp/stereo.opus" Opus_Mono="$tmp/mono.opus"
  "$ff" -v error -f lavfi -i 'aevalsrc=0.2*sin(t*3240)+0.1*sin(t*t*310)|0.4*sin(t*2115)' -ar 48000 -t 30 -c:a libopus -b:a 192k "$Opus_Stereo"
  "$ff" -v error -f lavfi -i 'anoisesrc=seed=223:amplitude=0.3' -ar 48000 -t 30 -c:a libopus -b:a 96k "$Opus_Mono"
  if command -v cygpath >/dev/null; then
    Opus_Stereo=$(cygpath -m "$Opus_Stereo")
    Opus_Mono=$(cygpath -m "$Opus_Mono")
  fi
elif [[ $BENCH_CODEC == Vorbis ]]; then
  export Vorbis_Stereo="$tmp/stereo.ogg" Vorbis_Mono="$tmp/mono.ogg"
  "$ff" -v error -f lavfi -i 'aevalsrc=0.2*sin(t*3240)+0.1*sin(t*t*310)|0.4*sin(t*2115)' -t 30 -c:a libvorbis -q:a 5 "$Vorbis_Stereo"
  "$ff" -v error -f lavfi -i 'anoisesrc=seed=223:amplitude=0.3' -ar 48000 -t 30 -c:a libvorbis -q:a 5 "$Vorbis_Mono"
  if [[ $OSTYPE == msys* ]]; then
    Vorbis_Stereo=$(cygpath -m "$Vorbis_Stereo")
    Vorbis_Mono=$(cygpath -m "$Vorbis_Mono")
  fi
elif [[ $BENCH_CODEC == MP3 ]]; then
export MP3_Stereo="$tmp/stereo.mp3" MP3_Mono="$tmp/mono.mp3"
"$ff" -v error -f lavfi -i 'aevalsrc=0.2*sin(t*3240)+0.1*sin(t*t*310)|0.4*sin(t*2115)' -t 30 -c:a libmp3lame -b:a 192k -write_xing 0 "$MP3_Stereo"
"$ff" -v error -f lavfi -i 'anoisesrc=seed=223:amplitude=0.3' -ar 48000 -t 30 -c:a libmp3lame -q:a 3 -write_xing 0 "$MP3_Mono"
if [[ $OSTYPE == msys* ]]; then
  MP3_Stereo=$(cygpath -m "$MP3_Stereo")
  MP3_Mono=$(cygpath -m "$MP3_Mono")
fi
else
  echo "Expected MP3, AAC, Opus, Vorbis or FLAC" >&2; exit 2
fi
for build in base candidate; do
  dir=$root
  if [[ $build == base ]]; then dir=$base; fi
  # Resolve each checkout's module path, including pre-v2 baselines.
  module=$(cd "$dir" && go list -m -f '{{.Path}}')
  awk -v mod="$module" '{sub(/"github.com\/YHQY-Dev\/velora\/v2"/, "\"" mod "\""); print}' "$root/benchmarks/mp3/stream_test.go" > "$tmp/stream_test.go"
  (cd "$dir" && go test -c -o "$tmp/$build.exe" "$tmp/stream_test.go")
  "$tmp/$build.exe" -test.bench=Stream -test.cpu=1 -test.benchtime=1x >/dev/null
  : > "$out/$build.txt"
done
for round in 1 2 3 4 5; do
  order=(base candidate)
  if ((round%2==0)); then order=(candidate base); fi
  for build in "${order[@]}"; do
    "$tmp/$build.exe" -test.bench=Stream -test.cpu=1 -test.benchmem -test.benchtime=400ms >> "$out/$build.txt"
  done
done
(cd "$root/benchmarks/mp3" && go run ./cmd/regression "$out") | tee "$out/summary.txt"
