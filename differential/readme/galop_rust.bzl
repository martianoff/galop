# galop_rust.bzl
"""galop_rust: galop's Rust lexer and parser modules of a combined grammar."""

def _galop_rust_impl(ctx):
    grammar = ctx.file.grammar
    base = grammar.basename.removesuffix(".g4").lower()
    outs = [ctx.actions.declare_file(base + "_lexer.rs"), ctx.actions.declare_file(base + "_parser.rs")]
    args = ctx.actions.args()
    args.add("-Dlanguage=Rust")
    args.add_all(ctx.attr.galop_opts)
    args.add_all(["-Xexact-output-dir", "-o", outs[0].dirname, grammar])
    ctx.actions.run(
        executable = ctx.toolchains["@rules_gala//galop:toolchain_type"].galopinfo.galop,
        arguments = [args],
        inputs = [grammar],
        outputs = outs,
        mnemonic = "GalopRust",
    )
    return [DefaultInfo(files = depset(outs))]

galop_rust = rule(
    implementation = _galop_rust_impl,
    attrs = {
        "grammar": attr.label(allow_single_file = [".g4"], mandatory = True),
        "galop_opts": attr.string_list(doc = "More of galop's options, such as -visitor."),
    },
    toolchains = ["@rules_gala//galop:toolchain_type"],
)
