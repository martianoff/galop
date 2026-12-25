#!/usr/bin/env bash
# The Rust target's MSRV check (see "The Rust target" in docs/DESIGN.md):
# builds every Rust lexer //differential/rust generates, and its API test,
# with Cargo and the oldest Rust the target supports, each lexer included
# into a module of one crate, as a crate that keeps generated code out of
# its source tree includes it.
#
#   rust-msrv.sh TOOLCHAIN DIR   DIR: the generated lexers (bazel-bin/differential/rust)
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
for f in "$generated"/*/*_lexer.rs; do
  name=$(basename "$(dirname "$f")")
  cp "$f" "$crate/src/$name.rs"
  printf 'pub mod %s {\n    include!("%s.rs");\n}\n' "$name" "$name" >> "$crate/src/lib.rs"
  n=$((n + 1))
done
if [ "$n" -eq 0 ]; then
  echo "no generated lexers in $generated" >&2
  exit 1
fi
# The API test, on Modes.g4's lexer, as the crate lexer.
sed 's/^use lexer::/use lexers::modes as lexer;\nuse lexer::/' "$src/api_test.rs" > "$crate/tests/api_test.rs"

cd "$crate"
echo "$n lexers, Rust $toolchain"
cargo "+$toolchain" test --quiet
