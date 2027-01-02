# Fuzzing and the performance gate

Two harnesses guard the generated parsers.

- **Fuzzing** checks that galop parses exactly like ANTLR on input no corpus holds.
- **The performance gate** checks that a change does not make galop's parsers
  slower, make them predict or allocate more, or make galop slower to generate them.

Both run on `gala.g4` in the [differential harness](../differential/README.md),
and the performance gate also on Milvus's filter expressions (Milvus's `Plan.g4`,
whose expression rule is left-recursive), on openCypher queries (openCypher's
`Cypher.g4`) and on the inputs listed below. The [Python gate](#the-python-gate), the
[TypeScript gate](#the-typescript-gate), the [Java gate](#the-java-gate) and the
[Rust gate](#the-rust-gate) hold
galop's Python, TypeScript and Java parsers and its Rust lexers to the same rules. The input generator works for any grammar
galop accepts.

```mermaid
flowchart LR
  g["gala.g4"] --> s["galop-sample<br/>(fixed seed)"]
  s --> v["generated sentences<br/>(valid code)"]
  c["GALA corpus"] --> m["token mutator<br/>(fixed seed)"]
  v --> m
  m --> i["mutants<br/>(mostly invalid code)"]
  v --> p["parity tests:<br/>both flavors vs ANTLR"]
  i --> p
  c --> p
  v --> q["perfgate"]
  i --> q
  c --> q
  c --> e["files with an unfinished declaration<br/>(recovery)"]
  e --> q
  x["Milvus's filter expressions"] --> q
  q --> b{"vs baseline.json"}
  b -- "counters: exact" --> r["report / fail"]
  b -- "ratios: tolerance" --> r
  b -- "Milvus on 32 goroutines: 10x bar" --> r
```

## Generated input: `galop-sample`

`galop-sample` (package [`sample`](../sample/sample.gala)) writes random sentences of a
grammar's parser rule.

**How it builds a sentence:**

1. It walks the grammar's parser ATN.
2. At each choice it takes an alternative that can still finish the rule. Half the
   time that is the alternative it has taken least often from that state, so rare
   alternatives come up too: a tuple pattern after `case`, a composite literal, a
   lambda. Otherwise it picks uniformly.
3. Once a rule is active more than `-nesting` times at once, or the sentence passes
   `-tokens` tokens, it takes the shortest way out. Every sentence ends.

**How it writes each token:** it walks that token's lexer rule and keeps a text only
if the grammar's own lexer reads it back as exactly that token. A token type with no
such text is never generated: for example, a `tokens {}` name that no lexer rule
produces, such as GALA's `NL_LPAREN`.

```sh
galop-sample [-n count] [-seed n] [-nesting n] [-tokens n] [-start rule] -o out grammar.g4
```

- **Deterministic.** The same grammar, flags and seed give the same file on every
  platform: the random source is SplitMix64, not Go's.
- **Output format.** Each sentence is written as its byte length on its own line,
  then the sentence and a newline.

The Bazel targets `//differential:samples`, `:samples_deep` and `:samples_large_1`
to `_4` generate fixed sets from `gala.g4`:

| Target | Sentences | Nesting | Max tokens | Used by |
|---|---:|---:|---:|---|
| `samples` | 600 | 2 | 300 | `generated_test` |
| `samples_deep` | 200 | 4 | 800 | `generated_deep_test` |
| `samples_large_1` … `_4` | 4 × 1,000 | 3 | 600 | `generated_large_1_test` … `_4_test` (run on main) |

Keep `-nesting` at 4 or below for `gala.g4`. Lambdas and if-expressions nest without
brackets, and at six levels some 2 KB sentences take ANTLR's own prediction minutes,
against 0.1 s for galop. The oracle would time out, not galop.

## Parity tests

The tests are `//differential/diff:generated_test` and `:generated_deep_test`, run on
every PR, plus `:generated_large_1_test` to `_4_test`, run on pushes to main. The
large set is split in four because ANTLR's caches grow with every deep sentence, to
about 7 GB per test process. Each one runs three
checks on its sample set, for both flavors:

- **`TestGeneratedMatchesANTLR`** runs every generated sentence:
  - same verdict as ANTLR (the GALA compiler's SLL-then-LL strategy);
  - on accepted input, ANTLR's tree;
  - on rejected input, ANTLR's first syntax error: the same message at the same line
    and column.
  - A sentence with a lexical error fails the test: `galop-sample` writes only token
    texts the lexer reads back, so that is a generator bug. (`lexdiff` checks the
    lexers themselves.)
- **`TestMutations`** checks mutated copies of the generated sentences: a token
  dropped, doubled or preceded by stray text, or brackets changed. It checks the
  verdict and tree, and that a rejected file reports the same error as ANTLR's
  whole-input LL rerun.
- **`TestSyntaxErrors`** checks that rejected mutants report ANTLR's first error.

These are the same checks the corpus mutation tests run (`diff_test`, `diff_errors_test`,
`heldout_test`, `heldout_errors_test` and the large runs), pointed at the generated input with `-samples` instead of
`-manifest`.

The converter from ANTLR's trees to the native tree (see
[design](DESIGN.md#from-antlrs-tree-to-the-native-tree)) has its own checks, run on
both corpora and both generated sets:

- **`TestConvertMatchesNative`** converts ANTLR's tree and galop's antlr-flavor tree
  of every input native parsing accepts, and requires native parsing's tree: the same
  tokens, hidden tokens, nodes, child references, token labels and `Next`, with no
  made-up tokens.
- **`TestConvertRecoveredTrees`** converts ANTLR's error-recovered trees of rejected
  mutants (`-recovered_trees`, 100 per PR target and 500 to 2,000 in the large runs).
  Each must be well formed: children before parents, every node but the root a
  child exactly once, real tokens in order and at most once, spans in bounds. It
  must also print as ANTLR prints the recovered tree.
- **`//differential/convert`** builds every test grammar (Expr, Calc, Labels, Errors,
  Repair, Recovery, Shapes, Text, Lines, Chain, Stops) and the corpus grammars from
  other projects
  (Milvus's Plan, CEL, SigNoz's HavingExpression, Grule, gofileseq's fileseq) with ANTLR, the antlr flavor
  with the converter and the native flavor with its listener and visitor. It runs
  the two checks above on sentences `galop-sample` generates and on mutants of them, and walks every tree with `Typed`, `Accept` and
  `Walk`. Labels.g4 holds the labels ANTLR's fields keep only the last match of;
  Shapes.g4 holds each shape of left-recursive alternative ANTLR's rewrite tells apart
  (binary left- and right-associative, with a middle part or an operator rule;
  prefix at high and low precedence; suffix; labeled and unlabeled; one such rule
  called from another's primary). Every node's `GetText` must be ANTLR's, on native,
  converted and recovered trees; Text.g4 and fileseq.g4 make whitespace a token, so
  nodes' tokens are contiguous and `GetText` returns a slice of the source, and
  Text.g4's entry rule goes on after EOF. **`TestVerdictsMatchANTLR`** parses
  sentences, mutants and pairs of sentences (one after the other) with ANTLR and both
  flavors: where ANTLR reports no error, both must accept with ANTLR's tree,
  and native recovery must report nothing; where it reports one, both must
  report ANTLR's first error. Stops.g4's entry rule has no EOF and ends in
  optional blocks and loops, so a pair may stop after its first sentence: ANTLR
  leaves such a subrule on any token it does not take and stops there.
- **`TestTypedVisitorListener`** (`diff_test`) checks `Typed`, `GalaAccept` and
  `GalaWalk` on the corpus trees and on recovered trees. Each node must get its
  rule's or labeled alternative's handle, and the walk must report the order
  ANTLR's `ParseTreeWalker` does.

The native flavor's error recovery (see
[design](DESIGN.md#recovering-from-syntax-errors-as-antlr-does)) is checked against
ANTLR's LL parse with its default error strategy, over a DFA that starts empty:

- **`TestRecoveryMatchesANTLR`** takes rejected inputs of two kinds: mutants
  (`mutate.Mutate`) and editor-style edits (the file cut off at a token, an
  opening bracket added, a closing one removed, or the rest of a line removed).
  `-recovery_mutants` and `-recovery_edits` set how many; 300 each on pull
  requests (`diff_recovery_test`, `heldout_recovery_test`, `generated_test`, `generated_deep_test`)
  and thousands in the large runs (`recovery_large_test` and
  `heldout_recovery_large_test` for the corpora). For each it requires every syntax error
  ANTLR reports, in order, the error-recovered tree converted by galop's
  converter, error tokens and made-up tokens included, and for every error the
  node, its child count and the token the GALA compiler's error hints read.
  It logs the share of inputs that match on the first error, on all errors,
  on the tree and on the error contexts.
- **`TestLexAndSyntaxErrorOrder`** puts stray characters into corpus files and into
  expressions re-parsed at their position (half of them mutated too), and requires
  ANTLR's order of lexical and syntax errors (its lexer's listener and its parser's,
  one list) from galop's token recognition errors merged with its syntax errors
  by `ErrorAt` and `Read` (`-lex_error_inputs` per kind).
- **`TestRecoveryWalkOnValidInput`** runs the recovering walk on every input
  native parsing accepts: no errors, and native parsing's tree.
- **`//differential/convert`** runs `TestRecoveryMatchesANTLR` on mutants of every
  test grammar. Inputs where ANTLR's runtime panics (`MatchWildcard` at EOF) are
  counted and skipped.

**`TestParseAtMatchesANTLR`** (`diff_test`, `heldout_test`) re-parses expressions cut
from the corpus at their line and column, as the GALA compiler re-parses interpolated
expressions and default values. It parses each one alone and with a stray `)` after it.
Both flavors must give ANTLR's tree, its tokens at its lines and columns, and stop
before the token ANTLR stops before.

```sh
bazel test //differential/diff:generated_test //differential/diff:generated_deep_test
bazel test //differential/diff:generated_large_1_test   # one of the four large runs (manual)
```

## The performance gate: `perfgate`

`bazel run //differential/cmd/perfgate` measures thirteen fixed inputs:

- **corpus:** every third file of the GALA corpus (241 files);
- **generated:** `differential/perf/samples.txt`, 600 sentences that
  galop-sample wrote with the flags of `//differential:samples`. The file is
  checked in, not generated, because galop-sample walks galop's ATN: a fix to
  how galop builds the ATN changes the sentences, and the gate would compare
  different input with its baseline. A fix to tail calls did that, and the
  gate's `generated` counters moved while the parser did the same work on the
  same sentences. Regenerate the file only together with the baseline;
- **mutants:** 100 mutants of the corpus subset (seed 1);
- **large:** one GALA file of about 400 KB, a package clause and then the
  top-level declarations of the corpus subset, in order. Some of them fail the
  first pass, as in their own files, so the native parser's search settles them
  item by item (see [DESIGN.md](DESIGN.md#why-a-retry-of-one-item-is-exact)).
  Its counters guard that: the search's replays of the whole file, its
  full-context predictions and its allocations would all rise many times if it
  went back to replaying the whole file. ANTLR's SLL pass fails on this file
  and its LL pass takes seconds, so it is not timed against ANTLR: only galop
  and the lexer, on one goroutine, and its time is judged against the lexer's;
- **recovery:** the files of the corpus subset under 20 KB, each with a
  declaration left unfinished (`func broken(a int = a +`) before a function
  in its second half, as an editor sends a file being typed in and as the
  GALA compiler's broken-file benchmark makes its input. They are parsed with
  `ParseSourceFileWithRecovery`, the GALA compiler's entry point: the parse
  fails at the unfinished declaration and error recovery parses the rest.
  ANTLR's side is the GALA compiler's strategy, whose LL pass recovers with
  ANTLR's default error strategy. Its native counters are the predictions of
  the first pass and the recovering parse, the caches' states, and
  `allocs-per-pass` of the entry point, which reuses a pooled parser's
  recovery scratch: one that made a new parser for every call, as 0.14.0
  did, allocates about five times as often. The same files are also parsed
  with the antlr flavor's recovering rule method (`SourceFile()`, a new
  parser per file, as a drop-in for ANTLR's parser runs), timed against
  ANTLR's generated method alone, one LL parse that recovers
  (`recovery/w1/*/antlrflavor-vs-antlr-ll`), and counted
  (`antlrflavor/recovery/allocs-per-pass`): before the antlr flavor's rule
  methods stopped replaying to the first error and pooled the replay's
  scratch, such a parse was about twice as slow as ANTLR's on short inputs;
- **milvus:** the 1,613 filter expressions of Milvus's plan parser tests
  ([`differential/milvus`](../differential/milvus), about 33 bytes each), parsed
  with Milvus's `Plan.g4`.
  `//differential/milvus:milvus_test` checks that galop builds ANTLR's tree for each.
- **chain:** ten files of Java-like code, 20 statements each (about 35,000
  tokens, seeds 1 to 10), parsed with `Chain.g4`
  ([`differential/chain`](../differential/chain)): expressions as the Java
  Language Specification writes them, a chain of one rule per precedence level
  and names that are a type's, an expression's or a package's by where they
  stand, each rule calling itself at every dot. Its entry rule does not end
  with EOF, so each parse predicts as ANTLR's LL mode does, and prediction
  reads whole statements through the chain, making many contexts no cached
  state keeps. Before galop#132 the prediction caches kept them all, filled
  their bounds with them and started over; on this input galop then took
  1.6 s for every warm pass instead of 0.05 s. Its counters guard that:
  `sll-resets` and `full-context-resets` would leave 0 (1 and 2 before the
  fix), and a warm pass's allocations would rise many times, since every pass
  would rebuild the states the caches dropped; `sll-contexts` and
  `full-context-contexts` are the contexts the caches hold after one pass,
  all of them reached from their states. It is not timed against ANTLR,
  only galop and the lexer on one goroutine, and its time is judged against
  the lexer's. `//differential/chain:chain_test` checks that galop builds
  ANTLR's tree for each file, that the caches hold only the contexts their
  states reach, and that bounded caches give the same trees.
- **flow:** 40 programs of 40 top-level items each (about 140 KB, seeds 1 to
  40) in `Flow.g4` ([`differential/flow`](../differential/flow)), a dataflow
  language shaped like the grammars that brought semantic predicates to
  galop: a predicate on every flow node and call says whether a name touches
  the `(` after it, items need no separator, and alternatives match the same
  input, so ANTLR's default LL parse settles most statements with
  full-context prediction and takes about 15 times as long as its SLL mode.
  galop's antlr flavor parses it (the predicates are Go code over ANTLR's
  parser), and its SLL pass settles every program alone (see
  [DESIGN.md](DESIGN.md#semantic-predicates)). ANTLR's side is ANTLR's
  fastest route: SLL prediction, and LL again only after an SLL error.
  `//differential/flow:flow_test` checks that galop builds ANTLR's tree and
  reports ANTLR's errors on each program and on 3,000 mutants, against
  ANTLR with a DFA per parse.
- **attrs:** 40 programs of 200 top-level statements each (about 180 KB,
  seeds 1 to 40) in `Attrs.g4`
  ([`differential/attrs/workload`](../differential/attrs/workload)), whose
  rule arguments, return values, locals, `@init` and `@after` actions and
  embedded actions run on every statement. The native flavor parses it, its
  code running on contexts shaped like ANTLR's (see
  [DESIGN.md](DESIGN.md#code-in-parser-rules)); ANTLR's side is its
  generated parser used out of the box, LL prediction, since a grammar with
  actions has no second pass to take. Both lex first. It is timed on one
  goroutine only: the actions append to a package variable. Its counters are
  the actions run (`actions`), which `//differential/attrs/workload:workload_test`
  holds to ANTLR's count, and `allocs-per-pass`.
  `//differential/attrs:attrs_test` checks that the native parser's actions
  see what ANTLR's see, in the same order, and that it builds ANTLR's tree
  and reports ANTLR's errors, on each program and on 3,000 mutants.
- **gala-actions** and **plan-actions:** the corpus subset and Milvus's
  expressions, parsed with `GalaActions.g4` and `PlanActions.g4`
  ([`differential/deferred`](../differential/deferred)), made at build time
  from the corpus copies of `gala.g4` and `Plan.g4` by adding one plain
  action, a count of the top-level declarations and of the field names.
  The native flavor defers such actions: the rule functions' passes log
  them, and they run once the parse has succeeded (see
  [DESIGN.md](DESIGN.md#code-in-parser-rules), "Deferred actions"). Before,
  the rule functions ran them inline, in passes that failed too; these
  inputs hold the native parse to that route's time. ANTLR's side is its
  fastest route, SLL prediction and LL again only after an SLL error, and
  the warm ratio to it has a fixed bar of 1. They are timed on one goroutine
  only: the actions count into a package variable. Their counters are the
  actions run (`actions`), which `//differential/deferred:deferred_test`
  holds to ANTLR's LL parse on every corpus file and every expression, and
  `allocs-per-pass`.
- **codepass:** 400 programs of 20 statements each (seeds 1 to 400) in
  `Pass.g4` ([`differential/codepass/workload`](../differential/codepass/workload)),
  a grammar with actions, predicates and arguments that three programs in four
  do not reach. The native flavor parses it for the native tree, with a first
  pass that runs no code and stops where it meets some (see
  [DESIGN.md](DESIGN.md#code-in-parser-rules)). ANTLR's side is its fastest
  route, SLL prediction and LL again only after an SLL error, and the warm
  ratio to it has a fixed bar of 1. It is timed on one goroutine only: the
  actions append to a package variable. Its counters are attrs's; the
  allocations are those of the programs whose contexts are built.
- **cypher:** 500 openCypher queries made from a fixed seed (seeds 1 to 500,
  about 300 bytes each), parsed with openCypher's `Cypher.g4`
  ([`differential/cypher`](../differential/cypher)) by the antlr flavor, as a
  drop-in for ANTLR's generated parser: a fresh lexer and parser per query.
  Its whitespace is a token the rules name, and its property lookups and
  projection items need lookahead past a whole expression. A first pass that
  guessed them, as the antlr flavor's did before it predicted wherever more
  than one alternative is left, guessed wrong and replayed most queries,
  building ANTLR's contexts again each time, and was slower than ANTLR's
  parser (see [DESIGN.md](DESIGN.md#guessing-first-pass-and-search)). Its
  counters guard that: `replayed-files` and `replays` (each query's passes
  beyond the first) and `allocs-per-pass` would rise. ANTLR's side is its
  generated parser used out of the box, in its default LL mode.
  `//differential/cypher:cypher_test` checks that the antlr flavor gives
  ANTLR's tree and errors for each query, and for each cut short.
- **plsql:** 100 PL/SQL-like scripts of 30 lines each (seeds 1 to 100),
  keywords of grammars-v4's `PlSqlLexer.g4` in any case, names, numbers,
  strings, comments and operators ([`differential/plsql`](../differential/plsql)),
  lexed only, with that grammar's lexer: about 2,500 rules, 2,000 of them
  keywords matched in any case, and predicates in its superclass. galop's
  static DFA for it stops at its 4,000-state cap, and most keywords are
  finished on the runtime DFA (see
  [DESIGN.md](DESIGN.md#lexer-lexgen)). Before the runtime DFA, galop's Go
  lexer took 1,614 ms on this input against ANTLR's 13.8 ms. Both flavors'
  lexers are timed against ANTLR's (`plsql/w1/*/galop-vs-antlr`, native, and
  `plsql/w1/*/antlrflavor-vs-antlr`), and both are held to a fixed bar of 1:
  with default settings, galop's lexer is never slower than ANTLR's. The
  Python, TypeScript and Java gates time the same input with the same bar.
  `//differential/plsql:plsql_test` checks that both flavors give ANTLR's
  tokens on it and on mutants of it.
- **postgres:** 27 of PostgreSQL's regression test scripts (673 KB) from
  grammars-v4's PostgreSQL grammar, parsed with that grammar
  ([`differential/postgres`](../differential/postgres)) by the antlr flavor,
  lexer and parser, as a drop-in for ANTLR's: a fresh lexer and parser per
  script. Its parser has a superclass, an action and a semantic predicate at
  the end of every expression, so full-context prediction meets a predicate
  in most of its start states. ANTLR's side is its fastest route, SLL
  prediction and LL again only after an SLL error (8 of the 27 scripts), and
  both ratios to it, first pass and warm, have a fixed bar of 1. It has no
  counters. `//differential/postgres:postgres_test` checks that galop's lexer
  gives ANTLR's tokens and its parser ANTLR's tree and errors on each script.

### Counters

Counters are deterministic, so they are gated exactly. Each is measured on one
goroutine in a fresh process, so the process-wide caches start empty. They are taken
for both flavors on gala.g4's inputs; on milvus, only `allocs-per-pass`, `files` and
`accepted`, for both flavors; on recovery, for the native flavor:
`predictions`, `full-context`, `sll-states`, `full-context-states`,
`allocs-per-pass`, `files` and `accepted`, and for the antlr flavor
`allocs-per-pass`, `files` and `accepted`; on chain, for the native flavor: `predictions`,
`full-context`, the caches' states, contexts and resets, `allocs-per-pass`,
`files` and `accepted`; on flow, for the antlr flavor: `replayed-files`,
`predictions`, `full-context`, `allocs-per-pass`, `files` and `accepted`; on
attrs, gala-actions, plan-actions and codepass, for the native flavor: `actions`,
`allocs-per-pass`, `files` and `accepted`; on cypher, for the antlr flavor:
`predictions`, `full-context`, `replayed-files`, `replays`, `allocs-per-pass`,
`files` and `accepted`. Milvus's expressions are short (about 33 bytes), so the
antlr flavor's count there, a fresh lexer and parser per expression as ANTLR's
generated parser is used out of the box, is mostly what setting up a parse costs.

| Counter | Meaning |
|---|---|
| `predictions` | runtime (adaptive) predictions, in every pass: the first, the repair or LL passes, and the replay that finds a rejected file's first error |
| `full-context` | full-context (LL) predictions |
| `replayed-files` | files that needed more than one pass (repair, rerun over tokens) |
| `replays-median`, `replays-max` | extra passes per such file; the maximum is the worst file, so a rise there fails even when the median holds |
| `replays` | extra passes over all files (cypher only) |
| `item-replays` | the native search's replays of one item alone, in the middle of a pass (0 in the antlr flavor) |
| `sll-states`, `full-context-states` | states the prediction caches built: the warm-up |
| `sll-peak-states`, `sll-resets` | the most states the bounded SLL cache held, and how many times it started over (0 below its bound) |
| `sll-contexts`, `full-context-contexts` | contexts the caches' current generations hold (chain only): the ones their states reach |
| `full-context-resets` | how many times the full-context cache started over (chain only) |
| `actions` | the actions run (attrs, gala-actions, plan-actions and codepass): each runs once, in ANTLR's order |
| `allocs-per-pass` | allocations of a warm pass: the fewest of three, on one P (the parsers reuse themselves through a `sync.Pool`, which on several Ps makes a new parser at random), since the count is process-wide and the Go runtime adds a few at random |
| `files`, `accepted` | the input's size and how much of it parses (reported, not judged: the parity tests check acceptance) |

The generated parser counts its own work in plain fields (`PFXStats`), which cost no
synchronization. The harness reads them through `nativegala.ParseWithStats` and
`antlrgala.ParseGalopWithStats`.

A counter above its baseline fails the gate. Allocations are the one exception: the
Go runtime's own background allocations move them by a few, so the baseline's
rules give them 1% (see [The baseline's rules](#the-baselines-rules)).

### Wall-clock times

Three operations are timed on 1 and on 32 goroutines:

- the native flavor;
- ANTLR, running the GALA compiler's strategy;
- the native lexer alone, which is the floor every parse pays.

On flow the native flavor's place is taken by the antlr flavor, and ANTLR's by its
SLL-then-LL route; on cypher too, with ANTLR's parser in its default LL mode,
and on postgres, with ANTLR's SLL-then-LL route. On
corpus the antlr flavor (`antlrflavor`) is timed as well, against the same ANTLR
strategy: its first pass in a fresh process builds the prediction's DFA states
where more than one alternative is left, which a warm pass finds cached.

On milvus there is a fourth: ANTLR's parser as Milvus drives it (`driver`: a pooled
lexer and parser, SLL prediction first, LL again only after an SLL error), next to
ANTLR used out of the box (`antlr`: a fresh parser in its default LL mode, which is
what galop reproduces).

Each is timed both warm and as the first pass in a fresh process.

Absolute times depend on the machine and are only reported, so the gate judges
ratios measured in the same job:

- **`…/galop-vs-antlr`:** galop's time over ANTLR's.
- **`milvus/…/galop-vs-driver`:** galop's time over Milvus's driver's.
- **`corpus/…/antlrflavor-vs-antlr`:** the antlr flavor's time over ANTLR's.
- **`recovery/…/antlrflavor-vs-antlr-ll`:** the antlr flavor's recovering rule
  method's time over ANTLR's generated method's (one LL parse that recovers).
- **`…/galop-vs-lexer`:** galop's time over the lexer's warm time. The lexer's first
  pass is too short to time well. The warm ratio is taken round by round, like the
  ratios to ANTLR; the first pass's is its median over the lexer's median.

**The runner's processor.** CI runners come with different processor models, and a
model speeds galop and its references up by different amounts. On main the lexer's
warm pass over chain took either about 1.1 ms or about 1.8 ms, and the warm ratio
to it was 27 to 30 on the faster machines and 23 to 25 on the slower ones; Milvus's
warm ratio to its driver was about 0.04 on one kind and 0.10 on another. A retry
runs on the same machine, so it cannot tell such a difference from a regression. Each
gate's report names the model (`CPU:` above its table, `cpu` in the JSON), read
from `/proc/cpuinfo`.

**The 10× bar.** galop's target on left-recursive expression grammars is at least 10
times ANTLR's throughput on 32 goroutines, against both of Milvus's baselines (see
[DESIGN.md](DESIGN.md#left-recursive-rules)). The baseline's rules hold
`milvus/w32/warm/galop-vs-antlr` and `milvus/w32/warm/galop-vs-driver` to a fixed bar
of 0.1, whatever their baseline. Limited to four cores as on the CI runner
(`GOMAXPROCS=4` on a 32-thread machine), galop parsed 1.81M expressions/s against 30k and 44k, about 60 and 40
times, so the bar has a wide margin over the runner's noise.

**The SLL-then-LL bar.** On a grammar with semantic predicates galop's antlr flavor
must be no slower than ANTLR's fastest route, SLL prediction and LL only after an SLL
error. The baseline's rules hold `flow/w1/warm/galop-vs-antlr` to a fixed bar of 1,
whatever its baseline; its first-pass ratio is judged as the others are. The
same bar holds the native flavor's deferred actions, `gala-actions/w1/warm/galop-vs-antlr`
and `plan-actions/w1/warm/galop-vs-antlr`; their ratios to the lexer, judged as the
others are, start from main's medians when the rule functions ran the actions inline,
so the deferral is held to that route's time.

Apart from the 10× bar, the ratios on 32 goroutines are only reported. The CI runner has four cores, and two
runs of the same code differed by up to a third there. Ratios on one goroutine moved
by up to 25%, and first-pass ratios by up to a third, so they are judged within
40%. A whole measurement can still run in a slow stretch of the runner: a change to
BUILD files alone once moved a warm ratio by 46%. So an input with a ratio worse than
the baseline is timed a second time, and each of its ratios is judged on the better of
the two (the report lists it as `<input>/timed-again`). A regression is worse both
times; a slow stretch rarely is.

To keep the ratios stable on a shared runner:

- The operations are timed in rounds, one sample of each per round. Each ratio
  is the median over rounds of that round's ratio, so a slow stretch slows both sides
  alike.
- Before timing, two untimed passes fill the caches. A warm pass is then timed to
  work out how many passes make a 50 ms sample (rounded up), and each sample runs
  passes until it has lasted at least 50 ms.
- On 32 goroutines the goroutines of a warm sample share all its passes, taking
  sources from one index, so none waits for the others between passes: on Milvus's
  expressions a pass lasts about a millisecond, and starting and joining the
  goroutines each pass would be timed as parsing.
- A ratio fails only when it exceeds its baseline by more than its rule's tolerance.

The gaps (first pass minus warm) are reported for galop and for the lexer. The
lexer's gap is the floor any Go program pays.

`…/w1/convert/warm-ms` is the warm time of converting each input's ANTLR trees to
the native tree on one goroutine (the antlr flavor's tree where it accepts the file,
ANTLR's recovered one where it does not). It is only reported.

### Generation time

A grammar galop takes minutes to generate is a regression too, so the gate times galop
generating every corpus grammar and the guard grammars, for both targets and both
flavors (`-Dflavor=native` and `-Dflavor=antlr`, in Go and in Python): the best of
three runs of each (one run of each for PostgreSQL's two files, whose parser takes
tens of seconds per target, and for `Arguments.g4` and `Statements.g4`, which are
also generated in TypeScript, and the first in Java), summed per grammar as `generate/<grammar>/w1/seconds` and over
the corpus grammars as `generate/corpus/w1/seconds`. A parser grammar with a
`tokenVocab` is generated with its lexer grammar, as galop takes them.

Most corpus grammars generate in a fraction of a second on the CI runner, too short to
judge one by one against a baseline, so the baseline's rules judge:
- the corpus total within twice its baseline (about 23 s on the runner);
- each guard grammar by a fixed bar, far below its time before the fix and far above
  its time now, except PostgreSQL's, each judged within twice its baseline (the median
  of three CI runs);
- every other grammar by a fixed bar of 40 seconds.

The guard grammars in [`differential/perf/grammars`](../differential/perf/grammars)
reproduce eight generation times galop once regressed on:

| Grammar | Shape | Before the fix | Now (all four targets) | Bar |
|---|---|---:|---:|---:|
| `Arguments.g4` | 300 rules that take arguments and call each other: the TypeScript and Java native emitters looked for every call written with arguments, in every rule, again for each rule | 44 s for one target (Java native), over a minute for another (TypeScript native) | about 2 to 4 s per target, six targets | 40 s |
| `Keywords.g4` | statements whose optional clauses hold statement lists, and a word that is any of 800 keywords, like COBOL's: after each word the lookahead meets as many configuration sets as there are keywords, though they all decide alike | 22 s for one target | about 4 s | 30 s |
| `Letters.g4` | rules made of hundreds of single-range alternatives (Unicode letters and digits, written by `letters.py`) | 13 s for one target | under 1 s | 5 s |
| `Nested.g4` | a recursive fragment that several tokens reach through another fragment | 36 s for one target | about 3 to 4 s | 20 s |
| `PostgreSQLParser.g4` (with `PostgreSQLLexer.g4`) | PostgreSQL's grammar with its code in Go and a parser superclass, a copy (see the directory's [README](../differential/perf/grammars/README.md)): 719 parser rules, 619 lexer rules. The native flavor's code-grammar emitter worked out the rule calls with arguments and the implicit labels again for every context type, each time over every ATN state | 22 to 30 minutes for one target (Go native) | about 70 to 115 s on the CI runner (lexer alone about 3 to 5 s) | twice the baseline: 175 s (lexer 7.5 s) |
| `Shell.g4` | shell words of strings and substitutions that nest in each other, and line continuations that may hold comments, like earthly's: the lexer DFA keeps every reading of `$(`, `\` and `#` open, and its states multiply with each character at any rule-call depth | never finished (stopped at 60 s for one target) | about 3 s | 20 s |
| `Stacks.g4` | an expression of many precedence levels whose factors start with chunks, chunks that hold whole expressions and follow each other: lookahead meets each rule under a great many call stacks, like HyperTalk's | 25 s and 7 GB of memory for one target | about 10 s | 40 s |
| `Statements.g4` | a hundred kinds of statement with no separator between them, some ending in optional clauses, and names that may be any of 400 keywords, like T-SQL's: each clause's decisions build a tree over the first three tokens of every statement | 55 s and 2.4 GB of memory for one target | about 5 s per target, five targets | 120 s |

`-times=false` skips them with the other times.

### Generation memory

What generating a grammar allocates is a regression to guard too. galop's analysis
once allocated 89 GB to generate the Go parser of a Java grammar (#132) whose heap
never held more than about 1 GB: on a busy machine, under a memory cap, the garbage
collector fell behind and the process died with `fatal error: out of memory`. So the
gate counts the memory generating `gala.g4`'s Go parser (native flavor) allocates, as
the counter `generate/gala/allocated-mb`. It runs
[`genalloc`](../differential/cmd/genalloc/main.gala), which runs galop's generator
in-process as `cmd/galop` does and reports what the run allocated, on one P
(`GOMAXPROCS=1`): the decisions are then analyzed one at a time, and the count is
the same from run to run within a few kilobytes, on any machine. It is a counter like
the others, so `-times=false` measures it too, and the baseline's rules give it 2%.

### CI

| Where | What | Judged |
|---|---|---|
| every PR: job `performance gate (pull request)`; pushes to main: job `performance gate (main)` | `perfgate` with the defaults above (9 to 12 minutes once built) | against `baseline.json`; enforcing (`PERF_ENFORCE: "true"` in `ci.yml`): a regression, a missing number or an unfinished run fails the job |
| pushes to main, `workflow_dispatch`, and PRs that change more than Markdown: jobs `fuzz (…)` | the large fuzz runs, one runner each: corpus mutants, held-out mutants, corpus recovery, held-out recovery, generated sets 1–4 | parity with ANTLR |
| pushes to main and `workflow_dispatch`: job `performance sweep` | `perfgate -every=1 -mutants=300 -runs=7 -passes=7` | not judged: a wider report |

The gate's build and measurement run under a time budget (50 minutes), and when
they run past it the gate fails as not measured: a run without numbers is never
green. The gate starts from the caches of the `bazel test` shards, which build its
binaries; the budget leaves room for a change that rebuilds them all (a change to
the generator, for example). On pushes to main the gates wait for the shards and
start from the caches they saved in the same run. The other targets' gates, below,
run after this one in the same job, also when it failed.

The gate writes its tables to the job summary and its numbers to the `perf` artifact
(`perf.json`).

### Running it locally

```sh
bazel run //differential/cmd/perfgate                    # report against the baseline
bazel run //differential/cmd/perfgate -- -times=false    # counters only (about 20 s)
bazel run //differential/cmd/perfgate -- -enforce        # exit 1 on a regression
```

On a busy machine the ratios are noisy, so judge ratios from CI runs. The counters
are the same everywhere.

### Updating the baseline

The baseline is [`differential/perf/baseline.json`](../differential/perf/baseline.json).
Update it when a change is meant to move the numbers, for example a change that
removes runtime predictions, and say so in the PR:

```sh
bazel run //differential/cmd/perfgate -- -update=differential/perf/baseline.json
```

- **Counters** come out the same on any machine.
- **Ratios** come from the CI runner (`ubuntu-latest`), never from a local machine:
  they depend on it. `ubuntu-latest` is not one machine either. It runs on several
  CPU models, and the same code moves a ratio by up to a third between them. So take
  each ratio's median over the `perf` artifacts of many runs (at least ten). That means
  pushes to main for a re-baseline, or the PR's own runs for a change that moves the
  numbers. The fleet also changes under the baseline. Ratios taken from one run on
  October 27 failed 16 of the 57 runs that followed, although the same code measured
  the same on one runner. Leave out the ratios of an input a run timed twice (it
  reports `<input>/timed-again`): they are the better of two measurements, and taking
  them would drift the baseline low and the gate stricter.
- `-update` keeps the baseline's rules. With `-times=false` it measures counters only
  and keeps the baseline's ratios.

### The baseline's rules

How each number is judged is policy, kept in the baseline file rather than in code.
`rules` is a list tried in order; the first whose `pattern` (a `path.Match` pattern,
`*` matching one `/`-separated part of the name) matches a number judges it:

```json
"rules": [
  {"pattern": "*/*/files", "tolerance": 0, "report_only": true},
  {"pattern": "*/*/accepted", "tolerance": 0, "report_only": true},
  {"pattern": "*/*/allocs-per-pass", "tolerance": 0.01},
  {"pattern": "generate/*/allocated-mb", "tolerance": 0.02},
  {"pattern": "milvus/w32/warm/galop-vs-antlr", "tolerance": 0, "max": 0.1},
  {"pattern": "milvus/w32/warm/galop-vs-driver", "tolerance": 0, "max": 0.1},
  {"pattern": "flow/w1/warm/galop-vs-antlr", "tolerance": 0, "max": 1},
  {"pattern": "gala-actions/w1/warm/galop-vs-antlr", "tolerance": 0, "max": 1},
  {"pattern": "plan-actions/w1/warm/galop-vs-antlr", "tolerance": 0, "max": 1},
  {"pattern": "codepass/w1/warm/galop-vs-antlr", "tolerance": 0, "max": 1},
  {"pattern": "plsql/w1/*/galop-vs-antlr", "tolerance": 0, "max": 1},
  {"pattern": "plsql/w1/*/antlrflavor-vs-antlr", "tolerance": 0, "max": 1},
  {"pattern": "*/w32/*/*", "tolerance": 0, "report_only": true},
  {"pattern": "generate/corpus/w1/seconds", "tolerance": 1},
  {"pattern": "generate/Arguments/w1/seconds", "tolerance": 0, "max": 40},
  {"pattern": "generate/Keywords/w1/seconds", "tolerance": 0, "max": 30},
  {"pattern": "generate/Letters/w1/seconds", "tolerance": 0, "max": 5},
  {"pattern": "generate/Nested/w1/seconds", "tolerance": 0, "max": 20},
  {"pattern": "generate/Shell/w1/seconds", "tolerance": 0, "max": 20},
  {"pattern": "generate/Stacks/w1/seconds", "tolerance": 0, "max": 40},
  {"pattern": "generate/Statements/w1/seconds", "tolerance": 0, "max": 120},
  {"pattern": "generate/*/w1/seconds", "tolerance": 0, "max": 40},
  {"pattern": "*/*/*/*", "tolerance": 0.4}
]
```

- A number may exceed its baseline by `tolerance` (0.4 allows 40%) before it is
  `worse`.
- A number whose rule has `max` is judged against that fixed bar instead of its
  baseline: above it is `worse`, at or below it `ok`.
- A `report_only` number is shown and never fails the gate. `files` and `accepted`
  are report-only because the parity tests already fail on any difference from ANTLR
  in what parses; fewer accepted files is a correctness failure there, not a speed-up.
- A number the baseline has but the run doesn't measure is `missing`, which fails
  like a regression: a renamed or dropped counter can't slip through.
- A number no rule matches has tolerance 0: counters (`flavor/input/name`, three
  parts) are judged exactly, and the last rule matches only ratios (four parts).

A verdict of `better` means a number fell below its baseline by more than its
tolerance. It doesn't fail the gate, but the baseline should be tightened to it so
the gain is kept.

## The Python gate

`bazel run //differential/python:perfgate` measures galop's Python parsers, both
flavors, against ANTLR's Python runtime (hermetic Python 3.12,
`antlr4-python3-runtime` 4.13.1) on the Python benchmark's four inputs:

- **gala:** every third file of the GALA corpus;
- **plan, grule, cel:** the galop-sample sentences of Milvus's `Plan.g4`, Grule's
  `grulev3.g4` and `CEL.g4`, checked in as
  `differential/perf/python_{plan,grule,cel}_samples.txt`: what main's
  galop-sample wrote with the flags of the Python diff tests' sample sets. They
  are pinned for the reason the Go gate's generated input is (see
  [the performance gate](#the-performance-gate-perfgate)): galop-sample walks
  galop's ATN, so a fix to how galop builds the ATN changes the sentences.
  The tail-call fix wrote different cel and grule sentences, and their call
  counters moved with the input: on main's sentences, the fixed cel parsers
  make the same calls in both passes, and the grule parsers the same warm
  calls. The diff tests still read the generated sets. Regenerate a file only together with `python_baseline.json`.

It keeps the inputs ANTLR's parser in SLL mode reads without a syntax error. The
reference is ANTLR in SLL mode, its fastest: the speed-ups galop claims are against it.

A fifth workload, **gala-large**, is the Go gate's large input built the same way:
one file of the top-level declarations of every third corpus file. The native
parser's SLL first pass fails in some of its items and retries each on its own in
LL mode (see [DESIGN.md](DESIGN.md#why-a-retry-of-one-item-is-exact)). It gets only
the native flavor's call counters, which rise about three times if the parser
goes back to rerunning the whole file in LL mode. It is not timed: ANTLR's LL pass,
and the antlr flavor's, over the whole file would take minutes.

A sixth, **plsql**, is the Go gate's PL/SQL input, lexed only: galop's lexers,
both flavors, against ANTLR's Python lexer for `PlSqlLexer.g4`, after a check
that each gives ANTLR's tokens on every script. Its ratios,
`plsql/w1/*/native-vs-antlr` and `plsql/w1/*/antlrflavor-vs-antlr`, are held to a
fixed bar of 1, as in the Go gate, and its call counters exactly, as every
workload's are.

The Python gate writes a report in the Go gate's format, and `//differential/cmd/perfjudge`
judges it against
[`differential/perf/python_baseline.json`](../differential/perf/python_baseline.json)
with the code and the [rules](#the-baselines-rules) the Go gate uses.

- **Counters, exact:** `calls-first-pass` and `calls-per-pass`, the Python
  function calls (profiler `call` and `c_call` events) of each flavor's first pass
  in a fresh process and of a warm pass after it. Python has no allocation count to
  gate, and the call count stands in for it: it rises with any extra work per token
  or per rule, and with a cache that stops working (the first pass fills the
  prediction caches). With the interpreter, the runtime and the hash seed
  (`PYTHONHASHSEED=0`) fixed, two runs count the same on any machine.
- **Ratios, within 40%:** `<input>/w1/warm/<flavor>-vs-sll`, galop's warm time over
  ANTLR's (the median over five rounds of each round's ratio, each sample at least
  50 ms), and `<input>/w1/first/<flavor>-vs-sll`, the time to import the generated
  modules and parse every input once in a fresh process (the median over three
  runs). A cold start that gets slower, such as a module that takes longer to import,
  shows there. An input with a ratio worse than its baseline is timed again, and
  each of its ratios is judged on the better of the two, as in the Go gate.

CI runs it in the performance gate's job after the Go gate, enforcing, under its own
time budget (15 minutes), past which it fails as not measured. Its numbers are in the
`perf` artifact (`perf-python.json`).

```sh
bazel run //differential/python:perfgate                       # report against the baseline
bazel run //differential/python:perfgate -- --times=false      # counters only
bazel run //differential/python:perfgate -- --enforce=true     # exit 1 on a regression
bazel run //differential/python:perfgate -- --update=differential/perf/python_baseline.json
```

The baseline is updated as the Go gate's is: counters from any machine, ratios as the
median of CI runs (see [Updating the baseline](#updating-the-baseline)).

## The TypeScript gate

`bazel run //differential/typescript:perfgate` measures galop's TypeScript
parsers, native and [antlr flavor](DESIGN.md#the-typescript-antlr-flavor), against ANTLR's TypeScript target at its fastest: on each of
its two runtimes, the `antlr4` package (4.13.2) and antlr4ng (3.1.0), in two
stages, SLL prediction with `BailErrorStrategy` and LL again where that fails.
Node.js is the hermetic one Bazel fetches (22.23.4). The inputs:

- **signoz:** SigNoz's filter expressions
  ([`differential/signoz/exprs.json`](../differential/signoz/exprs.json)), with
  SigNoz's `FilterQuery.g4`;
- **signoz-1k:** the same expressions joined with `OR` into 100 queries of
  about 1 KB;
- **signoz-errors:** 300 inputs with syntax errors made from the same
  expressions, each with one to three characters inserted, removed or swapped
  at places a fixed seed picks (`mutants` in `engines.mjs`). Here galop's
  `parseQueryWithRecovery`, with the lexer's errors merged, is timed against
  ANTLR's parsers in SLL mode with ANTLR's default error strategy, which
  recover and report every error as galop's does;
- **gala:** every third file of the GALA corpus;
- **quint:** the Quint specifications in Quint's repository (220 files, the
  ones without a syntax error kept), with Quint's grammar without its code (`differential/quint`, see the
  [differential README](../differential/README.md#quints-grammar-and-specifications)).
  Its rules `expr` and `type` are left-recursive, and its decisions meet SLL
  conflicts that only full-context prediction settles, so the parser's speed
  rests on the SLL first pass (see
  [design](DESIGN.md#why-the-first-pass-is-exact)). 18 of the files fail
  ANTLR's SLL stage, and its LL rerun dominates ANTLR's time;
- **quint-sll:** the same files, keeping those both ANTLR runtimes parse in SLL
  mode without an error (199), so that ANTLR's time is its SLL parse alone.
  Without the first pass in left-recursive grammars galop took about 2.5
  times ANTLR's SLL time here;
- **quint-code:** the same specifications with Quint's grammar as it is, its
  actions and rule arguments run (`differential/quint/Quint.g4`, with a
  stand-in for the module its `@header` imports), against ANTLR's parsers of
  that grammar in their two stages. The grammar has code but no predicate,
  so galop's code-free rule functions parse in SLL mode first and the parse
  with the code takes SLL mode's answers (see
  [design](DESIGN.md#code-in-parser-rules)); without that it took about 0.4
  times ANTLR's two stages. The native flavor alone: the antlr flavor of a
  grammar with code is ANTLR's own parser;
- **plsql:** the Go gate's PL/SQL input, lexed only: galop's lexers, both
  flavors, against ANTLR's lexer for `PlSqlLexer.g4` on the `antlr4` runtime,
  after a check that each gives ANTLR's tokens on every script. Its ratios,
  `plsql/w1/warm/native-vs-antlr4` and `plsql/w1/warm/antlrflavor-vs-antlr4`,
  are held to a fixed bar of 1, as in the Go gate.
- **chain:** the Go gate's chain input (`Chain.g4`), parsed once by the native
  parser, for what its prediction caches hold then. It is not timed: ANTLR's
  parsers would take most of the gate's time budget.

It keeps the inputs every timed engine parses without a syntax error (for
signoz-errors, those every engine finds an error in), writes a report in the Go gate's format, and `//differential/cmd/perfjudge` judges it
against
[`differential/perf/typescript_baseline.json`](../differential/perf/typescript_baseline.json)
with the [rules](#the-baselines-rules) the other gates use.

- **Ratios, within 40%:** `<input>/w1/warm/native-vs-fastest`, galop's warm time
  over the faster ANTLR runtime's in the same round (the median over five rounds
  of each round's ratio, each sample at least 50 ms); and
  `<input>/w1/warm/antlrflavor-vs-antlr4`, the antlr flavor's lexer and parser
  classes, called as ANTLR's are, over ANTLR's on the `antlr4` runtime the
  flavor runs on (on signoz-errors, with ANTLR's default error strategy). An
  input with a ratio worse than its baseline is timed again, and judged on the
  better of the two.
- **A fixed bar for quint:** `quint/w1/warm/native-vs-fastest`,
  `quint-sll/w1/warm/native-vs-fastest` and
  `quint-code/w1/warm/native-vs-fastest` must be at most 1, galop no slower
  than ANTLR's SLL-then-LL route, and than ANTLR's SLL parse where it
  succeeds, whatever the baseline's ratios, as the Go gate's
  `flow/w1/warm/galop-vs-antlr`.
- **Counters, within 20%:** `native/<input>/bytes-per-pass` and
  `antlrflavor/<input>/bytes-per-pass`, the bytes galop's native parser or
  antlr flavor allocates on the JavaScript heap in one warm pass (lexing included),
  the median of seven passes. V8 does not count allocations, so the gate adds up
  how much the heap grew between garbage collections (`v8.GCProfiler`); the
  median is stable to well under 1% from run to run, and does not depend on the
  machine's speed. It rises with any extra object per token or per node.
- **Counters, exact, on chain:** `native/chain/sll-states`, `sll-contexts`,
  `full-context-states` and `full-context-contexts`: what the prediction caches
  hold after that pass, the same numbers as the Java parser's.

CI runs it in the performance gate's job after the Python gate, enforcing, under
its own time budget (10 minutes), past which it fails as not measured. Its numbers
are in the `perf` artifact (`perf-typescript.json`).

```sh
bazel run //differential/typescript:perfgate                   # report against the baseline
bazel run //differential/typescript:perfgate -- --enforce=true # exit 1 on a regression
bazel run //differential/typescript:perfgate -- --update=differential/perf/typescript_baseline.json
```

Both kinds of number are set from CI runs (ubuntu-latest), as the baseline's note
says: allocation depends on the V8 version, so a local Node.js measures its own.
The baseline is the median of three CI runs. On those runs galop took 0.15 to
0.16 of the faster ANTLR runtime's time on the GALA corpus, and 0.31 to 0.36 on
SigNoz's expressions. The antlr flavor took 0.30 to 0.33 of `antlr4`'s
time on the GALA corpus, 0.80 to 0.85 on SigNoz's 1 KB queries, and 1.02 to
1.10 on SigNoz's single expressions, where building ANTLR's contexts costs
about what ANTLR's whole SLL parse does.

## The Java gate

`bazel run //differential/java:perfgate` measures galop's Java lexers and
parsers, both flavors, against ANTLR's Java lexers and parsers (ANTLR 4.13.1's generated
code on its Java runtime, 4.13.2). ANTLR's lexer runs at its fastest: its
`nextToken` loop with no error listener, its DFA cache shared by every lexer of
the process as ANTLR shares it. A parsing workload lexes and parses: ANTLR's
parser at its fastest, in two stages (SLL prediction with `BailErrorStrategy`,
then LL where that fails), its DFAs shared across parses, with no error
listener, against galop's `parse<Rule>`; ANTLR's parser as it runs by default
(LL) is timed warm too and reported (`antlr-ll-ms`), not judged. It keeps the
inputs both parse without an error. A recovering workload parses inputs with
syntax errors: ANTLR's parser at its fastest there, SLL prediction with its
default error strategy, which recovers and reports every error, against
galop's `parse<Rule>WithRecovery` with the lexer's errors merged in; it
keeps the inputs both find a syntax error in. The JDK is rules_java's (see
`.bazelrc`). The antlr flavor's lexer and parser run in place of ANTLR's
classes, as ANTLR's do (SLL with `BailErrorStrategy`, then LL; or SLL with
the default strategy, recovering), on the inputs the native parser parses
(`antlrflavor-signoz`, `antlrflavor-signoz-1k`, `antlrflavor-gala`,
`antlrflavor-signoz-errors`), keeping the inputs ANTLR parses without an
error, or finds one in. The inputs, lexed (`signoz`, `signoz-1k`, `gala`),
parsed (`parse-signoz`, `parse-signoz-1k`, `parse-gala`) and parsed
recovering (`parse-signoz-errors`):

- **signoz:** SigNoz's filter expressions
  ([`differential/signoz/exprs.json`](../differential/signoz/exprs.json)), with
  SigNoz's `FilterQuery.g4`;
- **signoz-1k:** the same expressions joined with `OR` into 100 queries of
  about 1 KB;
- **gala:** every third file of the GALA corpus;
- **signoz-errors:** 300 mutants of SigNoz's expressions (one to three
  characters inserted, removed or swapped; the TypeScript gate's), those
  with a syntax error;
- **chain:** the Go gate's chain input, parsed with `Chain.g4` by the native
  parser. Building its prediction states makes far more contexts than the states
  hold, so it also has counters of what the caches keep (below).
- **plsql:** the Go gate's PL/SQL input, lexed by galop's antlr-flavor lexer
  for `PlSqlLexer.g4` against ANTLR's, after a check that it gives ANTLR's
  tokens on every script. Its ratios, `plsql/w1/*/antlrflavor-vs-antlr`, are
  held to a fixed bar of 1, as in the Go gate.
- **plsql-native:** the same input, lexed by galop's native lexer for
  `PlSqlLexer.g4`, whose superclass is `PlSqlLexerMembers`
  (`plsql_native_test` checks its tokens against ANTLR's). Its ratios,
  `plsql-native/w1/*/native-vs-antlr`, are held to the same bar.
- **graphql:** graphql-java's `Graphql.g4` and four of its documents (13
  KB to 70 KB; see the [differential
  README](../differential/README.md#graphql-javas-grammar-and-documents)),
  the antlr flavor's only, as graphql-java would run it: its lexer, whose
  predicates run the grammar's code (`graphql`), its parser
  (`antlrflavor-graphql`), and its parser with a parse listener on it that
  counts rules, tokens and depth, as graphql-java's limits listener does,
  on ANTLR's parser too (`antlrflavor-graphql-listener`). A listener makes
  the flavor rebuild the contexts in ANTLR's order after the native parse,
  so this one times that rebuild.

It writes a report in the Go gate's format, and `//differential/cmd/perfjudge`
judges it against
[`differential/perf/java_baseline.json`](../differential/perf/java_baseline.json)
with the [rules](#the-baselines-rules) the other gates use.

- **Ratios, within 40%:** `<input>/w1/warm/native-vs-antlr` (the antlr
  flavor's `antlrflavor-vs-antlr`), galop's warm time
  over ANTLR's in the same round, after a second of passes of each for the JIT
  (the median over seven rounds of each round's ratio, each sample at least
  50 ms). An input with a ratio worse than its baseline is timed again, and
  judged on the better of the two. `<input>/w1/cold/native-vs-antlr` is one
  pass in a fresh JVM, class loading and ANTLR's ATN deserialization or
  galop's table decoding included: seven pairs of fresh JVMs, ANTLR's then
  galop's, and the median of each pair's ratio. An input with a cold ratio
  worse than its baseline is timed again too, and judged on the better of the
  two.
  An antlr-flavor lexer's warm ratio is the median of five fresh JVMs' warm
  ratios, each measured as above: how fast its scan runs depends on how the
  JIT compiles it, which differs from one JVM to the next (on PL/SQL, one
  JVM's ratio ranges from about 0.65 to 0.95 around a median of 0.78), and
  the median of five is what the bar can judge without flaking.
- **Counters, within 20%:** `native/<input>/bytes-per-pass` (the antlr
  flavor's `antlrflavor/<input>/bytes-per-pass`), the bytes galop's
  lexer (and parser) allocates in one warm pass, the median of seven, from the JVM's
  per-thread allocation counter. It does not depend on the machine's speed.
- **Counters, exact, on chain:** `native/chain/sll-states`, `sll-contexts`,
  `full-context-states`, `full-context-contexts`, `full-context-resets` and
  `cache-resets`: what the prediction caches hold after one pass in a fresh JVM,
  how often the full-context automata were emptied, and how often all of them
  reached their bound and started over.

CI runs it in the performance gate's job after the TypeScript gate, enforcing,
under its own time budget (10 minutes), past which it fails as not measured. Its
numbers are in the `perf` artifact (`perf-java.json`).

```sh
bazel run //differential/java:perfgate                   # report against the baseline
bazel run //differential/java:perfgate -- --enforce=true # exit 1 on a regression
bazel run //differential/java:perfgate -- --update=differential/perf/java_baseline.json
```

Both kinds of number are set from CI runs (ubuntu-latest), as the baseline's note
says.

## The Rust gate

`bazel run //differential/rust:perfgate` measures galop's Rust lexers and
parsers against ANTLR's Go lexers and parsers (ANTLR 4.13.1's generated code
on its Go runtime: ANTLR has no maintained Rust runtime) at their fastest:
ANTLR's `NextToken` loop with no error listener, its DFA cache shared by
every lexer of the process as ANTLR shares it; and ANTLR's parser SLL first
(SLL prediction, then LL over the same tokens where SLL reports a syntax
error), its DFAs shared as ANTLR shares them, against galop's
`parse_<rule>`. The Rust code is compiled as a Cargo release build compiles
it (`-Copt-level=3`, no debug assertions or overflow checks), whatever
Bazel's compilation mode. The inputs are the Java gate's:

- **signoz:** SigNoz's filter expressions, with SigNoz's `FilterQuery.g4`;
- **signoz-1k:** the same expressions joined with `OR` into 100 queries of
  about 1 KB;
- **gala:** every third file of the GALA corpus;
- **parse-signoz**, **parse-signoz-1k** and **parse-gala**: the same inputs
  lexed and parsed (from `query` and `sourceFile`), keeping those ANTLR's
  parser parses without an error;
- **parse-signoz-errors:** 300 mutants of SigNoz's expressions (one to three
  edits each, the Java and TypeScript gates' mutants), keeping those
  ANTLR's parser finds a syntax error in, parsed with error recovery:
  ANTLR's parser at its fastest there (SLL prediction with its default
  error strategy, which recovers and reports every error) against galop's
  `parse_query_with_recovery` (`bench --recover`).

The gate (`perfgate/main.go`) times ANTLR's lexer or parser in its own
process and galop's in a `bench` program it starts and drives (`bench.rs`,
built with the feature `parse` for a parser, given `--recover` for
parse-signoz-errors), one sample
of each in turn per round. It writes a report in the Go gate's format, and
`//differential/cmd/perfjudge` judges it against
[`differential/perf/rust_baseline.json`](../differential/perf/rust_baseline.json)
with the [rules](#the-baselines-rules) the other gates use.

- **Ratios, within 40%:** `<input>/w1/warm/native-vs-antlr`, galop's warm time
  over ANTLR's in the same round, after a second of passes of each (the median
  over seven rounds of each round's ratio, each sample at least 50 ms). An
  input with a ratio worse than its baseline is timed again, and judged on the
  better of the two. `<input>/w1/cold/native-vs-antlr` is one pass in a fresh
  process, ANTLR's ATN deserialization and the Rust code's first use
  included, galop's median over ANTLR's, of seven processes each.
- **Counters, exact:** `native/<input>/bytes-per-pass`, the bytes galop's
  lexer (and parser) allocates in one warm pass, counted by the `bench` program's
  allocator. Rust frees memory when it is dropped, so the count is the same on
  every machine and run.

CI runs it in the performance gate's job after the Java gate, enforcing, under
its own time budget (10 minutes), past which it fails as not measured. Its
numbers are in the `perf` artifact (`perf-rust.json`).

```sh
bazel run //differential/rust:perfgate               # report against the baseline
bazel run //differential/rust:perfgate -- -enforce   # exit 1 on a regression
bazel run //differential/rust:perfgate -- -update=differential/perf/rust_baseline.json
```

Both kinds of number are set from CI runs (ubuntu-latest), as the baseline's note
says.

### Against antlr4rust

`bazel run //differential/rust:vs_antlr4rust` times galop's Rust parsers
against antlr4rust's (the community's Rust target, on ANTLR 4.8; see
[design](DESIGN.md#against-antlr4rust)) with the gate's code and inputs:
parse-signoz, parse-signoz-1k, parse-gala and parse-signoz-errors. Both run in
`bench` programs built from the same `bench.rs`, in release builds (Bazel's
`opt` mode for antlr4rust's runtime and its crates, as for galop's code), the
other parser through a shim with galop's entry points
(`differential/antlr4rust/api.rs`). antlr4rust's parser runs at its fastest:
SLL prediction first, LL again over the input where SLL reports an error (the
default error strategy and SLL prediction when recovering), its DFAs shared by
the process as ANTLR's are. The parse workloads leave out the inputs
antlr4rust's parser rejects and the table says how many; then the two are
timed as the gate times galop against ANTLR (warm, the medians of seven
rounds; fresh, the medians of seven processes; the bytes a warm pass
allocates). Each workload's dumps (`dump.rs`) count the inputs whose trees
are the same, and recovering, whose errors are the same too.

It is a manual report and judges nothing: the Rust gate already holds galop
to a runtime ANTLR maintains (its Go parser), antlr4rust is a 2022 beta, and
building it would spend the gate's time budget. CI builds it, and `agree_test` (in the
differential tests) checks the two's trees on every SigNoz expression and
GALA corpus file. On Windows, Bazel needs the privilege to create symbolic
links (Developer Mode) to fetch antlr4rust's crates.
