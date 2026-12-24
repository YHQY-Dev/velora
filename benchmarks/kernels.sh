#!/usr/bin/env bash
# Run from a workspace with baseline/ and candidate/ checkouts. Keep the
# measurements paired on the same native CPU, outside the build steps.
set -euo pipefail
mkdir -p results/kernels
out=$PWD/results/kernels
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
for pkg in flac layer3 mdct; do
  case $pkg in
    flac) bench='^BenchmarkLPC24$/(9|13|16|17|24|32)$' ;;
    layer3) bench='^BenchmarkSynthesis$' ;;
    mdct) bench='^BenchmarkInverse$' ;;
  esac
  for tree in baseline candidate; do
    (cd "$tree" && go test -c -o "$tmp/$tree" "./internal/$pkg")
    : > "$out/$pkg-$tree.txt"
  done
  for tree in baseline candidate candidate baseline baseline candidate; do
    "$tmp/$tree" -test.run '^$' -test.cpu=1 -test.bench "$bench" -test.benchtime=150ms | tee -a "$out/$pkg-$tree.txt"
  done
  # Pre-v2.2 baselines may not contain these benchmarks. Report only
  # matched cases; full-codec performance gates run separately.
  awk '
    function median(a,b,c) { return a>b ? (b>c ? b : (a>c ? c : a)) : (a>c ? a : (b>c ? c : b)) }
    /^Benchmark/ && $4=="ns/op" { key=(FNR==NR ? "base" : "new") SUBSEP $1; v[key,++n[key]]=$3; names[$1]=1 }
    END { for (name in names) {
      a="base" SUBSEP name; b="new" SUBSEP name
      if (n[b]!=3) exit 1
      if (!n[a]) { print name ": no matching baseline"; continue }
      if (n[a]!=3) exit 1
      x=median(v[a,1],v[a,2],v[a,3]); y=median(v[b,1],v[b,2],v[b,3])
      printf "%s: %.1f -> %.1f ns/op (%+.2f%%)\n",name,x,y,100*(y/x-1)
    }}' "$out/$pkg-baseline.txt" "$out/$pkg-candidate.txt" | tee "$out/$pkg-summary.txt"
  grep -q '^Benchmark' "$out/$pkg-candidate.txt"
done
