#!/usr/bin/env bash
# The Java target's floor check (see "Toolchain floors" in docs/api/README.md):
# compiles Calc.g4's classes //differential/java generates, the native flavor
# and the antlr flavor beside ANTLR's own, with the `javac` on PATH, which CI
# sets to the oldest Java the target supports, and --release of that version,
# galop's with every lint warning an error, as Bazel compiles them; then
# compiles the Java API test (ApiTest.java) against them and runs it there.
#
#   java-floor.sh RELEASE DIR RUNTIME   RELEASE: the floor (11); DIR: the
#                                       generated code
#                                       (bazel-bin/differential/java/calc_parser);
#                                       RUNTIME: ANTLR's Java runtime jar
set -euo pipefail

release=$1
generated=$(cd "$2" && pwd)
runtime=$3
src=$(cd "$(dirname "$0")/../.." && pwd)/differential/java
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT

[ -f "$runtime" ] || { echo "no ANTLR runtime at $runtime" >&2; exit 1; }
javac -version
java -version

javac --release "$release" -Xlint:all -Werror -d "$out/native" "$generated"/galop/*.java
# ANTLR's classes, compiled as Bazel compiles them (no lint options).
javac --release "$release" -cp "$runtime" -d "$out/antlr" "$generated"/flavor_antlr/*.java
javac --release "$release" -Xlint:all -Werror -cp "$runtime:$out/antlr" -d "$out/flavor" "$generated"/flavor_galop/*.java

cp="$runtime:$out/antlr:$out/native:$out/flavor"
javac --release "$release" -cp "$cp" -d "$out/test" "$src/ApiTest.java"
java -cp "$cp:$out/test" galopdiff.ApiTest
