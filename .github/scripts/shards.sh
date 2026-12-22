#!/usr/bin/env bash
# The shards of CI's `bazel test` job (.github/workflows/ci.yml): each runs on
# its own runner with its own disk cache, so a run that rebuilds everything
# (a change to the generator, which every differential test depends on) fits
# the job's limit.
#
#   shards.sh targets SHARD   the target patterns SHARD tests, for `bazel test`
#   shards.sh check           fail unless every test `bazel test //...` runs is
#                             in exactly one shard
#
# The Python, TypeScript and Java differential tests each take a shard; core is
# every other test, so a test added anywhere else lands in core.
set -euo pipefail

SHARDS="core python typescript java"
AREAS="//differential/python/... //differential/typescript/... //differential/java/..."

# patterns SHARD: the shard's target patterns, as `bazel test` takes them.
patterns() {
  case "$1" in
  core) printf -- '-- //...'; for a in $AREAS; do printf ' -%s' "$a"; done; echo ;;
  python) echo //differential/python/... ;;
  typescript) echo //differential/typescript/... ;;
  java) echo //differential/java/... ;;
  *) echo "unknown shard $1" >&2; exit 2 ;;
  esac
}

# query SHARD: the shard's tests as a query expression; `bazel test` skips
# tests tagged manual, and so does the expression.
query() {
  local set
  case "$1" in
  core) set="//..."; for a in $AREAS; do set="$set - $a"; done ;;
  *) set=$(patterns "$1") ;;
  esac
  echo "tests($set) except attr(tags, '\\bmanual\\b', //...)"
}

case "${1:-}" in
targets)
  patterns "$2"
  ;;
check)
  dir=$(mktemp -d)
  bazel query "tests(//...) except attr(tags, '\\bmanual\\b', //...)" | sort > "$dir/all"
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
