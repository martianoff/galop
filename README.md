# galop

**galop** is a parser generator for ANTLR-style `.g4` grammars, written in
[GALA](https://github.com/martianoff/gala).

It reads the grammar you already have and works out parsing decisions when it
generates the parser, not while the parser runs. The output is plain
recursive-descent code with a `switch` on the next tokens wherever a few tokens of
lookahead decide. Decisions that need unbounded lookahead are settled ahead of
time too: the parser guesses from small automata computed at generation time,
and finishing the parse proves the guess, so it picks exactly what ANTLR would
pick while its first pass predicts nothing at runtime. ANTLR's prediction
algorithm, compiled into the generated file, runs only to recover from a guess
that replaying cannot settle and to report a syntax error; grammars with
embedded actions do not guess and predict as before, and so does the `antlr`
flavor wherever more than one alternative is left, since a replay there would
build ANTLR's tree objects again. It
needs no grammar file at runtime and no deserialization, and galop itself is a
single native binary: generating a parser needs no Java.

**Every decision of the native flavor's first pass is made at generation time: no warm-up.
ANTLR's prediction runs only when replaying cannot settle a wrong guess, and to
report a syntax error.**

> **Status: 1.0.** The generated API, the command line and the Bazel rule follow the
> [stability policy](docs/STABILITY.md): from 1.0.0 they change incompatibly only in a
> major release. galop generates lexers and parsers for Go, Python, TypeScript and Java
> in both flavors, and for Rust in the native flavor. They produce exactly ANTLR's
> tokens and trees, checked against ANTLR's Go, Python, JavaScript and Java runtimes on
> the whole GALA source corpus (722 of 722 files ANTLR accepts), on code galop was not
> tuned on, and on the test grammars. The two flavors are galop's own compact tree (the
> default; 11× to 290× faster than ANTLR in Go) and ANTLR's tree types (3× to 54× in Go).
> Other grammars work as far as their features are supported (see below); C++ and C#
> come after 1.0 (see the [roadmap](docs/ROADMAP.md)).

**Independent benchmark.** [antlr/grammars-v4](https://github.com/antlr/grammars-v4)
runs galop in its performance tests
([#5289](https://github.com/antlr/grammars-v4/pull/5289), by
[@kaby76](https://github.com/kaby76)). In its first run over the repository's
grammars, galop's Go parser was never slower than ANTLR's Go target on the 327
grammars galop could run, and a median 9.8× faster where both times were above the
timer's 1 ms resolution. Grammars that need target-language actions or a custom
superclass were not part of that run.

In Go, the time to lex and parse a whole corpus, against ANTLR driven the way the GALA
compiler drives it (SLL, with an LL retry on a syntax error). "Warm" is a repeat
pass in a long-running process; "fresh process" is the first pass after start-up,
which is what a compiler run pays. From `bazel run -c opt //differential/cmd/bench`,
Go 1.25 on Windows, one machine with 32 hardware threads:

| | ANTLR 4.13.1 | galop, `native` (default) | galop, `antlr` flavor |
|---|---:|---:|---:|
| **GALA compiler** (723 files, 1.8 MB) | | | |
| Warm, one goroutine | 466 ms | 44 ms (11×) | 163 ms (2.9×) |
| Warm, 32 goroutines | 325 ms | 7.7 ms (42×) | 45 ms (7.2×) |
| Fresh process, one goroutine | 1.48 s | 49 ms (30×) | 174 ms (8.5×) |
| Fresh process, 32 goroutines | 773 ms | 12 ms (66×) | 67 ms (12×) |
| Allocations per warm pass | 6.8 M, 526 MB | 23 k, 75 MB | 4.1 M, 325 MB |
| **Code galop was not tuned on** (gala_team, gala_tui, gala-server: 247 files, 3.5 MB) | | | |
| Warm, one goroutine | 5.76 s | 59 ms (97×) | 227 ms (25×) |
| Warm, 32 goroutines | 3.26 s | 11 ms (286×) | 61 ms (54×) |
| Fresh process, one goroutine | 6.79 s | 59 ms (114×) | 239 ms (28×) |
| Fresh process, 32 goroutines | 2.89 s | 15 ms (187×) | 72 ms (40×) |

The `native` flavor is the default; the `antlr` flavor is for programs already
written against ANTLR's trees, and spends most of its time building ANTLR's
token and tree objects. Most of ANTLR's time on the second corpus goes to two
large files where its fast pass fails and it parses the whole file again in its
slow mode. The native flavor's first pass predicts nothing at runtime and
settles a wrong guess by replaying, so a fresh process costs about what a warm
pass does (see [design](docs/DESIGN.md#guessing-first-pass-and-search)). The
`antlr` flavor's predicts where more than one alternative is left, as ANTLR's
does, so its fresh process pays for building the prediction's caches. The table's
`antlr` column predates that: side by side on one machine, it made the
flavor's warm pass on the GALA corpus 17% faster and its fresh process 8%
slower (35% on 32 goroutines), still about a seventh of ANTLR's fresh-process
time.

**Large files.** galop's native parsers are fastest where a file is large. A
first pass that fails is settled one top-level declaration at a time, not by
parsing the whole file again (see
[design](docs/DESIGN.md#why-a-retry-of-one-item-is-exact)). These are single GALA
files made of the corpus's top-level declarations, in order, repeated up to the
size; some of those declarations fail the first pass, as they do in their own
files. One goroutine, same machine, with a harness over the same parsers:

| Lex and parse, one file | ANTLR 4.13.1 | galop 0.11.0, `native` | galop, `native` | galop, `antlr` flavor |
|---|---:|---:|---:|---:|
| 400 KB, warm | 4.73 s | 66 ms | 16 ms (300×) | 329 ms (14×) |
| 400 KB, fresh process | 5.80 s | 279 ms | 20 ms (290×) | 619 ms (9.4×) |
| 1 MB, warm | 12.4 s | 165 ms | 44 ms (280×) | 987 ms (13×) |
| 1 MB, fresh process | 15.2 s | 600 ms | 53 ms (290×) | 1.51 s (10×) |
| 10 MB, warm | | 1.35 s | 406 ms | |
| 10 MB, fresh process | | 2.14 s | 454 ms | |

ANTLR's SLL pass fails on these files, and it parses each again in LL mode. The
Python native parser retries a failed declaration on its own in LL mode: the
400 KB file takes 0.25 s instead of 0.61 s, and a 1.2 MB one 1.15 s instead of
1.50 s.

In Python, against ANTLR's Python runtime (4.13.1) on the same kind of input:
the GALA corpus and generated sentences of three test grammars (Milvus's filter
expressions, Grule's rules, CEL), keeping those ANTLR parses without an error.
ANTLR runs as it does by default (LL prediction) and in SLL mode, its fastest;
speed-ups are against SLL. From `bazel run -c opt //differential/python:bench`,
Python 3.12, same machine, best of three warm passes:

| Lex and parse, warm | ANTLR 4.13.1, LL (default) | ANTLR, SLL | galop, `antlr` flavor | galop, `native` |
|---|---:|---:|---:|---:|
| GALA compiler corpus (722 inputs, 1.7 MB) | 181.1 s | 11.0 s | 6.8 s (1.6×) | 1.1 s (9.7×) |
| Milvus filter expressions (300 inputs, 116 KB) | 911 ms | 340 ms | 123 ms (2.8×) | 42.4 ms (8.0×) |
| Grule rules (200 inputs, 91 KB) | 3.7 s | 616 ms | 177 ms (3.5×) | 60.8 ms (10.1×) |
| CEL expressions (300 inputs, 138 KB) | 1.2 s | 1.1 s | 570 ms (1.9×) | 134 ms (8.0×) |

A cold start is faster too. In a fresh process, importing the modules and
parsing every input once, which fills the prediction caches, on the inputs of
the Python performance gate (every third file of the GALA corpus), median of
three runs, same machine:

| Lex and parse, fresh process | ANTLR 4.13.1, LL (default) | ANTLR, SLL | galop, `antlr` flavor | galop, `native` |
|---|---:|---:|---:|---:|
| GALA compiler corpus (231 inputs) | | 8.81 s | 3.03 s (2.9×) | 1.69 s (5.2×) |
| Milvus filter expressions (300 inputs) | 1.25 s | 690 ms | 470 ms (1.5×) | 350 ms (2.0×) |
| Grule rules (200 inputs) | 5.02 s | 2.14 s | 1.74 s (1.2×) | 1.44 s (1.5×) |
| CEL expressions (300 inputs) | 1.15 s | 1.11 s | 550 ms (2.0×) | 130 ms (8.5×) |

In TypeScript, against ANTLR's TypeScript target on its two runtimes, the
`antlr4` package (ANTLR's own) and antlr4ng, each as it runs by default (LL
prediction) and in two stages, its fastest: SLL prediction with
`BailErrorStrategy`, and LL again where that fails. Inputs: filter
expressions from SigNoz's tests, alone and joined with `OR` into larger
queries; CEL sentences from galop-sample; the GALA corpus; each keeping what
every engine parses without an error. Speed-ups are against the fastest ANTLR
column. From `bazel run -c opt //differential/typescript:bench`, Node.js
22.23, same machine (busier than for the tables above), best of five warm
samples (each engine warmed up for a second first), the median of three runs:

| Lex and parse, warm | `antlr4` 4.13.2, LL (default) | `antlr4`, SLL then LL | antlr4ng 3.1.0, LL (default) | antlr4ng, SLL then LL | galop, `native` | galop, `antlr` flavor |
|---|---:|---:|---:|---:|---:|---:|
| SigNoz filter expressions (845 inputs, 31 KB) | 141 ms | 3.8 ms | 91 ms | 5.8 ms | 1.2 ms (3.2×) | 4.2 ms (0.9×) |
| SigNoz, 1 KB queries (100 inputs, 103 KB) | 433 ms | 11 ms | 286 ms | 16 ms | 4.0 ms (2.8×) | 9.1 ms (1.2×) |
| SigNoz, 10 KB queries (10 inputs, 100 KB) | 445 ms | 11 ms | 292 ms | 16 ms | 4.1 ms (2.7×) | 9.4 ms (1.2×) |
| SigNoz, one 100 KB query | 468 ms | 12 ms | 298 ms | 23 ms | 6.7 ms (1.8×) | 11 ms (1.1×) |
| CEL expressions (300 inputs, 141 KB) | 80 ms | 57 ms | 113 ms | 89 ms | 14 ms (4.1×) | 41 ms (1.4×) |
| GALA compiler corpus (721 inputs, 1.8 MB) | 48.1 s | 1.69 s | 30.9 s | 1.42 s | 195 ms (7.3×) | 522 ms (3.2×) |
| Quint specifications (217 inputs, 917 KB) | 15.0 s | 2.34 s | 8.29 s | 1.44 s | 62 ms (23×) | 138 ms (17×) |
| Quint specifications, the grammar with its code (216 inputs, 917 KB) | 17.7 s | 3.56 s | 10.1 s | 1.69 s | 323 ms (5.2×) | — |

The `antlr` flavor's speed-ups are against `antlr4`, SLL then LL: it runs
on that runtime. It parses with galop and makes ANTLR's contexts with the
runtime's own classes as it goes, which costs about what ANTLR's SLL parse
of a short expression costs: it is about as fast as ANTLR at its best on
SigNoz's short expressions (0.9×), 1.1× to 1.4× faster on its queries and
CEL, 3.2× on the GALA corpus and 17× on Quint's specifications. Against ANTLR as it runs by default (LL), the flavor is 35×
to 90× faster on SigNoz's inputs and the GALA corpus (ANTLR's LL parse of CEL
is nearly as fast as its SLL one).

The Quint row is Quint's grammar with its code stripped out, on every
specification in Quint's repository; 18 of them fail ANTLR's SLL stage, and its
LL rerun is most of ANTLR's time there. On the 199 that ANTLR's SLL stage
parses, ANTLR's SLL parse takes about 130 ms and galop 35 ms. Before galop ran
an SLL first pass in left-recursive grammars it took 865 ms on all 217, and
324 ms on the 199.
The next row, from an earlier run, is the same files with the grammar verbatim, its actions
included (one file fewer, which the code reports an error in). galop runs
the code as ANTLR's parser in LL mode runs it, after a pass in SLL mode
without it; before that pass it took 0.82 s. The `antlr` flavor does not
yet run this grammar's code, hence the dash.

ANTLR's TypeScript parsers run in LL mode unless the program switches them to
SLL, as SigNoz's front end does not: against that default, galop is 65× to
120× faster on SigNoz's queries.

In Java, against ANTLR 4.13's generated Java lexers and parsers on ANTLR's
Java runtime, warm after a second of JIT warm-up (median of seven rounds) and
in a fresh JVM (one pass, class loading included, median of seven JVMs).
ANTLR's parser runs at its fastest, SLL prediction with `BailErrorStrategy`
and LL where that fails; the first column is ANTLR as it runs by default (LL),
warm. Inputs every engine parses without an error. From
`bazel run //differential/java:perfgate`, JDK 17, same machine:

| Lex and parse | ANTLR 4.13, LL (default), warm | ANTLR, SLL then LL, warm | galop, warm | ANTLR, SLL then LL, fresh JVM | galop, fresh JVM |
|---|---:|---:|---:|---:|---:|
| SigNoz filter expressions (845 inputs, 31 KB) | 18.6 ms | 1.34 ms | 1.10 ms (1.2×) | 122 ms | 52 ms (2.3×) |
| SigNoz, 1 KB queries (100 inputs, 103 KB) | 58.1 ms | 3.87 ms | 2.49 ms (1.6×) | 149 ms | 69 ms (2.2×) |
| GALA compiler corpus, every third file (239 inputs) | 1.79 s | 85.2 ms | 23.4 ms (3.6×) | 1.31 s | 881 ms (1.5×) |

With syntax errors, recovering: 300 mutants of SigNoz's expressions (one to
three characters inserted, removed or swapped), the 131 with a syntax error.
ANTLR runs at its fastest there, SLL prediction with its default error
strategy; galop's `parseQueryWithRecovery` replays ANTLR's prediction as a
fresh process makes it, so that it reports the errors ANTLR reports there.
These are the performance gate's CI measures (ubuntu-latest), the median of
three runs, as its baseline holds them; the cell in parentheses is galop's
time over ANTLR's:

| Lex and parse, recovering | ANTLR, SLL, warm | galop, warm | ANTLR, SLL, fresh JVM | galop, fresh JVM |
|---|---:|---:|---:|---:|
| SigNoz filter expressions with errors (131 inputs) | 2.09 ms | 1.70 ms (0.86× ANTLR's time) | 136 ms | 116 ms (0.85× ANTLR's time) |

The `antlr` flavor runs on ANTLR's Java runtime and stands in for ANTLR's
lexer and parser: it parses with galop and then builds ANTLR's contexts with
the runtime's own methods. For a grammar with code in its parser rules, its
parser is ANTLR's own, so it parses at ANTLR's speed. On the same inputs, the performance gate's CI
measures (ubuntu-latest, one run, as its baseline holds them), the cell in
parentheses galop's time over ANTLR's at its fastest:

| Lex and parse, `antlr` flavor | ANTLR 4.13, LL (default), warm | ANTLR, SLL then LL, warm | galop, warm | ANTLR, SLL then LL, fresh JVM | galop, fresh JVM |
|---|---:|---:|---:|---:|---:|
| SigNoz filter expressions (845 inputs, 31 KB) | 17.2 ms | 1.20 ms | 1.15 ms (0.96× ANTLR's time) | 117 ms | 91 ms (0.78× ANTLR's time) |
| SigNoz, 1 KB queries (100 inputs, 103 KB) | 51.5 ms | 3.45 ms | 2.94 ms (0.85× ANTLR's time) | 130 ms | 106 ms (0.82× ANTLR's time) |
| GALA compiler corpus, every third file (239 inputs) | 1.52 s | 75.6 ms | 35.9 ms (0.48× ANTLR's time) | 1.37 s | 1.28 s (0.93× ANTLR's time) |
| SigNoz filter expressions with errors, recovering (131 inputs) | | 1.45 ms | 2.02 ms (1.38× ANTLR's time) | 99 ms | 132 ms (1.34× ANTLR's time) |

Building ANTLR's contexts as the parse goes costs little: where the input
parses, the flavor is faster than ANTLR at its best, warm and in a fresh JVM.
Where it recovers it is slower. ANTLR makes one pass, while galop makes three:
its first pass, which fails at the first error, the recovering walk that
reports ANTLR's errors, and the build of the contexts. Against ANTLR as it
runs by default (LL), it is 15× to 42× faster warm.

The lexers alone:

| Lex | ANTLR 4.13, warm | galop, warm | ANTLR, fresh JVM | galop, fresh JVM |
|---|---:|---:|---:|---:|
| SigNoz filter expressions (845 inputs, 31 KB) | 0.62 ms | 0.41 ms (1.5×) | 73 ms | 26 ms (2.8×) |
| SigNoz, 1 KB queries (100 inputs, 103 KB) | 1.39 ms | 1.22 ms (1.1×) | 75 ms | 29 ms (2.6×) |
| GALA compiler corpus, every third file (241 inputs) | 7.1 ms | 6.4 ms (1.1×) | 117 ms | 69 ms (1.7×) |

The `antlr` flavor is a drop-in: galop's lexer and parser classes in place of
ANTLR's, the rest of the program unchanged. In a real program the gain also
depends on what it does with the tree: omegaconf's uncached parses, evaluation
included, run 1.7 to 2.1 times faster than with ANTLR's.
On input with a syntax error, where the rule methods recover as ANTLR does,
the drop-in keeps pace with ANTLR: on every broken prefix of numscript's
scripts (short inputs, the case of an editor's parse while someone types) it
takes about ANTLR's time and allocates as much, where galop 0.16.0 took twice
the time and 2.5 times the memory.

On more than 60,000 broken files from both corpora, galop's first syntax error
has the same message, line and column as ANTLR's when ANTLR parses that input in
a fresh process. (ANTLR's error text can depend on what the same process parsed
earlier, because its prediction cache is shared.) Token sets that
ANTLR's Go runtime computes wrongly are the known exceptions (see
[design](docs/DESIGN.md#known-exceptions-token-sets-in-antlrs-go-runtime)).

The native flavor also recovers from syntax errors as ANTLR does: on 19,000 broken
GALA files from both corpora and the generated sentences (mutants, and edits like a
file being typed: cut off, a bracket left open or removed, a line half written) and
18,000 mutants of six test grammars, it reports every error ANTLR reports, in
order, and builds the error-recovered tree ANTLR builds, more than 10 times faster.

In Rust, the native lexers against ANTLR 4.13's Go lexers for the same
grammars, which run at their fastest (no error listener, the DFA cache shared
as ANTLR shares it): warm (the median of
seven rounds, after a second of passes) and in a fresh process (one pass, the
median of seven processes). These are the Rust performance gate's CI measures
(ubuntu-latest, one run, as its baseline holds them), from
`bazel run //differential/rust:perfgate`; the cell in parentheses is how many
times faster than ANTLR's lexer galop's is:

| Lex | ANTLR 4.13 (Go), warm | galop (Rust), warm | ANTLR 4.13 (Go), fresh process | galop (Rust), fresh process |
|---|---:|---:|---:|---:|
| SigNoz filter expressions (845 inputs, 31 KB) | 1.73 ms | 0.15 ms (12×) | 5.3 ms | 0.21 ms (25×) |
| SigNoz, 1 KB queries (100 inputs, 103 KB) | 5.03 ms | 0.38 ms (13×) | 8.4 ms | 0.51 ms (16×) |
| GALA compiler corpus, every third file (241 inputs, 560 KB) | 24.7 ms | 2.72 ms (9.1×) | 27.6 ms | 2.93 ms (9.4×) |

And the native parsers against ANTLR's Go parsers, lexing and parsing,
ANTLR's at its fastest (SLL prediction first, LL again only where SLL reports
an error, its DFAs shared as ANTLR shares them), on the inputs ANTLR's parser
accepts, measured the same way:

| Lex + parse | ANTLR 4.13 (Go), warm | galop (Rust), warm | ANTLR 4.13 (Go), fresh process | galop (Rust), fresh process |
|---|---:|---:|---:|---:|
| SigNoz filter expressions (845 inputs, 31 KB) | 6.85 ms | 0.53 ms (13×) | 12.2 ms | 0.62 ms (20×) |
| SigNoz, 1 KB queries (100 inputs, 103 KB) | 15.3 ms | 0.93 ms (16×) | 19.3 ms | 1.10 ms (18×) |
| GALA compiler corpus, every third file (240 inputs, 560 KB) | 359 ms | 12.2 ms (29×) | 1,297 ms | 61.1 ms (21×) |

With syntax errors, recovering: the same 300 mutants of SigNoz's expressions
as the Java gate's, the 131 with a syntax error, lexed and parsed by
`parse_query_with_recovery` against ANTLR's Go parser with its default error
strategy and SLL prediction, at its fastest; galop replays ANTLR's
prediction as a fresh process makes it, so that it reports the errors ANTLR
reports there:

| Lex + parse, recovering | ANTLR 4.13 (Go), SLL, warm | galop (Rust), warm | ANTLR 4.13 (Go), SLL, fresh process | galop (Rust), fresh process |
|---|---:|---:|---:|---:|
| SigNoz filter expressions with errors (131 inputs, 5 KB) | 2.86 ms | 0.46 ms (6.2×) | 7.99 ms | 1.21 ms (6.6×) |

**Against antlr4rust.** ANTLR has no Rust target of its own; the community's
[antlr4rust](https://github.com/rrevenantt/antlr4rust) (0.3.0-beta, 2022, on
ANTLR 4.8) is the one there is. Its parsers against galop's native ones, both
release builds, on the inputs above, antlr4rust's at its fastest (SLL
prediction first, LL again only where SLL reports an error, its DFAs shared by
the process), from `bazel run //differential/rust:vs_antlr4rust` on one
machine (an Intel Core i9-14900KF, Linux), not on CI; the cell in parentheses
is how many times faster galop's is:

| Lex + parse | antlr4rust, warm | galop, warm | antlr4rust, fresh process | galop, fresh process | Bytes per pass, antlr4rust / galop |
|---|---:|---:|---:|---:|---:|
| SigNoz filter expressions (845 inputs, 31 KB) | 2.87 ms | 0.365 ms (7.9×) | 5.86 ms | 0.414 ms (14×) | 14.3 MB / 0.60 MB |
| SigNoz, 1 KB queries (100 inputs, 103 KB) | 12.1 ms | 0.754 ms (16×) | 15.0 ms | 0.820 ms (18×) | 44.9 MB / 2.33 MB |
| GALA compiler corpus, every third file (239 inputs, 558 KB) | 229 ms | 8.08 ms (28×) | 708 ms | 37.3 ms (19×) | 497 MB / 15.4 MB |
| SigNoz filter expressions with errors, recovering (131 inputs, 5 KB) | 1.78 ms | 0.314 ms (5.7×) | 4.09 ms | 0.775 ms (5.3×) | 4.78 MB / 0.54 MB |

The two build the same tree for every input both parse: all 845 SigNoz
expressions and 719 of the GALA corpus's 723 files (one has a syntax error in
both). antlr4rust rejects the other three, and the GALA row leaves out the one
of them it would time: each starts with a comment, a token off the parser's
channel, which antlr4rust's token stream hands its parser as the first token.
Recovering from syntax errors, they build the same tree for 120 of the 131
inputs, and report the same errors for 57: antlr4rust's runtime is ANTLR 4.8's,
whose recovery and messages differ from ANTLR 4.13's, which galop's follow
(see [design](docs/DESIGN.md#against-antlr4rust)).

**A lexer past the DFA's cap.** grammars-v4's `PlSqlLexer.g4` has more than
2,000 keywords, and galop's static lexer DFA stops at 4,000 states; past them
the lexer matches with the ATN, caching what it learns in a runtime DFA as
ANTLR's does and resuming from the static DFA where it can. Lexing the
performance gates' PL/SQL input (100 scripts of 30 lines), on CI
(ubuntu-latest, one run); the cell in parentheses is how many times faster than
ANTLR's lexer galop's is:

| Lex PL/SQL | ANTLR 4.13 | galop, `native` | galop, `antlr` flavor |
|---|---:|---:|---:|
| Go, warm | 21.5 ms | 5.8 ms (3.7×) | 12.6 ms (1.7×) |
| Go, first pass | 143 ms | 54 ms (2.6×) | 61 ms (2.4×) |
| Python, warm | 358 ms | 76 ms (4.7×) | 162 ms (2.2×) |
| Python, first pass | 1.64 s | 329 ms (5.0×) | 421 ms (3.9×) |
| TypeScript (`antlr4`), warm | 40.0 ms | 9.2 ms (4.3×) | 25.9 ms (1.5×) |
| Java, warm | 5.07 ms | 3.32 ms (1.5×) | 3.33 ms (1.5×) |
| Java, fresh JVM | 302 ms | 125 ms (2.4×) | 199 ms (1.5×) |

The Java gate times ANTLR's lexer again for each flavor; each ratio is against
that run.

## Why

A parser keeps choosing which grammar alternative comes next. ANTLR makes those
choices while it parses: it works them out from the grammar at runtime and
learns as it goes, starting from scratch in every new process. That warm-up is
most of the parse for a short-lived tool like a compiler.

galop makes those choices when it generates the parser, and picks the cheapest
form for each:

```mermaid
flowchart LR
  g4[".g4 grammar"] --> galop["galop"]
  galop --> a["Settled by the next few tokens:<br/>a plain switch"]
  galop --> b["Needs a little more lookahead:<br/>a small precomputed state machine"]
  galop --> c["Needs unlimited lookahead:<br/>a guess from automata built ahead of time,<br/>proved by finishing the parse"]
```

In the GALA grammar, 86 of 107 choices land in the first group, so most of the
parser is the kind of code you would write by hand. The other 21 are guessed: a
loop of operators goes on, a long shared prefix is scanned once to see which
token follows it, and the rest read a small automaton over the next tokens, with
every bracketed group like `( … )` read as one step. A guess only rules
alternatives out, so when the parse reaches the end of the input it has built
ANTLR's own tree. A wrong guess makes the parse fail; the parser then replays it
with the next guesses, in ANTLR's order, and only if that cannot settle it does
it fall back to ANTLR's algorithm. On the GALA corpus and on code galop was not
tuned on, the first pass never predicts at runtime. The lexer is built entirely
ahead of time.

What you keep:

- **Your grammar.** galop reads the same `.g4` file. No rewrite.
- **The same results.** Tokens and trees match ANTLR's on the whole GALA corpus,
  in both flavors.
- **Your code, if you want.** The `antlr` flavor builds ANTLR's own parse-tree
  types, so existing listeners and visitors keep working. The default, `native`,
  builds galop's own compact tree, with ANTLR's accessors (`ctx.Expression()`,
  `ctx.AllStatement()`, `ctx.IDENTIFIER()`, `ctx.GetGuard()`), typed type
  switches, and a generated listener (`-listener`, the default) and visitor
  (`-visitor`), so porting code written against ANTLR's trees is mostly
  renaming; it has no dependency.

What you get: a faster parser, especially when many goroutines parse at once
(see the table above). galop's first user is the GALA compiler itself. It has been
GALA's default parser since GALA 0.94.0, and since GALA 0.100.0 GALA parses with
galop's native parser and builds no ANTLR tree for a clean file. On a real project
(gala-tui), GALA 0.100.0 compared with 0.93.2, the last release before galop:

| | GALA 0.93.2 | GALA 0.100.0 | change |
|---|---:|---:|---:|
| `gala build` | 10.0 s | 6.03 s | −40% |
| GALA→Go transpile | 7.91 s | 3.65 s | −54% |
| parsing | 491 ms | 32 ms | 15× faster |
| `gala test` | 15.4 s | 9.14 s | −41% |
| peak memory (`gala build`) | 859 MB | 178 MB | −79% |

See the [roadmap](docs/ROADMAP.md#m4-in-gala) for how GALA moved over.

## Install

galop is one native executable: no Java, no JVM and no ANTLR tool jar are needed to
generate a parser. Download it for Linux, macOS or Windows (amd64 or arm64; Windows
amd64 only) from the [latest release](https://github.com/martianoff/galop/releases/latest),
and check it against `checksums-sha256.txt`:

```sh
curl -LO https://github.com/martianoff/galop/releases/latest/download/galop-linux-amd64
chmod +x galop-linux-amd64 && mv galop-linux-amd64 /usr/local/bin/galop
```

In Bazel, rules_gala's `galop_parser` downloads it for you (see
[docs/api/bazel.md](docs/api/bazel.md)). The parsers the default `native` flavor
generates need no runtime library either: no ANTLR runtime, in any target. Only the
`antlr` flavor uses ANTLR's runtime for the target language.

To build galop from source, use the [GALA CLI](https://github.com/martianoff/gala/releases):

```sh
git clone https://github.com/martianoff/galop
cd galop
gala build -o galop ./cmd/galop
```

## Usage

galop is used like ANTLR's `antlr4` tool: the same options, the same output
layout, the same message format.

The [API reference](docs/api/README.md) lists the command line, the Bazel
rules and the generated API of each target and flavor, as tests check them;
[STABILITY.md](docs/STABILITY.md) says what galop promises about them from
1.0.

```sh
galop -o gen -package parser Expr.g4      # generate Go code into gen/
galop -depend -o gen Expr.g4              # list the files it would write
galop -check -roundtrip grammars/*.g4     # validate only; also check the formatter keeps each grammar
galop -format Expr.g4                     # print the grammar in canonical form
galop -report Expr.g4                     # list the decisions static lookahead cannot settle
```

```
galop 0.0.0-dev, a parser generator for ANTLR 4 grammars
usage: galop [options] grammar.g4...
 -o ___              specify output directory where all output is generated
 -lib ___            specify location of grammars, tokens files
 -atn                generate rule augmented transition network diagrams
 -message-format ___ specify output style for messages in antlr, gnu, vs2005
 -listener           generate parse tree listener (default)
 -no-listener        don't generate parse tree listener
 -visitor            generate parse tree visitor
 -no-visitor         don't generate parse tree visitor (default)
 -package ___        specify a package/namespace for the generated code (the Rust target ignores it: a crate places its modules)
 -depend             generate file dependencies
 -D<option>=value    set/override a grammar-level option
 -Werror             treat warnings as errors
 -Xexact-output-dir  all output goes into -o dir regardless of paths/package
galop options:
 -check              validate grammars without generating anything
 -roundtrip          with -check, also verify that formatting keeps each grammar
 -format             print each grammar in canonical form
 -report             print the decisions static lookahead cannot settle
 -Xno-brackets       predict over tokens only, never reading a bracketed group as one
 -version            print the galop version
 -help               print this help
```

- **Targets.** `-Dlanguage=Go` (the default) picks the Go target, and
  `-Dflavor=native|antlr` its output style, `native` by default (see
  [design](docs/DESIGN.md#code-generation-codegen-golang)). `-D` options override
  the grammar's own `options {}`; an unknown flavor is error 508.
- **Python.** `-Dlanguage=Python3` writes lexers and parsers, in two flavors
  (see [design](docs/DESIGN.md#the-python-lexer)). `-Dflavor=antlr` (the
  default) writes `<grammar>GalopLexer.py`, a lexer for ANTLR's Python runtime
  (`antlr4-python3-runtime` 4.7.2 or later, with no version warning on any)
  that stands in for ANTLR's generated lexer: same tokens, same errors; and
  `<grammar>GalopParser.py`, a subclass of ANTLR's generated parser to use in
  its place. Its rule methods return ANTLR's own contexts, and parse
  listeners, visitors and error listeners see what they see with ANTLR's
  parser, error recovery and `BailErrorStrategy` included (see
  [design](docs/DESIGN.md#the-python-parser-antlr-flavor) for what differs);
  `parser.parse_<rule>()`, as Go's `Parse<Rule>()`, returns the context or
  raises `<grammar>GalopSyntaxError`, the first error ANTLR reports.
  `-Dflavor=native` writes `<grammar>_lexer.py`, a module with no dependency
  whose `lex(src)` returns the same tokens as arrays
  (`lex(src, stop_at_error=True)` stops at the first token recognition
  error, and a `popMode` with no saved mode raises `LexerModeError`, located
  and with the errors before it), and for a combined
  grammar, or a parser grammar with
  `tokenVocab`, `<grammar>_parser.py`, whose
  `parse_<rule>(tokens)` builds ANTLR's tree with no runtime, left-recursive
  rules and ANTLR's runtime prediction included (timings above). A syntax error raises `ParseError` with the first
  error ANTLR reports: same line, column and message.
  `parse_<rule>_with_recovery(tokens)` recovers as ANTLR's default error
  strategy does: it returns ANTLR's error-recovered tree and every error ANTLR
  reports, in order (`merge_errors` adds the lexer's where ANTLR reports
  them). The tree has a class per rule and labeled alternative with ANTLR's
  getters, a listener and, with `-visitor`, a visitor
  ([below](#flavors)). A grammar with code in its parser rules (actions,
  predicates, rule arguments, return values, locals, `@init`, `@after`)
  gets ANTLR's `<Grammar>Parser` and context classes too, and runs the code
  as ANTLR's Python3 target does ([below](#code-in-parser-rules)). Python
  3.10 or later.
  Threads may parse with one module at once: the prediction caches it shares
  are safe for concurrent use, and a warm parse takes no lock (see
  [design](docs/DESIGN.md#the-native-python-parser)).
- **TypeScript.** `-Dlanguage=TypeScript` writes the native flavor:
  `<grammar>_lexer.ts`, an ES module with no dependency whose `lex(src)`
  returns ANTLR's tokens as arrays, and for a combined grammar or a parser
  grammar with `tokenVocab`, `<grammar>_parser.ts`, whose
  `parse<Rule>(tokens)` builds the tree ANTLR's TypeScript target builds on
  its `antlr4` runtime, and throws `ParseError` with ANTLR's first syntax
  error; `parse<Rule>WithRecovery(tokens)` returns ANTLR's error-recovered
  tree and every error it reports (`mergeErrors` adds the lexer's). The tree
  has a class per rule and labeled alternative with ANTLR's getters, a
  listener and, with `-visitor`, a visitor ([below](#flavors)). Both pass
  `tsc --strict` with TypeScript 5.0 and later, and run on Node.js 22 and
  later. A grammar with code in its parser rules (actions,
  predicates, rule arguments, return values, locals, `@init`, `@after`)
  gets ANTLR's `<Grammar>Parser` and context classes too, and runs the
  code as ANTLR's TypeScript target does ([below](#code-in-parser-rules)).
  `-Dflavor=antlr` writes
  `<grammar>GalopLexer.ts`, a subclass of the `antlr4` runtime's `Lexer`
  that stands in for ANTLR's generated lexer, and `<grammar>GalopParser.ts`,
  which re-exports the parser module ANTLR's TypeScript target generates and
  default-exports a subclass of its parser: its rule methods return ANTLR's
  contexts, and listeners, visitors and error listeners see what they see
  with ANTLR's parser, error recovery and `BailErrorStrategy` included (see
  [design](docs/DESIGN.md#the-typescript-antlr-flavor) for what differs),
  and its `parse<Rule>()` methods throw the first syntax error ANTLR reports
  (a `<Grammar>GalopSyntaxError`), as Go's `Parse<Rule>()` returns it;
  for a grammar with code in its parser rules, the parser subclass is
  ANTLR's parser, unchanged but for `parse<Rule>(args)`, which runs the
  code itself.
- **Java.** `-Dlanguage=Java` writes the native flavor:
  `<Grammar>Lexer.java`, a class with no dependency (in the package
  `-package` names) whose `lex(src)` returns the tokens ANTLR's Java lexer
  gives as arrays, its token recognition errors included, and for a combined
  grammar or a parser grammar with `tokenVocab`, `<Grammar>Parser.java`,
  whose `parse<Rule>(tokens)` builds the tree ANTLR's Java parser builds and
  throws `ParseError` with ANTLR's first syntax error, and whose
  `parse<Rule>WithRecovery(tokens)` recovers as ANTLR's default error
  strategy does: the tree ANTLR builds while it recovers and every error it
  reports. The tree has a class per rule and labeled alternative with
  ANTLR's getters, a listener and, with `-visitor`, a visitor. Any number of
  threads may lex and parse at once. Both compile with
  `javac -Xlint:all -Werror` for Java 11 and later. The lexer runs the
  grammar's lexer actions and predicates and extends its `superClass`, and
  the parser runs code in parser rules as ANTLR's Java target does
  ([below](#code-in-parser-rules); see
  [design](docs/DESIGN.md#the-java-target)).
  `-Dflavor=antlr` writes `<base>GalopLexer.java` and `<base>GalopParser.java`
  (`CalcGalopLexer`, `CalcGalopParser`), subclasses of ANTLR's Java
  runtime's `Lexer` and `Parser` that stand in for the classes ANTLR
  generates: the lexer runs the grammar's lexer actions and predicates and
  extends its `superClass`, as ANTLR's does, and the parser's rule methods return the contexts of ANTLR's
  generated parser, and listeners, visitors and error listeners see what they
  see with ANTLR's parser, error recovery and `BailErrorStrategy` included.
  ANTLR's rule methods are final, so the parser extends `Parser`, not
  `CalcParser`: a program declares it as `CalcGalopParser` (see
  [design](docs/DESIGN.md#the-java-antlr-flavor) for what differs). Its
  `parse<Rule>()` throws `CalcGalopParser.SyntaxError` with ANTLR's first
  syntax error instead of recovering, as the Go antlr flavor's
  `Parse<Rule>()` returns it. For a grammar with code in its parser rules,
  the parser class is ANTLR's parser, unchanged but for `parse<Rule>`, which
  runs the code itself, at ANTLR's speed.
- **Rust.** `-Dlanguage=Rust` writes the native flavor: `<grammar>_lexer.rs`
  (`calc_lexer.rs`), whose `lex(src)` gives the tokens ANTLR's lexer gives,
  with byte spans into the `&str`, its token recognition errors included;
  and, for a combined grammar or a parser grammar with `tokenVocab`,
  `<grammar>_parser.rs`, whose `parse_<rule>(src)` gives the tree ANTLR's
  parser builds or the first syntax error ANTLR's Go runtime reports, and
  `parse_<rule>_with_recovery(src)` the tree ANTLR's error recovery builds,
  with its error nodes, and every syntax error it reports
  (`tree.merged_errors()` adds the lexer's where ANTLR reports them). The
  tree is flat, with `Copy` node handles and a node type per rule and
  labeled alternative carrying ANTLR's getters (`stat_all()`, `stat(i)`,
  `ID()`, labels); `-listener` and `-visitor` add a listener with `walk`
  and a visitor. Both modules need only `std`; any number of threads may
  lex and parse at once, with no `unsafe` code and no lock. They build with
  Rust 1.70 and later, pass `cargo clippy` with no warning, in a library
  that declares them `pub` or a binary that declares them privately, and
  `rustfmt` leaves them unchanged (but for a parser rule's code, pasted as
  written).
  A crate declares them side by side (`pub mod
  calc_lexer; pub mod calc_parser;`) or includes them from `build.rs`'s
  output; `-package` does not apply. The lexer runs the grammar's lexer
  actions and predicates in a `Lexer` type, with its
  `@lexer::structmembers` as fields, and extends its `superClass` by
  holding it as a field it derefs to (see
  [design](docs/DESIGN.md#lexer-code-in-the-rust-target)). The parser runs
  the code in parser rules (actions, predicates, arguments, return values,
  locals, `@init` and `@after`) as ANTLR's parser does, in a `Parser` with
  its `@parser::structmembers` as fields; each rule's attributes are a
  struct the `Parser` keeps per context (see
  [design](docs/DESIGN.md#parser-code-in-the-rust-target)).
- **Output layout** follows ANTLR: files go next to the grammar; with `-o dir`
  they go to `dir` plus the grammar's relative directory (`-o gen sub/T.g4`
  writes to `gen/sub/`), unless `-Xexact-output-dir` is given.
- **`-atn`** writes each rule's network as a Graphviz file, `T.rule.dot` (a
  combined grammar's lexer rules are `TLexer.RULE.dot`), as ANTLR does.
- **Messages** use ANTLR's numbers and wording where the problem is the same
  one ANTLR reports, and numbers from 500 up for galop's own (such as a
  construct it does not support yet). `-message-format` picks ANTLR's layouts:

  ```
  error(56): Expr.g4:4:33: reference to undefined rule: factor                  # antlr (default)
  grammars/Expr.g4:4:33: error: reference to undefined rule: factor [error 56]  # gnu
  grammars/Expr.g4(4,33) : error 56 : reference to undefined rule: factor       # vs2005
  ```

  As in ANTLR, the column is the 0-based character position, and the `antlr`
  layout shows only the file name. The exit code is 1 when any error was
  reported; `-Werror` makes warnings errors.
- **`-check`** parses, checks and compiles each grammar: syntax errors,
  undefined or redefined rules, lexer rules that reference parser rules,
  undecodable literals and sets, and (a warning, as in ANTLR) tokens used but
  never defined, a fragment rule a parser rule uses among them. It also reports
  everything code generation for the chosen target (`-Dlanguage`, Go by
  default) and flavor would reject, as error 505 with generation's message
  and position: code in parser rules (predicates included) a target or
  flavor does not run (see
  [below](#code-in-parser-rules)), rules whose generated names clash, a parser grammar
  without the `tokenVocab` option its native parser needs, a bad
  `lexerDepth` or `nativePackage` option, a lexer whose start state needs
  rule calls deeper than `lexerDepth`. What generation would write but
  leave incomplete is warning 509, as generation reports it: the native
  Python or TypeScript parser module of a grammar with code it rejects,
  which only raises an error when loaded. Generation rejects exactly what `-check`
  lists, as both come from the target's one check, so a grammar `-check`
  accepts generates; a test runs both over the corpus and the differential
  grammars, for every target and flavor.
  Where its diagnostics differ from ANTLR 4.13.1's (a position, a code, a
  check galop does not run), the difference is listed, with a test, in
  [Known differences from ANTLR's diagnostics](docs/DESIGN.md#known-differences-from-antlrs-diagnostics).
- **`-format`** prints a canonical form. Comments are not part of the grammar
  model, so they are not printed.

Grammar imports (`import A, B = C;`) work as in ANTLR: an imported grammar is
looked for in the working directory, then next to the importing grammar, then
in the `-lib` directory, and its rules are merged in (see
[DESIGN.md](docs/DESIGN.md#grammar-imports)).

A parser grammar takes its tokens from a lexer grammar with
`options { tokenVocab = ExprLexer; }`, as in ANTLR. Give both grammars on one
command line (`galop ExprLexer.g4 ExprParser.g4`), or put ANTLR's
`ExprLexer.tokens` in the `-lib` directory, the `-o` directory or next to the
parser grammar. The generated parser reads the generated lexer's tokens: in
Go, from the same package; in Python's native flavor, `expr_parser.py`
imports `expr_lexer.py` (see
[DESIGN.md](docs/DESIGN.md#token-vocabularies)).

Grammar files are processed concurrently and independently: an error in one
does not stop the others, and output is reported in command-line order.

**Memory.** galop's analysis of a large grammar can take gigabytes. Under a
memory cap galop can see, it sets Go's soft memory limit to 85% of the cap, so
the garbage collector works harder near the cap instead of letting the heap
run into it: the caps it sees are a Linux cgroup's memory limit (v1 or v2, as
in a container or a CI job) and a Windows job object's process or job memory
limit. Java 20 from grammars-v4 then generates under a 2 GB cap, where it ran
out of memory before. The limit is soft: galop never fails for it, the
collector only runs more often. With no cap, galop sets no limit. A
`GOMEMLIMIT` environment variable overrides all this: `GOMEMLIMIT=1500MiB`
sets the limit, `GOMEMLIMIT=off` turns it off (see
[design](docs/DESIGN.md#memory-limit)).

### Flavors

Each target writes one of two kinds of lexer and parser, picked with
`-Dflavor`, for `Expr.g4`:

| Target | `native` | `antlr` |
|---|---|---|
| Go (`-Dlanguage=Go`, `native` by default) | `expr_lexer.go`, `expr_parser.go` | `expr_galop_lexer.go`, `expr_galop_parser.go`, with ANTLR's Go parser |
| Python (`-Dlanguage=Python3`, `antlr` by default) | `expr_lexer.py`, `expr_parser.py` | `ExprGalopLexer.py`, `ExprGalopParser.py`, with ANTLR's Python parser |
| TypeScript (`-Dlanguage=TypeScript`, `native` by default) | `expr_lexer.ts`, `expr_parser.ts` | `ExprGalopLexer.ts`, `ExprGalopParser.ts`, with ANTLR's TypeScript parser |
| Java (`-Dlanguage=Java`, `native` by default) | `ExprLexer.java`, `ExprParser.java` | `ExprGalopLexer.java`, `ExprGalopParser.java`, with ANTLR's Java parser |
| Rust (`-Dlanguage=Rust`, `native` only) | `expr_lexer.rs`, `expr_parser.rs` (see [Rust](#rust)) | none: ANTLR has no Rust runtime |

The `native` flavor has no dependency and builds galop's own tree, with
ANTLR's getters; the `antlr` flavor runs on ANTLR's runtime and builds
ANTLR's own contexts, for programs written against them. In Go:

| | `native` (default) | `antlr` |
|---|---|---|
| Files | `expr_lexer.go`, `expr_parser.go` | `expr_galop_lexer.go`, `expr_galop_parser.go` |
| Dependencies | none | ANTLR's Go runtime (`github.com/antlr4-go/antlr/v4`, v4.13.0 or later), and ANTLR's generated code in the same package |
| Go | 1.21 or later | 1.21 or later with runtime v4.13.0; v4.13.1 requires Go 1.22 |
| Tokens | a slice of 20-byte tokens; comments and other off-channel tokens in a side slice | `antlr.CommonToken`s from an `antlr.TokenStream` |
| Tree | galop's compact tree, with typed accessors per rule | ANTLR's own context types |
| For | new code, and speed | a drop-in for ANTLR's parser in programs written against its trees |

With the `antlr` flavor, a program that parses with ANTLR changes only its
constructors. `NewExprGalopParser` embeds ANTLR's `ExprParser`, so error
listeners and the rest of ANTLR's parser API work as before; its rule methods
return ANTLR's contexts and, on input with syntax errors, report every error
ANTLR reports to the error listeners and return the tree ANTLR's error
recovery builds. Token recognition errors reach the lexer's listeners where
ANTLR's would, among the syntax errors, though the parser reads every token
before it parses. After a parse that stops before EOF the parser leaves the
stream holding what ANTLR's parse read, and a token source that panics (at a
token limit, say) panics where ANTLR's parse would meet it; the token source
is still asked for every token (see
[DESIGN.md](docs/DESIGN.md#where-the-antlr-flavors-leave-the-token-stream);
the Java, Python and TypeScript flavors do the same):

```go
lexer := parser.NewExprGalopLexer(antlr.NewInputStream(src)) // was NewExprLexer
p := parser.NewExprGalopParser(antlr.NewCommonTokenStream(lexer, 0)) // was NewExprParser
p.RemoveErrorListeners()
p.AddErrorListener(myListener) // called as ANTLR calls it, GetExpectedTokens() included
prog := p.Prog()               // ANTLR's IProgContext, error-recovered on bad input
```

The lexer reads its input as ANTLR's does, through the stream's `LA`, so a
stream that overrides it, like ANTLR's documented `CaseChangingStream` for
case-insensitive grammars, works unchanged.

`p.ParseProg()` instead returns the first syntax error and no tree, and calls
no listener. A grammar with code in its parser rules takes their arguments
(`p.Prog(5)`, `p.ParseProg(5)`) and runs the code as ANTLR does (see
[below](#code-in-parser-rules)). The antlr flavor parses with galop's decisions and never with
ANTLR's: an error strategy, parse listeners or a prediction mode set on the
embedded parser are not used. ATN state numbers (an error listener's
`GetState()`, a context's invoking state, an exception's offending state) are
ANTLR's.

In TypeScript and Python the `antlr` flavor's parser is a subclass of ANTLR's
generated parser, so a program changes only the classes it makes; the
contexts, listener and visitor stay ANTLR's (TypeScript: generate ANTLR's
modules as before, next to galop's):

```ts
import { CharStreams, CommonTokenStream } from "antlr4";
import ExprGalopLexer from "./ExprGalopLexer.js";                  // was ExprLexer
import ExprGalopParser, { ProgContext } from "./ExprGalopParser.js"; // was ExprParser; re-exports its module

const parser = new ExprGalopParser(new CommonTokenStream(new ExprGalopLexer(CharStreams.fromString(src))));
parser.removeErrorListeners();
parser.addErrorListener(myListener);   // called as ANTLR calls it
const prog: ProgContext = parser.prog(); // ANTLR's context, error-recovered on bad input
prog.accept(new MyVisitor());            // a visitor of ANTLR's ExprVisitor
// or parser.parseProg(): throws ExprGalopSyntaxError, ANTLR's first syntax error
```

With the `native` flavor, for `Expr.g4` in package `parser`:

```go
toks := parser.ExprLex(src)          // tokens; toks.Hidden holds the comments
prog, err := parser.ParseProg(toks)  // a *parser.ExprSyntaxError with line and column
// or parser.ParseProgString(src), which lexes src first
for _, st := range prog.AllStat() {  // ANTLR's accessors, on typed handles
	if a, ok := st.AsAssign(); ok {  // a labeled alternative
		fmt.Println(a.ID().GetText(), a.Start().Line, a.Expr().GetText())
	}
}
```

Both flavors decide exactly as ANTLR does and give the same tokens and trees.
On input with a syntax error, both report the same first error as ANTLR
parsing that input in a fresh process, with the same message, line and column.
(ANTLR's error text can depend on what the same process parsed earlier, because
its prediction cache is shared.) The native flavor's `Parse<Rule>` and the
antlr flavor's `Parse<Rule>` method stop at that first error; the antlr
flavor's rule methods recover as ANTLR does (above).

For an editor, the native flavor's `Parse<Rule>WithRecovery` (and
`ExprParseWithRecovery(toks, rule)`) recovers as ANTLR's default error strategy
does: it returns every syntax error ANTLR reports, in order, and the
error-recovered tree, with ANTLR's error tokens and the tokens its recovery made
up (`<missing ';'>`). Each error also names its token and the node of the rule
being parsed when it was reported, which code that explains an error reads, the
tokens the parser expected there (`Expected`: what ANTLR's `GetExpectedTokens()`
gives an error listener, for messages such as "expecting one of ..."), and
how far ANTLR's parse had read (`Read`): with the lexer's `ErrorAt`, that places
token recognition errors among the syntax errors where ANTLR reports them. On
input without errors it is `Parse<Rule>` (see
[design](docs/DESIGN.md#recovering-from-syntax-errors-as-antlr-does)):

```go
prog, errs := parser.ParseProgWithRecovery(toks) // errs: []parser.ExprParseError
for _, e := range errs {
	fmt.Println(e.Line, e.Column, e.Msg)
}
// The lexer's errors and the parser's, in the order ANTLR reports them:
for _, e := range parser.ExprMergeErrors(toks, prog.Ref(), errs) {
	fmt.Println(e.Error()) // "line 1:4 ..."
}
```

The native flavor also generates a typed view, a listener (by default) and a
visitor (with `-visitor`), so code written against ANTLR's trees can keep its
shape:

```go
switch p := n.Parent().Typed().(type) {  // the node as its rule's handle
case *parser.AssignNode:
	...
}
parser.ExprWalk(prog.Ref(), myListener)       // EnterAssign/ExitAssign, VisitTerminal, ...
v := parser.ExprAccept[int](expr.Ref(), myVisitor) // VisitX per rule and labeled alternative
```

The TypeScript and native Python modules have the same API with ANTLR's
names, so a visitor or listener written for ANTLR's contexts ports by
renaming the classes (`AssignContext` to `AssignNode`): a class per rule and
labeled alternative, ANTLR's getters and labels, `RULE_`, `ALT_` and `LABEL_`
constants, a visitor with `-visitor`, and a listener with `walk` (see
[design](docs/DESIGN.md#the-typed-api-of-the-typescript-and-native-python-trees)).
In TypeScript a list getter is overloaded as in antlr4ng (`stat()` is ANTLR's
`stat_list()`), and a label is the getter `_target`:

```ts
import { AssignNode, CalcListener, CalcVisitor, ProgNode, Terminal, parseProg, walk } from "./calc_parser.js";

class Printer extends CalcVisitor<string> {  // generated with -visitor
  protected defaultResult(): string { return ""; }
  protected aggregateResult(a: string, b: string): string { return a + b; }
  visitTerminal(t: Terminal): string { return t.text; }
  visitProg(ctx: ProgNode): string { return ctx.stat().map((s) => this.visit(s)).join("\n"); }
  visitAssign(ctx: AssignNode): string { return ctx._target!.text + " := " + this.visit(ctx._value!); }
}
class Targets extends CalcListener {
  names: string[] = [];
  enterAssign(ctx: AssignNode): void { this.names.push(ctx._target!.text); }
}
const tree = parseProg("x = 1; y = x * 2;");
console.log(new Printer().visit(tree));
walk(new Targets(), tree);
```

In Python, as in ANTLR's Python3 target, `stat(i=None)` gives the list or the
i-th, and a label is the property `target`:

```python
import calc_parser

class Printer(calc_parser.CalcVisitor):  # generated with -visitor
    def defaultResult(self):
        return ""

    def aggregateResult(self, aggregate, next_result):
        return aggregate + next_result

    def visitTerminal(self, node):
        return node.text

    def visitProg(self, ctx):
        return "\n".join(self.visit(s) for s in ctx.stat())

    def visitAssign(self, ctx):
        return ctx.target.text + " := " + self.visit(ctx.value)

class Targets(calc_parser.CalcListener):
    def __init__(self):
        self.names = []

    def enterAssign(self, ctx):
        self.names.append(ctx.target.text)

tree = calc_parser.parse_prog("x = 1; y = x * 2;")
print(Printer().visit(tree))
calc_parser.walk(Targets(), tree)
```

To parse text cut from a larger file, such as an expression inside a string,
start the lexer at the text's position so tokens and errors report positions in
the enclosing file. The native flavor has `ExprLexAt(src, line, column)`, and
`ExprLexStopAtError(src, line, column)` for a caller that needs only the first
token recognition error: it stops there instead of lexing the rest;
`ExprLexWith(src, line, column, mode, stopAtError)` also starts in a lexer
mode (`ExprDefaultMode`, or `ExprMode<NAME>` per mode). Where a
token's `popMode` finds no saved mode, ANTLR's lexer panics; the native lexer
ends lexing with a located error instead (`Tokens.Stopped`). The
antlr flavor's lexer counts from its `Interpreter`'s `Line` and
`CharPositionInLine`, as ANTLR's lexer does. An entry rule that is not anchored
to EOF stops after its match: `Tree().Next` (native) or the stream's next token
(antlr flavor) is where it stopped, as in ANTLR.

To move a program from ANTLR's trees to the native tree step by step, generate
the antlr flavor with `-DnativePackage=<import path of the native package>`. It
then also writes `expr_galop_native.go`, whose `ExprToNative(root, stream, src)`
converts any tree of ANTLR's context types to the native tree;
`ExprToNativeContexts` also returns the ANTLR context of each native node, for
code that holds both trees while it moves:

```mermaid
flowchart LR
    A[ANTLR parser<br/>error-recovered tree] --> C[ExprToNative]
    B[galop antlr flavor] --> C
    C --> T[native tree]
    N[galop native flavor] --> T
```

On input native parsing accepts, the converted tree is the one native parsing
builds. On input with syntax errors it is ANTLR's error-recovered tree, with
error tokens, which an editor needs while a file is being typed (see
[design](docs/DESIGN.md#from-antlrs-tree-to-the-native-tree)); the native
flavor's `Parse<Rule>WithRecovery` builds the same tree without ANTLR.

### Rust

The Rust target writes the native flavor: a lexer module and a parser module
that need only `std`, for Rust 1.70 and later, with ANTLR's tokens, trees,
first error and error recovery, and the grammar's code run as ANTLR runs it.

**Getting started.** galop writes the modules into a crate's source tree
(`-visitor` adds the visitor; the listener comes by default):

```sh
galop -Dlanguage=Rust -visitor -o src Calc.g4   # src/calc_lexer.rs, src/calc_parser.rs
```

The crate needs no dependency, and the modules need nothing newer than Rust
1.70, which the crate may declare as its MSRV:

```toml
[package]
name = "calc"
version = "0.1.0"
edition = "2021"
rust-version = "1.70"
```

The crate declares the two modules side by side, as the parser module reads
the lexer module as `super::calc_lexer`. A binary that uses part of their
API allows `dead_code`, as for any generated module; a library declares them
`pub mod`. For [`Calc.g4`](differential/convert/grammars/Calc.g4):

```rust
// src/main.rs
#[allow(dead_code)]
mod calc_lexer;
#[allow(dead_code)]
mod calc_parser;

fn main() {
    match calc_parser::parse_prog("x = 1; print x * 2;") {
        Ok(tree) => println!("{}", tree.to_string_tree()),
        Err(e) => eprintln!("{e}"), // line 1:4 mismatched input ...
    }
}
```

To keep generated code out of the source tree, a `build.rs` runs galop into
`OUT_DIR`, and the crate includes the modules from there,
`mod calc_lexer { include!(concat!(env!("OUT_DIR"), "/calc_lexer.rs")); }`
and the same for `calc_parser`:

```rust
// build.rs
use std::process::Command;

fn main() {
    let out = std::env::var("OUT_DIR").unwrap();
    println!("cargo:rerun-if-changed=Calc.g4");
    let status = Command::new("galop")
        .args([
            "-Dlanguage=Rust",
            "-visitor",
            "-Xexact-output-dir",
            "-o",
            &out,
            "Calc.g4",
        ])
        .status()
        .expect("galop runs");
    assert!(status.success(), "galop failed");
}
```

With Bazel, rules_gala's `galop_parser` (rules_gala 0.7.0 and later) writes
the modules with `language = "Rust"`, and `rust_library` or `rust_binary`
takes them as sources. It runs galop 0.19.0 or later, registered as
[rules_gala's README](https://github.com/martianoff/rules-gala) describes:

```starlark
# BUILD.bazel
load("@rules_gala//galop:defs.bzl", "galop_parser")
load("@rules_rust//rust:defs.bzl", "rust_binary")

galop_parser(
    name = "calc_rs",
    galop_opts = ["-visitor"],
    grammar = "Calc.g4",
    language = "Rust",
)

rust_binary(
    name = "calc",
    srcs = [
        "calc.rs",
        ":calc_rs",
    ],
    crate_root = "calc.rs",
)
```

The modules are in a directory named after the target, so the crate root
declares them side by side in an inline module of that name:

```rust
// calc.rs
#[allow(dead_code)]
mod calc_rs {
    pub mod calc_lexer;
    pub mod calc_parser;
}

use calc_rs::calc_parser;

fn main() {
    match calc_parser::parse_prog("x = 1; print x * 2;") {
        Ok(tree) => println!("{}", tree.to_string_tree()),
        Err(e) => eprintln!("{e}"), // line 1:4 mismatched input ...
    }
}
```

For a parser grammar with `tokenVocab`, `token_vocab` names its lexer grammar,
and the target writes both modules; see [docs/api/bazel.md](docs/api/bazel.md).

**The API.** `lex` gives the tokens; `parse_<rule>` the tree or ANTLR's
first syntax error; `parse_<rule>_with_recovery` the tree ANTLR's error
recovery builds and every error it reports. A tree's nodes are `Copy`
handles, with a type per rule and labeled alternative carrying ANTLR's
getters (snake case, `stat_all()` for ANTLR's list `stat()`, token getters
as ANTLR names them, `ID()`), and labels; `typed()` gives a labeled rule's
alternative as an enum. With the modules declared as above (under Bazel,
brought into scope with `use calc_rs::{calc_lexer, calc_parser};`):

```rust
use calc_lexer::{lex, token};
use calc_parser::{parse_prog, parse_prog_with_recovery, ParseErrorKind, Stat};

fn main() {
    // Tokens: ANTLR's, the default channel's in `tokens`, ending with EOF,
    // with byte spans into the source and ANTLR's line and column.
    let toks = lex("x = 10;");
    assert_eq!(toks.tokens[2].kind, token::INT);
    assert_eq!(toks.text(2), "10");

    // A tree: Copy node handles, a type per rule and labeled alternative,
    // with ANTLR's getters (`stat_all()` is ANTLR's `stat()` list).
    let tree = parse_prog("x = 1; print x, 2;").unwrap();
    for stat in tree.root().stat_all() {
        match stat.typed() {
            Stat::Assign(a) => assert_eq!(a.target().unwrap().text(), "x"),
            Stat::Print(p) => assert_eq!(p.args().count(), 2),
            _ => {}
        }
    }

    // The first syntax error, as ANTLR reports it.
    let err = parse_prog("x = ;").unwrap_err();
    assert_eq!(err.kind, ParseErrorKind::InputMismatch);
    assert_eq!(
        err.to_string(),
        "line 1:4 mismatched input ';' expecting {'-', '(', ID, INT}"
    );

    // Recovery, as ANTLR's default error strategy recovers: every error it
    // reports, and the tree it builds, with its error nodes.
    let tree = parse_prog_with_recovery("x = ; print 1;");
    assert_eq!(tree.syntax_errors().len(), 1);
    println!("{}", tree.to_string_tree());
}
```

The listener has an `enter_` and `exit_` method per rule and labeled
alternative, which `walk` calls, and the visitor (`-visitor`) a `visit_`
method each, as ANTLR's generated listener and visitor have:

```rust
use calc_parser::{parse_prog, walk, AssignNode, CalcListener, CalcVisitor, ProgNode, Terminal};

// A listener: walk calls enter_ and exit_ per rule and labeled alternative.
struct Targets(Vec<String>);

impl<'t> CalcListener<'t> for Targets {
    fn enter_assign(&mut self, node: AssignNode<'t>) {
        self.0.push(node.target().unwrap().text().to_string());
    }
}

// A visitor (galop -visitor): visit calls visit_ per rule and labeled
// alternative, as ANTLR's generated visitor does.
struct Printer;

impl<'t> CalcVisitor<'t> for Printer {
    type Output = String;

    fn default_result(&mut self) -> String {
        String::new()
    }

    fn aggregate_result(&mut self, aggregate: String, next: String) -> String {
        aggregate + &next
    }

    fn visit_terminal(&mut self, terminal: Terminal<'t>) -> String {
        terminal.text().to_string()
    }

    fn visit_prog(&mut self, node: ProgNode<'t>) -> String {
        let stats: Vec<String> = node.stat_all().map(|s| self.visit(s.node())).collect();
        stats.join("\n")
    }

    fn visit_assign(&mut self, node: AssignNode<'t>) -> String {
        let value = self.visit(node.value().unwrap().node());
        format!("{} := {}", node.target().unwrap().text(), value)
    }
}

fn main() {
    let tree = parse_prog("x = 1; y = x * 2;").unwrap();
    let mut targets = Targets(Vec::new());
    walk(&mut targets, tree.root());
    assert_eq!(targets.0, ["x", "y"]);
    assert_eq!(Printer.visit(tree.root().node()), "x := 1\ny := x*2");
}
```

**Code in grammars.** The lexer runs the grammar's lexer actions and
predicates, its named actions and its `superClass`; the parser runs the
code in parser rules: actions, predicates, arguments, return values, locals,
`@init` and `@after`. The code is Rust: `$x` references mean what they mean
in ANTLR, and ANTLR's lexer and parser members are methods in Rust's style
(`self.lt(1)`, `self.la(1)`, `self.context()`, ...; see the design of
[lexer code](docs/DESIGN.md#lexer-code-in-the-rust-target) and [parser
code](docs/DESIGN.md#parser-code-in-the-rust-target)). The
`@parser::structmembers` are fields of the module's `Parser`, which a
program reads after the parse:

```antlr
// Sum.g4
grammar Sum;

@parser::structmembers {
    pub total: i64,
}

prog : (n=INT { self.total += i64::from($n.int); })+ EOF ;

INT : [0-9]+ ;
WS : [ \t\r\n]+ -> skip ;
```

```rust
use sum_parser::Parser;

fn main() {
    let mut parser = Parser::new(sum_lexer::lex("1 2 39"));
    let parsed = parser.parse_prog().unwrap();
    assert_eq!(parser.total, 42);
    println!("{}", parsed.tree.to_string_tree());
}
```

`differential/readme` builds and runs these snippets, and checks that the
README shows them as they are there. Where the Rust target differs from ANTLR,
in one list: [design](docs/DESIGN.md#where-the-rust-target-differs-from-antlr).
Its speed against ANTLR's Go runtime and against antlr4rust is in the
Rust tables at the top of this README.

### Bazel

[rules_gala](https://github.com/martianoff/rules-gala) provides
`galop_parser`, which runs galop on a `.g4` file and yields the generated Go
sources for a `go_library`, or with `language = "Rust"` the Rust modules for
a `rust_library` or `rust_binary` (see [Rust](#rust)). Its attributes are in
[docs/api/bazel.md](docs/api/bazel.md).

## Supported `.g4` syntax

- `grammar`, `lexer grammar`, `parser grammar` headers
- `options { ... }`, `tokens { ... }`, `channels { ... }`, `@name { ... }` and `@scope::name { ... }` actions
- `import A, B = C;`: imported grammars, merged as ANTLR merges them
- parser and lexer rules, `fragment` rules, alternatives with `# Label`
- rule and token references, quoted literals, `'a'..'z'` ranges, `[...]` sets, `.`, `~`
- `?` `*` `+` and their non-greedy forms `??` `*?` `+?`
- element labels `x=e` and `xs+=e`
- embedded actions `{...}` and predicates `{...}?`
- rule arguments, return values and locals (`r[int x] returns [int v] locals [int k]`,
  called as `r[$x + 1]`), the rule actions `@init` and `@after`, and attribute
  references in parser code (`$x`, `$v = e;`, `$ctx`, `$text`, `$start`,
  `$stop`, `$ID.text`, `$ID.int`, `$e.v`, `$e.text`, `$label`, `$list`,
  `$r::x`), with ANTLR's errors for references that resolve to nothing (57,
  63-67, 79, 80, 135); in both Go flavors and the Python and TypeScript
  native parsers (see [below](#code-in-parser-rules))
- element options on terminals, rule references, `.`, actions and predicates
  (`ID<x>`, `e<p=2>`, `{...}?<fail='msg'>`), with ANTLR's warnings 83 and 157;
  as in ANTLR, they do not change what the grammar matches
- lexer commands: `-> skip`, `-> channel(HIDDEN)`, `-> pushMode(X)`, ...
- `EOF` in lexer rules, matching the end of the input (`LINE : '//' ~[\n]* ('\n' | EOF) ;`)
- lexer modes: `mode NAME;` sections and the `mode(X)`, `pushMode(X)` and `popMode`
  commands, in the Go and Python lexers of both flavors
- embedded actions and predicates in lexer rules, and the lexer's named actions
  (`@lexer::header`, `@lexer::members`), in every target and flavor: the code is
  the target language's, run as ANTLR runs it, and the native lexers give it the
  members of ANTLR's lexer (`text`, `type`, `line`, `column`, `pushMode`, the
  input's `LA`, ...; see
  [design](docs/DESIGN.md#actions-and-predicates-in-lexer-rules))
- a lexer grammar's `superClass` option, in every target and flavor: the lexer extends
  the class, as ANTLR's does; in the `antlr` flavors the superclass may override
  `NextToken`/`nextToken` and the other lexer methods, and in the native flavors
  it adds members for the grammar's code (see
  [design](docs/DESIGN.md#a-lexers-superclass))
- the `caseInsensitive` option (ANTLR 4.10+), on a lexer or combined grammar
  (`options { caseInsensitive = true; }`) and on a lexer rule, overriding the
  grammar's (`ID options { caseInsensitive = false; } : [a-z]+ ;`), with ANTLR's
  meaning: literals, sets and ranges match letters in either case, token text
  keeps the input's case. It costs nothing at run time: the sets are expanded
  when galop generates the lexer. ANTLR's warnings 84 and 187 and, for other rule
  options, 83 are reported as ANTLR reports them (see
  [design](docs/DESIGN.md#the-caseinsensitive-option))
- Unicode property escapes in lexer sets, `\p{...}` and `\P{...}`, in every
  form ANTLR 4.13 accepts: general categories (`\p{Lu}`, `\p{Uppercase_Letter}`,
  `\p{L}`), scripts and blocks (`\p{Greek}`, `\p{Script=Latin}`,
  `\p{InBasic_Latin}`), binary properties (`\p{Emoji}`, `\p{White_Space}`,
  `\p{ID_Start}`), other enumerated properties (`\p{Line_Break=Alphabetic}`)
  and ANTLR's own sets (`\p{Extended_Pictographic}`,
  `\p{EmojiPresentation=EmojiDefault}`). The sets are ANTLR 4.13.1's exactly
  (Unicode 15.0), checked name by name against its table; an unknown name is
  ANTLR's error 156 (see [design](docs/DESIGN.md#unicode-property-escapes))

Not supported yet, and reported as errors rather than ignored: rule actions
other than `@init` and `@after`, `throws` and options and actions at the
start of a block (`( options {...} : ...)`; all three are ANTLR's error 169 in
a left-recursive rule), `catch` and `finally`, options at the start of an
alternative other than `<assoc=left|right>`, element options on a
left-recursive rule's call of itself at the start or end of an alternative
(where they change how ANTLR's rewrite reads it), and the target code
listed below.

### Code in parser rules

A grammar's code in parser rules (actions, rule arguments, return values,
locals, `@init`, `@after` and attribute references) is Go, and the Go target's
`antlr` flavor runs it as ANTLR's generated parser does: once, in ANTLR's
order, on valid input and on input with syntax errors. Attribute references
are translated as ANTLR's Go target translates them (`$e.v` is
`localctx.(*SContext).GetE().GetV()`), `localctx` itself has the rule's
context interface (`ISContext`) as its type, and the contexts are ANTLR's, so
the code and `@members` see what they see in ANTLR. Such a grammar is parsed by
galop's recovering parse alone, in ANTLR's default (LL) prediction mode,
since a second pass would run the code again; it is checked against ANTLR's
Go target on a grammar with each kind of reference
(`differential/attrs`), where it is about 15% slower than ANTLR, most of the
time going to the grammar's own code. The `Parse<Rule>` method stops at the
first syntax error, once the code before it has run.

The `native` flavor, the default, runs it the same way: the code is ANTLR's
Go translation of it, in a `<Grammar>Parser` type (`ExprParser`) with the
`@members`, ANTLR's constants and the parser methods code calls
(`p.GetTokenStream().LT(1)`, `GetCurrentToken`, `GetParserRuleContext`,
`NotifyErrorListeners`, `Precpred`, `GetInvokingContext`, ...), on contexts
shaped like ANTLR's (`IExprContext`, `AddContext`, with the getters `GetE`,
`AllID`, `Expr(i)`), whose runtime types are generated in the package with
the native prefix (`ExprParserRuleContext`, `ExprCommonToken`).
`NewExprParser(ExprLex(src)).Prog(args)` runs the code and returns the
rule's context; the parser's `Errors()` and `Root()` are the syntax errors
and the native tree, built in the same walk. `ParseProg(ts, args)` and
`ParseProgWithRecovery(ts, args)` return the native tree, as for a grammar
without code. It is checked against ANTLR's Go target on `differential/attrs`,
`differential/preds` and `differential/lexcode` (code in the lexer and the
parser): what the code sees, the contexts' tree, the native tree and every
error, on valid programs and thousands of mutants. Lex and parse, warm, one
goroutine (GOMAXPROCS=1), Go 1.23 on the machine above, the median of 21
rounds:

| Grammar with code | ANTLR 4.13.1, LL (default) | galop `antlr` flavor | galop `native` flavor |
|---|---:|---:|---:|
| Attrs.g4, the performance gate's 40 programs (179 KB), an action, `@init` or `@after` on every statement | 66 ms | 63 ms (1.05×) | 58 ms (1.14×) |

The actions format strings on every statement, which is most of the time on
both sides.

A grammar whose only code is embedded actions that cannot see the parser
(no predicates, attributes, `@init` or `@after`, no `p`, `localctx` or
`return` in them, and no parser type named in them or in the `@members`:
they only touch package state, such as the `@members`)
keeps the native parser's speed in `ParseProg(ts)` and
`ParseProgWithRecovery(ts)`: the parse logs the actions it passes, and once
it has succeeded runs them, each once, in ANTLR's order (see
[design](docs/DESIGN.md#code-in-parser-rules), "Deferred actions"). The
methods that return ANTLR's contexts run the code as above. Lex and parse,
warm, one goroutine, on the corpus copies of `gala.g4` and Milvus's
`Plan.g4` with one action added (`differential/deferred`):

| Grammar with one plain action | ANTLR 4.13.1, SLL | ANTLR 4.13.1, LL (default) | galop `native` flavor |
|---|---:|---:|---:|
| gala.g4, a count of top-level declarations, the GALA corpus (723 files) | 1,070 ms | about 24 s | 70 ms (15×) |
| Plan.g4, a count of field names, Milvus's 1,613 expressions | 51 ms | 97 ms | 2.2 ms (23×) |

A parser's `superClass` option works in the native flavor as in ANTLR's
Go target: the parser type embeds the superclass, which embeds galop's base
parser (`*ExprBaseParser`) where ANTLR's embeds `*antlr.BaseParser`, and the
code calls its methods. A superclass written for ANTLR ports by changing
that embedded type and dropping its constructor; its methods compile
unchanged (see [design](docs/DESIGN.md#code-in-parser-rules), "A parser's
superclass", for the PostgreSQL grammar's). The contextSuperClass and
TokenLabelType options are rejected in the native flavor, since the types
they name extend ANTLR's runtime (see
[design](docs/DESIGN.md#code-in-parser-rules)).

Semantic predicates (`{...}?`, with `<fail=...>`) decide alternatives
where ANTLR's prediction evaluates them: at the decision, at the input
position where it starts, in SLL and full-context prediction alike, with
ANTLR's rules for which predicates prediction sees (none past an action, and
one that reads `$` attributes only in the decision's own rule invocation). A
predicate the parse then fails reports ANTLR's `rule r failed predicate:
{...}?` or the fail option's message. In the `antlr` flavor the predicates
are ANTLR's translation of the code, and prediction calls ANTLR's own
`Sempred`; this is checked against ANTLR's Go target on
`differential/preds`, a grammar whose predicates read members, the next
tokens, attributes and state that actions change. The `native` flavor runs
the same grammar as a code grammar, as above. In a grammar whose only code is
predicates that read no attribute, it runs a predicate's text as Go in the
generated package, with `p` the native parser, and checks the same on a
grammar whose predicates read package state; it evaluates such a predicate
again when it parses input with a syntax error a second time, so those
predicates should have no side effects. A grammar with predicates gets no
converter (`nativePackage`), which picks alternatives without evaluating
them.

A parse of a grammar with predicates starts with a pass in SLL mode, as one
without does, when its entry rule ends with EOF and the grammar runs no code
but predicates (in the `antlr` flavor; in the `native` flavor, predicates
that read no attribute): it
takes ANTLR's LL tree, and LL mode parses only input that pass fails on (see
[design](docs/DESIGN.md#semantic-predicates)). ANTLR's default LL mode
settles such grammars with full-context prediction on most statements, and
its SLL-then-LL route, the fastest it offers, can give another tree. Lex and
parse, warm, one goroutine, Go 1.25 on the machine above:

| Grammar with predicates, `antlr` flavor | ANTLR 4.13.1, LL (default) | ANTLR, SLL then LL | galop before | galop |
|---|---:|---:|---:|---:|
| Flow.g4, the performance gate's 40 programs (137 KB) | 602 ms | 48 ms | 92 ms | 37 ms (1.3×) |
| Synnax's Arc grammar, its 58 test programs joined and repeated 20 times (one 52 KB input) | 175 ms | 8.7 ms | 21 ms | 7.7 ms (1.1×) |

Speed-ups are against SLL then LL; "galop before" walked in LL mode from
the start. Flow.g4's from `bazel run -c opt //differential/flow:flow_test --
-test.run='^$' -test.bench=.`; Arc's from a harness over synnax's grammar and
test programs, which are not in this repository.

The native Python parser runs a grammar's code as ANTLR's Python3 target
does: the code is ANTLR's Python translation of it (`$e.v` is
`localctx._e.v`, `$ID.text` is `(None if localctx._ID is None else
localctx._ID.text)`), in a `<Grammar>Parser` class that holds the
`@members`, ANTLR's constants and the context classes (`ExprContext`,
`AddContext`), built as ANTLR's runtime builds them, with the `@header` at
the top of the module. The actions of one rule invocation share local
variables, as in ANTLR's rule method. The parser members the code calls are
there (`self._input` with `LT`, `LA`, `tokens`, `getText` and the hidden
tokens, `self._ctx`, `self.state`, `getCurrentToken`,
`notifyErrorListeners`, `precpred`, `getInvokingContext`, ...), with
ANTLR's `Token`. Predicates are evaluated where ANTLR's Python runtime
evaluates them. `ExprParser(tokens).parse_prog(*args)` runs the code and
returns the tree's root (`parser.result` is ANTLR's context); a module
function `parse_prog(tokens, *args)` does the same with a new parser. It is
checked against ANTLR's Python3 target on a grammar with every kind of
reference and predicate (`differential/python/Code.g4`): what the actions
see, the contexts with their attributes and labels, and every error, on
valid programs and 3,000 mutants. Such a grammar is parsed in LL mode,
ANTLR's default, by galop's recovering parse alone; on `Code.g4`, whose actions format
strings, it takes about 25% less time than ANTLR's Python parser (260 ms to
340 ms for 50 KB). The superClass,
contextSuperClass and TokenLabelType options are rejected, since their
classes extend ANTLR's runtime (see
[design](docs/DESIGN.md#code-in-parser-rules)).

The native TypeScript parser runs a grammar's code as ANTLR's TypeScript
target does, on its `antlr4` runtime: the code is ANTLR's TypeScript
translation of it (`$e.v` is `localctx._e.v`, `$ID.text` is
`(localctx._ID != null ? localctx._ID.text : undefined)`), in a
`<Grammar>Parser` class that holds the `@members` and ANTLR's constants,
with the `@header` at the top of the module; the contexts are classes named
and declared as ANTLR's (`ExprContext`, `AddContext`), built as ANTLR's
runtime builds them; and the parser members the code calls are there
(`this._input` with `LT`, `LA`, `getText` and the hidden tokens,
`this._ctx`, `this.state`, `getCurrentToken`, `notifyErrorListeners`,
`precpred`, `getInvokingContext`, ...), with ANTLR's `Token` and `Interval`.
A local variable one action declares is in scope in the code after it, and
the code names the rule's arguments bare, as in ANTLR's rule method; such a
local named inside a function or a class, or declared with `var`, is error
505 (see [design](docs/DESIGN.md#code-in-parser-rules)).
Predicates are evaluated where ANTLR's JavaScript runtime evaluates them.
`new ExprParser(tokens).parseProg(args)` runs the code and returns the
tree's root (`parser.result` is ANTLR's context); a module function
`parseProg(tokens, args)` does the same with a new parser. It is checked
against ANTLR's TypeScript target on a grammar with every kind of reference
and predicate (`differential/typescript/Code.g4`): what the actions see, the
contexts with their attributes and labels, and every error, on valid
programs and 3,000 mutants; Quint's grammar, whose actions report errors
through `notifyErrorListeners`, gives ANTLR's contexts and errors on Quint's
220 specifications and 1,200 mutants of them (`quint_code_test`). Such a
grammar is parsed by galop's recovering parse, in LL mode, ANTLR's default,
or where that is exact after an SLL pass, so that the tree, the errors and
what the code does are LL mode's: a grammar whose only code is predicates
parses in SLL mode first, and one with code but no predicate is first
parsed in SLL mode without its code, which then runs in a parse that takes
the same answers (see [design](docs/DESIGN.md#code-in-parser-rules)). On
`Code.g4`, which has actions and predicates and whose actions format
strings, the parse takes about 20% longer than ANTLR's parser in its
default mode (40 ms to 34 ms for 50 KB). On Quint's specifications it takes
0.3 s, against 2.1 s for ANTLR's SLL-then-LL route on `antlr4` (1.5 s on
antlr4ng) and 16 s for its default mode, which Quint uses; ANTLR's SLL mode
alone, which does not promise the LL tree, takes 0.2 s. The superClass, contextSuperClass and
TokenLabelType options are rejected, since their classes extend ANTLR's
runtime (see [design](docs/DESIGN.md#code-in-parser-rules)).

The native Java parser runs a grammar's code as ANTLR's Java target does:
the code is ANTLR's Java translation of it (`$e.v` is
`((SContext)_localctx).e.v`, `$ID.text` is
`(((SContext)_localctx).ID!=null?((SContext)_localctx).ID.getText():null)`),
in the `<Grammar>Parser` class, which holds the `@members`, ANTLR's
constants and the context classes (`ExprContext`, `AddContext`), built as
ANTLR's runtime builds them, with the `@header` after the package line.
The parser members the code calls are there (`_input` with `LT`, `LA`,
`get`, `getText` and the hidden tokens, `_ctx`, `getState()`,
`getCurrentToken`, `notifyErrorListeners`, `precpred`,
`getInvokingContext`, ...), with ANTLR's `Token`. Predicates are evaluated
where ANTLR's Java runtime evaluates them. `new
ExprParser(tokens).parseProg(args)` runs the code and returns the tree's
root (`parser.result` is ANTLR's context); the static `parseProg(tokens,
args)` does the same with a new parser. It is checked against ANTLR's Java
target on a grammar with every kind of reference and predicate
(`differential/java/Code.g4`): what the actions see, the contexts with
their attributes and labels, and every error, on valid programs and 3,000
mutants. Such a grammar is parsed in LL mode, ANTLR's default, by galop's
recovering parse alone. The superClass, contextSuperClass and
TokenLabelType options are rejected, since their classes extend ANTLR's
runtime, and so are a few names. A local variable one action declares is
in scope in the code after it, and the code may name the rule's arguments
bare, as in ANTLR's rule method; galop keeps such locals in a field, so it
rejects one that a lambda or a class body names, or that is declared with
`var` (see [design](docs/DESIGN.md#code-in-parser-rules)).

Elsewhere galop rejects the grammar, with a message naming the rules:

| Target | Actions | Arguments, return values, locals, `@init`, `@after`, `$` references | Predicates |
|---|---|---|---|
| Go, `antlr` flavor | yes | yes | yes |
| Go, `native` flavor | yes | yes | yes |
| Python, `antlr` flavor | ANTLR's own parser runs the grammar | same | same |
| Python, native | yes | yes | yes |
| TypeScript, native | yes | yes | yes |
| TypeScript, `antlr` flavor | ANTLR's own parser runs the grammar | same | same |
| Java, native | yes | yes | yes |
| Java, `antlr` flavor | ANTLR's own parser runs the grammar | same | same |

Each module galop generates names which of these it lacks; the native
Python or TypeScript parser module of a grammar with code it rejects only
raises an error when loaded, and generation and `-check` say so (warning
509); the native Java target rejects such a grammar (error 505).
A left-recursive rule cannot declare arguments in any target: ANTLR
rejects it (error 169), and so does `-check`, which also reports ANTLR's
errors for conflicting names (69-76, 136-143).

Directly left-recursive rules (`e : e '+' e | INT`) are rewritten into a
precedence loop as ANTLR rewrites them, which `-report` shows, and both flavors
generate them, error recovery and the converter included (see
[design](docs/DESIGN.md#left-recursive-rules)). They are checked against ANTLR on
a grammar with each shape of alternative and on Milvus's, CEL's, SigNoz's and
Grule's grammars. Mutually left-recursive rules are an error, as in
ANTLR (error 119), and so is a left-recursive rule with no other alternative
(147), and so is one with an argument list (`e[int d] : e '+' e | INT`) or
with no binary or suffix alternative (`e : e | INT`), which ANTLR's rewrite
does not take (169), and one whose loop can match the empty string
(`e : e INT? | INT`, 148), and so is a left-recursive rule with `throws` or
with a block that has options or an action (169), which galop does not
support in other rules (error 500, see
[design](docs/DESIGN.md#left-recursive-rules)).

## Development

See [AGENTS.md](AGENTS.md) for the project rules and [CONTRIBUTING.md](CONTRIBUTING.md)
for the workflow.

```sh
gala test                                        # unit tests
gala build -o galop ./cmd/galop                  # the CLI
./galop -check -roundtrip testdata/grammars/*.g4 # the grammar corpus
bazel test //...                                 # the same suite under Bazel
bazel run //differential/cmd/perfgate            # the performance gate (docs/FUZZ_AND_PERF.md)
bazel run //differential/python:perfgate         # the same gate on the Python parsers
bazel run -c opt //differential/typescript:bench  # the TypeScript timing table
bazel run //differential/typescript:perfgate     # the same gate on the TypeScript parsers
bazel run //differential/java:perfgate           # the same gate on the Java lexers
bazel run //differential/rust:perfgate           # the same gate on the Rust lexers and parsers
bazel run //differential/rust:vs_antlr4rust      # the Rust parsers against antlr4rust's
```

## License

[Apache 2.0](LICENSE), with an exception for the code galop generates: the lexers,
parsers, listeners, visitors and converters it writes from your grammar are yours to
use under any terms, with or without attribution (see the end of [LICENSE](LICENSE)).
The corpus grammars in `testdata/grammars` are other projects' files under their own
licenses; see [their notices](testdata/grammars/NOTICE.md).
