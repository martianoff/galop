#!/usr/bin/env bash
# The Rust target's MSRV check (see "The Rust target" in docs/DESIGN.md):
# builds every Rust lexer and parser //differential/rust generates, and the
# lexer's API test, with Cargo and the oldest Rust the target supports, each
# lexer, and each parser test's lexer and parser modules, included into a
# module of one crate, as a crate that keeps generated code out of its source
# tree includes them.
#
#   rust-msrv.sh TOOLCHAIN DIR   DIR: the generated code (bazel-bin/differential/rust)
set -euo pipefail

toolchain=$1
generated=$(cd "$2" && pwd)
src=$(cd "$(dirname "$0")/../.." && pwd)/differential/rust
crate=$(mktemp -d)
trap 'rm -rf "$crate"' EXIT

mkdir -p "$crate/src" "$crate/tests"
cat > "$crate/Cargo.toml" <<TOML
[package]
name = "lexers"
version = "0.0.0"
edition = "2021"
rust-version = "${toolchain%.0}"
publish = false
TOML

: > "$crate/src/lib.rs"
n=0
p=0
for dir in "$generated"/*/; do
  name=$(basename "$dir")
  if [ -f "$dir/lib.rs" ]; then
    # A parser test's crate: its lexer and parser modules, as its lib.rs
    # declares them.
    mkdir -p "$crate/src/$name"
    printf 'pub mod %s {\n' "$name" >> "$crate/src/lib.rs"
    for f in "$dir"/*_lexer.rs "$dir"/*_parser.rs; do
      module=$(basename "$f" .rs)
      cp "$f" "$crate/src/$name/$module.rs"
      printf '    pub mod %s {\n        include!("%s/%s.rs");\n    }\n' "$module" "$name" "$module" >> "$crate/src/lib.rs"
    done
    printf '}\n' >> "$crate/src/lib.rs"
    p=$((p + 1))
    continue
  fi
  for f in "$dir"*_lexer.rs; do
    [ -f "$f" ] || continue
    cp "$f" "$crate/src/$name.rs"
    printf 'pub mod %s {\n    include!("%s.rs");\n}\n' "$name" "$name" >> "$crate/src/lib.rs"
    n=$((n + 1))
  done
done
if [ "$n" -eq 0 ] || [ "$p" -eq 0 ]; then
  echo "no generated lexers or parsers in $generated" >&2
  exit 1
fi
# The API test, on Modes.g4's lexer, as the crate lexer.
sed 's/^use lexer::/use lexers::modes as lexer;\nuse lexer::/' "$src/api_test.rs" > "$crate/tests/api_test.rs"

cd "$crate"
echo "$n lexers and $p parsers, Rust $toolchain"
cargo "+$toolchain" test --quiet
