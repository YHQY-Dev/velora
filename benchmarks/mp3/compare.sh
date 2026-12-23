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
export MP3_Stereo="$tmp/stereo.mp3" MP3_Mono="$tmp/mono.mp3"
"$ff" -v error -f lavfi -i 'aevalsrc=0.2*sin(t*3240)+0.1*sin(t*t*310)|0.4*sin(t*2115)' -t 30 -c:a libmp3lame -b:a 192k -write_xing 0 "$MP3_Stereo"
"$ff" -v error -f lavfi -i 'anoisesrc=seed=223:amplitude=0.3' -ar 48000 -t 30 -c:a libmp3lame -q:a 3 -write_xing 0 "$MP3_Mono"
if [[ $OSTYPE == msys* ]]; then
  MP3_Stereo=$(cygpath -m "$MP3_Stereo")
  MP3_Mono=$(cygpath -m "$MP3_Mono")
fi
for build in base candidate; do
  dir=$root
  if [[ $build == base ]]; then dir=$base; fi
  (cd "$dir" && go test -c -o "$tmp/$build.exe" "$root/benchmarks/mp3/stream_test.go")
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
