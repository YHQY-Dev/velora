#!/usr/bin/env bash
# Download test inputs only. Do not redistribute recordings in build artifacts.
set -euo pipefail
mkdir -p "${1:?supply a directory for test inputs}"
cd "$1"
base=https://raw.githubusercontent.com/ietf-wg-cellar/flac-test-files/aa7b0c6cf32994c106ae517a08134c28a96ff5b2/subset
fetch() {
  local file=$1 hash=$2 url=$3
  if ! echo "$hash  $file" | sha256sum -c --status 2>/dev/null; then
    curl --fail --location --retry 3 --max-time 480 "$url" -o "$file.part"
    echo "$hash  $file.part" | sha256sum -c -
    mv "$file.part" "$file"
  fi
}
while read -r hash name; do
  fetch "${name:0:2}.flac" "$hash" "$base/${name// /%20}.flac"
done <<'EOF'
164d0747e8c4855407990182b784fcd7475da228bf20a6cff67e947c683959b3 03 - blocksize 16
336a18eb7a78f7fc0ab34980348e2895bc3f82db440a2430d9f92e996f889f9a 45 - no total number of samples set
9b15791a8b8ca14a6b9a2374ecf7c34be25bc7b9e64fa600eb5f7608194b0b61 61 - predictor overflow check, 16-bit
d5e072373f2d9e80ca2e49b7dd349ebd4340929143d7e5f2c154a97f04755c38 63 - predictor overflow check, 24-bit
3ad0bf2e9b9c78cd04deb0a8e133f5d088db051e42cbf3ffb15e1b528f009ca6 64 - rice partitions with escape code zero
EOF
fetch luckynight.ape 6a7b79a6d530e9847c18119d627bd43c8d27dcefb3ec7ec979b9b6306e34ac15 https://samples.ffmpeg.org/A-codecs/lossless/luckynight.ape
