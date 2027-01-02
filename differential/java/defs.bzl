"""Macros that check galop's Java target against ANTLR's and time it."""

load("@rules_java//java:java_binary.bzl", "java_binary")
load("@rules_java//java:java_library.bzl", "java_library")
load("@rules_java//java:java_test.bzl", "java_test")

_RUNTIME = "@antlr4_runtime//jar"

# The packages ANTLR's generated classes and galop's are compiled in, so that
# classes of the same name do not clash.
ANTLR_PACKAGE = "antlrgen"
GALOP_PACKAGE = "galopgen"

# javac's options for galop's classes: every lint warning is an error, as
# tsc --strict is for the TypeScript target's modules.
_GALOP_JAVACOPTS = ["-Xlint:all", "-Werror"]

def galop_lexer_class(grammar_name, lexer_grammar):
    """The class galop's native Java lexer of a grammar is named.

    Args:
      grammar_name: the name the grammar declares.
      lexer_grammar: whether it is a lexer grammar (`lexer grammar Modes;`).
    """
    if lexer_grammar and grammar_name != "Lexer" and grammar_name.endswith("Lexer"):
        return grammar_name
    return grammar_name + "Lexer"

def galop_antlr_lexer_class(grammar_name, lexer_grammar):
    """The class galop's antlr-flavor Java lexer of a grammar is named.

    Args:
      grammar_name: the name the grammar declares.
      lexer_grammar: whether it is a lexer grammar.
    """
    if lexer_grammar and grammar_name != "Lexer" and grammar_name.endswith("Lexer"):
        return grammar_name[:-len("Lexer")] + "GalopLexer"
    return grammar_name + "GalopLexer"

def java_lexers(name, grammar, grammar_name, lexer_grammar = False, defines = [], imports = []):
    """Generates and compiles ANTLR's Java lexer of a grammar and galop's.

    <name>_antlr_lib: ANTLR 4.13.1's lexer, in package antlrgen, on ANTLR's
    Java runtime; <name>_galop_lib: galop's native lexer, in package
    galopgen, compiled with every javac lint warning an error;
    <name>_galop_antlr_lib: galop's antlr-flavor lexer, in package galopgen,
    on ANTLR's Java runtime, compiled so too.

    It returns the three classes' qualified names.

    Args:
      name: the prefix of the targets and of the output directory.
      grammar: the label of a combined or lexer grammar.
      grammar_name: the name the grammar declares.
      lexer_grammar: whether grammar is a lexer grammar, whose ANTLR class is
        named as the grammar is.
      defines: -D options for galop (`lexerDepth=2`).
      imports: the grammars the grammar imports, next to it.
    """
    antlr_class = grammar_name if lexer_grammar else grammar_name + "Lexer"
    galop_class = galop_lexer_class(grammar_name, lexer_grammar)
    native.genrule(
        name = name + "_antlr_java",
        srcs = [grammar] + imports,
        outs = [name + "/antlr/" + antlr_class + ".java"],
        cmd = """
            set -e
            out=$(RULEDIR)/{name}_antlr_out
            "$(JAVA)" -jar $(location @antlr4_tool//jar) -Dlanguage=Java -package {pkg} -no-listener \
                -Xexact-output-dir -o "$$out" $(location {grammar})
            cp "$$out"/{cls}.java $@
            rm -rf "$$out"
        """.format(name = name, grammar = grammar, cls = antlr_class, pkg = ANTLR_PACKAGE),
        toolchains = ["@bazel_tools//tools/jdk:current_host_java_runtime"],
        tools = ["@antlr4_tool//jar"],
    )
    native.genrule(
        name = name + "_galop_java",
        srcs = ["//cmd/galop", grammar] + imports,
        outs = [name + "/galop/" + galop_class + ".java"],
        cmd = "$(location //cmd/galop) -Dlanguage=Java -package {pkg} {defines} -Xexact-output-dir -o $(RULEDIR)/{name}/galop $(location {grammar})".format(
            pkg = GALOP_PACKAGE,
            defines = " ".join(["-D" + d for d in defines]),
            name = name,
            grammar = grammar,
        ),
    )
    flavor_class = galop_antlr_lexer_class(grammar_name, lexer_grammar)
    native.genrule(
        name = name + "_galop_antlr_java",
        srcs = ["//cmd/galop", grammar] + imports,
        outs = [name + "/galop_antlr/" + flavor_class + ".java"],
        cmd = "$(location //cmd/galop) -Dlanguage=Java -Dflavor=antlr -package {pkg} {defines} -Xexact-output-dir -o $(RULEDIR)/{name}/galop_antlr $(location {grammar})".format(
            pkg = GALOP_PACKAGE,
            defines = " ".join(["-D" + d for d in defines]),
            name = name,
            grammar = grammar,
        ),
    )
    java_library(
        name = name + "_antlr_lib",
        srcs = [":" + name + "_antlr_java"],
        deps = [_RUNTIME],
    )
    java_library(
        name = name + "_galop_lib",
        srcs = [":" + name + "_galop_java"],
        javacopts = _GALOP_JAVACOPTS,
    )
    java_library(
        name = name + "_galop_antlr_lib",
        srcs = [":" + name + "_galop_antlr_java"],
        javacopts = _GALOP_JAVACOPTS,
        deps = [_RUNTIME],
    )
    return ANTLR_PACKAGE + "." + antlr_class, GALOP_PACKAGE + "." + galop_class, GALOP_PACKAGE + "." + flavor_class

def java_lexer_test(name, grammar, grammar_name, lexer_grammar = False, inputs = None, samples = None, sample_flags = None, start = None, corpus = None, defines = [], imports = []):
    """Checks galop's Java lexers of a grammar against ANTLR's.

    It generates the lexers (java_lexers) and runs TokensTest.java over the
    inputs as `<name>_test`: a lexer grammar's inputs file, or sentences
    galop-sample writes for a combined grammar, and with corpus, every file
    the corpus manifest lists.

    Args:
      name: the test's name, also the prefix of the generated targets.
      grammar: see java_lexers.
      grammar_name: see java_lexers.
      lexer_grammar: see java_lexers.
      inputs: a file of inputs, one a line, with backslash escapes.
      samples: a file of inputs in galop-sample's format.
      sample_flags: galop-sample's flags (count, seed, nesting, length), to
        sample sentences of a combined grammar from rule start.
      start: the rule galop-sample's sentences start from.
      corpus: a corpus_manifest target whose files are lexed too.
      defines: see java_lexers.
      imports: see java_lexers.
    """
    antlr_class, galop_class, flavor_class = java_lexers(name, grammar, grammar_name, lexer_grammar, defines, imports)
    data = []
    args = [antlr_class, galop_class, flavor_class]
    if inputs:
        data.append(inputs)
        args.append("inputs:$(rlocationpath " + inputs + ")")
    if samples:
        data.append(samples)
        args.append("samples:$(rlocationpath " + samples + ")")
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
        args.append("samples:$(rlocationpath :" + name + "_samples)")
    if corpus:
        data.append(corpus)
        args.append("manifest:$(rlocationpath " + corpus + ")")
    java_test(
        name = name + "_test",
        size = "large" if corpus else "medium",
        main_class = "galopdiff.TokensTest",
        use_testrunner = False,
        args = args,
        data = data,
        runtime_deps = [
            ":harness",
            ":" + name + "_antlr_lib",
            ":" + name + "_galop_lib",
            ":" + name + "_galop_antlr_lib",
        ],
    )

def java_flavor_lexer_test(name, grammar, grammar_name, inputs, alphabet, defines = [], base = None):
    """Checks galop's antlr-flavor Java lexer of a lexer grammar with code.

    It generates both lexers of the grammar with java_flavor_lexers, both
    with base as the superclass when it is given, and runs ActionsTest.java
    over the inputs as `<name>_test`.

    Args:
      name: the test's name, also the prefix of the generated targets.
      grammar: the label of a lexer grammar.
      grammar_name: the name the grammar declares.
      inputs: a file of inputs, one a line, with backslash escapes.
      alphabet: the name of the alphabet the mutants draw from (see
        ActionsTest.java).
      defines: -D options for galop (`lexerDepth=2`).
      base: the qualified name of the superclass, a class of :actions_base.
    """
    base_deps = [":actions_base"] if base else []
    java_flavor_lexers(name, grammar, grammar_name, defines, base, base_deps)
    java_test(
        name = name + "_test",
        size = "medium",
        main_class = "galopdiff.ActionsTest",
        use_testrunner = False,
        args = [
            ANTLR_PACKAGE + "." + grammar_name,
            GALOP_PACKAGE + "." + galop_antlr_lexer_class(grammar_name, True),
            "$(rlocationpath " + inputs + ")",
            alphabet,
        ],
        data = [inputs],
        runtime_deps = [
            ":harness",
            ":" + name + "_antlr_lib",
            ":" + name + "_galop_antlr_lib",
        ] + base_deps,
    )

def java_native_lexer_test(name, grammar, grammar_name, inputs, alphabet, defines = [], base = None, base_deps = []):
    """Checks galop's native Java lexer of a lexer grammar with code.

    It generates ANTLR 4.13.1's lexer of the grammar, in package antlrgen,
    and galop's native lexer, in package galopgen, compiled with every javac
    lint warning an error, without the annotation that turns them off for
    the grammar's code, and runs ActionsTest.java over the inputs as
    `<name>_test`.

    Args:
      name: the test's name, also the prefix of the generated targets.
      grammar: the label of a lexer grammar.
      grammar_name: the name the grammar declares.
      inputs: a file of inputs, one a line, with backslash escapes.
      alphabet: the name of the alphabet the mutants draw from (see
        ActionsTest.java).
      defines: -D options for galop (`lexerDepth=2`).
      base: the qualified name of galop's lexer's superclass, which adds
        members only: a native lexer has no ANTLR lexer to build on. ANTLR's
        lexer has none.
      base_deps: the libraries the superclass is in.
    """
    galop_class = galop_lexer_class(grammar_name, True)
    super_define = ["superClass=" + base] if base else []
    native.genrule(
        name = name + "_antlr_java",
        srcs = [grammar],
        outs = [name + "/antlr/" + grammar_name + ".java"],
        cmd = """
            set -e
            out=$(RULEDIR)/{name}_antlr_out
            "$(JAVA)" -jar $(location @antlr4_tool//jar) -Dlanguage=Java -package {pkg} -no-listener \
                -Xexact-output-dir -o "$$out" $(location {grammar})
            cp "$$out"/{cls}.java $@
            rm -rf "$$out"
        """.format(name = name, grammar = grammar, cls = grammar_name, pkg = ANTLR_PACKAGE),
        toolchains = ["@bazel_tools//tools/jdk:current_host_java_runtime"],
        tools = ["@antlr4_tool//jar"],
    )
    native.genrule(
        name = name + "_galop_java",
        srcs = ["//cmd/galop", grammar],
        outs = [name + "/galop/" + galop_class + ".java"],
        cmd = """
            set -e
            out=$(RULEDIR)/{name}/galop_out
            $(location //cmd/galop) -Dlanguage=Java -package {pkg} {defines} -Xexact-output-dir -o "$$out" $(location {grammar})
            grep -v '^@SuppressWarnings({{"all"' "$$out"/{cls}.java > $@
            rm -rf "$$out"
        """.format(
            name = name,
            grammar = grammar,
            cls = galop_class,
            pkg = GALOP_PACKAGE,
            defines = " ".join(["-D" + d for d in defines + super_define]),
        ),
    )
    java_library(
        name = name + "_antlr_lib",
        srcs = [":" + name + "_antlr_java"],
        deps = [_RUNTIME],
    )
    java_library(
        name = name + "_galop_lib",
        srcs = [":" + name + "_galop_java"],
        javacopts = _GALOP_JAVACOPTS,
        deps = base_deps,
    )
    java_test(
        name = name + "_test",
        size = "medium",
        main_class = "galopdiff.ActionsTest",
        use_testrunner = False,
        args = [
            ANTLR_PACKAGE + "." + grammar_name,
            GALOP_PACKAGE + "." + galop_class,
            "$(rlocationpath " + inputs + ")",
            alphabet,
        ],
        data = [inputs],
        runtime_deps = [
            ":harness",
            ":" + name + "_antlr_lib",
            ":" + name + "_galop_lib",
        ] + base_deps,
    )

def java_flavor_lexers(name, grammar, grammar_name, defines = [], base = None, base_deps = []):
    """Generates and compiles ANTLR's Java lexer of a lexer grammar and galop's antlr flavor's.

    <name>_antlr_lib: ANTLR 4.13.1's, in package antlrgen; <name>_galop_antlr_lib:
    galop's antlr-flavor lexer, in package galopgen, compiled with every
    javac lint warning an error, without the annotation that turns them off
    for the grammar's code, so that the grammar's code must compile cleanly
    too.

    Args:
      name: the prefix of the targets and of the output directory.
      grammar: the label of a lexer grammar.
      grammar_name: the name the grammar declares.
      defines: -D options for galop (`lexerDepth=2`).
      base: the qualified name of the superclass, given to both tools, or
        None for the grammar's own.
      base_deps: the libraries the superclass is in.
    """
    flavor_class = galop_antlr_lexer_class(grammar_name, True)
    super_define = ["superClass=" + base] if base else []
    native.genrule(
        name = name + "_antlr_java",
        srcs = [grammar],
        outs = [name + "/antlr/" + grammar_name + ".java"],
        cmd = """
            set -e
            out=$(RULEDIR)/{name}_antlr_out
            "$(JAVA)" -jar $(location @antlr4_tool//jar) -Dlanguage=Java -package {pkg} -no-listener {defines} \
                -Xexact-output-dir -o "$$out" $(location {grammar})
            cp "$$out"/{cls}.java $@
            rm -rf "$$out"
        """.format(
            name = name,
            grammar = grammar,
            cls = grammar_name,
            pkg = ANTLR_PACKAGE,
            defines = " ".join(["-D" + d for d in super_define]),
        ),
        toolchains = ["@bazel_tools//tools/jdk:current_host_java_runtime"],
        tools = ["@antlr4_tool//jar"],
    )
    native.genrule(
        name = name + "_galop_antlr_java",
        srcs = ["//cmd/galop", grammar],
        outs = [name + "/galop_antlr/" + flavor_class + ".java"],
        cmd = """
            set -e
            out=$(RULEDIR)/{name}/galop_antlr_out
            $(location //cmd/galop) -Dlanguage=Java -Dflavor=antlr -package {pkg} {defines} -Xexact-output-dir -o "$$out" $(location {grammar})
            grep -v '^@SuppressWarnings({{"all"' "$$out"/{cls}.java > $@
            rm -rf "$$out"
        """.format(
            name = name,
            grammar = grammar,
            cls = flavor_class,
            pkg = GALOP_PACKAGE,
            defines = " ".join(["-D" + d for d in defines + super_define]),
        ),
    )
    java_library(
        name = name + "_antlr_lib",
        srcs = [":" + name + "_antlr_java"],
        deps = [_RUNTIME] + base_deps,
    )
    java_library(
        name = name + "_galop_antlr_lib",
        srcs = [":" + name + "_galop_antlr_java"],
        javacopts = _GALOP_JAVACOPTS,
        deps = [_RUNTIME] + base_deps,
    )

def java_perfgate(name, baseline, parsers, workloads, flavors = [], lexers = [], libs = [], caches = []):
    """`bazel run :<name>` is the Java performance gate (PerfGate.java).

    Args:
      name: the binary's name.
      baseline: the baseline file perfjudge judges the numbers against.
      parsers: the java_parsers names the workloads use.
      flavors: the java_antlr_flavor names the workloads use.
      lexers: the java_flavor_lexers names the workloads use, whose galop
        class is an antlr-flavor lexer (see PerfGate.java).
      libs: other libraries the workloads' classes are in.
      caches: the native parsing workloads to count the prediction caches of.
      workloads: (name, ANTLR class, galop class, inputs) tuples: a lexer
        class, or for a parsing workload prefix#rule (see PerfGate.java);
        inputs as PerfGate.java reads them with a label in place of the
        file: "json:<label>", "join:<bytes>:<n>:<label>" or
        "nth:<n>:<corpus_manifest label>", any of them after "mutants:<n>:".
    """
    args = [
        "--judge=$(rlocationpath //differential/cmd/perfjudge)",
        "--baseline=$(rlocationpath " + baseline + ")",
        "--caches=" + ",".join(caches),
    ]
    data = ["//differential/cmd/perfjudge", baseline]
    for wname, antlr_class, galop_class, inputs in workloads:
        mutants = ""
        if inputs.startswith("mutants:"):
            _, count, inputs = inputs.split(":", 2)
            mutants = "mutants:" + count + ":"
        kind, rest = inputs.split(":", 1)
        prefix = ""
        if kind == "join":
            size, count, target = rest.split(":", 2)
            prefix = "join:" + size + ":" + count + ":"
        elif kind == "nth":
            every, target = rest.split(":", 1)
            prefix = "nth:" + every + ":"
        else:
            target = rest
            prefix = kind + ":"
        if target not in data:
            data.append(target)
        args += [wname, antlr_class, galop_class, mutants + prefix + "$(rlocationpath " + target + ")"]
    java_binary(
        name = name,
        main_class = "galopdiff.PerfGate",
        args = args,
        data = data,
        # The gate measures with the JIT's default settings, a heap large
        # enough that collections do not dominate, and starts fresh JVMs of
        # its own for the cold numbers.
        jvm_flags = ["-Xms1g", "-Xmx1g"],
        runtime_deps = [":harness"] + [":" + p + "_antlr_lib" for p in parsers] + [":" + p + "_galop_lib" for p in parsers] +
                       [":" + f + "_flavor_antlr_lib" for f in flavors] + [":" + f + "_flavor_galop_lib" for f in flavors] +
                       [":" + p + suffix for p in lexers for suffix in ["_antlr_lib", "_galop_antlr_lib"]] + libs,
    )

def java_parsers(name, grammar, grammar_name, lexer = None, imports = [], javacopts = []):
    """Generates and compiles ANTLR's Java lexer and parser and galop's.

    <name>_antlr_lib: ANTLR 4.13.1's, in package antlrgen, on ANTLR's Java
    runtime; <name>_galop_lib: galop's native classes, with the typed API's
    listener and visitor (-visitor), in package galopgen, compiled with every
    javac lint warning an error.

    Args:
      name: the prefix of the targets and of the output directory.
      grammar: the combined grammar's label, or with lexer, the parser
        grammar's.
      grammar_name: the name the grammar declares, or with lexer, the name
        both grammars' names start with (`Expr` for `ExprLexer` and
        `ExprParser`): the classes are <grammar_name>Lexer and
        <grammar_name>Parser.
      lexer: the lexer grammar a parser grammar's tokenVocab option names.
      imports: the grammars the grammar imports, next to it.
      javacopts: more options of javac, for every class.
    """
    grammars = [grammar] + ([lexer] if lexer else [])
    locations = " ".join(["$(location " + g + ")" for g in grammars])
    classes = [grammar_name + "Lexer.java", grammar_name + "Parser.java"]
    native.genrule(
        name = name + "_antlr_java",
        srcs = grammars + imports,
        outs = [name + "/antlr/" + c for c in classes],
        cmd = """
            set -e
            out=$(RULEDIR)/{name}_antlr_out
            "$(JAVA)" -jar $(location @antlr4_tool//jar) -Dlanguage=Java -package {pkg} -no-listener \
                -Xexact-output-dir -o "$$out" {grammars}
            cp {files} $(RULEDIR)/{name}/antlr/
            rm -rf "$$out"
        """.format(
            name = name,
            pkg = ANTLR_PACKAGE,
            grammars = locations,
            files = " ".join(['"$$out"/' + c for c in classes]),
        ),
        toolchains = ["@bazel_tools//tools/jdk:current_host_java_runtime"],
        tools = ["@antlr4_tool//jar"],
    )
    native.genrule(
        name = name + "_galop_java",
        srcs = ["//cmd/galop"] + grammars + imports,
        outs = [name + "/galop/" + c for c in classes],
        cmd = "$(location //cmd/galop) -Dlanguage=Java -package {pkg} -visitor -Xexact-output-dir -o $(RULEDIR)/{name}/galop {grammars}".format(
            pkg = GALOP_PACKAGE,
            name = name,
            grammars = locations,
        ),
    )
    java_library(
        name = name + "_antlr_lib",
        srcs = [":" + name + "_antlr_java"],
        javacopts = javacopts,
        deps = [_RUNTIME],
    )
    java_library(
        name = name + "_galop_lib",
        srcs = [":" + name + "_galop_java"],
        javacopts = _GALOP_JAVACOPTS + javacopts,
    )

# The package ANTLR's classes with its listener and visitor, and galop's
# antlr-flavor classes, which name ANTLR's contexts, are compiled in.
FLAVOR_PACKAGE = "antlrflavor"

def java_antlr_flavor(name, grammar, grammar_name, lexer = None, imports = [], api = None, deps = [], package = FLAVOR_PACKAGE, javacopts = []):
    """Generates and compiles ANTLR's Java classes and galop's antlr flavor.

    <name>_flavor_antlr_lib: ANTLR 4.13.1's lexer, parser, listener and
    visitor; <name>_flavor_galop_lib: galop's antlr-flavor lexer and parser
    (<grammar_name>GalopLexer, <grammar_name>GalopParser), compiled with every
    javac lint warning an error; both in package antlrflavor, on ANTLR's Java
    runtime.

    It returns the name ANTLR's listener and visitor start with.

    Args:
      name: the prefix of the targets and of the output directory.
      grammar: see java_parsers.
      grammar_name: see java_parsers.
      lexer: see java_parsers.
      imports: see java_parsers.
      api: the name ANTLR's listener and visitor start with: by default the
        grammar's name, grammar_name, or with lexer, grammar_name + "Parser".
      deps: what the classes need besides ANTLR's runtime: a lexer's
        superclass.
      package: the classes' package; empty for a grammar whose @header
        declares it.
      javacopts: see java_parsers.
    """
    grammars = [grammar] + ([lexer] if lexer else [])
    locations = " ".join(["$(location " + g + ")" for g in grammars])
    pkg_flag = "-package " + package if package else ""
    if not api:
        api = grammar_name + "Parser" if lexer else grammar_name
    classes = [grammar_name + "Lexer.java", grammar_name + "Parser.java"] + [
        api + suffix + ".java"
        for suffix in ["Listener", "BaseListener", "Visitor", "BaseVisitor"]
    ]
    native.genrule(
        name = name + "_flavor_antlr_java",
        srcs = grammars + imports,
        outs = [name + "/flavor_antlr/" + c for c in classes],
        cmd = """
            set -e
            out=$(RULEDIR)/{name}_flavor_antlr_out
            "$(JAVA)" -jar $(location @antlr4_tool//jar) -Dlanguage=Java {pkg} -visitor \
                -Xexact-output-dir -o "$$out" {grammars}
            cp {files} $(RULEDIR)/{name}/flavor_antlr/
            rm -rf "$$out"
        """.format(
            name = name,
            pkg = pkg_flag,
            grammars = locations,
            files = " ".join(['"$$out"/' + c for c in classes]),
        ),
        toolchains = ["@bazel_tools//tools/jdk:current_host_java_runtime"],
        tools = ["@antlr4_tool//jar"],
    )
    galop_classes = [grammar_name + "GalopLexer.java", grammar_name + "GalopParser.java"]
    native.genrule(
        name = name + "_flavor_galop_java",
        srcs = ["//cmd/galop"] + grammars + imports,
        outs = [name + "/flavor_galop/" + c for c in galop_classes],
        cmd = "$(location //cmd/galop) -Dlanguage=Java -Dflavor=antlr {pkg} -Xexact-output-dir -o $(RULEDIR)/{name}/flavor_galop {grammars}".format(
            pkg = pkg_flag,
            name = name,
            grammars = locations,
        ),
    )
    java_library(
        name = name + "_flavor_antlr_lib",
        srcs = [":" + name + "_flavor_antlr_java"],
        javacopts = javacopts,
        deps = [_RUNTIME] + deps,
    )
    java_library(
        name = name + "_flavor_galop_lib",
        srcs = [":" + name + "_flavor_galop_java"],
        javacopts = _GALOP_JAVACOPTS + javacopts,
        deps = [":" + name + "_flavor_antlr_lib", _RUNTIME] + deps,
    )
    return api

def java_parser_test(name, grammar, grammar_name, start, sample_flags = None, imports = [], corpus = None, lexer = None, samples = None, api = None, native_flavor = True, deps = [], none_valid = False):
    """Checks galop's Java parsers against ANTLR's Java parser.

    It generates them (java_parsers, java_antlr_flavor), sentences from
    galop-sample (or samples), and runs ParserTest.java over them as
    `<name>_test`, for the native flavor, and AntlrParserTest.java as
    `<name>_antlr_test`, for the antlr flavor.

    Args:
      name: the test's name, also the prefix of the generated targets.
      grammar: see java_parsers.
      grammar_name: see java_parsers.
      start: the entry rule the sentences start from.
      sample_flags: galop-sample's flags (count, seed, nesting, length).
      imports: see java_parsers.
      corpus: a corpus_manifest target whose files are parsed too.
      lexer: see java_parsers.
      samples: a file of sentences in galop-sample's format, used instead of
        sampling.
      api: see java_antlr_flavor.
      native_flavor: whether to test the native flavor too; it rejects
        grammars with code.
      deps: see java_antlr_flavor.
      none_valid: for a start rule ANTLR accepts nothing from: ANTLR must accept
        none of the inputs, at least 50, where it must accept one otherwise.
    """
    if native_flavor:
        java_parsers(name, grammar, grammar_name, lexer, imports)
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
    data = [samples] + ([corpus] if corpus else [])
    extra = (["manifest:$(rlocationpath " + corpus + ")"] if corpus else []) + (["none-valid"] if none_valid else [])
    args = [
        ANTLR_PACKAGE + "." + grammar_name,
        GALOP_PACKAGE + "." + grammar_name,
        start,
        "samples:$(rlocationpath " + samples + ")",
    ] + extra
    if native_flavor:
        java_test(
            name = name + "_test",
            size = "large" if corpus else "medium",
            main_class = "galopdiff.ParserTest",
            use_testrunner = False,
            args = args,
            data = data,
            runtime_deps = [
                ":harness",
                ":" + name + "_antlr_lib",
                ":" + name + "_galop_lib",
            ],
        )
    api = java_antlr_flavor(name, grammar, grammar_name, lexer, imports, api, deps)
    java_test(
        name = name + "_antlr_test",
        size = "large" if corpus else "medium",
        main_class = "galopdiff.AntlrParserTest",
        use_testrunner = False,
        args = [FLAVOR_PACKAGE, grammar_name, api, start, "samples:$(rlocationpath " + samples + ")"] + extra,
        data = data,
        runtime_deps = [
            ":harness",
            ":" + name + "_flavor_antlr_lib",
            ":" + name + "_flavor_galop_lib",
        ],
    )

# The bounds java_order_test tries besides the ones galop writes, by package.
# They decide only how an answer is found, so none may change one.
_ORDER_BOUNDS = {
    "build0": {"_SCAN_BUILD": "0"},
    "build1": {"_SCAN_BUILD": "1"},
    "unbounded": {"_SCAN_BUILD": "1 << 30"},
    # A walk computes every full-context prediction but the first again.
    "keep0": {"_SCAN_BUILD": "0", "_KEEP_MAX": "0"},
    # The full-context cache holds next to nothing, and is emptied again and
    # again, also in the middle of a prediction.
    "full0": {"_FULL_MAX_STATES": "0", "_FULL_CREDIT": "1"},
    "full2": {"_FULL_MAX_STATES": "2", "_FULL_CREDIT": "1"},
    # The prediction caches start over at every state they build, or at every
    # few, so again and again in the middle of a parse.
    "caches1": {"_CACHE_CONTEXTS": "1"},
    "caches20": {"_CACHE_CONTEXTS": "20"},
    "walks20": {"_CACHE_CONTEXTS": "20", "_SCAN_BUILD": "0"},
}

# SMALL_CACHES makes a parser's prediction caches start over every few states, in
# the middle of a parse (see java_rebounded).
SMALL_CACHES = {"_CACHE_CONTEXTS": "20"}

def java_rebounded(name, parsers, grammar_name, bounds, package = GALOP_PACKAGE, flavor = False):
    """Compiles a copy of galop's native Java parser with other bounds.

    Args:
      name: the library is <name>_lib.
      parsers: the java_parsers name whose parser it copies.
      grammar_name: see java_parsers.
      bounds: the values of the parser's int constants to replace, by name.
      package: the copy's package.
      flavor: whether to copy the antlr flavor's parser of the java_antlr_flavor
        parsers instead. Its package stays, as it is that of ANTLR's classes.
    """
    infix = "Galop" if flavor else ""
    classes = [grammar_name + infix + "Lexer.java", grammar_name + infix + "Parser.java"]
    native.genrule(
        name = name + "_java",
        srcs = [":" + parsers + ("_flavor" if flavor else "") + "_galop_java"],
        outs = [name + "/" + c for c in classes],
        cmd = """
            set -e
            for f in $(SRCS); do
                sed -e 's/^package {galop};/package {package};/' {edits} "$$f" > $(RULEDIR)/{name}/$$(basename "$$f")
            done
            {checks}
        """.format(
            name = name,
            package = package,
            galop = GALOP_PACKAGE,
            edits = " ".join(["-e 's/ int {} = .*;/ int {} = {};/'".format(k, k, v) for k, v in bounds.items()]),
            # A bound the parser no longer declares would leave it as it is.
            checks = "\n            ".join([
                "grep -q ' int {} = {};' $(RULEDIR)/{}/{}".format(k, v, name, classes[1])
                for k, v in bounds.items()
            ]),
        ),
    )
    java_library(
        name = name + "_lib",
        srcs = [":" + name + "_java"],
        javacopts = _GALOP_JAVACOPTS,
        deps = [":" + parsers + "_flavor_antlr_lib", _RUNTIME] if flavor else [],
    )

def java_order_test(name, grammar, grammar_name, answers):
    """Checks that galop's Java parsers answer alike whatever was parsed before.

    It generates the parsers of java_parsers and java_antlr_flavor, copies of
    the native one with the bounds of _ORDER_BOUNDS, and runs
    ReuseOrderTest.java over them as `<name>_test`.

    Args:
      name: the test's name, also the prefix of the generated targets.
      grammar: see java_parsers.
      grammar_name: see java_parsers.
      answers: a file of rules, inputs and ANTLR's answers.
    """
    java_parsers(name, grammar, grammar_name)
    java_antlr_flavor(name, grammar, grammar_name)
    libs = []
    for package, bounds in _ORDER_BOUNDS.items():
        java_rebounded(name + "_" + package, name, grammar_name, bounds, package)
        libs.append(":" + name + "_" + package + "_lib")
    java_test(
        name = name + "_test",
        size = "small",
        srcs = ["ReuseOrderTest.java"],
        args = ["$(rlocationpath " + answers + ")", GALOP_PACKAGE] + _ORDER_BOUNDS.keys(),
        data = [answers],
        main_class = "galopdiff.ReuseOrderTest",
        use_testrunner = False,
        runtime_deps = [":" + name + "_galop_lib"] + libs,
        deps = [
            ":" + name + "_flavor_antlr_lib",
            ":" + name + "_flavor_galop_lib",
            ":harness",
            _RUNTIME,
        ],
    )

def java_code_test(name, grammar, grammar_name, start, samples, mutants = 3000):
    """Checks galop's native Java parser of a grammar with code against ANTLR's.

    It generates and compiles ANTLR 4.13.1's Java lexer and parser and
    galop's native ones (java_parsers), and runs CodeTest.java over the
    programs and mutants of them as `<name>_test`: the code's trace, the
    contexts and the errors must be ANTLR's. `<name>_small_test` does it with
    SMALL_CACHES.

    Args:
      name: the test's name, also the prefix of the generated targets.
      grammar: the combined grammar's label.
      grammar_name: the name the grammar declares.
      start: the entry rule, which takes no arguments.
      samples: a galop-sample file of programs.
      mutants: how many mutants of the programs to parse too.
    """
    java_parsers(name, grammar, grammar_name)
    java_rebounded(name + "_small", name, grammar_name, SMALL_CACHES)
    for suffix, lib in [("", name + "_galop_lib"), ("_small", name + "_small_lib")]:
        java_test(
            name = name + suffix + "_test",
            size = "medium",
            main_class = "galopdiff.CodeTest",
            use_testrunner = False,
            args = [
                ANTLR_PACKAGE + "." + grammar_name,
                GALOP_PACKAGE + "." + grammar_name,
                start,
                "samples:$(rlocationpath " + samples + ")",
                str(mutants),
            ],
            data = [samples],
            runtime_deps = [
                ":harness",
                ":" + name + "_antlr_lib",
                ":" + lib,
            ],
        )
