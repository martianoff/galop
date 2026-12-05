"""Times galop's Python lexers and parsers against ANTLR's Python runtime.

Usage: bench.py <workload>... where each workload is six arguments:
<label> <grammar name> <native base> <start rule> <samples> <corpus manifest
or ->. The inputs are the corpus files when a manifest is given, else the
galop-sample sentences, keeping those ANTLR parses without a syntax error.

Each engine lexes and parses every input: ANTLR's generated lexer and parser
as they run by default (LL prediction) and in SLL mode, its fastest (which can
build a different tree or report an error where LL does not), galop's antlr
flavor (<grammar>GalopLexer and <grammar>GalopParser in their place) and
galop's native flavor (lex and parse_<start rule>). Speed-ups are against
ANTLR in SLL mode. After one pass to warm up, the best of three passes is
reported, as a Markdown table.
"""

import importlib
import sys
import time

from antlr4 import CommonTokenStream, InputStream
from antlr4.atn.PredictionMode import PredictionMode
from python.runfiles import runfiles

from differential.python.parser_test import samples

PASSES = 3


def inputs_of(r, sample_path, corpus):
    if corpus == "-":
        return samples(r.Rlocation(sample_path))
    texts = []
    with open(r.Rlocation(corpus), encoding="utf-8") as f:
        for line in f:
            with open(r.Rlocation(line.rstrip("\n").split("\t")[-1]), encoding="utf-8") as src:
                texts.append(src.read())
    return texts


def best(run, texts):
    """The fastest of PASSES timed passes of run over texts, after one more."""
    for t in texts:
        run(t)
    times = []
    for _ in range(PASSES):
        t0 = time.perf_counter()
        for t in texts:
            run(t)
        times.append(time.perf_counter() - t0)
    return min(times)


def workload(r, label, grammar, base, start, sample_path, corpus):
    mod = lambda name: importlib.import_module(name)
    lexer_cls = getattr(mod(grammar + "Lexer"), grammar + "Lexer")
    parser_cls = getattr(mod(grammar + "Parser"), grammar + "Parser")
    galop_lexer_cls = getattr(mod(grammar + "GalopLexer"), grammar + "GalopLexer")
    galop_parser_cls = getattr(mod(grammar + "GalopParser"), grammar + "GalopParser")
    native_lexer = mod(base + "_lexer")
    native_parse = getattr(mod(base + "_parser"), "parse_" + start)
    method = start + "_" if hasattr(parser_cls, start + "_") else start

    def antlr(lexer, parser, sll=False):
        def run(text):
            lx = lexer(InputStream(text))
            lx.removeErrorListeners()
            p = parser(CommonTokenStream(lx))
            p.removeErrorListeners()
            if sll:
                p._interp.predictionMode = PredictionMode.SLL
            getattr(p, method)()
            return p.getNumberOfSyntaxErrors()
        return run

    def native(text):
        native_parse(native_lexer.lex(text))

    texts = inputs_of(r, sample_path, corpus)
    reference = antlr(lexer_cls, parser_cls)
    texts = [t for t in texts if reference(t) == 0]
    size = sum(len(t.encode("utf-8")) for t in texts)
    ll = best(reference, texts)
    a = best(antlr(lexer_cls, parser_cls, sll=True), texts)
    g = best(antlr(galop_lexer_cls, galop_parser_cls), texts)
    n = best(native, texts)
    return "| %s (%d inputs, %s) | %s | %s | %s (%.1f×) | %s (%.1f×) |" % (
        label, len(texts), kb(size), ms(ll), ms(a), ms(g), a / g, ms(n), a / n)


def kb(n):
    return "%.0f KB" % (n / 1024) if n < 1 << 20 else "%.1f MB" % (n / (1 << 20))


def ms(s):
    if s >= 1:
        return "%.1f s" % s
    return "%.0f ms" % (s * 1000) if s >= 0.1 else "%.1f ms" % (s * 1000)


def main(argv):
    r = runfiles.Create()
    print("| Lex and parse, warm | ANTLR 4.13.1, LL (default) | ANTLR, SLL | galop, `antlr` flavor | galop, `native` |")
    print("|---|---:|---:|---:|---:|")
    for i in range(0, len(argv), 6):
        print(workload(r, *argv[i : i + 6]), flush=True)


if __name__ == "__main__":
    main(sys.argv[1:])
