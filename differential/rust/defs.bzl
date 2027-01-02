"""Macros that check galop's Rust target against ANTLR's Go lexers and time it."""

load("@rules_go//go:def.bzl", "go_library", "go_test")
load("@rules_rust//rust:defs.bzl", "rust_binary", "rust_clippy", "rust_library", "rust_test")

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

def rust_private_clippy(name, rs, modules):
    """Clippy's lints on generated modules declared privately in a binary.

    A crate's exported API is exempt from some of Clippy's lints
    (enum_variant_names, wrong_self_convention), so a library of the
    modules (<name>_clippy) does not meet them; a binary that declares the
    modules with `mod`, as the README's programs do, does. <name>_private is
    that binary, its crate root <name>/private_main.rs declaring each module
    with `#[allow(dead_code)]`, and <name>_private_clippy Clippy's lints on
    it, every warning an error. The binary is manual: the lints need only
    the check its Clippy target runs.

    Args:
      name: the prefix of the targets and of the output directory.
      rs: the label of the rule that generates the modules, in <name>/.
      modules: the modules, without .rs.
    """
    main = name + "/private_main.rs"
    native.genrule(
        name = name + "_private_main",
        outs = [main],
        cmd = "printf '%s\\n' {lines} > $@".format(lines = " ".join(["'" + line + "'" for line in [
            "// The modules of the " + name + " test, declared privately in a binary.",
        ] + [a for m in modules for a in ["#[allow(dead_code)]", "mod " + m + ";"]] + [
            "",
            "fn main() {}",
        ]])),
    )
    rust_binary(
        name = name + "_private",
        srcs = [rs, ":" + name + "_private_main"],
        crate_root = main,
        edition = EDITION,
        tags = ["manual"],
    )
    rust_clippy(
        name = name + "_private_clippy",
        deps = [":" + name + "_private"],
    )

def rust_lexers(name, grammar, grammar_name, lexer_grammar = False, defines = [], imports = [], reference = None, log = False):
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
      reference: the grammar ANTLR's lexer is generated from, when it is not
        grammar: a grammar with code has a twin with the same rules and Go
        code (differential/actions/Actions.g4 for RsActions.g4).
      log: whether the grammar's actions log what they see in a field log of
        the Lexer, which dump.rs then prints (its feature "log").
    """
    module = rust_lexer_module(grammar_name, lexer_grammar)
    antlr_dir = name + "/antlr"
    antlr_grammar = reference if reference else grammar
    native.genrule(
        name = name + "_antlr_go",
        srcs = [antlr_grammar] + imports,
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
        """.format(name = name, dir = antlr_dir, grammar = antlr_grammar),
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
    rust_private_clippy(name, ":" + name + "_rs", [module])
    rust_binary(
        name = name + "_dump",
        srcs = ["//differential/rust:dump.rs"],
        aliases = {":" + name + "_lexer": "lexer"},
        crate_features = ["log"] if log else [],
        edition = EDITION,
        deps = [":" + name + "_lexer"],
    )

def rust_lexer_test(name, grammar, grammar_name, lexer_grammar = False, inputs = None, samples = None, sample_flags = None, start = None, corpus = None, defines = [], imports = [], reference = None):
    """Checks galop's Rust lexer of a grammar against ANTLR's Go lexer.

    It generates the lexers (rust_lexers) and runs rustlex.Check over the
    inputs as `<name>_test`: a lexer grammar's inputs file, or sentences
    galop-sample writes for a combined grammar, mutants of them, and with
    corpus, every file the corpus manifest lists. With reference, the
    grammar has code, and its twin with Go code is ANTLR's: the test
    compares what the actions log too (rustlex's -code).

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
      reference: see rust_lexers.
    """
    rust_lexers(name, grammar, grammar_name, lexer_grammar, defines, imports, reference, log = reference != None)
    data = [":" + name + "_dump", ":" + name + "_rs", _RUSTFMT]
    args = [
        "-dump=$(rlocationpath :" + name + "_dump)",
        "-source=$(rlocationpath :" + name + "_rs)",
        "-rustfmt=$(rlocationpath " + _RUSTFMT + ")",
    ] + (["-code"] if reference else [])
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

def rust_parser_module(grammar_name, parser_grammar):
    """The module (and file, without .rs) galop's Rust parser of a grammar is.

    Args:
      grammar_name: the name the grammar declares.
      parser_grammar: whether it is a parser grammar (`parser grammar P;`).
    """
    if parser_grammar and grammar_name != "Parser" and grammar_name.endswith("Parser"):
        grammar_name = grammar_name[:-len("Parser")]
    return grammar_name.lower() + "_parser"

def rust_parsers(name, grammar, grammar_name, start, lexer = None, lexer_name = None, parser_grammar = False, imports = []):
    """Generates ANTLR's Go lexer and parser of a grammar and galop's Rust ones.

    <name>_antlr: ANTLR 4.13.1's Go lexer and parser in Go package
    <name>/antlr, with NewLexer and NewParser making them;
    <name>_crate: a crate of galop's Rust lexer and parser modules, as a
    crate that includes them declares them (its root, lib.rs, also has
    parse_start and parse_start_with_recovery, the start rule's entries, for
    the bench program);
    <name>_clippy: Clippy's lints on it, every warning an error;
    <name>_dump: the parse dump program rustapi writes for the parser.

    Args:
      name: the prefix of the targets and of the output directory.
      grammar: the label of a combined or parser grammar.
      grammar_name: the name the grammar declares.
      start: the rule the bench program and the dump program parse.
      lexer: the label of the lexer grammar the grammar's tokenVocab option
        names, for a grammar without lexer rules.
      lexer_name: the name lexer declares.
      parser_grammar: whether grammar is a parser grammar.
      imports: the grammars the grammar imports, next to it.
    """
    lexer_module = rust_lexer_module(lexer_name, True) if lexer else rust_lexer_module(grammar_name, False)
    parser_module = rust_parser_module(grammar_name, parser_grammar)
    grammars = [grammar] + ([lexer] if lexer else [])
    antlr_dir = name + "/antlr"
    native.genrule(
        name = name + "_antlr_go",
        srcs = grammars + imports,
        outs = [antlr_dir + "/lexer.go", antlr_dir + "/parser.go", antlr_dir + "/new.go"],
        cmd = """
            set -e
            out=$(RULEDIR)/{name}_antlr_out
            "$(JAVA)" -jar $(location @antlr4_tool//jar) -Dlanguage=Go -package reference -no-listener -no-visitor \
                -Xexact-output-dir -o "$$out" {grammars}
            cp "$$out"/*_lexer.go $(RULEDIR)/{dir}/lexer.go
            cp "$$out"/*_parser.go $(RULEDIR)/{dir}/parser.go
            rm -rf "$$out"
            newlexer=$$(sed -n 's/^func \\(New[A-Za-z0-9_]*\\)(input antlr.CharStream).*/\\1/p' $(RULEDIR)/{dir}/lexer.go)
            newparser=$$(sed -n 's/^func \\(New[A-Za-z0-9_]*\\)(input antlr.TokenStream).*/\\1/p' $(RULEDIR)/{dir}/parser.go)
            printf '%s\\n' \
                'package reference' \
                '' \
                'import "github.com/antlr4-go/antlr/v4"' \
                '' \
                '// NewLexer makes ANTLR'"'"'s lexer over input.' \
                "func NewLexer(input antlr.CharStream) antlr.Lexer {{ return $$newlexer(input) }}" \
                '' \
                '// NewParser makes ANTLR'"'"'s parser over input; fresh gives it empty DFAs,' \
                '// as in a fresh process.' \
                'func NewParser(input antlr.TokenStream, fresh bool) antlr.Parser {{' \
                "	p := $$newparser(input)" \
                '	if fresh {{' \
                '		atn := p.GetATN()' \
                '		dfas := make([]*antlr.DFA, len(atn.DecisionToState))' \
                '		for i, ds := range atn.DecisionToState {{' \
                '			dfas[i] = antlr.NewDFA(ds, i)' \
                '		}}' \
                '		p.Interpreter = antlr.NewParserATNSimulator(p, atn, dfas, antlr.NewPredictionContextCache())' \
                '	}}' \
                '	return p' \
                '}}' \
                > $(RULEDIR)/{dir}/new.go
        """.format(
            name = name,
            dir = antlr_dir,
            grammars = " ".join(["$(location " + g + ")" for g in grammars]),
        ),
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
        srcs = ["//cmd/galop"] + grammars + imports,
        outs = [name + "/" + lexer_module + ".rs", name + "/" + parser_module + ".rs", name + "/lib.rs"],
        cmd = """
            set -e
            # One run, so that a parser grammar finds the tokens of the lexer
            # grammar its tokenVocab option names.
            $(location //cmd/galop) -Dlanguage=Rust -listener -visitor -Xexact-output-dir -o $(RULEDIR)/{name} {grammars}
            entry=$$(sed -n 's|^/// \\(parse_[a-z0-9_]*\\) lexes src and parses it as rule {start} (.*|\\1|p' $(RULEDIR)/{name}/{parser}.rs)
            printf '%s\\n' \
                '// The crate of the {name} test: galop'"'"'s Rust lexer and parser, as a' \
                '// crate that includes them declares them.' \
                '' \
                'pub mod {lexer};' \
                'pub mod {parser};' \
                '' \
                '// parse_start and parse_start_with_recovery parse as rule {start}, for the' \
                '// bench program.' \
                "pub use {parser}::$$entry as parse_start;" \
                "pub use {parser}::$${{entry}}_with_recovery as parse_start_with_recovery;" \
                > $(RULEDIR)/{name}/lib.rs
        """.format(
            name = name,
            grammars = " ".join(["$(location " + g + ")" for g in grammars]),
            start = start,
            lexer = lexer_module,
            parser = parser_module,
        ),
    )
    rust_library(
        name = name + "_crate",
        srcs = [":" + name + "_rs"],
        crate_name = name,
        crate_root = name + "/lib.rs",
        edition = EDITION,
    )
    rust_clippy(
        name = name + "_clippy",
        deps = [":" + name + "_crate"],
    )
    rust_private_clippy(name, ":" + name + "_rs", [lexer_module, parser_module])
    native.genrule(
        name = name + "_dump_rs",
        srcs = [name + "/" + parser_module + ".rs"],
        outs = [name + "_dump.rs"],
        cmd = "$(location //differential/rust/rustapi) -start {start} -o $@ $(location {parser})".format(
            start = start,
            parser = name + "/" + parser_module + ".rs",
        ),
        tools = ["//differential/rust/rustapi"],
    )
    rust_binary(
        name = name + "_dump",
        srcs = [":" + name + "_dump_rs"],
        aliases = {":" + name + "_crate": "grammar"},
        edition = EDITION,
        deps = [":" + name + "_crate"],
    )
    return parser_module

# The bounds rust_order_test tries besides the ones galop writes, by crate. They
# decide only how an answer is found, so none may change one.
_ORDER_BOUNDS = {
    "build0": {"SCAN_BUILD": "0"},
    "build1": {"SCAN_BUILD": "1"},
    "unbounded": {"SCAN_BUILD": "usize::MAX"},
    # A walk computes every full-context prediction but the first again.
    "keep0": {"SCAN_BUILD": "0", "KEEP_MAX": "0"},
}

def rust_order_test(name, grammar, grammar_name, start, answers):
    """Checks that galop's Rust parser answers alike whatever was parsed before.

    It generates the parser of rust_parsers, copies of it with the bounds of
    _ORDER_BOUNDS, and runs reuse_order_test.rs over them as `<name>_test`.

    Args:
      name: the test's name, also the prefix of the generated targets.
      grammar: see rust_parsers.
      grammar_name: see rust_parsers.
      start: see rust_parsers.
      answers: a file of rules, inputs and ANTLR's answers, which
        reuse_order_test.rs includes.
    """
    parser = rust_parsers(name, grammar, grammar_name, start)
    files = [rust_lexer_module(grammar_name, False) + ".rs", parser + ".rs", "lib.rs"]
    aliases = {":" + name + "_crate": "grammar"}
    for crate, bounds in _ORDER_BOUNDS.items():
        out = name + "_" + crate
        native.genrule(
            name = out + "_rs",
            srcs = [":" + name + "_rs"],
            outs = [out + "/" + f for f in files],
            cmd = "set -e; cp $(SRCS) $(RULEDIR)/" + out + "/; f=$(RULEDIR)/" + out + "/" + parser + ".rs; " + "; ".join([
                # A bound the parser no longer declares fails the build.
                "sed -i.bak 's/const {k}: usize = .*;/const {k}: usize = {v};/' $$f; rm $$f.bak; grep -q 'const {k}: usize = {v};' $$f".format(k = k, v = v)
                for k, v in bounds.items()
            ]),
        )
        rust_library(
            name = out + "_crate",
            srcs = [":" + out + "_rs"],
            crate_name = crate,
            crate_root = out + "/lib.rs",
            edition = EDITION,
        )
        aliases[":" + out + "_crate"] = crate
    rust_test(
        name = name + "_test",
        size = "small",
        srcs = ["reuse_order_test.rs"],
        aliases = aliases,
        compile_data = [answers],
        edition = EDITION,
        deps = aliases.keys(),
    )

def rust_parser_test(name, grammar, grammar_name, start, lexer = None, lexer_name = None, parser_grammar = False, samples = None, sample_flags = None, corpus = None, imports = [], trees = None, none_valid = False):
    """Checks galop's Rust parser of a grammar against ANTLR's Go parser.

    It generates the parsers (rust_parsers), sentences from galop-sample (or
    samples), and runs rustparse.Check over them as `<name>_test`: the
    sentences, mutants of them, the sentences in pairs, and with corpus,
    every file the corpus manifest lists.

    Args:
      name: the test's name, also the prefix of the generated targets.
      grammar: see rust_parsers.
      grammar_name: see rust_parsers.
      start: the rule the inputs are parsed as, and sampled from.
      lexer: see rust_parsers.
      lexer_name: see rust_parsers.
      parser_grammar: see rust_parsers.
      samples: a file of sentences in galop-sample's format, used instead of
        sampling.
      sample_flags: galop-sample's flags (count, seed, nesting, length).
      corpus: a corpus_manifest target whose files are parsed too.
      imports: see rust_parsers.
      trees: a file of inputs and their trees, checked instead of ANTLR's Go
        parser (rustparse.CheckTrees), where that parser is no reference.
      none_valid: for a start rule ANTLR accepts nothing from: ANTLR must accept
        none of the inputs, at least 50, where it must accept one otherwise.
    """
    parser_module = rust_parsers(name, grammar, grammar_name, start, lexer, lexer_name, parser_grammar, imports)
    if trees:
        samples = trees
    if not samples:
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
        samples = ":" + name + "_samples"
    source = name + "/" + parser_module + ".rs"
    data = [":" + name + "_dump", source, samples, _RUSTFMT] + ([corpus] if corpus else [])
    args = [
        "-dump=$(rlocationpath :" + name + "_dump)",
        "-source=$(rlocationpath " + source + ")",
        "-rustfmt=$(rlocationpath " + _RUSTFMT + ")",
        ("-trees=" if trees else "-samples=") + "$(rlocationpath " + samples + ")",
        "-start=" + start,
    ] + (["-manifest=$(rlocationpath " + corpus + ")"] if corpus else []) + (["-none-valid"] if none_valid else [])
    native.genrule(
        name = name + "_test_go",
        outs = [name + "_test.go"],
        cmd = """printf '%s\\n' \
            'package {pkg}_test' \
            '' \
            'import (' \
            '	"testing"' \
            '' \
            {reference}'	"github.com/martianoff/galop/differential/rust/rustparse"' \
            ')' \
            '' \
            'func TestParse(t *testing.T) {{' \
            '	rustparse.{check}' \
            '}}' \
            > $@""".format(
            pkg = name,
            reference = "" if trees else "'	reference \"" + _PREFIX + name + "/antlr\"' ",
            check = "CheckTrees(t)" if trees else "Check(t, rustparse.Reference{NewLexer: reference.NewLexer, NewParser: reference.NewParser})",
        ),
    )
    go_test(
        name = name + "_test",
        size = "large" if corpus else "medium",
        srcs = [":" + name + "_test_go"],
        args = args,
        data = data,
        deps = [
            ":" + name + "_antlr",
            "//differential/rust/rustparse",
        ],
    )
