# galop API reference

What galop 1.0 promises to keep: the command line, the Bazel rules, and the
API of the code it generates, per target and flavor.
[STABILITY.md](../STABILITY.md) says what a promise means (a draft until the
maintainer approves it); [DESIGN.md](../DESIGN.md) says what the generated
code does. This reference names things and links to the design for their
meaning, which is ANTLR 4's.

| Page | Covers |
|---|---|
| [cli.md](cli.md) | `galop`'s options, grammar options, languages and flavors, output, exit codes |
| [bazel.md](bazel.md) | rules_gala's galop toolchain and `galop_parser` rule |
| [go.md](go.md) | Go, `native` and `antlr` flavors |
| [python.md](python.md) | Python, `antlr` and `native` flavors |
| [typescript.md](typescript.md) | TypeScript, `native` and `antlr` flavors |
| [java.md](java.md) | Java, `native` and `antlr` flavors |
| [rust.md](rust.md) | Rust, `native` flavor |

## How to read a target's page

Each page shows what galop generates for one grammar,
[`Calc.g4`](../../differential/convert/grammars/Calc.g4), whose names stand
for a grammar's own: the grammar's name (`Calc`), its rules (`prog`, `stat`),
its labeled alternatives (`# Assign`) and its labels (`target=ID`). A name
built from them follows the same pattern for every grammar: `ParseProg` is
`Parse` plus the rule's name, and so on.

Across targets, the flavors are the same two ideas:

- **native**: no dependency; galop's own tokens and tree, with ANTLR's
  getters, listener and visitor under the target's naming. Lexing gives all
  tokens at once; a parse gives the tree or ANTLR's first syntax error, and
  a recovering parse gives the tree ANTLR's error recovery builds and every
  error ANTLR reports.
- **antlr**: a drop-in for the lexer and parser ANTLR generates, on ANTLR's
  runtime: the same contexts, listeners, visitors and error listeners.

## How the reference is checked

The fenced blocks after an `api-check` comment are lines of the generated
code, in the order the file has them. `//targets:targets_test`
(`TestGeneratedAPIReference`) generates each block's file with the command
line the comment gives and fails if one of its lines is missing, so renaming
or removing a documented item fails CI until the reference changes with it.
A line matches a line of the file that starts with it, spaces aside, found
after the block's previous line's match (so that a member is found in its
class): reordering a file means reordering its blocks too, though the order
is not part of the API. The same test fails if a target or flavor has no
block. `TestCLIReference` checks [cli.md](cli.md)'s tables against galop,
and `TestBazelRuleCommandLines` runs the command lines of
[bazel.md](bazel.md).

A test per target also calls the documented API from the target's language,
on `Calc.g4`, so an item that stops compiling or stops doing what its page
says fails there:

| Target | Test | Flavors |
|---|---|---|
| Go | `//differential/convert:calc_api_test` | `native`, and the `antlr` flavor's parser and converter |
| Python | `//differential/python:api_test` | `native`, and the `antlr` flavor's parser |
| TypeScript | `//differential/typescript:calc_api_test`, `:calc_antlr_api_test` and `:code_antlr_api_test` (compiled with `tsc --strict`) | `native` and `antlr`, with and without code in the parser rules |
| Java | `//differential/java:api_test` | `native` and `antlr` |
| Rust | `//differential/rust:calc_api_test` | `native` |

## Toolchain floors

The oldest toolchain each target's generated code builds and runs on. CI
checks the floor where the table says so: after the target's Bazel tests,
it builds the code generated for `Calc.g4` with that toolchain and runs the
target's API test on it (`.github/scripts`).

| Target | Floor | Checked in CI |
|---|---|---|
| Go | Go 1.21 (the native flavor uses the `min`/`max` builtins and the `slices` package). The `antlr` flavor needs ANTLR's Go runtime `github.com/antlr4-go/antlr/v4` v4.13.0 or later; v4.13.1 itself requires Go 1.22, so on Go 1.21 use v4.13.0. | Go 1.21.0, both flavors with runtime v4.13.0: `go vet`, and the API test (`go-floor.sh`) |
| TypeScript | Node.js 22, the oldest maintained LTS line, and TypeScript 5.0 with `--strict`, `--target ES2022` | Node.js 22.0.0 and TypeScript 5.0.4, the native flavor and its API test (`typescript-floor.sh`) |
| Java | Java 11. The `antlr` flavor needs ANTLR's 4.13 Java runtime. | JDK 11's `javac --release 11`, both flavors (galop's code with `-Xlint:all -Werror`), and the API test run on Java 11 (`java-floor.sh`) |
| Rust | Rust 1.70, edition 2021 | Rust 1.70.0, every lexer and parser the Rust tests generate, and the lexer's API test (`rust-msrv.sh`) |
| Python | Python 3.10. The `antlr` flavor needs `antlr4-python3-runtime` 4.7.2 or later. | no: the tests run on Python 3.12 |

## What is not part of the API

Each page ends with what is internal for its target. In every target, names
the target marks private (`_x` in Python and TypeScript, unexported in Go,
`private` and package-private in Java and Rust) and names with galop's
internal prefix (`Galop` in Go, `_galop` and `galop` elsewhere) are internal,
and so are the layout of a tree's arrays, the order of declarations in a
generated file, comments, and the generated code's speed.
