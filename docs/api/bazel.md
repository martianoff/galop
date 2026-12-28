# Bazel

galop's own repository provides no Starlark rules for users: its `.bzl`
files are test harnesses under `differential/`. Bazel users get galop through
[rules_gala](https://github.com/martianoff/rules-gala), which runs a galop
release from a toolchain of prebuilt binaries (see
[DESIGN.md](../DESIGN.md#bazel-rules_gala) for why). The rules below are
rules_gala's, as of rules_gala 0.7.0; 1.0 promises that the galop options
they pass keep working, and the rules themselves follow rules_gala's
releases.

## Registering galop

```starlark
# MODULE.bazel
bazel_dep(name = "rules_gala", version = "0.7.0")

galop = use_extension("@rules_gala//galop:extensions.bzl", "galop")
galop.toolchain(version = "0.19.0")
use_repo(galop, "galop_toolchains")
register_toolchains("@galop_toolchains//:all")
```

`galop.toolchain` takes:

| Attribute | Meaning |
|---|---|
| `version` | The galop release, a bare tag such as `0.19.0`. Mandatory. |
| `sha256` | Per-platform SHA-256 hashes (`linux_amd64`, `darwin_arm64`, `windows_amd64`, ...), for a release rules_gala's checksum table does not have yet; they override the table. |
| `base_url` | Where release assets are fetched from, as `<base_url>/<version>/<asset>`, for a mirror. |

The root module's request wins; otherwise the highest requested version is
used. To run another galop binary (built from source, say), declare a
`galop_toolchain(name, galop = <executable label>)` from
`@rules_gala//galop:toolchain.bzl` and a `toolchain()` of type
`@rules_gala//galop:toolchain_type`, and register it.

## `galop_parser`

```starlark
load("@rules_gala//galop:defs.bzl", "galop_parser")
load("@rules_go//go:def.bzl", "go_library")

galop_parser(
    name = "calc_parser",
    grammar = "Calc.g4",
    package = "calc",
)

go_library(
    name = "calc",
    srcs = [":calc_parser"],
    importpath = "example.com/calc",
)
```

It runs `galop -o <dir> -Xexact-output-dir -Dlanguage=<language>
-Dflavor=<flavor> [-package <package>] [-D<key>=<value> ...] <galop_opts>
[<token_vocab>] <grammar>` and yields the generated files, named as galop
names them (`galop_outputs` in `@rules_gala//galop:defs.bzl` gives the
names), in a directory named after the target.

| Attribute | Meaning | Default |
|---|---|---|
| `grammar` | The `.g4` file; its base name must be the grammar's name. | mandatory |
| `kind` | `combined`, `lexer` or `parser`: what the grammar declares, which decides the output files. | `combined` |
| `language` | `Go` or `Rust` (`-Dlanguage`); Rust needs galop 0.19.0 or later. | `Go` |
| `package` | The Go package (`-package`); Go only, rejected for Rust. | galop's (`parser`) |
| `flavor` | `native` or `antlr` (`-Dflavor`); Rust has only `native`. | `native` |
| `token_vocab` | For `kind = "parser"`: the lexer grammar its `tokenVocab` names, put on the command line before the grammar, so the target yields the lexer's files too. galop writes no `.tokens` file, so this is how a parser grammar gets its lexer's tokens when no `.tokens` file is in `imports`. | none |
| `defines` | More grammar options, `-D<key>=<value>`; `language` and `flavor` are the rule's own and rejected here. `nativePackage` needs `flavor = "antlr"` and adds the converter's file. | none |
| `imports` | Grammars it imports and `.tokens` files its `tokenVocab` names, as action inputs. | none |
| `galop_opts` | More command-line options, before the grammar (`-visitor`, `-lib ...`); options that change which files are written break the declared outputs. | none |

## `galop_parser`: Rust

```starlark
load("@rules_gala//galop:defs.bzl", "galop_parser")
load("@rules_rust//rust:defs.bzl", "rust_binary")

galop_parser(
    name = "calc_rs",
    grammar = "Calc.g4",
    language = "Rust",
)

rust_binary(
    name = "calc",
    srcs = [
        "calc.rs",
        ":calc_rs",
    ],
    crate_root = "calc.rs",
)
```

The modules, `calc_lexer.rs` and `calc_parser.rs`, are in the directory
`calc_rs`, and the parser reads the lexer as `super::calc_lexer`, so the crate
root declares them side by side in an inline module of the target's name:

```rust
// calc.rs
mod calc_rs {
    pub mod calc_lexer;
    pub mod calc_parser;
}
```

For a parser grammar with `tokenVocab`, give its lexer grammar as
`token_vocab`; both modules are then in the target's directory:

```starlark
galop_parser(
    name = "calc_rs",
    grammar = "CalcParser.g4",  # parser grammar CalcParser; options { tokenVocab = CalcLexer; }
    kind = "parser",
    language = "Rust",
    token_vocab = "CalcLexer.g4",
)
```

The README's [Rust](../../README.md#rust) section has a whole program, which
`//differential/readme` builds and runs.

## Other targets

For the targets `galop_parser` does not generate, a small rule over the same
toolchain runs galop with `-Dlanguage=...`. The toolchain gives the
executable as
`ctx.toolchains["@rules_gala//galop:toolchain_type"].galopinfo.galop`.
