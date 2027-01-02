"""Macros that check galop's TypeScript target against ANTLR's and time it."""

load("@rules_python//python:defs.bzl", "py_binary", "py_test")

_NODE = "@nodejs//:node_bin"
_TSC = "@npm_typescript//:bin/tsc"

# tsc's options for ANTLR's generated TypeScript, which is compiled without a
# type check: it does not type-check against the antlr4 package's
# declarations.
_ANTLR_TSC = "--target ES2022 --module ES2022 --moduleResolution Bundler --noCheck --skipLibCheck"

# tsc's options for galop's, which must pass TypeScript's strict checks.
_GALOP_TSC = "--target ES2022 --module ES2022 --moduleResolution Bundler --strict --skipLibCheck"

# _ANTLR4_TYPES is a genrule's shell line that puts the antlr4 package in
# node_modules/ of the directory $$src, where tsc finds its declarations for
# the sources it compiles there.
_ANTLR4_TYPES = 'mkdir -p "$$src"/node_modules && cp -r "$$(dirname $(execpath @npm_antlr4//:package.json))" "$$src"/node_modules/antlr4'

def _compile(name, srcs, outs, flags):
    """Compiles TypeScript srcs to the JavaScript outs, in <name>/ beside them."""
    native.genrule(
        name = name,
        srcs = srcs,
        outs = outs,
        cmd = "$(execpath {node}) $(execpath {tsc}) {flags} --outDir $(RULEDIR)/{dir} $(SRCS)".format(
            node = _NODE,
            tsc = _TSC,
            flags = flags,
            dir = outs[0].rsplit("/", 1)[0],
        ),
        tools = [_NODE, _TSC, "@npm_typescript//:files"],
    )

def ts_parsers(name, grammar, grammar_name, lexer = None, imports = [], antlr4ng = False, decls = []):
    """Generates and compiles ANTLR's TypeScript lexer and parser and galop's.

    <name>_antlr_js: ANTLR 4.13.1's, for the antlr4 runtime, in <name>/antlr/;
    <name>_galop_js: galop's native flavor, with the typed API's listener and
    visitor (-visitor), in <name>/galop/; with antlr4ng,
    <name>_antlr4ng_js: antlr4ng-cli's, for the antlr4ng runtime, in
    <name>/antlr4ng/.

    Args:
      name: the prefix of the targets and of the output directory.
      grammar: the combined grammar's label, or with lexer, the parser
        grammar's.
      grammar_name: the name the grammar declares, or with lexer, the name
        both grammars' names start with (`Expr` for `ExprLexer` and
        `ExprParser`).
      lexer: the lexer grammar a parser grammar's tokenVocab option names.
      imports: the grammars the grammar imports, next to it.
      antlr4ng: whether to generate antlr4ng's parsers too.
      decls: TypeScript declaration files (.d.ts) of modules the grammar's
        code imports from beside the parsers' directories (`../quintError`),
        copied to <name>/ for the compiler.
    """
    grammars = [grammar] + ([lexer] if lexer else [])
    if decls:
        native.genrule(
            name = name + "_decls",
            srcs = decls,
            outs = [name + "/" + d.rsplit(":", 1)[-1].rsplit("/", 1)[-1] for d in decls],
            cmd = "cp $(SRCS) $(RULEDIR)/" + name + "/",
        )
    beside = [":" + name + "_decls"] if decls else []
    locations = " ".join(["$(location " + g + ")" for g in grammars])
    base = grammar_name.lower()
    antlr_ts = [grammar_name + f + ".ts" for f in ["Lexer", "Parser"]]
    galop_ts = [base + f + ".ts" for f in ["_lexer", "_parser"]]

    tools = [("antlr", "@antlr4_tool//jar")] + ([("antlr4ng", "@npm_antlr4ng_cli//:antlr4-4.13.2-SNAPSHOT-complete.jar")] if antlr4ng else [])
    for flavor, jar in tools:
        native.genrule(
            name = name + "_" + flavor + "_ts",
            srcs = grammars + imports,
            outs = [name + "/" + flavor + "_ts/" + f for f in antlr_ts],
            cmd = """
                set -e
                out=$(RULEDIR)/{name}_{flavor}_out
                "$(JAVA)" -jar $(location {jar}) -Dlanguage=TypeScript -encoding UTF-8 -no-listener \
                    -Xexact-output-dir -o "$$out" {grammars}
                cp {files} $(RULEDIR)/{name}/{flavor}_ts/
                rm -rf "$$out"
            """.format(
                name = name,
                flavor = flavor,
                jar = jar,
                grammars = locations,
                files = " ".join(['"$$out"/' + f for f in antlr_ts]),
            ),
            toolchains = ["@bazel_tools//tools/jdk:current_host_java_runtime"],
            tools = [jar],
        )
        _compile(
            name + "_" + flavor + "_js",
            [":" + name + "_" + flavor + "_ts"] + beside,
            [name + "/" + flavor + "/" + f.replace(".ts", ".js") for f in antlr_ts],
            _ANTLR_TSC,
        )

    native.genrule(
        name = name + "_galop_ts",
        srcs = ["//cmd/galop"] + grammars + imports,
        outs = [name + "/galop_ts/" + f for f in galop_ts],
        cmd = "$(location //cmd/galop) -Dlanguage=TypeScript -visitor -Xexact-output-dir -o $(RULEDIR)/{name}/galop_ts {grammars}".format(
            name = name,
            grammars = locations,
        ),
    )
    _compile(
        name + "_galop_js",
        [":" + name + "_galop_ts"] + beside,
        [name + "/galop/" + f.replace(".ts", ".js") for f in galop_ts],
        _GALOP_TSC,
    )

def ts_antlr_flavor(name, grammar, grammar_name, lexer = None, imports = []):
    """Generates galop's antlr-flavor TypeScript lexer and parser, compiled.

    In <name>/aflavor/: ANTLR 4.13.1's lexer, parser, listener and visitor
    (compiled with declarations, which galop's parser imports), and galop's
    antlr flavor, <grammar_name>GalopLexer.js and
    <grammar_name>GalopParser.js, compiled with tsc --strict against them.
    Its target <name>_aflavor_js.

    Args:
      name: the prefix of the targets and of the output directory.
      grammar: see ts_parsers.
      grammar_name: see ts_parsers.
      lexer: see ts_parsers.
      imports: see ts_parsers.
    """
    grammars = [grammar] + ([lexer] if lexer else [])
    api = _api_name(grammar)
    antlr = [grammar_name + "Lexer", grammar_name + "Parser", api + "Listener", api + "Visitor"]
    galop = [grammar_name + "GalopLexer", grammar_name + "GalopParser"]
    native.genrule(
        name = name + "_aflavor_ts",
        srcs = ["//cmd/galop"] + grammars + imports,
        outs = [name + "/aflavor_ts/" + f + ".ts" for f in antlr + galop],
        cmd = """
            set -e
            out=$(RULEDIR)/{name}_aflavor_out
            "$(JAVA)" -jar $(location @antlr4_tool//jar) -Dlanguage=TypeScript -encoding UTF-8 -listener -visitor \
                -Xexact-output-dir -o "$$out" {grammars}
            $(location //cmd/galop) -Dlanguage=TypeScript -Dflavor=antlr -Xexact-output-dir -o "$$out" {grammars}
            cp {files} $(RULEDIR)/{name}/aflavor_ts/
            rm -rf "$$out"
        """.format(
            name = name,
            grammars = " ".join(["$(location " + g + ")" for g in grammars]),
            files = " ".join(['"$$out"/' + f + ".ts" for f in antlr + galop]),
        ),
        toolchains = ["@bazel_tools//tools/jdk:current_host_java_runtime"],
        tools = ["@antlr4_tool//jar"],
    )

    _aflavor_compile(name + "_aflavor_js", name, name + "/aflavor", antlr, galop)

def _aflavor_compile(name, flavor, out, antlr, galop, extra = None):
    """Compiles ts_antlr_flavor(flavor)'s modules to the JavaScript in <out>/.

    ANTLR's modules (antlr) are compiled without a type check, with
    declarations; galop's (galop), and the module extra (a TypeScript source
    that imports them), next to those declarations, with TypeScript's strict
    checks.
    """
    module = [extra.rsplit("/", 1)[-1].rsplit(":", 1)[-1][:-len(".ts")]] if extra else []
    tsc = "$(execpath {node}) $(execpath {tsc})".format(node = _NODE, tsc = _TSC)
    native.genrule(
        name = name,
        srcs = [":" + flavor + "_aflavor_ts"] + ([extra] if extra else []),
        outs = [out + "/" + f + ".js" for f in antlr + galop + module],
        cmd = """
            set -e
            dir=$(RULEDIR)/{out}
            src=$(RULEDIR)/{name}_src
            {tsc} {antlr_flags} --declaration --outDir "$$dir" {antlr}
            rm -rf "$$src"
            {types}
            cp {galop} {extra} "$$dir"/*.d.ts "$$src"/
            {tsc} {galop_flags} --outDir "$$dir" {galop_src}
            rm -rf "$$src" "$$dir"/*.d.ts
        """.format(
            name = name,
            out = out,
            tsc = tsc,
            antlr_flags = _ANTLR_TSC,
            galop_flags = _GALOP_TSC,
            antlr = " ".join(["$(RULEDIR)/" + flavor + "/aflavor_ts/" + f + ".ts" for f in antlr]),
            galop = " ".join(["$(RULEDIR)/" + flavor + "/aflavor_ts/" + f + ".ts" for f in galop]),
            extra = "$(location " + extra + ")" if extra else "",
            galop_src = " ".join(['"$$src"/' + f + ".ts" for f in galop + module]),
            types = _ANTLR4_TYPES,
        ),
        tools = [_NODE, _TSC, "@npm_typescript//:files", "@npm_antlr4//:files", "@npm_antlr4//:package.json"],
    )

def _api_name(grammar):
    """The name ANTLR gives a grammar's listener and visitor: the grammar
    file's (`Calc` for Calc.g4, `MoreParser` for MoreParser.g4)."""
    return grammar.rsplit("/", 1)[-1].rsplit(":", 1)[-1][:-len(".g4")]

def _antlr_flavor_files(name, grammar_name, prefix, grammar = None):
    """node_run.py's --file arguments and data for ts_antlr_flavor(name)'s
    modules, which go to <prefix> in node_run.py's directory: the lexers and
    parsers, and with grammar, ANTLR's listener and visitor."""
    api = [_api_name(grammar) + "Listener", _api_name(grammar) + "Visitor"] if grammar else []
    args = []
    data = []
    for f in [grammar_name + "Lexer", grammar_name + "Parser", grammar_name + "GalopLexer", grammar_name + "GalopParser"] + api:
        label = ":" + name + "/aflavor/" + f + ".js"
        args += ["--file", prefix + f + ".js=$(rlocationpath " + label + ")"]
        data.append(label)
    return args, data

def _files(name, grammar_name, antlr4ng, prefix = ""):
    """node_run.py's --file arguments and data for ts_parsers(name)'s modules.

    The modules go to <prefix><flavor>/ in node_run.py's directory.
    """
    base = grammar_name.lower()
    flavors = ["antlr", "galop"] + (["antlr4ng"] if antlr4ng else [])
    names = {
        "antlr": [grammar_name + "Lexer.js", grammar_name + "Parser.js"],
        "antlr4ng": [grammar_name + "Lexer.js", grammar_name + "Parser.js"],
        "galop": [base + "_lexer.js", base + "_parser.js"],
    }
    args = []
    data = []
    for flavor in flavors:
        for f in names[flavor]:
            label = ":" + name + "/" + flavor + "/" + f
            args += ["--file", prefix + flavor + "/" + f + "=$(rlocationpath " + label + ")"]
            data.append(label)
    return args, data

def _package(name, repo):
    return ["--package", name + "=$(rlocationpath " + repo + "//:package.json)"]

def ts_parser_test(name, grammar, grammar_name, start, sample_flags = None, imports = [], corpus = None, lexer = None, samples = None, flags = [], size = None, native_flavor = True):
    """Checks galop's TypeScript lexers and parsers against ANTLR's.

    It generates ANTLR 4.13.1's TypeScript lexer and parser and galop's
    (ts_parsers), sentences from galop-sample (or samples), and runs
    parser_test.mjs over them with the antlr4 runtime as `<name>_test`; and
    galop's antlr flavor (ts_antlr_flavor), with antlr_parser_test.mjs over
    the same inputs, as `<name>_antlr_test`. Without native_flavor, only
    `<name>_antlr_test`: for a grammar with code in its parser rules, which
    ts_code_test checks the native flavor on.

    Args:
      name: the test's name, also the prefix of the generated targets.
      grammar: see ts_parsers.
      grammar_name: see ts_parsers.
      start: the entry rule the sentences start from.
      sample_flags: galop-sample's flags (count, seed, nesting, length).
      imports: see ts_parsers.
      corpus: a corpus_manifest target whose files are parsed too.
      lexer: see ts_parsers.
      samples: a file of sentences in galop-sample's format, used instead of
        sampling.
      flags: parser_test.mjs's and antlr_parser_test.mjs's flags
        (--negated-sets; --none-valid; parser_test.mjs's --mutant-rounds=A-B;
        antlr_parser_test.mjs's --args=<the start rule's arguments>).
      size: the test's size, by default large with a corpus and medium
        without.
      native_flavor: whether to check the native flavor too.
    """
    if native_flavor:
        ts_parsers(name, grammar, grammar_name, lexer, imports)
    ts_antlr_flavor(name, grammar, grammar_name, lexer, imports)
    if samples:
        native.genrule(
            name = name + "_samples",
            srcs = [samples],
            outs = [name + "_samples.txt"],
            cmd = "cp $< $@",
        )
    else:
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

    if native_flavor:
        _native_parser_test(name, grammar_name, start, corpus, flags, size)

    files, data = _antlr_flavor_files(name, grammar_name, "a/", grammar)
    py_test(
        name = name + "_antlr_test",
        size = size or ("large" if corpus else "medium"),
        srcs = ["node_run.py"],
        main = "node_run.py",
        args = ["$(rlocationpath " + _NODE + ")"] + files + _package("antlr4", "@npm_antlr4") +
               ["--file", "antlr_parser_test.mjs=$(rlocationpath :antlr_parser_test.mjs)", "--",
                "antlr_parser_test.mjs", "dir:a", grammar_name, grammar_name, start,
                "rloc:$(rlocationpath :" + name + "_samples)"] +
               (["@manifest:$(rlocationpath " + corpus + ")"] if corpus else []) + flags,
        data = data + [
            _NODE,
            ":antlr_parser_test.mjs",
            ":" + name + "_samples",
            "@npm_antlr4//:files",
            "@npm_antlr4//:package.json",
        ] + ([corpus] if corpus else []),
        deps = ["@rules_python//python/runfiles"],
    )

def _native_parser_test(name, grammar_name, start, corpus, flags, size):
    """ts_parser_test's `<name>_test`: parser_test.mjs on ts_parsers(name)."""
    files, data = _files(name, grammar_name, False)
    py_test(
        name = name + "_test",
        size = size or ("large" if corpus else "medium"),
        srcs = ["node_run.py"],
        main = "node_run.py",
        args = ["$(rlocationpath " + _NODE + ")"] + files + _package("antlr4", "@npm_antlr4") +
               ["--file", "parser_test.mjs=$(rlocationpath :parser_test.mjs)", "--",
                "parser_test.mjs", "dir:antlr", "dir:galop", grammar_name, grammar_name.lower(), start,
                "rloc:$(rlocationpath :" + name + "_samples)"] +
               (["@manifest:$(rlocationpath " + corpus + ")"] if corpus else []) + flags,
        data = data + [
            _NODE,
            ":parser_test.mjs",
            ":" + name + "_samples",
            "@npm_antlr4//:files",
            "@npm_antlr4//:package.json",
        ] + ([corpus] if corpus else []),
        deps = ["@rules_python//python/runfiles"],
    )

def ts_port_test(name, parsers, grammar_name, port, samples):
    """Checks code ported from ANTLR's generated contexts to galop's typed API.

    It compiles port (a TypeScript module that imports galop's parser of
    ts_parsers(parsers)) with tsc --strict, next to galop's modules, and runs
    port_test.mjs, which compares the port with the same code on ANTLR's
    trees, as `<name>_test`.

    Args:
      name: the test's name, also the prefix of the generated targets.
      parsers: the name of the ts_parsers (or ts_parser_test) to port from.
      grammar_name: see ts_parsers.
      port: the port's TypeScript source.
      samples: the galop-sample sentences port_test.mjs reads.
    """
    base = grammar_name.lower()
    module = port.rsplit("/", 1)[-1].rsplit(":", 1)[-1][:-len(".ts")]
    sources = [base + "_lexer.ts", base + "_parser.ts", module + ".ts"]
    native.genrule(
        name = name + "_ts",
        srcs = [":" + parsers + "_galop_ts", port],
        outs = [name + "/ts/" + f for f in sources],
        cmd = "cp $(SRCS) $(RULEDIR)/{name}/ts/".format(name = name),
    )
    modules = [name + "/galop/" + f.replace(".ts", ".js") for f in sources]
    _compile(name + "_js", [":" + name + "_ts"], modules, _GALOP_TSC)
    antlr = [parsers + "/antlr/" + grammar_name + f + ".js" for f in ["Lexer", "Parser"]]
    files = []
    for m in antlr + modules:
        files += ["--file", "/".join(m.split("/")[1:]) + "=$(rlocationpath :" + m + ")"]
    py_test(
        name = name + "_test",
        size = "small",
        srcs = ["node_run.py"],
        main = "node_run.py",
        args = ["$(rlocationpath " + _NODE + ")"] + files + _package("antlr4", "@npm_antlr4") +
               ["--file", "port_test.mjs=$(rlocationpath :port_test.mjs)", "--",
                "port_test.mjs", "dir:antlr", "dir:galop", "rloc:$(rlocationpath " + samples + ")"],
        data = [":" + m for m in antlr + modules] + [
            _NODE,
            ":port_test.mjs",
            samples,
            "@npm_antlr4//:files",
            "@npm_antlr4//:package.json",
        ],
        deps = ["@rules_python//python/runfiles"],
    )

def ts_api_test(name, parsers, grammar_name, test):
    """Compiles and runs a module that uses galop's native parser's API.

    It compiles test (a TypeScript module that imports galop's parser of
    ts_parsers(parsers)) with tsc --strict, next to galop's modules, and runs
    it with Node.js as `<name>_test`: the test fails when the module does not
    compile or throws.

    Args:
      name: the test's name, also the prefix of the generated targets.
      parsers: the name of the ts_parsers (or ts_parser_test) to use.
      grammar_name: see ts_parsers.
      test: the module's TypeScript source.
    """
    base = grammar_name.lower()
    module = test.rsplit("/", 1)[-1].rsplit(":", 1)[-1][:-len(".ts")]
    sources = [base + "_lexer.ts", base + "_parser.ts", module + ".ts"]
    native.genrule(
        name = name + "_ts",
        srcs = [":" + parsers + "_galop_ts", test],
        outs = [name + "/ts/" + f for f in sources],
        cmd = "cp $(SRCS) $(RULEDIR)/{name}/ts/".format(name = name),
    )
    modules = [name + "/galop/" + f.replace(".ts", ".js") for f in sources]
    _compile(name + "_js", [":" + name + "_ts"], modules, _GALOP_TSC)
    files = []
    for m in modules:
        files += ["--file", m.rsplit("/", 1)[-1] + "=$(rlocationpath :" + m + ")"]
    py_test(
        name = name + "_test",
        size = "small",
        srcs = ["node_run.py"],
        main = "node_run.py",
        args = ["$(rlocationpath " + _NODE + ")"] + files + ["--", module + ".js"],
        data = [":" + m for m in modules] + [_NODE],
        deps = ["@rules_python//python/runfiles"],
    )

def ts_antlr_api_test(name, parsers, grammar, grammar_name, test):
    """Compiles and runs a module that uses galop's antlr-flavor parser's API.

    It compiles test (a TypeScript module that imports the modules of
    ts_antlr_flavor(parsers)) with tsc --strict, next to them and the antlr4
    package's declarations, and runs it with Node.js as `<name>_test`: the
    test fails when the module does not compile or throws.

    Args:
      name: the test's name, also the prefix of the generated targets.
      parsers: the name of the ts_antlr_flavor (or ts_parser_test) to use.
      grammar: see ts_parsers.
      grammar_name: see ts_parsers.
      test: the module's TypeScript source.
    """
    api = _api_name(grammar)
    antlr = [grammar_name + "Lexer", grammar_name + "Parser", api + "Listener", api + "Visitor"]
    galop = [grammar_name + "GalopLexer", grammar_name + "GalopParser"]
    module = test.rsplit("/", 1)[-1].rsplit(":", 1)[-1][:-len(".ts")]
    _aflavor_compile(name + "_js", parsers, name + "/js", antlr, galop, test)
    files = []
    data = []
    for f in antlr + galop + [module]:
        label = ":" + name + "/js/" + f + ".js"
        files += ["--file", f + ".js=$(rlocationpath " + label + ")"]
        data.append(label)
    py_test(
        name = name + "_test",
        size = "small",
        srcs = ["node_run.py"],
        main = "node_run.py",
        args = ["$(rlocationpath " + _NODE + ")"] + files + _package("antlr4", "@npm_antlr4") + ["--", module + ".js"],
        data = data + [_NODE, "@npm_antlr4//:files", "@npm_antlr4//:package.json"],
        deps = ["@rules_python//python/runfiles"],
    )

def ts_script_test(name, parsers, script, args = [], srcs = [], data = [], size = "small"):
    """Runs a script over galop's native parser of ts_parsers as `<name>_test`.

    Args:
      name: the test's name.
      parsers: (ts_parsers name, grammar name) of the parser; its modules are
        in the directory galop.
      script: the script, which gets the directory and args.
      args: see node_run.py.
      srcs: the modules script imports.
      data: what args refer to.
      size: the test's size.
    """
    files, modules = _files(parsers[0], parsers[1], False)
    for f in [script] + srcs:
        files += ["--file", f + "=$(rlocationpath :" + f + ")"]
    py_test(
        name = name + "_test",
        size = size,
        srcs = ["node_run.py"],
        main = "node_run.py",
        args = ["$(rlocationpath " + _NODE + ")"] + files + ["--", script, "dir:galop"] + args,
        data = modules + [_NODE, ":" + script] + [":" + f for f in srcs] + data,
        deps = ["@rules_python//python/runfiles"],
    )

def ts_order_test(name, grammar, grammar_name, answers):
    """Checks that galop's TypeScript parsers answer alike whatever was parsed before.

    It generates the parsers of ts_parsers and ts_antlr_flavor and runs
    reuse_order_test.mjs over them as `<name>_test`.

    Args:
      name: the test's name, also the prefix of the generated targets.
      grammar: see ts_parsers.
      grammar_name: see ts_parsers.
      answers: a file of rules, inputs and ANTLR's answers.
    """
    ts_parsers(name, grammar, grammar_name)
    ts_antlr_flavor(name, grammar, grammar_name)
    native, native_data = _files(name, grammar_name, False, "n/")
    flavor, flavor_data = _antlr_flavor_files(name, grammar_name, "a/", grammar)
    py_test(
        name = name + "_test",
        size = "small",
        srcs = ["node_run.py"],
        main = "node_run.py",
        args = ["$(rlocationpath " + _NODE + ")"] + native + flavor + _package("antlr4", "@npm_antlr4") +
               ["--file", "caches.mjs=$(rlocationpath :caches.mjs)"] +
               ["--file", "reuse_order_test.mjs=$(rlocationpath :reuse_order_test.mjs)", "--",
                "reuse_order_test.mjs", "dir:n/galop", "dir:a", "rloc:$(rlocationpath " + answers + ")"],
        data = native_data + flavor_data + [
            _NODE,
            ":caches.mjs",
            ":reuse_order_test.mjs",
            answers,
            "@npm_antlr4//:files",
            "@npm_antlr4//:package.json",
        ],
        deps = ["@rules_python//python/runfiles"],
    )

def ts_code_test(name, grammar, grammar_name, start, args, programs, mutants = 3000, samples = False, decls = [], modules = {}, size = "medium", parsers = None, script = "code_test.mjs", srcs = []):
    """Checks galop's native TypeScript parser of a grammar with code against ANTLR's.

    It generates ANTLR 4.13.1's TypeScript lexer and parser and galop's
    (ts_parsers), and runs code_test.mjs over the programs and mutants of
    them with the antlr4 runtime as `<name>_test`: the code's trace, the
    contexts and the errors must be ANTLR's.

    Args:
      name: the test's name, also the prefix of the generated targets.
      grammar: the combined grammar's label.
      grammar_name: the name the grammar declares.
      start: the entry rule.
      args: the entry rule's arguments, a JSON array.
      programs: a file of programs, one a line, or with samples, a
        galop-sample file of them.
      mutants: how many mutants of the programs to parse too, or "A-B" for
        mutants A to B-1 alone (see code_test.mjs).
      samples: whether programs is a galop-sample file.
      decls: declarations of the modules the grammar's code imports (see
        ts_parsers).
      modules: those modules, compiled, as {path in node_run.py's directory:
        label}.
      size: the test's size.
      parsers: the prefix of a ts_parsers of the grammar to use, made by
        another ts_code_test, rather than making one.
      script: the test script, which gets code_test.mjs's arguments.
      srcs: the modules script imports.
    """
    if parsers == None:
        ts_parsers(name, grammar, grammar_name, decls = decls)
    files, data = _files(parsers or name, grammar_name, False)
    for f in srcs:
        files += ["--file", f + "=$(rlocationpath :" + f + ")"]
        data.append(":" + f)
    for dest, label in modules.items():
        files += ["--file", dest + "=$(rlocationpath " + label + ")"]
        data.append(label)
    py_test(
        name = name + "_test",
        size = size,
        srcs = ["node_run.py"],
        main = "node_run.py",
        args = ["$(rlocationpath " + _NODE + ")"] + files + _package("antlr4", "@npm_antlr4") +
               ["--file", script + "=$(rlocationpath :" + script + ")", "--",
                script, "dir:antlr", "dir:galop", grammar_name, grammar_name.lower(), start, "'" + args + "'",
                ("samples:" if samples else "") + "rloc:$(rlocationpath " + programs + ")", str(mutants)],
        data = data + [
            _NODE,
            ":" + script,
            programs,
            "@npm_antlr4//:files",
            "@npm_antlr4//:package.json",
        ],
        deps = ["@rules_python//python/runfiles"],
    )

def ts_lexer_test(name, grammar, grammar_name, inputs, defines = [], scripts = ["lexer_test.mjs"], antlr_flavor = True, galop_grammar = None, galop_srcs = []):
    """Checks galop's TypeScript lexers of a lexer grammar against ANTLR's.

    It generates and compiles ANTLR 4.13.1's TypeScript lexer and galop's,
    native and, with antlr_flavor, antlr flavor, and runs lexer_test.mjs over
    inputs with the antlr4 runtime as `<name>_test`.

    Args:
      name: the test's name, also the prefix of the generated targets.
      grammar: the lexer grammar's label.
      grammar_name: the name the grammar declares (`lexer grammar Modes;`).
      inputs: a file of inputs, one a line, with backslash escapes.
      defines: -D options for galop (`lexerDepth=2`).
      scripts: the test scripts, each run as a test with lexer_test.mjs's
        arguments: lexer_test.mjs as `<name>_test`, any other, such as
        actions_test.mjs, as `<name>_<script>_test` (`<name>_actions_test`).
      antlr_flavor: whether the antlr flavor's lexer is generated and
        checked too; False for a grammar it rejects (lexer code).
      galop_grammar: the grammar galop's lexers are generated from, when not
        grammar: one that must lex as grammar does.
      galop_srcs: TypeScript files galop's lexers import, compiled with them,
        such as their superclass.
    """
    galop_grammar = galop_grammar or grammar
    base = grammar_name[:-len("Lexer")] if grammar_name.endswith("Lexer") and grammar_name != "Lexer" else grammar_name
    galop_module = base.lower() + "_lexer"
    flavor_module = base + "GalopLexer"
    galop_modules = [galop_module, flavor_module] if antlr_flavor else [galop_module]
    native.genrule(
        name = name + "_antlr_ts",
        srcs = [grammar],
        outs = [name + "/antlr_ts/" + grammar_name + ".ts"],
        cmd = """
            set -e
            out=$(RULEDIR)/{name}_antlr_out
            "$(JAVA)" -jar $(location @antlr4_tool//jar) -Dlanguage=TypeScript -encoding UTF-8 -no-listener \
                -Xexact-output-dir -o "$$out" $(location {grammar})
            cp "$$out"/{module}.ts $@
            rm -rf "$$out"
        """.format(name = name, grammar = grammar, module = grammar_name),
        toolchains = ["@bazel_tools//tools/jdk:current_host_java_runtime"],
        tools = ["@antlr4_tool//jar"],
    )
    _compile(name + "_antlr_js", [":" + name + "_antlr_ts"], [name + "/antlr/" + grammar_name + ".js"], _ANTLR_TSC)
    flavor_cmd = """
            $(location //cmd/galop) -Dlanguage=TypeScript -Dflavor=antlr {defines} -Xexact-output-dir -o $(RULEDIR)/{name}/galop_ts $(location {grammar})"""
    native.genrule(
        name = name + "_galop_ts",
        srcs = ["//cmd/galop", galop_grammar],
        outs = [name + "/galop_ts/" + m + ".ts" for m in galop_modules],
        cmd = ("""
            set -e
            $(location //cmd/galop) -Dlanguage=TypeScript {defines} -Xexact-output-dir -o $(RULEDIR)/{name}/galop_ts $(location {grammar})""" +
               (flavor_cmd if antlr_flavor else "") + "\n        ").format(
            defines = " ".join(["-D" + d for d in defines]),
            name = name,
            grammar = galop_grammar,
        ),
    )

    # The sources galop's lexers import, compiled next to them.
    extra = [src.rsplit("/", 1)[-1].rsplit(":", 1)[-1][:-len(".ts")] for src in galop_srcs]
    compiled = galop_modules + extra

    # The antlr flavor's lexer imports the antlr4 package's declarations.
    native.genrule(
        name = name + "_galop_js",
        srcs = [":" + name + "_galop_ts"] + galop_srcs,
        outs = [name + "/galop/" + m + ".js" for m in compiled],
        cmd = """
            set -e
            src=$(RULEDIR)/{name}_galop_src
            rm -rf "$$src"
            {types}
            cp $(SRCS) "$$src"/
            $(execpath {node}) $(execpath {tsc}) {flags} --outDir $(RULEDIR)/{name}/galop {files}
            rm -rf "$$src"
        """.format(
            name = name,
            types = _ANTLR4_TYPES,
            node = _NODE,
            tsc = _TSC,
            flags = _GALOP_TSC,
            files = " ".join(['"$$src"/' + m + ".ts" for m in compiled]),
        ),
        tools = [_NODE, _TSC, "@npm_typescript//:files", "@npm_antlr4//:files", "@npm_antlr4//:package.json"],
    )

    modules = [":" + name + "/antlr/" + grammar_name + ".js"] + [":" + name + "/galop/" + m + ".js" for m in compiled]
    for script in scripts:
        py_test(
            name = name + ("" if script == "lexer_test.mjs" else "_" + script[:-len("_test.mjs")]) + "_test",
            size = "medium",
            srcs = ["node_run.py"],
            main = "node_run.py",
            args = ["$(rlocationpath " + _NODE + ")"] +
                   ["--file", "antlr/" + grammar_name + ".js=$(rlocationpath " + modules[0] + ")"] +
                   [arg for m in compiled for arg in ["--file", "galop/" + m + ".js=$(rlocationpath :" + name + "/galop/" + m + ".js)"]] +
                   _package("antlr4", "@npm_antlr4") +
                   ["--file", script + "=$(rlocationpath :" + script + ")", "--file", "streams.mjs=$(rlocationpath :streams.mjs)", "--",
                    script, "dir:antlr", "dir:galop", grammar_name, galop_module,
                    "rloc:$(rlocationpath " + inputs + ")"] +
                   ([flavor_module] if antlr_flavor else []),
            data = modules + [
                _NODE,
                ":" + script,
                ":streams.mjs",
                inputs,
                "@npm_antlr4//:files",
                "@npm_antlr4//:package.json",
            ],
            deps = ["@rules_python//python/runfiles"],
        )

def ts_flavor_lexer_test(name, grammar, grammar_name, script, args = [], defines = [], base = None):
    """Checks galop's antlr flavor TypeScript lexer of a lexer grammar against ANTLR's.

    It generates and compiles ANTLR 4.13.1's TypeScript lexer and galop's
    antlr flavor lexer of grammar and runs script with the antlr4 runtime as
    `<name>_test`, with the arguments <ANTLR lexer dir> <galop lexer dir>
    <ANTLR lexer module> <galop lexer module> and args.

    Args:
      name: the test's name, also the prefix of the generated targets.
      grammar: the lexer grammar's label.
      grammar_name: the name the grammar declares.
      script: the test script.
      args: more arguments for the script ("rloc:" + an rlocationpath, for
        a file).
      defines: -D options for galop (`lexerDepth=2`).
      base: a TypeScript file `<Base>.ts`, both lexers' superclass: the
        grammar is generated with `options { superClass = <Base>; }`, and
        <Base> is compiled with each lexer. ANTLR's lexer imports it as
        './<Base>', which Node.js does not resolve: the test gives it the
        extension, as galop's lexer has it.
    """
    module = base.rsplit("/", 1)[-1].rsplit(":", 1)[-1][:-len(".ts")] if base else None
    if base:
        native.genrule(
            name = name + "_grammar",
            srcs = [grammar],
            outs = [name + "/grammar/" + grammar_name + ".g4"],
            cmd = "sed 's/^lexer grammar {g};/lexer grammar {g};\\noptions {{ superClass = {m}; }}/' $< > $@".format(g = grammar_name, m = module),
        )
        grammar = ":" + name + "_grammar"
    native.genrule(
        name = name + "_antlr_ts",
        srcs = [grammar],
        outs = [name + "/antlr_ts/" + grammar_name + ".ts"],
        cmd = """
            set -e
            out=$(RULEDIR)/{name}_antlr_out
            "$(JAVA)" -jar $(location @antlr4_tool//jar) -Dlanguage=TypeScript -encoding UTF-8 -no-listener \
                -Xexact-output-dir -o "$$out" $(location {grammar})
            sed "s|from './{base}';|from './{base}.js';|" "$$out"/{g}.ts > $@
            rm -rf "$$out"
        """.format(name = name, grammar = grammar, g = grammar_name, base = module or "-"),
        toolchains = ["@bazel_tools//tools/jdk:current_host_java_runtime"],
        tools = ["@antlr4_tool//jar"],
    )
    extra = [module] if base else []

    # The lexer and its superclass, compiled from one directory.
    native.genrule(
        name = name + "_antlr_js",
        srcs = [":" + name + "_antlr_ts"] + ([base] if base else []),
        outs = [name + "/antlr/" + m + ".js" for m in [grammar_name] + extra],
        cmd = """
            set -e
            src=$(RULEDIR)/{name}_antlr_src
            rm -rf "$$src"
            mkdir -p "$$src"
            cp $(SRCS) "$$src"/
            $(execpath {node}) $(execpath {tsc}) {flags} --outDir $(RULEDIR)/{name}/antlr {files}
            rm -rf "$$src"
        """.format(
            name = name,
            node = _NODE,
            tsc = _TSC,
            flags = _ANTLR_TSC,
            files = " ".join(['"$$src"/' + m + ".ts" for m in [grammar_name] + extra]),
        ),
        tools = [_NODE, _TSC, "@npm_typescript//:files"],
    )
    base_name = grammar_name[:-len("Lexer")] if grammar_name.endswith("Lexer") and grammar_name != "Lexer" else grammar_name
    flavor = base_name + "GalopLexer"
    native.genrule(
        name = name + "_galop_ts",
        srcs = ["//cmd/galop", grammar],
        outs = [name + "/galop_ts/" + flavor + ".ts"],
        cmd = "$(location //cmd/galop) -Dlanguage=TypeScript -Dflavor=antlr {defines} -Xexact-output-dir -o $(RULEDIR)/{name}/galop_ts $(location {grammar})".format(
            defines = " ".join(["-D" + d for d in defines]),
            name = name,
            grammar = grammar,
        ),
    )

    # galop's lexer imports the antlr4 package's declarations.
    compiled = [flavor] + extra
    native.genrule(
        name = name + "_galop_js",
        srcs = [":" + name + "_galop_ts"] + ([base] if base else []),
        outs = [name + "/galop/" + m + ".js" for m in compiled],
        cmd = """
            set -e
            src=$(RULEDIR)/{name}_galop_src
            rm -rf "$$src"
            {types}
            cp $(SRCS) "$$src"/
            $(execpath {node}) $(execpath {tsc}) {flags} --outDir $(RULEDIR)/{name}/galop {files}
            rm -rf "$$src"
        """.format(
            name = name,
            types = _ANTLR4_TYPES,
            node = _NODE,
            tsc = _TSC,
            flags = _GALOP_TSC,
            files = " ".join(['"$$src"/' + m + ".ts" for m in compiled]),
        ),
        tools = [_NODE, _TSC, "@npm_typescript//:files", "@npm_antlr4//:files", "@npm_antlr4//:package.json"],
    )
    antlr_modules = [":" + name + "/antlr/" + m + ".js" for m in [grammar_name] + extra]
    galop_modules = [":" + name + "/galop/" + m + ".js" for m in compiled]
    data_files = [a[len("rloc:"):] for a in args if a.startswith("rloc:")]
    py_test(
        name = name + "_test",
        size = "medium",
        srcs = ["node_run.py"],
        main = "node_run.py",
        args = ["$(rlocationpath " + _NODE + ")"] +
               [arg for m in [grammar_name] + extra for arg in ["--file", "antlr/" + m + ".js=$(rlocationpath :" + name + "/antlr/" + m + ".js)"]] +
               [arg for m in compiled for arg in ["--file", "galop/" + m + ".js=$(rlocationpath :" + name + "/galop/" + m + ".js)"]] +
               _package("antlr4", "@npm_antlr4") +
               ["--file", script + "=$(rlocationpath :" + script + ")", "--file", "streams.mjs=$(rlocationpath :streams.mjs)", "--",
                script, "dir:antlr", "dir:galop", grammar_name, flavor] +
               ["rloc:$(rlocationpath " + a[len("rloc:"):] + ")" if a.startswith("rloc:") else a for a in args],
        data = antlr_modules + galop_modules + data_files + [
            _NODE,
            ":" + script,
            ":streams.mjs",
            "@npm_antlr4//:files",
            "@npm_antlr4//:package.json",
        ],
        deps = ["@rules_python//python/runfiles"],
    )

def ts_lexers(name, grammar, grammar_name, base, native_base):
    """Generates and compiles a lexer grammar's three TypeScript lexers, for
    a lexer workload of ts_perfgate.

    <name>/antlr/: ANTLR 4.13.1's, for the antlr4 runtime; <name>/aflavor/:
    galop's antlr flavor; <name>/galop/: galop's native flavor; each with the
    grammar's superclass, <Base>.js, beside it. The grammar names its
    superclass in its options.

    Args:
      name: the prefix of the generated targets and their directory.
      grammar: the lexer grammar's label.
      grammar_name: the name the grammar declares.
      base: `<Base>.ts`, the superclass of ANTLR's lexer and the antlr
        flavor's, which extends the runtime's Lexer.
      native_base: the native flavor's superclass, which is compiled as
        `<Base>.ts`, the module the native lexer imports.
    """
    module = base[:-len(".ts")]
    native.genrule(
        name = name + "_antlr_ts",
        srcs = [grammar],
        outs = [name + "/antlr_ts/" + grammar_name + ".ts"],
        cmd = """
            set -e
            out=$(RULEDIR)/{name}_antlr_out
            "$(JAVA)" -jar $(location @antlr4_tool//jar) -Dlanguage=TypeScript -no-listener \
                -Xexact-output-dir -o "$$out" $(location {grammar})
            sed "s|from './{base}';|from './{base}.js';|" "$$out"/{g}.ts > $@
            rm -rf "$$out"
        """.format(name = name, grammar = grammar, g = grammar_name, base = module),
        toolchains = ["@bazel_tools//tools/jdk:current_host_java_runtime"],
        tools = ["@antlr4_tool//jar"],
    )
    native.genrule(
        name = name + "_native_base",
        srcs = [native_base],
        outs = [name + "/native_base/" + base],
        cmd = "cp $< $@",
    )
    flavor = grammar_name[:-len("Lexer")] + "GalopLexer"
    native_module = grammar_name[:-len("Lexer")].lower() + "_lexer"
    for kind, lexer, flag in [("aflavor", flavor, "antlr"), ("galop", native_module, "native")]:
        native.genrule(
            name = name + "_" + kind + "_ts",
            srcs = ["//cmd/galop", grammar],
            outs = [name + "/" + kind + "_ts/" + lexer + ".ts"],
            cmd = "$(location //cmd/galop) -Dlanguage=TypeScript -Dflavor={flag} -Xexact-output-dir -o $(RULEDIR)/{name}/{kind}_ts $(location {grammar})".format(
                flag = flag,
                name = name,
                kind = kind,
                grammar = grammar,
            ),
        )

    # Each lexer and its superclass, compiled from one directory; galop's,
    # which must pass TypeScript's strict checks, with the antlr4 package's
    # declarations.
    for kind, lexer, superclass, flags, types in [
        ("antlr", grammar_name, base, _ANTLR_TSC, ""),
        ("aflavor", flavor, base, _GALOP_TSC, _ANTLR4_TYPES),
        ("galop", native_module, ":" + name + "_native_base", _GALOP_TSC, ""),
    ]:
        native.genrule(
            name = name + "_" + kind + "_js",
            srcs = [":" + name + "_" + kind + "_ts", superclass],
            outs = [name + "/" + kind + "/" + m + ".js" for m in [lexer, module]],
            cmd = """
                set -e
                src=$(RULEDIR)/{name}_{kind}_src
                rm -rf "$$src"
                mkdir -p "$$src"
                {types}
                cp $(SRCS) "$$src"/
                $(execpath {node}) $(execpath {tsc}) {flags} --outDir $(RULEDIR)/{name}/{kind} "$$src"/{lexer}.ts "$$src"/{module}.ts
                rm -rf "$$src"
            """.format(name = name, kind = kind, types = types, node = _NODE, tsc = _TSC, flags = flags, lexer = lexer, module = module),
            tools = [_NODE, _TSC, "@npm_typescript//:files", "@npm_antlr4//:files", "@npm_antlr4//:package.json"],
        )

def ts_bench(name, workloads, modules = {}):
    """`bazel run :<name>` times galop's TypeScript parsers (bench.mjs).

    Args:
      name: the binary's name.
      workloads: (label, ts_parsers name, grammar name, start rule, inputs)
        tuples; see _workloads.
      modules: modules the parsers' code imports, as {path in node_run.py's
        directory: label}.
    """
    _node_binary(name, "bench.mjs", [], [], workloads, modules)

def ts_perfgate(name, baseline, workloads, modules = {}):
    """`bazel run :<name>` is the TypeScript performance gate (perfgate.mjs).

    Args:
      name: the binary's name.
      baseline: the baseline file perfjudge judges the numbers against.
      workloads: (name, ts_parsers name, grammar name, start rule, inputs)
        tuples; see _workloads. A lexer workload's start rule is "-": its
        second element is a ts_lexers name, its grammar name the lexer
        grammar's, and it is lexed only.
      modules: see ts_bench.
    """
    _node_binary(
        name,
        "perfgate.mjs",
        [
            "--judge=rloc:$(rlocationpath //differential/cmd/perfjudge)",
            "--baseline=rloc:$(rlocationpath " + baseline + ")",
        ],
        ["//differential/cmd/perfjudge", baseline],
        workloads,
        modules,
    )

def _node_binary(name, script, script_args, script_data, workloads, modules):
    """A py_binary that runs script with node_run.py over workloads."""
    args = ["$(rlocationpath " + _NODE + ")"] + _package("antlr4", "@npm_antlr4") + _package("antlr4ng", "@npm_antlr4ng")
    data = [
        _NODE,
        ":" + script,
        ":caches.mjs",
        ":engines.mjs",
        "@npm_antlr4//:files",
        "@npm_antlr4//:package.json",
        "@npm_antlr4ng//:files",
        "@npm_antlr4ng//:package.json",
    ] + script_data
    run, more_args, more_data = _workloads(workloads)
    for dest, label in modules.items():
        more_args += ["--file", dest + "=$(rlocationpath " + label + ")"]
        more_data.append(label)
    for d in more_data:
        if d not in data:
            data.append(d)
    py_binary(
        name = name,
        srcs = ["node_run.py"],
        main = "node_run.py",
        args = args + more_args + [
            "--file",
            script + "=$(rlocationpath :" + script + ")",
            "--file",
            "caches.mjs=$(rlocationpath :caches.mjs)",
            "--file",
            "engines.mjs=$(rlocationpath :engines.mjs)",
            "--",
            script,
        ] + script_args + run,
        data = data,
        deps = ["@rules_python//python/runfiles"],
    )

def _workloads(workloads):
    """The script arguments, node_run.py arguments and data of workloads.

    Each workload is (label, ts_parsers name, grammar name, start rule,
    inputs): ts_parsers made with antlr4ng, with a ts_antlr_flavor of the
    same name; inputs being bench.mjs's inputs with a label in place of the
    file: "json:<label>", "join:<bytes>:<n>:<label>", "samples:<label>",
    "manifest:<corpus_manifest label>" (every file it lists),
    "nth:<n>:<corpus_manifest label>" (every nth) or "mutants:<n>:<inputs>"
    (n inputs with syntax errors made from those inputs; see engines.mjs);
    "sll:<inputs>" for perfgate.mjs keeps those ANTLR parses in SLL mode;
    "native:<inputs>", for a grammar whose antlr flavor is ANTLR's own parser
    (one with code in its parser rules), times no antlr flavor, and its
    ts_parsers needs no ts_antlr_flavor; "caches:<inputs>" for perfgate.mjs
    times nothing and only counts what the native parser's prediction caches
    hold, and needs a ts_parsers alone.
    """
    args = []
    data = []
    seen = {}
    run = []
    for label, parsers, grammar_name, start, inputs in workloads:
        if start == "-":
            # ts_lexers' three lexers and their superclass, whose module is
            # the name the grammar's lexers import.
            files, more = _lexer_files(parsers, grammar_name)
            args += files
            data += more
            spec, target = _inputs(inputs)
            if target not in data:
                data.append(target)
            run += ["'" + label + "'", grammar_name, "-", start, "dir:" + parsers + "/antlr", "-", "dir:" + parsers + "/galop", "dir:" + parsers + "/aflavor", spec + "$(rlocationpath " + target + ")"]
            continue
        if inputs.startswith("caches:"):
            files, more = _files(parsers, grammar_name, False, parsers + "/")
            args += files
            data += more
            spec, target = _inputs(inputs[len("caches:"):])
            if target not in data:
                data.append(target)
            run += ["'" + label + "'", grammar_name, grammar_name.lower(), start, "-", "-", "dir:" + parsers + "/galop", "-", "caches:" + spec + "$(rlocationpath " + target + ")"]
            continue
        flavor = not inputs.startswith("native:")
        if not flavor:
            inputs = inputs[len("native:"):]
        if parsers not in seen:
            seen[parsers] = True
            files, more = _files(parsers, grammar_name, True, parsers + "/")
            args += files
            data += more
            if flavor:
                files, more = _antlr_flavor_files(parsers, grammar_name, parsers + "/aflavor/")
                args += files
                data += more
        spec, target = _inputs(inputs)
        if target not in data:
            data.append(target)
        run += ["'" + label + "'", grammar_name, grammar_name.lower(), start, "dir:" + parsers + "/antlr", "dir:" + parsers + "/antlr4ng", "dir:" + parsers + "/galop", "dir:" + parsers + "/aflavor" if flavor else "-", spec + "$(rlocationpath " + target + ")"]
    return run, args, data

def _lexer_files(name, grammar_name):
    """node_run.py's --file arguments and data for ts_lexers(name)'s modules,
    which go to <name>/<kind>/ in node_run.py's directory."""
    base = grammar_name[:-len("Lexer")]
    args = []
    data = []
    for kind, lexer in [("antlr", grammar_name), ("aflavor", base + "GalopLexer"), ("galop", base.lower() + "_lexer")]:
        for m in [lexer, grammar_name + "Base"]:
            label = ":" + name + "/" + kind + "/" + m + ".js"
            args += ["--file", name + "/" + kind + "/" + m + ".js=$(rlocationpath " + label + ")"]
            data.append(label)
    return args, data

def _inputs(inputs):
    """The inputs spec for workload inputs, up to the target's path, and the target."""
    kind, rest = inputs.split(":", 1)
    prefix = ""
    if kind == "sll":
        prefix = "sll:"
        kind, rest = rest.split(":", 1)
    if kind == "mutants":
        count, inner = rest.split(":", 1)
        prefix += "mutants:" + count + ":"
        kind, rest = inner.split(":", 1)
    if kind == "join":
        size, count, target = rest.split(":", 2)
        return prefix + "join:" + size + ":" + count + ":rloc:", target
    if kind == "nth":
        every, target = rest.split(":", 1)
        return prefix + "nth:" + every + ":manifest:", target
    if kind == "manifest":
        return prefix + "files:manifest:", rest
    return prefix + kind + ":rloc:", rest
