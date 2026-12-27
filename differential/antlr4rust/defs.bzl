"""antlr4rust's parsers, for the comparison with galop's Rust parsers."""

load("@rules_rust//rust:defs.bzl", "rust_binary", "rust_library")

EDITION = "2021"

def _opt_transition_impl(_settings, _attr):
    return {"//command_line_option:compilation_mode": "opt"}

_opt_transition = transition(
    implementation = _opt_transition_impl,
    inputs = [],
    outputs = ["//command_line_option:compilation_mode"],
)

def _opt_binary_impl(ctx):
    binary = ctx.attr.binary[0][DefaultInfo]
    exe = binary.files_to_run.executable
    out = ctx.actions.declare_file(ctx.label.name + ("." + exe.extension if exe.extension else ""))
    ctx.actions.symlink(output = out, target_file = exe, is_executable = True)
    return [DefaultInfo(
        executable = out,
        files = depset([out]),
        runfiles = ctx.runfiles(files = [exe]).merge(binary.default_runfiles),
    )]

opt_binary = rule(
    implementation = _opt_binary_impl,
    doc = """A binary built in Bazel's opt compilation mode, whatever the build's.

    The comparison times release builds of both parsers: galop's bench
    programs set their own optimization flags, but the crates antlr4rust's
    parsers depend on come from crate_universe, which builds them in the
    build's compilation mode.
    """,
    attrs = {
        "binary": attr.label(
            cfg = _opt_transition,
            executable = True,
            mandatory = True,
            doc = "The binary to build in opt mode.",
        ),
    },
    executable = True,
)

def antlr4rust_parser(name, grammar, grammar_name, start):
    """antlr4rust's lexer and parser of a grammar, and its bench and dump programs.

    <name>_crate: a crate of the lexer, parser and listener modules
    antlr4rust's tool generates, from a copy of the grammar whose rules named
    like Rust keywords are renamed (see rename/main.go), with the entries of
    api.rs; <name>_bench: differential/rust/bench.rs over it, timing
    parse_start (or with --recover parse_start_with_recovery);
    <name>_dump: dump.rs over it. <name>_bench_opt and <name>_dump_opt are
    the two built in opt mode.

    Args:
      name: the prefix of the targets and of the output directory.
      grammar: the label of a combined grammar.
      grammar_name: the name the grammar declares.
      start: the rule the entries parse.
    """
    lower = grammar_name.lower()
    g4 = name + "/" + grammar_name + ".g4"
    renamed = name + "/renamed.txt"
    native.genrule(
        name = name + "_g4",
        srcs = [grammar],
        outs = [g4, renamed],
        cmd = "$(location :rename) -o $(location {g4}) -renamed $(location {renamed}) $(location {grammar})".format(
            g4 = g4,
            renamed = renamed,
            grammar = grammar,
        ),
        tools = [":rename"],
    )
    modules = [lower + "lexer", lower + "listener", lower + "parser"]
    native.genrule(
        name = name + "_rs",
        srcs = [g4, renamed, "api.rs"],
        outs = [name + "/" + m + ".rs" for m in modules] + [name + "/api.rs", name + "/lib.rs"],
        cmd = """
            set -e
            out=$(RULEDIR)/{name}_out
            "$(JAVA)" -jar $(location @antlr4rust_tool//jar) -Dlanguage=Rust -Xexact-output-dir -o "$$out" $(location {g4})
            for m in {modules}; do cp "$$out/$$m.rs" $(RULEDIR)/{name}/; done
            rm -rf "$$out"
            cp $(location api.rs) $(RULEDIR)/{name}/api.rs
            {{
                printf '%s\\n' \
                    '// The crate of {name}: antlr4rust'"'"'s lexer and parser of {grammar_name}, with' \
                    '// the entries of api.rs.' \
                    '#![allow(warnings, clippy::all)]' \
                    '' \
                    'pub mod {lower}lexer;' \
                    'pub mod {lower}listener;' \
                    'pub mod {lower}parser;' \
                    '' \
                    'use {lower}lexer::{grammar_name}Lexer as GLexer;' \
                    'use {lower}parser::{grammar_name}Parser as GParser;' \
                    '' \
                    '// RENAMED are the rules renamed for antlr4rust'"'"'s tool, (new name, name).' \
                    'const RENAMED: &[(&str, &str)] = &['
                cat $(location {renamed})
                printf '%s\\n' \
                    '];' \
                    '' \
                    'macro_rules! start {{' \
                    '    ($$p:expr) => {{' \
                    '        $$p.{start}()' \
                    '    }};' \
                    '}}' \
                    '' \
                    'include!("api.rs");'
            }} > $(RULEDIR)/{name}/lib.rs
        """.format(
            name = name,
            g4 = g4,
            renamed = renamed,
            modules = " ".join(modules),
            lower = lower,
            grammar_name = grammar_name,
            start = start,
        ),
        toolchains = ["@bazel_tools//tools/jdk:current_host_java_runtime"],
        tools = ["@antlr4rust_tool//jar"],
    )
    rust_library(
        name = name + "_crate",
        srcs = [":" + name + "_rs"],
        crate_name = name,
        crate_root = name + "/lib.rs",
        edition = EDITION,
        deps = ["@antlr4rust_crates//:antlr-rust"],
    )
    rust_binary(
        name = name + "_bench",
        srcs = ["//differential/rust:bench.rs"],
        aliases = {":" + name + "_crate": "grammar"},
        crate_features = ["parse"],
        edition = EDITION,
        deps = [":" + name + "_crate"],
    )
    rust_binary(
        name = name + "_dump",
        srcs = ["dump.rs"],
        aliases = {":" + name + "_crate": "grammar"},
        crate_features = ["antlr4rust"],
        edition = EDITION,
        deps = [":" + name + "_crate"],
    )
    for b in [name + "_bench", name + "_dump"]:
        opt_binary(
            name = b + "_opt",
            binary = ":" + b,
        )
