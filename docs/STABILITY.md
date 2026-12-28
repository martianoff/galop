# Stability policy

> **Applies from 1.0.0.** Until 1.0.0 is released, galop is pre-1.0: a minor
> release may change the generated API or the command line, and
> [CHANGELOG.md](../CHANGELOG.md) says how. The questions settled before 1.0 are
> listed [at the end](#settled-before-10).

What changes with this policy: before 1.0 any release may change what galop
promises; from 1.0, the parts listed under [Stable](#stable) change incompatibly only in a
major release, after a deprecation. Nothing changes in how galop reads a grammar:
ANTLR's meaning stays the specification.

## Versions

galop follows [Semantic Versioning](https://semver.org/) from 1.0.0:

- **Major** (2.0.0): may remove or change what is stable, after the
  [deprecation](#deprecation) of what goes.
- **Minor** (1.1.0): adds to what is stable (a flag, a target, a generated function)
  and fixes bugs; deprecates, never removes.
- **Patch** (1.0.1): fixes bugs only.

A fix that makes galop do what ANTLR does where it did not is a bug fix, in any
release, even when a program relied on the old behaviour (see
[ANTLR compatibility](#antlr-compatibility)). CHANGELOG.md marks such a fix
**Fixed** and says what changes.

## Stable

These are the public API, documented in [docs/api](api/README.md) and checked by
tests that fail when one is renamed or removed:

| What | Reference | Checked by |
|---|---|---|
| The command line: flags, their meaning and defaults, the grammar options galop reads, the languages and flavors, the files each writes, exit codes | [api/cli.md](api/cli.md) | `//targets:targets_test` (`TestCLIReference`) |
| The Bazel rules: rules_gala's `galop_parser` and `galop_toolchain` attributes, the `galop` module extension, and the command line and output names `galop_parser` relies on | [api/bazel.md](api/bazel.md) | `//targets:targets_test` (`TestBazelRuleCommandLines`) |
| The generated API of each target and flavor: entry functions, token, tree and error types, getters, listeners and visitors, options, and how grammar code (actions, members, `superClass`) plugs in | [api/go.md](api/go.md), [python.md](api/python.md), [typescript.md](api/typescript.md), [java.md](api/java.md), [rust.md](api/rust.md) | `//targets:targets_test` (`TestGeneratedAPIReference`) and an API test per target (see [api/README.md](api/README.md#how-the-reference-is-checked)) |
| Diagnostics: the numbers and messages of the problems ANTLR reports, which are ANTLR's, and galop's own numbers (500 to 509) with what each means | [DESIGN.md](DESIGN.md#command-line-cmdgalop) | the tests of `diag`, `g4` and `tool` |

A diagnostic ANTLR reports keeps ANTLR's number and wording. If a later ANTLR
release changes one, galop follows it in a minor release, like any other
[ANTLR compatibility](#antlr-compatibility) fix. galop's own numbers keep their
meaning; their wording may be improved in a minor release.

Adding to a generated module is not a breaking change: a new function, a new
getter, a new field of an error, a new variant of a Rust enum marked
`#[non_exhaustive]`. A grammar whose names then clash with the new name is
reported as other clashes are, with the name galop picks instead.

## Not stable

- **The generated code's internals**: what each page of docs/api lists under "Not
  part of the API" (in Go, unexported names such as the `<grammar>Galop...` tables and
  helpers; in Python and TypeScript, names starting with `_`; in Rust, private items and names starting
  with `galop`), the layout of the tree's storage, the parse tables, and the
  text of the generated files beyond the documented declarations.
- **Performance**: the speed, memory and generation time the README and the
  performance gates report. The gates keep galop from getting slower in CI; they
  are not promises to a user.
- **Output formats meant for people**: `-report`, `-format`'s layout, `-atn`'s
  Graphviz files, `-help`'s text.
- **Anything marked experimental** in the README or the CHANGELOG.
- **The differential harness** (`differential/`) and galop's own Go packages: they
  are how galop is tested, not a library.

## Deprecation

Something stable is removed or changed incompatibly only after a deprecation:

1. A minor release announces it in CHANGELOG.md under **Deprecated**, with what
   to use instead, and galop warns where it can (a deprecated flag prints a
   warning; a generated deprecated function carries the target's deprecation
   marker: `// Deprecated:` in Go, `@Deprecated` in Java, `#[deprecated]` in Rust,
   `@deprecated` in TypeScript's doc comment, `warnings.warn` in Python).
2. It keeps working for at least one minor release and six months, whichever is
   longer.
3. The next major release may remove it.

A flag that stops having an effect can stay accepted as a no-op instead, as
`-Xleft-recursion` has been since 0.5.0, when left recursion stopped being
experimental: it is listed in [api/cli.md](api/cli.md#deprecated-options).

## Toolchain floors

The oldest toolchain each target's generated code is meant to build and run on.
Raising a floor is a breaking change, made in a major release, except when the
floor's own maintainers have stopped supporting it (then a minor release, announced
under **Changed**).

| Target | Floor | Checked in CI |
|---|---|---|
| Go | 1.21; the antlr flavor needs `antlr4-go/antlr/v4` 4.13.0 or later (4.13.1 itself needs Go 1.22) | yes (`go-floor.sh`) |
| TypeScript | Node.js 22 and TypeScript 5.0, `--strict`, `--target ES2022`; the antlr flavor needs the `antlr4` npm package 4.13 | yes, the native flavor (`typescript-floor.sh`) |
| Java | 11; the antlr flavor needs ANTLR's 4.13 Java runtime | yes, `javac --release 11` and the API test on Java 11 (`java-floor.sh`) |
| Rust | 1.70, edition 2021 | yes (`rust-msrv.sh`) |
| Python | 3.10; the antlr flavor needs `antlr4-python3-runtime` 4.7.2 or later | the runtime floor only; the tests run on Python 3.12 |

[api/README.md](api/README.md#toolchain-floors) says what each check builds and runs.

The floor of galop itself, the tool, is whatever its release binaries need: it
is a program, not a library, so building it from source is not covered.

## ANTLR compatibility

ANTLR 4.13.1 is the specification: a grammar means in galop what it means in
ANTLR 4.13.1, which the differential tests check on every target (tokens, trees,
errors and recovery against ANTLR's runtimes, on the corpus and on generated
inputs). Diagnostics follow ANTLR 4.13.1's numbers and wording.

A difference from ANTLR is one of:

- **A bug**, fixed in any release. A fix that changes a tree, a token or an error
  to ANTLR's is not a breaking change, even if a program relied on it.
- **A documented difference**, described in [DESIGN.md](DESIGN.md) where the
  feature is (for the Rust target, in
  [one list](DESIGN.md#where-the-rust-target-differs-from-antlr)) and covered by a
  test. The differences in `-check`'s diagnostics are in
  [one list](DESIGN.md#known-differences-from-antlrs-diagnostics). It is part of
  the stable API: changing it is a breaking change, unless
  the change makes galop do what ANTLR does.

When a newer ANTLR release changes what a grammar means, galop moves the
specification to that release in a minor release, announced in CHANGELOG.md, with
the differential tests run against it.

## Settled before 1.0

- **Toolchain floors.** Every target states one, and CI holds the Go, TypeScript,
  Java and Rust floors (see [Toolchain floors](#toolchain-floors)).
- **Differences between targets.** Where the targets differed, each was either
  made the same or kept as the target's idiom:
  - *Made the same:*
    - *Merging the lexer's errors with the parser's* in ANTLR's order:
      `<Grammar>MergeErrors` in Go, `merge_errors` in Python and TypeScript,
      `mergeErrors` in Java, `Tree::merged_errors` in Rust.
    - *Parsing a string*: every target has a string entry point (in Go,
      `Parse<Rule>String` and `Parse<Rule>StringWithRecovery`).
    - *Lexer modes*: every target takes a starting mode and has a constant for
      each mode, the default mode included.
    - *First-error entry points in the antlr flavor*: one per rule in every
      target (`Parse<Rule>()` in Go, `parse_<rule>()` in Python,
      `parse<Rule>()` in TypeScript and Java), also for grammars with code in
      their parser rules. Python's antlr-flavor module exports only its parser
      and its syntax error.
    - *Go names*: the native flavor's internals are unexported, so the
      `<Grammar>Galop` prefix belongs to the antlr flavor.
  - *Kept as the target's idiom:*
    - *A recovering parse's result*: a pair in Go and Python, a tuple type in
      TypeScript, a `Recovered<T>` in Java, a `Tree` with `syntax_errors()` in Rust.
    - *Error fields*: `message` in Rust, `msg` in the others; which recovery
      details are public differs by target, as docs/api says.
    - *Token positions*: byte offsets in Go and Rust, code points in Python,
      TypeScript and Java, as each target's page says.
- **rules_gala.** `galop_parser` generates Go and Rust (`language`), as of
  rules_gala 0.7.0, which [api/bazel.md](api/bazel.md) documents. rules_gala
  versions on its own: it changes a documented attribute incompatibly only in a
  release whose version says so (a minor release while it is 0.x, a major one
  after), and galop's docs move to such a release in a galop minor release.
  Generating Python, TypeScript and Java with `galop_parser` would be an addition.
