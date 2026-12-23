"""The Python performance gate: measures galop's Python parsers and has
perfjudge judge the numbers against differential/perf/python_baseline.json, with
the rules of the Go gate (see docs/FUZZ_AND_PERF.md).

Usage: perfgate.py [flags] <workload>..., each workload five arguments: <name>
<grammar name> <native base> <start rule> <inputs>, where inputs is
"samples:<galop-sample file>", "corpus:<manifest>:<every>" (every Nth file of
a corpus manifest), "large:<manifest>:<every>" or "json:<file>" (a JSON
array of strings). The inputs are those ANTLR's parser in SLL mode reads
without a syntax error. A lexer workload, whose start rule is "-", only lexes,
every input: its grammar name is the package of its ANTLR and antlr flavor
lexers and the grammar's name (differential.python.plsql.PlSql), its native
base the native lexer's module without "_lexer", and its ratios are galop's
lexers' time over ANTLR's lexer's ("<flavor>-vs-antlr"). Before it is timed,
both of galop's lexers must give ANTLR's tokens on every input. A large workload is one file:
a package clause, then the top-level declarations of every Nth corpus file, in
order (about 400 KB of GALA). Its first pass fails in some of them, as they do
in their own files, and the native parser retries those items on their own
(see galop's docs/DESIGN.md, "Why a retry of one item is exact"); it gets only
the native flavor's counters: timing it against ANTLR, or counting the antlr
flavor's calls, would take minutes, its LL pass over the whole file.

Engines: ANTLR's generated lexer and parser in SLL mode (the reference: ANTLR at
its fastest), galop's antlr flavor (<grammar>GalopLexer and <grammar>GalopParser)
and galop's native flavor (lex and parse_<start rule>).

- Counters, exact: the Python function calls (profiler "call" and "c_call"
  events) of each galop flavor's first pass in a fresh process, which fills its
  caches, and of a warm pass after it. With the interpreter, the ANTLR runtime
  and the hash seed fixed, they do not depend on the machine or its load.
- Ratios: galop's time over ANTLR's, warm (the median over rounds of each
  round's ratio, a sample lasting at least 50 ms) and first (importing the
  generated modules and parsing every input once, in a fresh process, the
  median over runs). A workload with a ratio worse than the baseline is timed
  again, and each ratio is judged on the better of the two.
"""

import argparse
import concurrent.futures
import importlib
import json
import math
import os
import shutil
import statistics
import subprocess
import sys
import tempfile
import time

from antlr4 import CommonTokenStream, InputStream, Token
from antlr4.atn.PredictionMode import PredictionMode
from python.runfiles import runfiles

from differential.python.parser_test import samples

FLAVORS = ("antlrflavor", "native")
SAMPLE_SECONDS = 0.05


def generated(grammar, suffix, kind):
    """ANTLR's or galop's (suffix "Galop") generated class of kind (Lexer or
    Parser) for grammar, a name with its package, if any, before it."""
    package, _, name = grammar.rpartition(".")
    module = importlib.import_module((package + "." if package else "") + name + suffix + kind)
    return getattr(module, name + suffix + kind)


def engine(name, grammar, base, start):
    """A function that lexes and parses one input with engine name; for a
    lexer workload (start "-"), that lexes it and returns its tokens' types."""
    mod = importlib.import_module
    suffix = "Galop" if name == "antlrflavor" else ""
    if start == "-":
        if name == "native":
            lex = mod(base + "_lexer").lex
            return lambda text: lex(text).types
        lexer = generated(grammar, suffix, "Lexer")

        def run_lexer(text):
            lx = lexer(InputStream(text))
            lx.removeErrorListeners()
            types = []
            while True:
                t = lx.nextToken()
                if t.channel == 0:
                    types.append(t.type)
                if t.type == Token.EOF:
                    return types

        return run_lexer
    if name == "native":
        lex = mod(base + "_lexer").lex
        parse = getattr(mod(base + "_parser"), "parse_" + start)
        return lambda text: parse(lex(text))
    lexer = generated(grammar, suffix, "Lexer")
    parser = generated(grammar, suffix, "Parser")
    method = start + "_" if hasattr(parser, start + "_") else start

    def run(text):
        lx = lexer(InputStream(text))
        lx.removeErrorListeners()
        p = parser(CommonTokenStream(lx))
        p.removeErrorListeners()
        if name == "sll":
            p._interp.predictionMode = PredictionMode.SLL
        getattr(p, method)()
        return p.getNumberOfSyntaxErrors()

    return run


def calls(run, texts):
    """The Python function calls one pass of run over texts makes."""
    n = 0

    def count(frame, event, arg):
        nonlocal n
        if event == "call" or event == "c_call":
            n += 1

    sys.setprofile(count)
    try:
        for t in texts:
            run(t)
    finally:
        sys.setprofile(None)
    return n


def child(mode, flavor, grammar, base, start, inputs):
    """Runs one measurement in this fresh process and prints its result."""
    with open(inputs, encoding="utf-8") as f:
        texts = json.load(f)
    if mode == "counters":
        run = engine(flavor, grammar, base, start)
        first = calls(run, texts)
        print(json.dumps({"calls-first-pass": first, "calls-per-pass": calls(run, texts)}))
    else:
        t0 = time.perf_counter()
        run = engine(flavor, grammar, base, start)
        for t in texts:
            run(t)
        print(time.perf_counter() - t0)


def spawn(args):
    """Runs this script as a child in a fresh process and returns its output.
    The child gets this process's import path and a fixed hash seed."""
    env = dict(os.environ, PYTHONPATH=os.pathsep.join(sys.path), PYTHONHASHSEED="0")
    out = subprocess.run([sys.executable, os.path.abspath(__file__), "--child"] + args,
                         env=env, check=True, capture_output=True, text=True)
    return out.stdout.strip()


def warm(runs, texts, rounds):
    """The warm time of one pass of each of runs (a dict), as a list per
    engine with one sample per round."""
    for run in runs.values():
        for _ in range(2):
            for t in texts:
                run(t)
    reps = {}
    for name, run in runs.items():
        t0 = time.perf_counter()
        for t in texts:
            run(t)
        reps[name] = max(1, math.ceil(SAMPLE_SECONDS / max(time.perf_counter() - t0, 1e-9)))
    out = {name: [] for name in runs}
    for _ in range(rounds):
        for name, run in runs.items():
            t0 = time.perf_counter()
            for _ in range(reps[name]):
                for t in texts:
                    run(t)
            out[name].append((time.perf_counter() - t0) / reps[name])
    return out


def ratios(times, prefix, r, ref="sll"):
    """Adds galop's ratios over ANTLR's from per-round times to report r,
    named for ANTLR's side, ref ("antlr" for a lexer workload)."""
    for flavor in FLAVORS:
        r["ratios"][prefix + "/" + flavor + "-vs-" + ref] = statistics.median(
            g / a for g, a in zip(times[flavor], times["sll"]))
    for name, ts in times.items():
        r["info"][prefix + "/" + name + "-ms"] = statistics.median(ts) * 1000


def measure_times(w, texts, path, args, r):
    """Times workload w's warm and first passes into report r."""
    name, grammar, base, start = w
    ref = "antlr" if start == "-" else "sll"
    runs = {e: engine(e, grammar, base, start) for e in ("sll",) + FLAVORS}
    ratios(warm(runs, texts, args.passes), name + "/w1/warm", r, ref)
    first = {e: [] for e in runs}
    for _ in range(args.runs):
        for e in runs:
            first[e].append(float(spawn(["time", e, grammar, base, start, path])))
    ratios(first, name + "/w1/first", r, ref)


def large(base, start, texts):
    """One file of a package clause, then the top-level declarations of the
    texts the native parser accepts, in order."""
    lexer = importlib.import_module(base + "_lexer")
    parser = importlib.import_module(base + "_parser")
    out = ["package large\n\n"]
    for text in texts:
        ts = lexer.lex(text)
        try:
            root = getattr(parser, "parse_" + start)(ts)
        except parser.ParseError:
            continue
        for c in root.children:
            if isinstance(c, parser.Node) and c.rule_name == "topLevelDeclaration":
                out.append(text[ts.starts[c.start]:ts.ends[c.stop]] + "\n\n")
    return ["".join(out)]


def load_inputs(rf, spec, grammar, base, start):
    kind, _, rest = spec.partition(":")
    if kind == "json":
        with open(rf.Rlocation(rest), encoding="utf-8") as f:
            texts = json.load(f)
        if start == "-":
            check_lexers(grammar, base, texts)
            return texts
    elif kind == "samples":
        texts = samples(rf.Rlocation(rest))
    else:
        manifest, every = rest.rsplit(":", 1)
        texts = []
        with open(rf.Rlocation(manifest), encoding="utf-8") as f:
            lines = f.read().splitlines()
        for line in lines[::int(every)]:
            with open(rf.Rlocation(line.split("\t")[-1]), encoding="utf-8") as src:
                texts.append(src.read())
        if kind == "large":
            return large(base, start, texts)
    sll = engine("sll", grammar, base, start)
    return [t for t in texts if sll(t) == 0]


def check_lexers(grammar, base, texts):
    """Fails unless both of galop's lexers give ANTLR's lexer's token types
    on every one of texts."""
    want = engine("sll", grammar, base, "-")
    for flavor in FLAVORS:
        got = engine(flavor, grammar, base, "-")
        for t in texts:
            if list(got(t)) != want(t):
                raise SystemExit("perfgate: galop's %s lexer differs from ANTLR's on %r" % (flavor, t))


def main(argv):
    if argv and argv[0] == "--child":
        child(*argv[1:])
        return 0
    ap = argparse.ArgumentParser()
    ap.add_argument("--judge", required=True, help="perfjudge, by runfiles location")
    ap.add_argument("--baseline", required=True, help="baseline file, by runfiles location")
    ap.add_argument("--json", default="", help="also write the numbers to this file")
    ap.add_argument("--update", default="", help="write the numbers as the baseline to this path (relative to the workspace)")
    ap.add_argument("--enforce", default="false", help="true: exit 1 when a number regresses")
    ap.add_argument("--times", default="true", help="false: counters only, ratios kept from the baseline")
    ap.add_argument("--passes", type=int, default=5, help="warm samples per time, one per round (the median is kept)")
    ap.add_argument("--runs", type=int, default=3, help="fresh processes per first-pass time, one per round")
    ap.add_argument("workloads", nargs="+")
    args = ap.parse_args(argv)
    tmp = tempfile.mkdtemp(prefix="perfgate-py-")
    try:
        return gate(args, tmp)
    finally:
        shutil.rmtree(tmp, ignore_errors=True)


def gate(args, tmp):
    """Measures the workloads with the inputs written to tmp, has perfjudge
    judge the numbers, and returns its exit code."""
    rf = runfiles.Create()
    baseline_path = rf.Rlocation(args.baseline)
    with open(baseline_path, encoding="utf-8") as f:
        baseline = json.load(f)

    r = {"counters": {}, "ratios": {}, "info": {}}
    work = []
    for i in range(0, len(args.workloads), 5):
        name, grammar, base, start, spec = args.workloads[i:i + 5]
        texts = load_inputs(rf, spec, grammar, base, start)
        path = os.path.join(tmp, name + ".json")
        with open(path, "w", encoding="utf-8") as f:
            json.dump(texts, f)
        flavors = ("native",) if spec.startswith("large:") else FLAVORS
        work.append(((name, grammar, base, start), texts, path, flavors))
        for flavor in flavors:
            r["counters"][flavor + "/" + name + "/files"] = len(texts)

    # Counters do not depend on timing: their children run all at once.
    with concurrent.futures.ThreadPoolExecutor(max_workers=os.cpu_count()) as pool:
        jobs = {(flavor, w[0]): pool.submit(spawn, ["counters", flavor, w[1], w[2], w[3], path])
                for w, _, path, flavors in work for flavor in flavors}
        for (flavor, name), job in jobs.items():
            for counter, n in json.loads(job.result()).items():
                r["counters"][flavor + "/" + name + "/" + counter] = n

    if args.times == "true":
        timed = [(w, texts, path) for w, texts, path, flavors in work if flavors == FLAVORS]
        for w, texts, path in timed:
            measure_times(w, texts, path, args, r)
        for w, texts, path in timed:
            prefix = w[0] + "/"
            if any(v > baseline["ratios"].get(k, math.inf) for k, v in r["ratios"].items() if k.startswith(prefix)):
                again = {"ratios": {}, "info": {}}
                measure_times(w, texts, path, args, again)
                for k, v in again["ratios"].items():
                    r["ratios"][k] = min(r["ratios"][k], v)
                r["info"][prefix + "timed-again"] = 1
    else:
        r["ratios"] = baseline.get("ratios", {})

    out = args.json or os.path.join(tmp, "report.json")
    with open(out, "w", encoding="utf-8") as f:
        json.dump(r, f, indent=2, sort_keys=True)
    note = "measured by the Python perfgate on %s, Python %s" % (sys.platform, sys.version.split()[0])
    cmd = [rf.Rlocation(args.judge), "-report=" + out, "-baseline=" + baseline_path,
           "-title=galop Python performance gate", "-note=" + note, "-enforce=" + args.enforce]
    if args.update:
        cmd.append("-update=" + args.update)
    return subprocess.run(cmd).returncode


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
