#!/usr/bin/env bash
# Validate relative file links only. Do not fetch remote resources in CI.
set -euo pipefail
git ls-files -z '*.md' | xargs -0 perl -MFile::Basename -ne '
  while (/\]\(([^\s)]+)\)/g) {
    my $dest = $1;
    next if $dest =~ m{^(?:[a-z]+:|#|/)}i;
    $dest =~ s/[?#].*//;
    $dest =~ s/%20/ /g;
    die "$ARGV: missing $dest\n" unless -e dirname($ARGV)."/$dest";
  }
'
