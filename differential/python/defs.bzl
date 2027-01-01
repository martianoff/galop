"""py_lexer_test: galop's Python lexer checked against ANTLR's for one grammar."""

load("@rules_python//python:defs.bzl", "py_library", "py_test")

# The ANTLR tool and Python runtime a test generates ANTLR's code with and
# runs on: 4.13.1, the version galop's Python target follows, or 4.7.2, the
# oldest runtime its antlr flavor supports; and lexer_test.py's flags for the
# tool's lexers (see lexer_test.py).
_RUNTIMES = {
    "4.13.1": ("@antlr4_tool//jar", "@pypi//antlr4_python3_runtime", []),
    "4.7.2": ("@antlr4_tool_4_7_2//jar", "@pypi_antlr_4_7_2//antlr4_python3_runtime", ["--before-4.10"]),
}

def py_lexer_test(name, grammar, grammar_name, sample_flags = None, inputs = None, antlr_module = None, defines = [], imports = [], corpus = None, runtime = "4.13.1"):
    """Generates both Python lexers of a grammar and compares them.

    It generates ANTLR's Python lexer (by default 4.13.1's) and galop's in both flavors, and
    sentences from galop-sample, and runs lexer_test.py over them as
    `<name>_test`: every sentence, mutants of them and, with corpus, every file
    it lists, must give the same tokens and errors from all three lexers. A lexer grammar, which
    galop-sample cannot write sentences for, gives its own inputs instead.

    Args:
      name: the test's name, also the prefix of the generated targets.
      grammar: the .g4 file's label.
      grammar_name: the name the grammar declares (`grammar Expr;`).
      sample_flags: galop-sample's flags (count, seed, nesting, length).
      inputs: instead of sentences from galop-sample, which needs parser
        rules, a file of inputs: one per line, with Python's backslash
        escapes.
      antlr_module: the module and class of ANTLR's lexer, when not
        `<grammar_name>Lexer` (a lexer grammar's is its own name).
      defines: -D options for galop (`lexerDepth=2`).
      imports: the grammars the grammar imports, next to it.
      corpus: a corpus_manifest target whose files are lexed too.
      runtime: the version of the ANTLR tool that generates ANTLR's lexer
        and of the runtime the test runs on, "4.13.1" or "4.7.2".
    """
    tool, runtime_lib, lexer_flags = _RUNTIMES[runtime]
    antlr_module = antlr_module or grammar_name + "Lexer"
    base = grammar_name[:-len("Lexer")] if grammar_name.endswith("Lexer") and grammar_name != "Lexer" else grammar_name
    galop_module = base + "GalopLexer"
    native_module = base.lower() + "_lexer"

    native.genrule(
        name = name + "_antlr_py",
        srcs = [grammar] + imports,
        outs = [name + "/" + antlr_module + ".py"],
        cmd = """
            set -e
            out=$(RULEDIR)/{name}_antlr_out
            "$(JAVA)" -jar $(location {tool}) -Dlanguage=Python3 -encoding UTF-8 -no-listener \
                -Xexact-output-dir -o "$$out" $(location {grammar})
            cp "$$out"/{module}.py $@
            rm -rf "$$out"
        """.format(name = name, grammar = grammar, module = antlr_module, tool = tool),
        toolchains = ["@bazel_tools//tools/jdk:current_host_java_runtime"],
        tools = [tool],
    )

    native.genrule(
        name = name + "_galop_py",
        srcs = ["//cmd/galop", grammar] + imports,
        outs = [name + "/" + galop_module + ".py"],
        cmd = "$(location //cmd/galop) -Dlanguage=Python3 {defines} -Xexact-output-dir -o $(RULEDIR)/{name} $(location {grammar})".format(
            defines = " ".join(["-D" + d for d in defines]),
            name = name,
            grammar = grammar,
        ),
    )

    native.genrule(
        name = name + "_native_py",
        srcs = ["//cmd/galop", grammar] + imports,
        outs = [name + "/" + native_module + ".py"],
        cmd = "$(location //cmd/galop) -Dlanguage=Python3 -Dflavor=native {defines} -Xexact-output-dir -o $(RULEDIR)/{name} $(location {grammar})".format(
            defines = " ".join(["-D" + d for d in defines]),
            name = name,
            grammar = grammar,
        ),
    )

    samples = inputs or ":" + name + "_samples"
    if not inputs:
        native.genrule(
            name = name + "_samples",
            srcs = ["//cmd/galop-sample", grammar] + imports,
            outs = [name + "_samples.txt"],
            cmd = "$(location //cmd/galop-sample) {flags} -o $@ $(location {grammar})".format(
                flags = sample_flags,
                grammar = grammar,
            ),
        )

    py_library(
        name = name + "_lexers",
        srcs = [":" + name + "_antlr_py", ":" + name + "_galop_py", ":" + name + "_native_py"],
        imports = [name],
    )

    args = lexer_flags + [antlr_module, galop_module, native_module, "$(rlocationpath " + samples + ")"]
    data = [samples]
    if corpus:
        args.append("$(rlocationpath " + corpus + ")")
        data.append(corpus)

    py_test(
        name = name + "_test",
        size = "large" if corpus else "medium",
        srcs = ["lexer_test.py"],
        main = "lexer_test.py",
        args = args,
        data = data,
        deps = [
            ":" + name + "_lexers",
            ":streams",
            runtime_lib,
            "@rules_python//python/runfiles",
        ],
    )

def py_parsers(name, grammar, grammar_name, imports = [], lexer = None, runtime = "4.13.1"):
    """Generates a grammar's Python parsers, the library <name>_parsers.

    It has ANTLR's Python lexer and parser, galop's native lexer and parser
    (with the typed API's listener and visitor, -visitor) and galop's
    antlr-flavor parser.

    Args:
      name: the prefix of the generated targets.
      grammar: see py_parser_test, as the other arguments.
      grammar_name: see py_parser_test.
      imports: see py_parser_test.
      lexer: see py_parser_test.
      runtime: see py_parser_test.
    """
    tool, _, _ = _RUNTIMES[runtime]
    grammars = [grammar] + ([lexer] if lexer else [])
    locations = " ".join(["$(location " + g + ")" for g in grammars])
    base = grammar_name.lower()

    native.genrule(
        name = name + "_antlr_py",
        srcs = grammars + imports,
        outs = [name + "/" + grammar_name + f + ".py" for f in ["Lexer", "Parser"]],
        cmd = """
            set -e
            out=$(RULEDIR)/{name}_antlr_out
            "$(JAVA)" -jar $(location {tool}) -Dlanguage=Python3 -encoding UTF-8 -no-listener \
                -Xexact-output-dir -o "$$out" {grammars}
            cp "$$out"/{g}Lexer.py "$$out"/{g}Parser.py $(RULEDIR)/{name}/
            rm -rf "$$out"
        """.format(name = name, grammars = locations, g = grammar_name, tool = tool),
        toolchains = ["@bazel_tools//tools/jdk:current_host_java_runtime"],
        tools = [tool],
    )

    native.genrule(
        name = name + "_native_py",
        srcs = ["//cmd/galop"] + grammars + imports,
        outs = [name + "/" + base + f + ".py" for f in ["_lexer", "_parser"]],
        cmd = "$(location //cmd/galop) -Dlanguage=Python3 -Dflavor=native -visitor -Xexact-output-dir -o $(RULEDIR)/{name} {grammars}".format(
            name = name,
            grammars = locations,
        ),
    )

    native.genrule(
        name = name + "_galop_py",
        srcs = ["//cmd/galop"] + grammars + imports,
        outs = [name + "/" + grammar_name + "GalopParser.py"],
        cmd = """
            set -e
            out=$(RULEDIR)/{name}_galop_out
            $(location //cmd/galop) -Dlanguage=Python3 -Xexact-output-dir -o "$$out" {grammars}
            cp "$$out"/{g}GalopParser.py $(RULEDIR)/{name}/
            rm -rf "$$out"
        """.format(name = name, grammars = locations, g = grammar_name),
    )

    py_library(
        name = name + "_parsers",
        srcs = [":" + name + "_antlr_py", ":" + name + "_native_py", ":" + name + "_galop_py"],
        imports = [name],
    )

def py_order_test(name, grammar, grammar_name, answers):
    """Checks that galop's Python parsers answer alike whatever was parsed before.

    It generates the parsers of py_parsers and runs reuse_order_test.py over
    them as `<name>_test`.

    Args:
      name: the test's name, also the prefix of the generated targets.
      grammar: the combined grammar's label.
      grammar_name: the name the grammar declares.
      answers: a file of rules, inputs and ANTLR's answers.
    """
    _, runtime_lib, _ = _RUNTIMES["4.13.1"]
    py_parsers(name, grammar, grammar_name)
    py_test(
        name = name + "_test",
        size = "small",
        srcs = ["reuse_order_test.py"],
        main = "reuse_order_test.py",
        args = ["$(rlocationpath " + answers + ")"],
        data = [answers],
        deps = [
            ":" + name + "_parsers",
            runtime_lib,
            "@rules_python//python/runfiles",
        ],
    )

def py_parser_test(name, grammar, grammar_name, start, sample_flags = None, imports = [], corpus = None, lexer = None, samples = None, shard_count = None, runtime = "4.13.1", none_valid = False):
    """Generates ANTLR's Python parser and galop's, in both flavors, and compares them.

    It generates ANTLR's Python lexer and parser (by default 4.13.1's), galop's
    native lexer and parser (with the typed API's listener and visitor,
    -visitor), galop's antlr-flavor parser, and sentences from galop-sample,
    and runs parser_test.py over them as `<name>_test`: where ANTLR parses an
    input without a syntax error, galop must build the same tree; where ANTLR
    reports one, galop must raise ParseError. `<name>_antlr_test` runs
    antlr_parser_test.py: the antlr flavor must build ANTLR's contexts and
    tell listeners what ANTLR's parser tells them.

    Args:
      name: the test's name, also the prefix of the generated targets.
      grammar: the combined grammar's label, or with lexer, the parser
        grammar's.
      grammar_name: the name the grammar declares (`grammar Expr;`), or with
        lexer, the name both grammars' names start with (`Expr` for
        `ExprLexer` and `ExprParser`).
      start: the entry rule the sentences start from.
      sample_flags: galop-sample's flags (count, seed, nesting, length).
      imports: the grammars the grammar imports, next to it.
      corpus: a corpus_manifest target whose files are parsed too.
      lexer: the lexer grammar a parser grammar's tokenVocab option names,
        generated with it.
      samples: a file of sentences in galop-sample's format, used instead of
        sampling, for a grammar galop-sample cannot sample (a parser grammar
        whose lexer has modes).
      shard_count: how many shards each of the two tests runs in, each
        checking a share of the inputs (see parser_test.py's shard), for a
        test that would otherwise come near its size's timeout.
      runtime: the version of the ANTLR tool that generates ANTLR's lexer
        and parser and of the runtime the tests run on, "4.13.1" or "4.7.2".
      none_valid: for a start rule ANTLR accepts nothing from: ANTLR must accept
        none of the inputs, at least 50, where it must accept one otherwise.
    """
    _, runtime_lib, _ = _RUNTIMES[runtime]
    py_parsers(name, grammar, grammar_name, imports, lexer, runtime)

    if samples:
        native.genrule(
            name = name + "_samples",
            srcs = [samples],
            outs = [name + "_samples.txt"],
            cmd = "cp $< $@",
        )
    else:
        _sample(name, grammar, imports, start, sample_flags)

    _test(name, grammar_name, grammar_name.lower(), start, corpus, shard_count, runtime_lib, none_valid)

def py_code_test(name, grammar, grammar_name, start, args, programs, mutants = 3000):
    """Checks galop's native Python parser of a grammar with code against ANTLR's.

    It generates ANTLR 4.13.1's Python lexer and parser and galop's native
    lexer and parser, and runs code_test.py over the programs and mutants of
    them on antlr4-python3-runtime 4.13.1 as `<name>_test`: the code's trace,
    the contexts and the errors must be ANTLR's.

    Args:
      name: the test's name, also the prefix of the generated targets.
      grammar: the combined grammar's label.
      grammar_name: the name the grammar declares.
      start: the entry rule.
      args: the entry rule's arguments, a JSON array.
      programs: a file of programs, one a line.
      mutants: how many mutants of the programs to parse too.
    """
    tool, runtime_lib, _ = _RUNTIMES["4.13.1"]
    base = grammar_name.lower()

    native.genrule(
        name = name + "_antlr_py",
        srcs = [grammar],
        outs = [name + "/" + grammar_name + f + ".py" for f in ["Lexer", "Parser"]],
        cmd = """
            set -e
            out=$(RULEDIR)/{name}_antlr_out
            "$(JAVA)" -jar $(location {tool}) -Dlanguage=Python3 -encoding UTF-8 -no-listener \
                -Xexact-output-dir -o "$$out" $(location {grammar})
            cp "$$out"/{g}Lexer.py "$$out"/{g}Parser.py $(RULEDIR)/{name}/
            rm -rf "$$out"
        """.format(name = name, grammar = grammar, g = grammar_name, tool = tool),
        toolchains = ["@bazel_tools//tools/jdk:current_host_java_runtime"],
        tools = [tool],
    )

    native.genrule(
        name = name + "_native_py",
        srcs = ["//cmd/galop", grammar],
        outs = [name + "/" + base + f + ".py" for f in ["_lexer", "_parser"]],
        cmd = "$(location //cmd/galop) -Dlanguage=Python3 -Dflavor=native -Xexact-output-dir -o $(RULEDIR)/{name} $(location {grammar})".format(
            name = name,
            grammar = grammar,
        ),
    )

    py_library(
        name = name + "_parsers",
        srcs = [":" + name + "_antlr_py", ":" + name + "_native_py"],
        imports = [name],
    )

    py_test(
        name = name + "_test",
        size = "medium",
        srcs = ["code_test.py"],
        main = "code_test.py",
        args = [grammar_name, base, start, "'" + args + "'", "$(rlocationpath " + programs + ")", str(mutants)],
        data = [programs],
        deps = [
            ":" + name + "_parsers",
            runtime_lib,
            "@rules_python//python/runfiles",
        ],
    )

def _sample(name, grammar, imports, start, sample_flags):
    """Samples grammar's sentences into <name>_samples.txt with galop-sample."""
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

def _test(name, grammar_name, base, start, corpus, shard_count, runtime_lib, none_valid):
    """Declares the tests, <name>_test and <name>_antlr_test."""
    samples = "$(rlocationpath :" + name + "_samples)"
    extra = (["$(rlocationpath " + corpus + ")"] if corpus else []) + (["--none-valid"] if none_valid else [])
    data = [":" + name + "_samples"] + ([corpus] if corpus else [])
    deps = [
        ":" + name + "_parsers",
        runtime_lib,
        "@rules_python//python/runfiles",
    ]

    py_test(
        name = name + "_test",
        size = "large" if corpus else "medium",
        srcs = ["parser_test.py"],
        main = "parser_test.py",
        args = [grammar_name, base, start, samples] + extra,
        data = data,
        deps = deps,
        shard_count = shard_count,
    )

    py_test(
        name = name + "_antlr_test",
        size = "large" if corpus else "medium",
        srcs = ["antlr_parser_test.py", "parser_test.py"],
        main = "antlr_parser_test.py",
        args = [grammar_name, grammar_name + "GalopParser", base, start, samples] + extra,
        data = data,
        deps = deps,
        shard_count = shard_count,
    )
