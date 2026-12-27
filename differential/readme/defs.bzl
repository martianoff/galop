"""on_this_checkout: a binary built for a platform whose galop is this checkout's."""

def _platform_transition_impl(_settings, _attr):
    return {"//command_line_option:platforms": [str(Label(":this_checkout_platform"))]}

_platform_transition = transition(
    implementation = _platform_transition_impl,
    inputs = [],
    outputs = ["//command_line_option:platforms"],
)

def _on_this_checkout_impl(ctx):
    binary = ctx.attr.binary[0][DefaultInfo]
    exe = binary.files_to_run.executable
    out = ctx.actions.declare_file(ctx.label.name + ("." + exe.extension if exe.extension else ""))
    ctx.actions.symlink(output = out, target_file = exe, is_executable = True)
    return [DefaultInfo(
        executable = out,
        files = depset([out]),
        runfiles = ctx.runfiles(files = [exe]).merge(binary.default_runfiles),
    )]

on_this_checkout = rule(
    implementation = _on_this_checkout_impl,
    doc = """A binary built for :this_checkout_platform, the host with the
    constraint :this_checkout, which galop's toolchain from this checkout
    requires (see BUILD.bazel).""",
    attrs = {
        "binary": attr.label(
            cfg = _platform_transition,
            executable = True,
            mandatory = True,
            doc = "The binary to build.",
        ),
    },
    executable = True,
)
