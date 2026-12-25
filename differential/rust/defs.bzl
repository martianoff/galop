"""Macros that check galop's Rust target against ANTLR's Go lexers and time it."""

load("@rules_go//go:def.bzl", "go_library", "go_test")
load("@rules_rust//rust:defs.bzl", "rust_binary", "rust_clippy", "rust_library")

_PREFIX = "github.com/martianoff/galop/differential/rust/"

# The edition galop's Rust lexers are compiled and formatted with: the oldest
# the target supports (see the Rust target in docs/DESIGN.md).
EDITION = "2021"

# rustfmt of the Rust toolchain, run by the tests.
_RUSTFMT = "@rules_rust//tools/upstream_wrapper:rustfmt"

def rust_lexer_module(grammar_name, lexer_grammar):
    """The module (and file, without .rs) galop's Rust lexer of a grammar is.

    Args:
      grammar_name: the name the grammar declares.
      lexer_grammar: whether it is a lexer grammar (`lexer grammar Modes;`).
    """
    if lexer_grammar and grammar_name != "Lexer" and grammar_name.endswith("Lexer"):
        grammar_name = grammar_name[:-len("Lexer")]
    return grammar_name.lower() + "_lexer"

def rust_lexers(name, grammar, grammar_name, lexer_grammar = False, defines = [], imports = []):
    """Generates ANTLR's Go lexer of a grammar and galop's Rust lexer.

    <name>_antlr: ANTLR 4.13.1's Go lexer in Go package <name>/antlr, with
    NewLexer making it; <name>_lexer: galop's Rust lexer as a library crate;
    <name>_clippy: Clippy's lints on it, every warning an error (rules_rust
    builds Clippy's report with -Dwarnings), so `bazel build` fails on one;
    <name>_dump: dump.rs over the lexer.

    Args:
      name: the prefix of the targets and of the output directory.
      grammar: the label of a combined or lexer grammar.
      grammar_name: the name the grammar declares.
      lexer_grammar: whether grammar is a lexer grammar.
      defines: -D options for galop (`lexerDepth=2`).
      imports: the grammars the grammar imports, next to it.
    """
    module = rust_lexer_module(grammar_name, lexer_grammar)
    antlr_dir = name + "/antlr"
    native.genrule(
        name = name + "_antlr_go",
        srcs = [grammar] + imports,
        outs = [antlr_dir + "/lexer.go", antlr_dir + "/new.go"],
        cmd = """
            set -e
            out=$(RULEDIR)/{name}_antlr_out
            "$(JAVA)" -jar $(location @antlr4_tool//jar) -Dlanguage=Go -package reference -no-listener \
                -Xexact-output-dir -o "$$out" $(location {grammar})
            cp "$$out"/*_lexer.go $(RULEDIR)/{dir}/lexer.go
            rm -rf "$$out"
            new=$$(sed -n 's/^func \\(New[A-Za-z0-9_]*\\)(input antlr.CharStream).*/\\1/p' $(RULEDIR)/{dir}/lexer.go)
            printf '%s\\n' \
                'package reference' \
                '' \
                'import "github.com/antlr4-go/antlr/v4"' \
                '' \
                '// NewLexer makes ANTLR'"'"'s lexer over input.' \
                "func NewLexer(input antlr.CharStream) antlr.Lexer {{ return $$new(input) }}" \
                > $(RULEDIR)/{dir}/new.go
        """.format(name = name, dir = antlr_dir, grammar = grammar),
        toolchains = ["@bazel_tools//tools/jdk:current_host_java_runtime"],
        tools = ["@antlr4_tool//jar"],
    )
    go_library(
        name = name + "_antlr",
        srcs = [":" + name + "_antlr_go"],
        importpath = _PREFIX + antlr_dir,
        deps = ["@com_github_antlr4_go_antlr_v4//:antlr"],
    )
    native.genrule(
        name = name + "_rs",
        srcs = ["//cmd/galop", grammar] + imports,
        outs = [name + "/" + module + ".rs"],
        cmd = "$(location //cmd/galop) -Dlanguage=Rust {defines} -Xexact-output-dir -o $(RULEDIR)/{name} $(location {grammar})".format(
            defines = " ".join(["-D" + d for d in defines]),
            name = name,
            grammar = grammar,
        ),
    )
    rust_library(
        name = name + "_lexer",
        srcs = [":" + name + "_rs"],
        crate_root = ":" + name + "_rs",
        edition = EDITION,
    )
    rust_clippy(
        name = name + "_clippy",
        deps = [":" + name + "_lexer"],
    )
    rust_binary(
        name = name + "_dump",
        srcs = ["//differential/rust:dump.rs"],
        aliases = {":" + name + "_lexer": "lexer"},
        edition = EDITION,
        deps = [":" + name + "_lexer"],
    )

def rust_lexer_test(name, grammar, grammar_name, lexer_grammar = False, inputs = None, samples = None, sample_flags = None, start = None, corpus = None, defines = [], imports = []):
    """Checks galop's Rust lexer of a grammar against ANTLR's Go lexer.

    It generates the lexers (rust_lexers) and runs rustlex.Check over the
    inputs as `<name>_test`: a lexer grammar's inputs file, or sentences
    galop-sample writes for a combined grammar, mutants of them, and with
    corpus, every file the corpus manifest lists.

    Args:
      name: the test's name, also the prefix of the generated targets.
      grammar: see rust_lexers.
      grammar_name: see rust_lexers.
      lexer_grammar: see rust_lexers.
      inputs: a file of inputs, one a line, with backslash escapes.
      samples: a file of inputs in galop-sample's format.
      sample_flags: galop-sample's flags (count, seed, nesting, length), to
        sample sentences of a combined grammar from rule start.
      start: the rule galop-sample's sentences start from.
      corpus: a corpus_manifest target whose files are lexed too.
      defines: see rust_lexers.
      imports: see rust_lexers.
    """
    rust_lexers(name, grammar, grammar_name, lexer_grammar, defines, imports)
    data = [":" + name + "_dump", ":" + name + "_rs", _RUSTFMT]
    args = [
        "-dump=$(rlocationpath :" + name + "_dump)",
        "-source=$(rlocationpath :" + name + "_rs)",
        "-rustfmt=$(rlocationpath " + _RUSTFMT + ")",
    ]
    if inputs:
        data.append(inputs)
        args.append("-inputs=$(rlocationpath " + inputs + ")")
    if samples:
        data.append(samples)
        args.append("-samples=$(rlocationpath " + samples + ")")
    if sample_flags:
        native.genrule(
            name = name + "_samples",
            srcs = ["//cmd/galop-sample", grammar] + imports,
            outs = [name + "_samples.txt"],
            cmd = "$(location //cmd/galop-sample) {flags} -start {start} -o $@ $(location {grammar})".format(
                flags = sample_flags,
                start = start,
                grammar = grammar,
            ),
        )
        data.append(":" + name + "_samples")
        args.append("-samples=$(rlocationpath :" + name + "_samples)")
    if corpus:
        data.append(corpus)
        args.append("-manifest=$(rlocationpath " + corpus + ")")
    native.genrule(
        name = name + "_test_go",
        outs = [name + "_test.go"],
        cmd = """printf '%s\\n' \
            'package {pkg}_test' \
            '' \
            'import (' \
            '	"testing"' \
            '' \
            '	reference "{prefix}{name}/antlr"' \
            '	"github.com/martianoff/galop/differential/rust/rustlex"' \
            ')' \
            '' \
            'func TestTokens(t *testing.T) {{ rustlex.Check(t, reference.NewLexer) }}' \
            > $@""".format(pkg = name, prefix = _PREFIX, name = name),
    )
    go_test(
        name = name + "_test",
        size = "large" if corpus else "medium",
        srcs = [":" + name + "_test_go"],
        args = args,
        data = data,
        deps = [
            ":" + name + "_antlr",
            "//differential/rust/rustlex",
        ],
    )
