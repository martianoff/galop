# Differential harness

A Go harness that runs ANTLR 4.13.1's own Go parser for
[`gala.g4`](../testdata/grammars/gala.g4) over the GALA compiler's sources, so a
galop-generated parser can be checked against it tree for tree and timed against it.

ANTLR runs the way the GALA compiler runs it: the same token stream (GALA's line-break
rule re-types some tokens to `NL_LPAREN`, `NL_STAR` and `NL_AMP`; see
[`gala/newline.go`](gala/newline.go), ported from GALA 0.92.1), the same SLL-then-LL
strategy, and per-parse prediction-context caches so files parse in parallel safely.

It is plain Go built with Bazel only: the reference parser is generated from `gala.g4`
at build time, never checked in. `go.mod` here exists for Bazel's `go_deps`.

## Layout

| Path | What |
|------|------|
| `antlrgala/` | ANTLR's generated parser (`-package antlrgala`), galop's `antlr` flavor next to it, and `SameTypes`, the hook for parsers that build the same tree types |
| `nativegala/` | galop's `native` flavor for `gala.g4` (`-package nativegala`, no ANTLR dependency) and GALA's line-break rule ported to its token list |
| `gala/` | `Tokens`, `ParseANTLR`, the `Parser` type and the parser registry |
| `corpus/` | Loading input: the Bazel corpus manifest, a directory, files, or `galop-sample` output |
| `diff/` | Parallel tree comparison; the corpus tests (both flavors) and `testing.B` benchmarks |
| `nativetokens/` | The native flavor for `gala.g4` generated with `-Xno-brackets`; the mutation tests require it to agree with `nativegala/` |
| `mutate/` | The token-level mutants the tests and the fuzz runs use |
| `measure/` | Timing helpers shared by `cmd/bench` and `cmd/perfgate` |
| `errors/`, `repair/` | Test grammars (`Errors.g4`, `Repair.g4`) with both flavors and ANTLR's parser, checked against ANTLR (below) |
| `calls/` | `Calls.g4`, a small grammar for programs that call rule methods more than once on one parser: the antlr flavors of Go, Python, TypeScript and Java against ANTLR's parsers, also after a reset or with a new token stream or error strategy between the calls |
| `operators/` | `Operators.g4`, left-recursive rules whose operators start with the same rule, and a generator of random ones (`random/`) |
| `tails/` | `Tails.g4`, a grammar whose alternatives end in a call, after another call or with no call before, or in a token, and a left-recursive rule that recovers at the input's start: both flavors against ANTLR's Go parser (below) |
| `reuse/` | `Reuse.g4`, a grammar whose entry rules end without EOF where the answer depends on which sets of configurations are one DFA state: both Go flavors against ANTLR's Go parser in a fresh process |
| `attrs/` | `Attrs.g4`, a grammar with rule arguments, return values, locals, `@init`, `@after`, actions and attribute references: both flavors against ANTLR's Go parser (below), and `workload/`, the performance gate's `attrs` input |
| `preds/` | `Preds.g4`, a grammar with semantic predicates, `Gate.g4`, one with side-effect-free predicates, and `Flip.g4`, whose predicates change value under the same call stack: the antlr and native flavors against ANTLR's Go parser (below) |
| `codereads/` | `Reads.g4`, a grammar whose code reads tokens ahead of the parse: where both Go flavors report the lexer's errors among the parser's, against ANTLR's Go parser |
| `returns/` | `Returns.g4`, where prediction returns from a call of a left-recursive rule into an outer one: both Go flavors against the trees ANTLR's Java parser builds, as ANTLR's Go parser rejects some of the inputs (`returns_trees.txt`, for Rust too), and `returns_inputs.txt` for the other targets |
| `irreducible/` | `Loops.g4`, a grammar whose static lookahead has loops entered at more than one state, which some Go releases compile wrongly when written with `goto`: the fail-fast parse functions of both Go flavors against ANTLR's Go parser, and `loops_inputs.txt` for the other targets |
| `predpaths/` | `Paths.g4`, a grammar where paths past an action and paths without one leave a rule at the same place, which decides the semantic predicates prediction collects: both Go flavors against ANTLR's Go parser |
| `codepass/` | `Pass.g4`, a grammar whose code runs in some statements only: the native flavor's first pass, which runs none of it, against ANTLR's Go parser, and `workload/`, the performance gate's `codepass` input |
| `lexcode/` | `LexCode.g4`, a grammar with code in its lexer and its parser rules, and `Order.g4`, which shows when lexer actions run: the native flavor against ANTLR's Go parser (below) |
| `deferred/` | `gala.g4` with `{ Decls++ }` and Milvus's `Plan.g4` with `{ Names++ }`, derived at build time from the corpus copies: the native flavor, which defers these actions, against ANTLR's Go parser (below), and the performance gate's `gala-actions` and `plan-actions` inputs |
| `parserbase/` | `Pg.g4`, a grammar with a parser superclass shaped like the PostgreSQL grammar's (`antlr/base.go`, and its port to the native flavor `native/base.go`): the native flavor against ANTLR's Go parser (below) |
| `csharp/` | grammars-v4's C# grammar (`csharp/v8-spec`), its Go superclasses and examples, verbatim under `upstream/` (see [`csharp/NOTICE.md`](csharp/NOTICE.md)): the antlr flavor's parser against ANTLR's Go parser (below) |
| `postgres/` | grammars-v4's PostgreSQL grammar, its Go superclasses and 27 of its examples, verbatim under `upstream/` (see [`postgres/NOTICE.md`](postgres/NOTICE.md)): galop's antlr-flavor lexer and parser against ANTLR's Go ones, and the routes the performance gate times on them |
| `rulenames/` | `Names.g4`, whose rules are named like methods of the parsers' runtimes (`root`, `errors`, `getNumberOfSyntaxErrors`) and like the types the parsers embed (`namesParser`, `namesBaseParser`): both Go flavors against ANTLR's Go parser (below) |
| `more/` | A split test grammar (`MoreLexer.g4`, `MoreParser.g4`) whose lexer can end the input inside a `more` token, when ANTLR's EOF token holds that token's text: both Go flavors against ANTLR's Go parser here, and the Python and TypeScript targets in `python/` and `typescript/` |
| `caseless/` | `Caseless.g4`, a grammar written for a stream whose `LA` changes the input's case (ANTLR's `CaseChangingStream`): the antlr flavor's lexer and parser against ANTLR's Go ones, read through such streams; the `caseless_test`s of `python/`, `java/` and `typescript/` do the same for those targets' lexers |
| `streams/` | Character streams that change what `LA` returns or the text a token gets, which the Go lexer tests read their inputs through (`python/streams.py`, `java/Streams.java` and `typescript/streams.mjs` for the other targets) |
| `caseinsensitive/` | Lexer grammars with the `caseInsensitive` option: a test grammar (`CaseInsensitive.g4`) and the corpus's `SQLiteLexer.g4`, with inputs in mixed case (`caseinsensitive_inputs.txt`, `sqlite_inputs.txt`): both Go flavors against ANTLR's Go lexer here, and the Python and TypeScript lexers on the same inputs in `python/` and `typescript/` |
| `milvus/` | Milvus's filter expressions (`exprs.json`, below) parsed by galop's native flavor of Milvus's `Plan.g4`, by ANTLR out of the box and by ANTLR as Milvus drives it: the performance gate's `milvus` input, and a test that galop builds ANTLR's tree for each |
| `convert/` | For each test grammar and each corpus grammar with left-recursive rules: ANTLR's parser, both flavors and the converter, checked against each other (see [FUZZ_AND_PERF.md](../docs/FUZZ_AND_PERF.md)) |
| `lexdiff/` | galop's generated lexers (both flavors) against ANTLR's, token by token over the corpus; lexer benchmarks |
| `literals/` | `Lit.g4`, whose literals ANTLR's code generators escape in their names (`'\\'`, `'é'`, `'\u00e9x'`): both Go flavors' literal names and syntax errors against ANTLR's (below); the Python and TypeScript tests use it too |
| `python/` | galop's Python lexers and parsers, both flavors, against ANTLR's Python runtime (hermetic Python 3.12, `antlr4-python3-runtime` 4.13.1, and 4.7.2 for the antlr flavor on the oldest runtime it supports, the `_4_7_2` tests): the corpus and test grammars, `Commands.g4` for lexer commands, `Code.g4` for code in parser rules (what its actions see, the contexts and the errors, on `code_programs.txt` and 3,000 mutants, `code_test.py`), `states_test.py` for the numbers galop gives ANTLR's parser states, the GALA corpus, `bench`, the Python timing table, and `perfgate`, the Python performance gate (against `perf/python_baseline.json`) |
| `typescript/` | galop's TypeScript lexers and parsers, both flavors, against ANTLR's TypeScript target on the `antlr4` runtime (4.13.2), with a hermetic Node.js (`rules_nodejs`) and the TypeScript compiler fetched from npm: the native flavor in `<name>_test` (`parser_test.mjs`), the antlr flavor against ANTLR's lexer, parser, listener and visitor in `<name>_antlr_test` (`antlr_parser_test.mjs`); SigNoz's filter grammar, the corpus and test grammars, the lexer grammars `Commands.g4` and `Modes.g4` (`lexer_test.mjs`, both flavors' lexers), `Neg.g4` (the known `~` set difference, see DESIGN), `Globals.g4` (tokens named like JavaScript globals), `Reserved.g4` (rules named like reserved words, collected by list labels), `TsPreds.g4` (only predicates for code: an SLL walk first, `tspreds_test`) and, for the native flavor, `Code.g4` (code in parser rules: what its actions see, the contexts and the errors, on `code_programs.txt` and 3,000 mutants, `code_test.mjs`), the GALA corpus, Quint's grammar without its code on Quint's specifications and mutants of them, and with its code (`quint_code_test`, `code_test.mjs`); `bench`, the TypeScript timing table, against `antlr4` and antlr4ng, and `perfgate`, the TypeScript performance gate |
| `java/` | galop's native Java lexers and parsers, and its antlr-flavor Java lexers and parsers, against ANTLR's Java lexers and parsers on ANTLR's Java runtime (4.13.2, from Maven), with rules_java's JDK: tokens (`TokensTest.java`, both flavors' lexers, the antlr flavor's with start and stop indexes, its constants, names and vocabulary) for the corpus and test grammars on galop-sample's sentences and mutants, the lexer grammars on their inputs and the GALA corpus; trees, the first syntax error, error recovery on every input (the recovered tree and every error) and the typed API (`ParserTest.java`) for the grammars the TypeScript parsers are checked on, the split grammars, `Globals.g4` (tokens named like the Java types the classes use, rules like `Node`'s methods), `Expected.g4` (the expected tokens the Java runtime reports after a sync that noted its state), `Literals.g4` (literal names with escapes) and the GALA corpus; the antlr flavor's lexer and parser against ANTLR's lexer, parser, listener and visitor on the same grammars and inputs (`AntlrParserTest.java`, `<grammar>_parser_antlr_test`: parse listener events and errors, every context, the walks and visits, `BailErrorStrategy`, the class's declarations), also for `JavaCodeParser.g4` behind a lexer with code and a superclass (`JavaCodeLexer.g4`) and for `Code.g4`, whose parser rules have code, so that the flavor's parser is ANTLR's; both flavors' lexers of grammars with code against ANTLR's (`ActionsTest.java`), and the native lexer of grammars-v4's `PlSqlLexer.g4` with a native superclass (`plsql_native_test`); `perfgate`, the Java performance gate, both flavors |
| `rust/` | galop's Rust lexers and parsers against ANTLR's Go lexers and parsers on ANTLR's Go runtime, with rules_rust's Rust toolchain. Lexers (`rustlex/rustlex.go` over a `dump.rs` program per lexer): tokens with their spans, errors, the vocabulary, lexing that stops at the first error and lexing from another line and column, for the corpus and test grammars on galop-sample's sentences and mutants, the lexer grammars on their inputs and the GALA corpus. Parsers (`rustparse/rustparse.go` over a dump program `rustapi` writes for each parser, `<grammar>_parser_test`): trees, every node's position, parent and text, every getter of ANTLR's contexts, walks and visits, and the first syntax error in a fresh process, for the grammars the Java parsers are checked on and the GALA corpus; and, parsing every input with error recovery against ANTLR's default error strategy, every syntax error in order and the recovered tree, error nodes included. Each crate is linted by Clippy (`<grammar>_clippy`) and checked with `rustfmt --check`; `api_test.rs`, what ANTLR's lexer has no counterpart for (input too large for `u32` positions, `popMode` with no saved mode); `parser_api_test.rs`, what the comparison of the parsers cannot reach (tokens without EOF parsed with recovery, the tokens recovery skips or makes up); `perfgate`, the Rust performance gate, and `vs_antlr4rust`, the comparison with antlr4rust |
| `readme/` | The README's Rust snippets as files, built and run: the getting-started program, the API tour, the listener and visitor, a grammar with code (`Sum.g4`), `build.rs`, and the README's Bazel example, rules_gala's `galop_parser` with `language = "Rust"` and its crate root `calc.rs`, run with galop built from this checkout as rules_gala's galop toolchain; `readme_test` checks that the README's blocks are these files and runs the programs |
| `antlr4rust/` | antlr4rust's parsers of `FilterQuery.g4` and `gala.g4` (its fork of ANTLR 4.8's tool, fetched from its GitHub release, and the `antlr-rust` crates, pinned by `Cargo.lock`): `agree_test`, their trees against galop's Rust parsers' on SigNoz's expressions and the GALA corpus; the `bench` and `dump` programs `vs_antlr4rust` runs; `rename`, which renames rules named like Rust keywords in the copy of a grammar the tool is given (see [DESIGN.md](../docs/DESIGN.md#against-antlr4rust)) |
| `signoz/` | SigNoz's filter expressions (`exprs.json`, below), the TypeScript benchmark's input for `FilterQuery.g4` |
| `quint/` | Quint's grammar and every Quint specification in its repository (below), `plain/Quint.g4`, the grammar with its code stripped out at build time, and `quintError.js`, a stand-in for the module the grammar's `@header` imports: the TypeScript differential tests' and performance gate's `quint` inputs |
| `graphql/` | graphql-java's grammar and four of its test documents (below), and a stand-in for the exception its lexer code throws: the Java performance gate's `graphql` inputs |
| `cmd/treedump` | Print each file's tree (ANTLR's `ToStringTree`) |
| `cmd/difftest` | Compare two parsers over a corpus; exit 1 on any mismatch |
| `cmd/bench` | Lexer and parser timings, warm and in a fresh process |
| `cmd/perfgate` | The performance gate: counters and time ratios against `perf/baseline.json` (see [FUZZ_AND_PERF.md](../docs/FUZZ_AND_PERF.md)) |
| `cmd/genalloc` | Runs galop's generator in-process and prints what it allocated: the performance gate's generation memory counter |
| `cmd/perfjudge` | Judges a report another gate measured (the Python gate's) against a baseline, with the Go gate's rules |
| `perf/` | The gates' rules and their checked-in baselines (`baseline.json`, `python_baseline.json`), the pinned galop-sample inputs of the Go and Python gates (`samples.txt`, `python_*_samples.txt`), and the guard grammars the Go gate times generating (`grammars/`) |

## The corpus

Every `.gala` file of [martianoff/gala](https://github.com/martianoff/gala) at release
0.92.1, the release `gala.g4` was copied from: 723 files, 1.8 MB. Bazel fetches the
release archive (pinned by sha256 in `MODULE.bazel`); `//differential:corpus` lists it.

One file, `examples/slice_type_param.gala`, is not valid under `gala.g4` (GALA's own
tests skip it too). The tests list it explicitly.

The **held-out corpus** is GALA code galop was not tuned on: every `.gala` file of
[gala-team](https://github.com/martianoff/gala-team),
[gala-tui](https://github.com/martianoff/gala-tui) and
[gala-server](https://github.com/martianoff/gala-server) at pinned commits of their
default branches (247 files, 3.6 MB; `//differential:heldout`). ANTLR accepts all of
them. Its two largest files need ANTLR's LL stage, so they exercise the repair of a
failed SLL parse (see [DESIGN.md](../docs/DESIGN.md#repairing-a-failed-sll-parse)).

## Running

```sh
bazel test //differential/...                       # the corpus tests
bazel run //differential/cmd/difftest               # antlr-lenient vs antlr-ll over the corpus
bazel run //differential/cmd/difftest -- -a antlr-sll -b antlr-ll
bazel run //differential/cmd/treedump -- -parser antlr-ll path/to/file.gala
bazel run -c opt //differential/cmd/bench           # timing table (Markdown)
bazel run -c opt //differential/python:bench       # Python timing table (Markdown)
bazel run -c opt //differential/typescript:bench   # TypeScript timing table (Markdown)
bazel run //differential/cmd/perfgate               # the performance gate (report only)
bazel run //differential/python:perfgate            # the Python performance gate (report only)
bazel run //differential/java:perfgate              # the Java performance gate (report only)
bazel run //differential/rust:perfgate              # the Rust performance gate (report only)
bazel run -c opt //differential/diff:diff_test -- -test.run='^$' -test.bench=. -test.benchmem
bazel test //differential/lexdiff:lexdiff_test         # galop's lexer vs ANTLR's, token by token
```

Every tool reads the Bazel corpus by default. `-dir <dir>` or file arguments point it at
other input instead, relative to the directory you ran `bazel run` from.

Parsers, selected by name with `-a`, `-b` and `-parser`:

| Name | What |
|------|------|
| `antlr-lenient` | The GALA compiler's strategy: SLL, then LL from the start on a syntax error |
| `antlr-sll` | SLL prediction only |
| `antlr-ll` | Full-context LL prediction only |

## What the tests check

- galop's generated lexer (`antlrgala.NewgalaGalopLexer`, built from `gala.g4` by
  the galop CLI) gives ANTLR's tokens, errors and stream positions on every corpus
  file, on mutated copies (truncated, with stray characters) and on nested
  interpolations past its static DFA depth. The native flavor's lexer
  (`nativegala.GalaLex`) gives the same tokens, every channel, and errors on the
  same inputs.
- galop's antlr flavor builds ANTLR's tree on every file ANTLR accepts and
  rejects the one it rejects (`TestGalopMatchesANTLR`).
- The native flavor, with GALA's line-break rule on its token list, matches ANTLR
  on every file (`TestNativeMatchesANTLR`): every token, on and off the default
  channel; node for node the rule, the labeled alternative, the first and last
  token and the children; and the typed accessors of a few rules. On prefixes of
  the corpus files it agrees with ANTLR on whether the input parses and on the
  tree when it does (`TestNativeMutations`).
- `antlr-lenient` and `antlr-ll` build the same tree for all 723 files, error-recovered
  trees included, so either one is the reference.
- Where SLL alone builds a tree without a syntax error, it is LL's tree. SLL rejects 15
  files that LL accepts; those are the decisions that need full-context prediction, and
  the test logs them.
- LL accepts every corpus file but the one listed above.
- `heldout_test` runs the two flavors' acceptance tests above on the held-out corpus.
- On mutated corpus files (a token dropped or doubled, stray text, or a statement
  added whose decisions need full-context prediction), both flavors agree with
  ANTLR on whether the input parses and on the tree, and on rejected input give
  the same error, at the same place, as the whole-input LL rerun
  (`TestMutations`; 200 mutants
  per corpus in `diff_test` and `heldout_test`, `-mutants` and `-mutant_seed` for
  more). `mutations_large_test` and `heldout_mutations_large_test` (tagged
  `manual`) check 20,000 and 10,000; CI runs them on pushes to `main`.
- On mutated corpus files that ANTLR rejects, both flavors report ANTLR's first
  syntax error, as the GALA compiler gets it (SLL, then LL after an error): the
  same message at the same line and column (`TestSyntaxErrors`; 200 rejected
  mutants per corpus, `-error_mutants` for more; the large runs check 5,000 and
  3,000).
- `//differential/repair:repair_test` checks both flavors against ANTLR on
  [`repair/Repair.g4`](repair/Repair.g4), a grammar whose SLL prediction fails
  where LL prediction finds the parse: through the static automaton, through
  runtime prediction past deep nesting, several times in one input, with no
  viable alternative, and for an entry rule without EOF. On rejected inputs it
  also checks ANTLR's first error.
- `//differential/tails:tails_test` checks both flavors against ANTLR on
  [`tails/Tails.g4`](tails/Tails.g4), whose alternatives end in calls that
  ANTLR's ATN factory returns to the block's end, or, after another call, not:
  full-context prediction must stop where ANTLR's does, with the same errors
  and trees, on fixed inputs and on mutants. Its entry `s4` has alternatives
  that end in a token, which lead to the block's end as well; the other
  targets check it on `tails/ends_inputs.txt`. Its entry `s3` checks the antlr
  flavor's recovery when a left-recursive rule's loop goes on before any
  token was read.
- `generated_test` and `generated_deep_test` run `TestGeneratedMatchesANTLR`, `TestMutations` and
  `TestSyntaxErrors` on random sentences of `gala.g4` that `galop-sample` generated with a
  fixed seed (`//differential:samples`, `:samples_deep`): valid code no corpus has, and
  mutated copies of it. Both flavors must give ANTLR's verdict, ANTLR's tree on accepted
  input and ANTLR's first error on rejected input. `generated_large_1_test` to `_4_test`
  (tagged `manual`) check 4,000 sentences and 10,000 mutants in four processes; CI runs it on pushes to `main`. See
  [FUZZ_AND_PERF.md](../docs/FUZZ_AND_PERF.md).
- `//differential/errors:errors_test` checks both flavors' syntax errors against
  ANTLR's on mutations of programs in [`errors/Errors.g4`](errors/Errors.g4), a
  grammar galop decides without runtime prediction.
- `//differential/literals:literals_test` checks both flavors' literal names
  for [`literals/Lit.g4`](literals/Lit.g4) against ANTLR's lexer's and
  parser's, and their syntax errors, whose "expecting" shows the names, on
  every sequence of up to three tokens.
- `//differential/attrs:attrs_test` checks that the antlr flavor runs the code
  of [`attrs/Attrs.g4`](attrs/Attrs.g4) as ANTLR's Go parser does: what each
  action sees, in order, the tree, the start rule's return value and the
  syntax errors, on valid programs and on mutants, and what `ParseProg` runs
  before its first error. `BenchmarkANTLR` and `BenchmarkGalop` time both.
  It checks the native flavor the same way, on valid programs and 3,000
  mutants, with the native tree too; `BenchmarkNative` times it.
- `//differential/preds:preds_test` checks the antlr flavor on
  [`preds/Preds.g4`](preds/Preds.g4), whose predicates read members, the next
  tokens, labels, attributes and state that actions change, in SLL,
  full-context and precedence decisions, with both kinds of fail option: what
  each action sees, in order, the tree and the syntax errors, on valid
  programs and 3,000 mutants, and `ParseProg`'s first error. It checks the
  native flavor on [`preds/Gate.g4`](preds/Gate.g4) the same way (the tree,
  every error and `ParseGate`'s first), and the native flavor on `Preds.g4`
  as the antlr flavor, on 5,000 mutants. On
  [`preds/Flip.g4`](preds/Flip.g4), whose full-context predictions meet
  predicates that change value from one statement to the next under the same
  call stack, it checks the antlr flavor's tree and errors against ANTLR
  with a DFA per parse: on 4,000 programs in one process, on 1,000 with the
  full-context cache bounded to four states, and on 800 that eight
  goroutines at once each parse in their own order, sharing the cache; and
  that a predicate guarded by another runs unguarded only at decisions where
  ANTLR's does (`-flip_inputs` sets the count). `BenchmarkANTLR` and `BenchmarkGalop`
  time the antlr flavor and ANTLR.
- `//differential/lexcode:lexcode_test` checks the native flavor on
  [`lexcode/LexCode.g4`](lexcode/LexCode.g4), whose lexer actions change
  tokens' text and type and whose parser's code reads them: what each action
  sees, the trees and the syntax errors, on valid programs and 2,000
  mutants. `//differential/lexcode:order_test` shows, on
  [`lexcode/Order.g4`](lexcode/Order.g4), the documented difference in when
  lexer actions run: before the parse in galop, as the parser reads ahead
  in ANTLR.
- `//differential/parserbase:parserbase_test` checks the native flavor on
  [`parserbase/Pg.g4`](parserbase/Pg.g4), whose parser has a superclass
  whose methods an action and a predicate call, and a rule `pgBaseParser`
  whose method hides the field the superclass embeds galop's base parser
  in: what the methods see, in
  order, the trees and the syntax errors, on valid programs and 3,000
  mutants, and `ParseProg`'s first error.
- `//differential/csharp:csharp_test` checks the antlr flavor's parser on
  grammars-v4's C# grammar (`csharp/v8-spec`), whose predicates and actions
  call its superclass, built for Go with grammars-v4's own
  `transformGrammar.py`: the trees and the syntax errors, on the grammar's 26
  examples and 150 mutants of them, against ANTLR's Go parser with a fresh
  DFA per parse. Both parsers read the tokens of ANTLR's lexer, whose
  superclass overrides `NextToken`. ANTLR's Go runtime can give such a
  grammar different results from run to run (see
  [DESIGN.md](../docs/DESIGN.md#semantic-predicates)); on this one it gives
  one, and galop must match it exactly.
- `//differential/rulenames:rulenames_test` checks both Go flavors on
  [`rulenames/Names.g4`](rulenames/Names.g4), whose rules are named like
  methods of the parsers' runtimes or like the types the parsers embed,
  which the rules' methods take as in ANTLR's parser: the actions run, the trees and the syntax errors of the
  rules' methods, of the native `ParseRootWithRecovery` (which runs the rule
  once) and of each flavor's `ParseRoot`, on valid programs and 2,000
  mutants.
- `//differential/deferred:deferred_test` checks the native flavor's deferred
  actions on two grammars derived from corpus copies (`gala.g4` with
  `{ Decls++ }` and `Plan.g4` with `{ Names++ }`): that the recovering parse
  accepts what ANTLR's LL parse accepts and runs its actions as many times,
  on every GALA corpus file and every Milvus expression, and that the
  stop-at-first-error parse agrees on acceptance and, when it accepts, on
  the count.
- `//differential/convert` checks, for the test grammars and for Milvus's, CEL's,
  SigNoz's and Grule's grammars (left-recursive rules), that ANTLR's tree converted to the native tree is native
  parsing's tree, and that native error recovery reports ANTLR's errors; see
  [FUZZ_AND_PERF.md](../docs/FUZZ_AND_PERF.md).

## Milvus's filter expressions

[`milvus/exprs.json`](milvus/exprs.json) holds 1,613 filter expressions taken from
the string literals of Milvus's plan parser tests
([milvus-io/milvus](https://github.com/milvus-io/milvus)
`internal/parser/planparserv2/*_test.go` at `efb4bc44`, Apache-2.0): every literal
that looks like an expression and that ANTLR's LL parse of Milvus's `Plan.g4`
accepts, sorted and without duplicates. They are test data, not edited by hand; to
refresh them, extract them again from a newer Milvus.

## SigNoz's filter expressions

[`signoz/exprs.json`](signoz/exprs.json) holds 845 filter expressions taken from
the string literals of SigNoz's Go tests
([SigNoz/signoz](https://github.com/SigNoz/signoz) `pkg/querybuilder`,
`pkg/parser`, `pkg/querier`, `pkg/contextlinks`, `pkg/variables`,
`pkg/telemetrymetadata` and `pkg/telemetryschema`, `*_test.go` at `0bc53d55`,
MIT): every literal that ANTLR's parse of SigNoz's `FilterQuery.g4` accepts
without an error and that holds a comparison or function token, sorted and
without duplicates. They are test data, not edited by hand; to refresh them,
extract them again from a newer SigNoz.

## Quint's grammar and specifications

[`quint/Quint.g4`](quint/Quint.g4) and the 220 specifications under
[`quint/specs/`](quint/specs) are verbatim copies from
[informalsystems/quint](https://github.com/informalsystems/quint)
(`quint/src/generated/Quint.g4`, and every `.qnt` file of the repository with
its path, `main` at `6cd3bec2`, Apache-2.0; see
[`quint/NOTICE.md`](quint/NOTICE.md)). Some are test fixtures with syntax
errors, which the differential tests parse too. The grammar
has left-recursive rules (`expr`, `type`) and code: an `@header` action, actions
that report errors, and a rule parameter. `quint_code_test` and its shards
parse the grammar as it is, with its code, as the native TypeScript parser
runs it (`code_test.mjs`); the `@header` imports `../quintError`, for which
[`quint/quintError.js`](quint/quintError.js) (with its declarations) stands
in, written for these tests, not copied. The antlr flavor leaves a grammar
with code to ANTLR's parser, so for the tests of both flavors
`//differential/quint:quint_plain` strips the code out at build time
(`strip_code.mjs`), keeping Quint's rules and alternatives. To refresh the
files, copy them again from a newer Quint.

## graphql-java's grammar and documents

[`graphql/Graphql.g4`](graphql/Graphql.g4) and the three grammars it imports,
and four documents under [`graphql/docs/`](graphql/docs), are verbatim
copies from [graphql-java/graphql-java](https://github.com/graphql-java/graphql-java)
(`src/main/antlr/*.g4` and four files of `src/test/resources`, `master` at
`be9c6b5a`, MIT; see [`graphql/NOTICE.md`](graphql/NOTICE.md)). The grammar's
`@header` declares the package `graphql.parser.antlr`, and its lexer's
predicates run Java code that throws graphql-java's
`NumericLiteralTooLongException`, for which
[`graphql/NumericLiteralTooLongException.java`](graphql/NumericLiteralTooLongException.java)
stands in, written for these tests, not copied. The Java perf gate times the
antlr flavor's lexer and parser of it on the documents (`graphql`,
`antlrflavor-graphql`), and the parser with a parse listener on it, as
graphql-java always parses (`antlrflavor-graphql-listener`). To refresh the
files, copy them again from a newer graphql-java.

## Plugging in a parser

A parser is a `gala.Parser`:

```go
type Parser func(stream antlr.TokenStream) (antlr.ParserRuleContext, error)
```

It gets the token stream from `gala.Tokens` and returns the `sourceFile` tree, plus an
error when there are syntax errors. Trees are compared by ANTLR's `ToStringTree`, so a
parser may build its own tree types, but galop's antlr flavor builds ANTLR's
generated context types. It lives in the `antlrgala` package next to ANTLR's output.
To add one:

1. Add its file to `antlrgala/` and to the `srcs` of `//differential/antlrgala`.
2. Register it from that file:

   ```go
   func init() { SameTypes["galop"] = ParseGalop }
   ```

Then `bazel run //differential/cmd/difftest -- -a galop -b antlr-lenient` compares it with
ANTLR over the corpus.
