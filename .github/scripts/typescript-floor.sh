#!/usr/bin/env bash
# The TypeScript target's floor check (see "Toolchain floors" in
# docs/api/README.md): compiles Calc.g4's native lexer and parser and the
# TypeScript API test (calc_api.ts), as //differential/typescript:calc_api
# copies them, with the oldest TypeScript the target supports under --strict,
# and runs the test with the `node` on PATH, which CI sets to the oldest
# Node.js the target supports.
#
#   typescript-floor.sh TYPESCRIPT DIR   TYPESCRIPT: the npm version of
#                                        TypeScript; DIR: the sources
#                                        (bazel-bin/differential/typescript/calc_api/ts)
set -euo pipefail

typescript=$1
sources=$(cd "$2" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

npm install --silent --no-audit --no-fund --prefix "$work/tsc" "typescript@$typescript"
tsc="$work/tsc/node_modules/typescript/bin/tsc"
echo "Node.js $(node --version), TypeScript $(node "$tsc" --version)"

# The options the Bazel build compiles galop's code with, without
# --skipLibCheck.
node "$tsc" --target ES2022 --module ES2022 --moduleResolution Bundler --strict \
  --outDir "$work/out" "$sources"/*.ts
echo '{"type": "module"}' > "$work/out/package.json"
node "$work/out/calc_api.js"
