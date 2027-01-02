#!/usr/bin/env bash
# Keeps the caches that runs on main save down to what the run used, and keeps
# one copy of each.
#
#   cache.sh mark DIR         after restoring DIR: mark every restored file unused
#   cache.sh trim DIR [LIST]  before saving DIR: delete the files this run never used,
#                             and the files LIST names (paths relative to DIR)
#   cache.sh adopt SRC DIR LIST  hard-link the files of SRC into DIR, and write
#                             them to LIST (paths relative to DIR)
#   cache.sh collect DIR OUT  hard-link into OUT the files of DIR this run has used
#                             so far (after mark)
#   cache.sh note DIR LIST    add those files to LIST (paths relative to DIR)
#   cache.sh prune PREFIX KEY after saving KEY: delete main's caches named PREFIX
#                             and an earlier run's id, if KEY is there
#
# Go and Bazel both set a cache entry's mtime when they use it (Go only when the
# mtime is over an hour old), so `mark` sets every restored file two hours back
# and `trim` deletes the files still that old. Two hours is past Go's one-hour
# interval and well short of the five days after which Go trims an entry itself.
#
# Without this both caches only grow: Bazel's own disk-cache GC runs only after
# the server has idled for minutes, which never happens in CI, and Go trims only
# entries unused for five days.
set -euo pipefail

cmd=$1
dir=${2:-}
if [ "$cmd" != prune ] && command -v cygpath >/dev/null; then
  dir=$(cygpath -u "$dir") # Windows: go env GOCACHE gives a Windows path
fi
stamp="${RUNNER_TEMP:-/tmp}/cache-mark-$(printf %s "$dir" | cksum | cut -d' ' -f1)"

size() { du -sh "$1" 2>/dev/null | cut -f1; }

case "$cmd" in
mark)
  mkdir -p "$dir"
  find "$dir" -type f -exec perl -e '$t = time - 7200; utime $t, $t, @ARGV' {} +
  touch "$stamp"
  echo "restored $(size "$dir") in $dir"
  ;;
trim)
  if [ ! -e "$stamp" ]; then echo "no mark for $dir; keeping it whole"; exit 0; fi
  before=$(size "$dir")
  find "$dir" -type f ! -newer "$stamp" -delete
  if [ -n "${3:-}" ]; then
    (cd "$dir" && xargs -r -d '\n' rm -f -- < "$3")
  fi
  echo "trimmed $dir from $before to $(size "$dir")"
  ;;
adopt)
  # A cache is restored only to the path it was saved from (the path is part
  # of its version), so the generator's cache comes back in a directory of
  # its own and is linked into the disk cache from there.
  src=$dir dir=$3 list=$4
  mkdir -p "$src" "$dir"
  (cd "$src" && find . -type f) > "$list"
  cp -al "$src/." "$dir/"
  echo "linked $(wc -l < "$list") files of $src into $dir"
  ;;
collect)
  out=$3
  rm -rf "$out"
  mkdir -p "$out"
  (cd "$dir" && find . -type f -newer "$stamp" -print0 | xargs -0 -r cp --parents -l -t "$out")
  echo "collected $(size "$out") from $dir into $out"
  ;;
note)
  list=$3
  (cd "$dir" && find . -type f -newer "$stamp") >> "$list"
  echo "noted $(sort -u "$list" | wc -l) files of $dir in $list"
  ;;
prune)
  prefix=$2 key=$3
  # actions/cache/save ends green when it saved nothing too (over the quota,
  # say), so look for KEY before deleting what it is to replace. A cache just
  # saved can take a moment to be listed.
  caches=
  for wait in 0 5 15; do
    sleep "$wait"
    caches=$(gh cache list --ref refs/heads/main --key "$prefix" --limit 100 --json id,key \
      --jq '.[] | "\(.id) \(.key)"')
    case "$caches"$'\n' in *" $key"$'\n'*) break ;; esac
    caches=
  done
  if [ -z "$caches" ]; then
    echo "::warning::$key was not saved; main's older caches stay"
    exit 0
  fi
  # Keys are PREFIX followed by the run id, and runs on main overlap, so
  # delete only the caches of earlier runs: a run that finishes late keeps a
  # newer run's cache. A key with more than a run id after PREFIX is another
  # cache's (bazel-disk-core-ID is not a copy of bazel-disk-ID), and stays.
  run=${key##*-}
  while read -r id old; do
    rest=${old#"$prefix"}
    case "$rest" in '' | *[!0-9]*) continue ;; esac
    if [ "$rest" -lt "$run" ]; then
      echo "deleting $old, superseded by $key"
      gh cache delete "$id"
    fi
  done <<< "$caches"
  ;;
*)
  echo "usage: cache.sh mark DIR | trim DIR [LIST] | adopt SRC DIR LIST | collect DIR OUT | note DIR LIST | prune PREFIX KEY" >&2
  exit 2
  ;;
esac
