#!/usr/bin/env bash
# The shards of CI's `bazel test` job (.github/workflows/ci.yml): each runs on
# its own runner with its own disk cache, so a run that rebuilds everything
# (a change to the generator, which every differential test depends on) fits
# the job's limit.
#
#   shards.sh targets SHARD   the labels of the tests SHARD runs
#   shards.sh check           fail unless every test `bazel test //...` runs is
#                             in exactly one shard
#
# A shard is a query over the tests `bazel test //...` runs (those not tagged
# manual). Core takes every test outside //differential, and differential
# every test under it outside the Python, TypeScript and Java areas, so a test
# in a new package lands in one of those two rather than in no shard. Python
# and TypeScript split by name: the tests of the antlr flavor (named *antlr*)
# and the rest, and Python's rest again into the tests named *parser* and the
# others.
set -euo pipefail

TESTS="tests(//...) except attr(tags, '\\bmanual\\b', //...)"

# query SHARD: the shard's tests, as a query expression.
query() {
  local py="tests(//differential/python/...)" ts="tests(//differential/typescript/...)"
  case "$1" in
  differential) echo "($TESTS) intersect (tests(//differential/...) - $py - $ts - tests(//differential/java/...))" ;;
  python) echo "($TESTS) intersect ($py - attr(name, antlr, $py) - attr(name, parser, $py))" ;;
  parsers-python) echo "($TESTS) intersect (attr(name, parser, $py) - attr(name, antlr, $py))" ;;
  antlr-python) echo "($TESTS) intersect attr(name, antlr, $py)" ;;
  typescript) echo "($TESTS) intersect ($ts - attr(name, antlr, $ts))" ;;
  antlr-typescript) echo "($TESTS) intersect attr(name, antlr, $ts)" ;;
  java) echo "($TESTS) intersect tests(//differential/java/...)" ;;
  core) echo "($TESTS) - tests(//differential/...)" ;;
  *) echo "unknown shard $1" >&2; exit 2 ;;
  esac
}

SHARDS="core differential python parsers-python antlr-python typescript antlr-typescript java"

case "${1:-}" in
targets)
  labels=$(bazel query "$(query "$2")")
  if [ -z "$labels" ]; then echo "shard $2 has no tests" >&2; exit 1; fi
  echo "$labels"
  ;;
check)
  dir=$(mktemp -d)
  bazel query "$TESTS" | sort > "$dir/all"
  : > "$dir/union"
  for s in $SHARDS; do
    bazel query "$(query "$s")" | sort > "$dir/$s"
    echo "$s: $(wc -l < "$dir/$s") tests"
    cat "$dir/$s" >> "$dir/union"
  done
  sort "$dir/union" > "$dir/sorted"
  status=0
  if ! diff <(sort -u "$dir/sorted") "$dir/all" > "$dir/diff"; then
    echo "::error::the shards' tests are not the tests bazel test //... runs:"
    cat "$dir/diff"
    status=1
  fi
  if [ -n "$(uniq -d "$dir/sorted")" ]; then
    echo "::error::tests in more than one shard:"
    uniq -d "$dir/sorted"
    status=1
  fi
  echo "all: $(wc -l < "$dir/all") tests"
  exit "$status"
  ;;
*)
  echo "usage: shards.sh targets SHARD | check" >&2
  exit 2
  ;;
esac
