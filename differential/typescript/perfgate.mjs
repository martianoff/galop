// The TypeScript performance gate: measures galop's TypeScript parsers, native
// and antlr flavor, against ANTLR's at their fastest and has perfjudge judge
// the numbers against
// differential/perf/typescript_baseline.json, with the rules of the Go and
// Python gates (see docs/FUZZ_AND_PERF.md).
//
// Usage: node perfgate.mjs --judge=<perfjudge> --baseline=<file> [--json=<file>]
// [--update=<path>] [--enforce=true] [--passes=N] <workload>..., each workload
// nine arguments, as bench.mjs takes them: <name> <grammar name> <native base>
// <start rule> <ANTLR dir> <antlr4ng dir> <galop dir> <antlr flavor dir>
// <inputs>, the antlr flavor dir "-" where the antlr flavor is ANTLR's own
// parser (a grammar with code in its parser rules), which is not timed. The
// inputs are
// those every timed engine parses without a syntax error, or, for inputs
// "mutants:..." (see engines.mjs), those every engine finds an error in; for
// inputs "sll:...", only those ANTLR's parsers also parse in SLL mode without
// an error, so that ANTLR's time is its SLL parse's alone. A lexer workload,
// whose start rule is "-", is lexed only, every input, by ANTLR's lexer on
// the antlr4 runtime and galop's two (lexerEngines); before it is timed,
// galop's lexers must give ANTLR's tokens on every input. Its native base
// and antlr4ng directory are "-".
//
// Engines: ANTLR's TypeScript parsers on the antlr4 and antlr4ng runtimes, each
// in two stages (SLL with BailErrorStrategy, then LL where that fails), its
// fastest; galop's native parser; and galop's antlr flavor, its lexer and
// parser classes called as ANTLR's are. For inputs with errors, ANTLR's
// parsers in SLL mode with its default error strategy, which recovers and
// reports every error, galop's parse<Start>WithRecovery, and the antlr
// flavor with ANTLR's default error strategy (recoveringEngines).
//
// - Ratio, "<name>/w1/warm/native-vs-fastest": galop's warm time over the
//   faster of the two ANTLR runtimes' in the same round, the median over
//   rounds; a sample lasts at least 50 ms. A workload whose ratio is worse
//   than the baseline is timed again, and judged on the better of the two.
// - Ratio, "<name>/w1/warm/antlrflavor-vs-antlr4": the same for the antlr
//   flavor, over ANTLR's on the antlr4 runtime the flavor runs on.
// - Ratio, "<name>/w1/warm/native-vs-antlr4", for a lexer workload: galop's
//   native lexer over ANTLR's on the antlr4 runtime, as above.
// - Counter, "<flavor>/<name>/bytes-per-pass": the bytes galop's native
//   parser (native) or antlr flavor (antlrflavor) allocates on the JavaScript
//   heap in one warm pass, the median of seven (V8's heap statistics around
//   each garbage collection, from v8.GCProfiler). It does not depend on the
//   machine's speed or load.
// - Counters, for inputs "caches:...", "native/<name>/sll-states",
//   "sll-contexts", "full-context-states" and "full-context-contexts": what the
//   native parser's prediction caches hold after one pass over the inputs (see
//   caches.mjs). Such a workload is not timed, and has no ANTLR parsers ("-").

import { spawnSync } from "node:child_process";
import { readFileSync, writeFileSync, mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import v8 from "node:v8";
import { count, open } from "./caches.mjs";
import { engines, inputsOf, lexerEngines, recoveringEngines } from "./engines.mjs";

const SAMPLE_MS = 50;
const ALLOC_SAMPLES = 7;

const median = (xs) => {
  const s = [...xs].sort((a, b) => a - b);
  const m = s.length >> 1;
  return s.length % 2 ? s[m] : (s[m - 1] + s[m]) / 2;
};

const pass = (run, texts) => {
  for (const t of texts) {
    run(t);
  }
};

// warm times one pass of each of runs (an object of engines), one sample per
// round, after two passes to warm up.
function warm(runs, texts, rounds) {
  const names = Object.keys(runs);
  for (const n of names) {
    pass(runs[n], texts);
    pass(runs[n], texts);
  }
  const reps = {};
  for (const n of names) {
    const t0 = performance.now();
    pass(runs[n], texts);
    reps[n] = Math.max(1, Math.ceil(SAMPLE_MS / Math.max(performance.now() - t0, 1e-6)));
  }
  const out = Object.fromEntries(names.map((n) => [n, []]));
  for (let r = 0; r < rounds; r++) {
    for (const n of names) {
      const t0 = performance.now();
      for (let k = 0; k < reps[n]; k++) {
        pass(runs[n], texts);
      }
      out[n].push((performance.now() - t0) / reps[n]);
    }
  }
  return out;
}

// measureTimes adds workload name's ratios and times to report r.
function measureTimes(name, runs, texts, rounds, r) {
  const t = warm(runs, texts, rounds);
  if (t.antlr4ng) {
    r.ratios[name + "/w1/warm/native-vs-fastest"] = median(t.native.map((g, k) => g / Math.min(t.antlr4[k], t.antlr4ng[k])));
  } else {
    r.ratios[name + "/w1/warm/native-vs-antlr4"] = median(t.native.map((g, k) => g / t.antlr4[k]));
  }
  if (t.antlrflavor) {
    r.ratios[name + "/w1/warm/antlrflavor-vs-antlr4"] = median(t.antlrflavor.map((g, k) => g / t.antlr4[k]));
  }
  for (const [n, ts] of Object.entries(t)) {
    r.info[name + "/w1/warm/" + n + "-ms"] = median(ts);
  }
}

// allocated is the bytes f allocates on the JavaScript heap: what the heap
// grew by between garbage collections, and after the last.
function allocated(f) {
  const profiler = new v8.GCProfiler();
  const before = v8.getHeapStatistics().used_heap_size;
  profiler.start();
  f();
  const after = v8.getHeapStatistics().used_heap_size;
  const { statistics } = profiler.stop();
  let total = 0;
  let last = before;
  for (const s of statistics) {
    total += s.beforeGC.heapStatistics.usedHeapSize - last;
    last = s.afterGC.heapStatistics.usedHeapSize;
  }
  return total + after - last;
}

const flags = {};
const workloads = [];
for (const a of process.argv.slice(2)) {
  const m = /^--(\w+)=(.*)$/.exec(a);
  if (m) {
    flags[m[1]] = m[2];
  } else {
    workloads.push(a);
  }
}
const rounds = Number(flags.passes || 5);
const baseline = JSON.parse(readFileSync(flags.baseline, "utf8"));
const r = { counters: {}, ratios: {}, info: {} };

for (let i = 0; i + 9 <= workloads.length; i += 9) {
  const [name, grammar, base, start, antlrDir, ngDir, galopDir, flavorDir, given] = workloads.slice(i, i + 9);
  if (given.startsWith("caches:")) {
    const m = await open(galopDir, base + "_parser");
    const parse = m["parse" + start[0].toUpperCase() + start.slice(1)];
    const texts = inputsOf(given.slice("caches:".length));
    texts.forEach((t) => parse(t));
    const c = count(m);
    r.counters["native/" + name + "/files"] = texts.length;
    r.counters["native/" + name + "/sll-states"] = c.sllStates;
    r.counters["native/" + name + "/sll-contexts"] = c.sllContexts;
    r.counters["native/" + name + "/full-context-states"] = c.fullStates;
    r.counters["native/" + name + "/full-context-contexts"] = c.fullContexts;
    continue;
  }
  // "sll:<inputs>" keeps the inputs both ANTLR runtimes parse in SLL mode
  // without an error, where their two stages are their SLL parse alone.
  const sllOnly = given.startsWith("sll:");
  const spec = sllOnly ? given.slice("sll:".length) : given;
  const withErrors = spec.startsWith("mutants:");
  let runs;
  let texts;
  if (start === "-") {
    runs = await lexerEngines(grammar, antlrDir, galopDir, flavorDir);
    texts = inputsOf(spec);
    for (const t of texts) {
      const want = runs.antlr4(t).join(" ");
      for (const flavor of ["native", "antlrflavor"]) {
        if (runs[flavor](t).join(" ") !== want) {
          throw new Error("galop's " + flavor + " lexer differs from ANTLR's on " + JSON.stringify(t));
        }
      }
    }
  } else if (withErrors) {
    const all = await recoveringEngines(grammar, base, start, antlrDir, ngDir, galopDir, flavorDir);
    runs = { antlr4: all[0][1], antlr4ng: all[1][1], native: all[2][1], antlrflavor: all[3][1] };
  } else {
    const all = await engines(grammar, base, start, antlrDir, ngDir, galopDir, flavorDir);
    runs = { antlr4: all[1][1], antlr4ng: all[3][1], native: all[4][1], antlrflavor: all[5][1] };
  }
  if (runs.antlrflavor === null) {
    delete runs.antlrflavor;
  }
  texts ??= inputsOf(spec).filter((t) => Object.values(runs).every((run) => (run(t) > 0) === withErrors));
  if (sllOnly) {
    const sll = await recoveringEngines(grammar, base, start, antlrDir, ngDir, galopDir, flavorDir);
    texts = texts.filter((t) => sll[0][1](t) === 0 && sll[1][1](t) === 0);
  }
  r.counters["native/" + name + "/files"] = texts.length;

  measureTimes(name, runs, texts, rounds, r);
  const keys = Object.keys(r.ratios).filter((key) => key.startsWith(name + "/w1/"));
  if (keys.some((key) => r.ratios[key] > (baseline.ratios?.[key] ?? Infinity))) {
    const again = { ratios: {}, info: {} };
    measureTimes(name, runs, texts, rounds, again);
    for (const key of keys) {
      r.ratios[key] = Math.min(r.ratios[key], again.ratios[key]);
    }
    r.info[name + "/timed-again"] = 1;
  }

  for (const flavor of ["native", "antlrflavor"].filter((f) => f in runs)) {
    const bytes = [];
    for (let k = 0; k < ALLOC_SAMPLES; k++) {
      bytes.push(allocated(() => pass(runs[flavor], texts)));
    }
    r.counters[flavor + "/" + name + "/bytes-per-pass"] = Math.round(median(bytes));
  }
}

const out = flags.json || join(mkdtempSync(join(tmpdir(), "perfgate-ts-")), "report.json");
writeFileSync(out, JSON.stringify(r, null, 2) + "\n");
const note = "measured by the TypeScript perfgate on " + process.platform + ", Node " + process.version;
const cmd = ["-report=" + out, "-baseline=" + flags.baseline, "-title=galop TypeScript performance gate",
  "-note=" + note, "-enforce=" + (flags.enforce || "false")];
if (flags.update) {
  cmd.push("-update=" + flags.update);
}
const res = spawnSync(flags.judge, cmd, { stdio: "inherit" });
process.exit(res.status ?? 1);
