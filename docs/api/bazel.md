# Bazel

galop's own repository provides no Starlark rules for users: its `.bzl`
files are test harnesses under `differential/`. Bazel users get galop through
[rules_gala](https://github.com/martianoff/rules-gala), which runs a galop
release from a toolchain of prebuilt binaries (see
[DESIGN.md](../DESIGN.md#bazel-rules_gala) for why). The rules below are
rules_gala's, as of rules_gala 0.6.17; 1.0 promises that the galop options
they pass keep working, and the rules themselves follow rules_gala's
releases.

## Registering galop

```starlark
# MODULE.bazel
bazel_dep(name = "rules_gala", version = "0.6.17")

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

## `galop_parser`: Go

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

It runs `galop -o <dir> -Xexact-output-dir -Dlanguage=Go -Dflavor=<flavor>
[-package <package>] [-D<key>=<value> ...] <galop_opts> <grammar>` and yields
the generated `.go` files, named as galop names them (`galop_go_outputs` in
`@rules_gala//galop:defs.bzl` gives the names).

| Attribute | Meaning | Default |
|---|---|---|
| `grammar` | The `.g4` file; its base name must be the grammar's name. | mandatory |
| `kind` | `combined`, `lexer` or `parser`: what the grammar declares, which decides the output files. | `combined` |
| `package` | The Go package (`-package`). | galop's (`parser`) |
| `flavor` | `native` or `antlr` (`-Dflavor`). | `native` |
| `defines` | More grammar options, `-D<key>=<value>`; `language` and `flavor` are the rule's own and rejected here. `nativePackage` needs `flavor = "antlr"` and adds the converter's file. | none |
| `imports` | Grammars it imports and `.tokens` files its `tokenVocab` names, as action inputs. | none |
| `galop_opts` | More command-line options, before the grammar (`-visitor`, `-lib ...`); options that change which files are written break the declared outputs. | none |

## Other targets

`galop_parser` generates Go only. For the other targets, a small rule over the
same toolchain runs galop with `-Dlanguage=...`: the README's
[Rust](../../README.md#rust) section has one, `galop_rust`, which
`//differential/readme` builds and runs. The toolchain gives the executable as
`ctx.toolchains["@rules_gala//galop:toolchain_type"].galopinfo.galop`.
