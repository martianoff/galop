#!/usr/bin/env bash
# The shards of CI's `bazel test` job (.github/workflows/ci.yml): each runs on
# its own runner with its own disk cache, so a run that rebuilds everything
# (a change to the generator, which every differential test depends on) fits
# the job's limit.
#
#   shards.sh targets SHARD   the labels SHARD builds and tests
#   shards.sh check           fail unless every target `bazel test //...`
#                             builds is in exactly one shard
#
# `bazel test //...` builds every target not tagged manual, tests or not, and
# runs the tests among them; a shard is a query over those targets. Core
# takes every target outside //differential, and differential every target
# under it outside //differential/diff and the Python, TypeScript, Java and
# Rust areas (each a shard of its own), so a target in a new package lands in one
# of those two rather than in no shard. Python's tests
# split by name: the antlr flavor's (named *antlr*), the other tests named
# *parser*, and the rest, with the area's targets that are not tests (the
# performance gate's among them). TypeScript's split in two: the tests not
# named *antlr*, and the rest of the area.
set -euo pipefail

ALL="//... except attr(tags, '\\bmanual\\b', //...)"

# query SHARD: the shard's targets, as a query expression.
query() {
  local py="//differential/python/..." ts="//differential/typescript/..." java="//differential/java/..." rust="//differential/rust/..." diff="//differential/diff/..."
  local pyantlr="attr(name, antlr, tests($py))" pyparser="attr(name, parser, tests($py))"
  local tsnative="(tests($ts) - attr(name, antlr, tests($ts)))"
  case "$1" in
  core) echo "($ALL) - //differential/..." ;;
  differential) echo "($ALL) intersect (//differential/... - $diff - $py - $ts - $java - $rust)" ;;
  diff) echo "($ALL) intersect $diff" ;;
  python) echo "($ALL) intersect ($py - $pyantlr - $pyparser)" ;;
  parsers-python) echo "($ALL) intersect ($pyparser - $pyantlr)" ;;
  antlr-python) echo "($ALL) intersect $pyantlr" ;;
  typescript) echo "($ALL) intersect $tsnative" ;;
  antlr-typescript) echo "($ALL) intersect ($ts - $tsnative)" ;;
  java) echo "($ALL) intersect $java" ;;
  rust) echo "($ALL) intersect $rust" ;;
  *) echo "unknown shard $1" >&2; exit 2 ;;
  esac
}

SHARDS="core differential diff python parsers-python antlr-python typescript antlr-typescript java rust"

case "${1:-}" in
targets)
  labels=$(bazel query "$(query "$2")")
  if [ -z "$labels" ]; then echo "shard $2 has no targets" >&2; exit 1; fi
  echo "$labels"
  ;;
check)
  dir=$(mktemp -d)
  bazel query "$ALL" | sort > "$dir/all"
  : > "$dir/union"
  for s in $SHARDS; do
    bazel query "$(query "$s")" | sort > "$dir/$s"
    echo "$s: $(wc -l < "$dir/$s") targets, $(bazel query "tests($(query "$s"))" | wc -l) tests"
    cat "$dir/$s" >> "$dir/union"
  done
  sort "$dir/union" > "$dir/sorted"
  status=0
  if ! diff <(sort -u "$dir/sorted") "$dir/all" > "$dir/diff"; then
    echo "::error::the shards' targets are not the targets bazel test //... builds:"
    cat "$dir/diff"
    status=1
  fi
  if [ -n "$(uniq -d "$dir/sorted")" ]; then
    echo "::error::targets in more than one shard:"
    uniq -d "$dir/sorted"
    status=1
  fi
  echo "all: $(wc -l < "$dir/all") targets, $(bazel query "tests($ALL)" | wc -l) tests"
  exit "$status"
  ;;
*)
  echo "usage: shards.sh targets SHARD | check" >&2
  exit 2
  ;;
esac
