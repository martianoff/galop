# galop design

This is the working design behind the [roadmap](ROADMAP.md): how a `.g4` grammar
becomes a parser, and the contracts between the packages that do it.

## Pipeline

```mermaid
flowchart LR
    src[".g4 text"] -->|g4.Parse| grammar["g4.Grammar"]
    grammar -->|g4.Check| diags["diagnostics"]
    grammar -->|atn.Compile| compiled["atn.Compiled<br/>Vocab, parser ATN + rule IR, lexer ATN"]
    compiled -->|analysis.Analyze| plans["decision plans"]
    compiled -->|lexgen| dfa["lexer DFA"]
    plans --> target["codegen.Target (Go)"]
    dfa --> target
    target --> files["generated files"]
```

| Package | Role |
|---|---|
| `g4` | `.g4` reader: lexer, parser, model, formatter, semantic checks |
| `atn` | Token numbering (ANTLR-compatible), the ATN, the parser rule IR |
| `analysis` | FIRST/FOLLOW, static LL(k) per decision, adaptive decisions, conflict report |
| `brackets` | Bracket pairs runtime prediction may read as one symbol (see [Bracket abstraction](#bracket-abstraction)) |
| `repair` | Where a failed SLL parse may be repaired, and so where groups may be read |
| `lexgen` | Lexer ATN → DFA with ANTLR's lexer semantics |
| `codegen` | The `Target` interface |
| `golang` | The Go target |
| `python`, `typescript`, `java` | The Python, TypeScript and Java targets |
| `targets` | The targets galop ships, and the test that `-check` and generation agree on them |
| `diag` | Diagnostics: ANTLR's error numbers and message formats, galop's own codes |
| `tool` | The command line: argument parsing, output layout, the per-file pipeline |
| `memlimit` | The soft memory limit `main` sets under a detected memory cap |
| `cmd/galop` | `main`: wires the targets and the file system into `tool` |

Each stage is a pure function of the previous stage's output, so stages that do
not depend on each other run concurrently (see [Concurrency](#concurrency)).

## Compatibility with ANTLR

galop's contract is "the same grammar means the same thing as in ANTLR 4":

- **Token types** are numbered as ANTLR numbers them (`atn/vocab.gala`): implicit
  literal tokens `T__n` in order of first use in parser rules, then the lexer
  rules that define a token, then `tokens {}` names, then names only referenced.
  As in ANTLR, the lexer rules are numbered in two passes: first those without
  a `type(...)` or `more` command, in file order, then those that are exactly
  one literal (with at most two commands) and have no type yet. A rule with
  such a command that is not one literal defines no token, and a parser rule
  that uses its name gets warning 125. A lexer grammar numbers its
  `tokens {}` names before its rules. Literal names (`'+'`) hold what ANTLR's
  generated code holds (`atn.LiteralName`): the escapes of `n`, `r`, `t`,
  `b` and `f` stay a backslash and the letter (`'\n'` is two characters),
  `\\` is a backslash (`'\\'` is named `'\'`), a code point given as a `\u`
  escape, or outside printable ASCII, is an escape with upper-case hex
  digits (`'é'` and `'\u00e9'` are named `'\u00E9'`), and other escapes lose
  their backslash (`'\''` is named `'''`). A code point past the BMP is
  `\U0001F600` in Go and Python, and its surrogates' escapes `\uD83D\uDE00`
  in Java and TypeScript (`atn.LiteralNameUTF16`). There galop differs:
  ANTLR's Java and TypeScript code holds the first escape and then the low
  surrogate itself, which no Go string can hold. `differential/literals`
  checks the Go names against ANTLR's, and the Python and TypeScript tests
  check theirs on the same grammar. Generated code can therefore consume
  tokens from an ANTLR-generated lexer and vice versa.
- **Decisions and alternative numbers** come from an ATN built the way ANTLR builds
  it (`atn/build.gala`): an optional block's alternatives and its exit share one
  decision; a loop has its own enter/exit (or repeat/exit) decision; a non-greedy
  quantifier puts the exit first; a block of single-token alternatives is a set, not
  a decision.
- **Prediction** picks the alternative ANTLR's prediction picks on every input ANTLR
  parses without a syntax error. Three mechanisms, chosen per decision by the analysis:
  1. *Static lookahead.* If the alternatives' lookahead languages (computed with
     global FOLLOW, i.e. any calling context) are disjoint within K ≤ 3 tokens, the
     decision is a `switch` on `LA(1)`, then `LA(2)`… Only one alternative can be
     viable on that lookahead in any context, so this agrees with ANTLR.
  2. *A guessing first pass*, for the decisions static lookahead cannot settle, in
     grammars whose parses may be repaired: the first pass takes the smallest
     alternative that automata built at generation time do not rule out, and a
     pass that reaches EOF has built ANTLR's tree; a failed one is searched by
     replaying it with the next guesses in ANTLR's order (see
     [Guessing first pass and search](#guessing-first-pass-and-search)).
  3. *Adaptive prediction*, where the first pass does not guess and after a first
     pass that the search does not settle. This is
     ANTLR's own prediction (its Go runtime 4.13.1, quirks included) run over the
     ATN, which generated parsers carry as Go literal tables:
     - **SLL first.** The calling context is a wildcard: a rule's end continues
       after every call of the rule. Prediction stops at a unique alternative or at
       an SLL conflict (`hasSLLConflictTerminatingPrediction`), which SLL settles by
       the lowest conflicting alternative. Prediction reads the token stream with
       each bracketed group, `( … )`, as one symbol (see
       [Bracket abstraction](#bracket-abstraction)), which keeps the cached DFA
       small: its states are computed at runtime and cached for the life of the
       process, as ANTLR caches them, and walking cached edges takes no lock.
     - **LL after a failed SLL parse.** A parse runs in SLL mode; if it hits a
       syntax error, the result is the parse ANTLR's LL mode gives, where an SLL
       conflict runs full-context prediction with the parser's real call stack
       (generated parsers push one `int32` return state per rule call) until
       ANTLR's stopping rule picks an alternative. This is how the GALA compiler
       drives ANTLR. galop gets that parse by
       [repairing the failed SLL parse](#repairing-a-failed-sll-parse) rather than
       rerunning all of it in LL mode, and caches full-context predictions. A
       first pass that succeeds always gives the LL tree (see
       [Why the first pass is exact](#why-the-first-pass-is-exact)) when the
       entry rule ends with EOF. A rule that does not (an expression parsed on
       its own) runs in LL mode from its first pass: at an SLL conflict, the
       lowest alternative may end the rule early and succeed, where ANTLR's
       full-context prediction drops an alternative that ended the entry rule
       once another one ends it further on (`a {} b` as an expression is the
       composite literal `a {}`, not `a`).
     - **Falling back where prediction fails.** Where SLL prediction finds no
       viable alternative but some configuration had already left the
       decision's rule, ANTLR takes the lowest such alternative and parses on.
       With an entry rule that ends with EOF the parse then fails anyway; one
       that does not can stop early without an error (`a {}; b` as an
       expression is `a`). The replay that finds ANTLR's syntax error (see
       [Reporting syntax errors as ANTLR does](#reporting-syntax-errors-as-antlr-does))
       makes those choices; when it finds no error, the parse runs again in LL
       mode, taking them. ANTLR's code for an optional block or a loop it
       decides by one token leaves the subrule on any token its alternatives
       do not take, with no prediction at all, so the replay records those
       exits as fallbacks too: where the generated lookahead, which
       follows the entry rule to EOF, finds no case (`s : 'x' ID* ;` on
       `x ,`), the rerun takes the exit and stops before `,` as ANTLR does.
     - **Contexts** are graph-structured stacks, hash-consed and merged with ANTLR's
       rules (`merge`, `mergeSingletons`, `mergeArrays`, wildcard root in SLL), so
       configuration sets, conflict subsets and DFA states are exactly ANTLR's.
       Tracking each stack separately is not just slower: with global FOLLOW the
       number of distinct stacks grows combinatorially.
- **Trees.** The Go target's `antlr` flavor (below) builds ANTLR's own context
  objects, so trees print identically with `antlr.TreesStringTree`. The default,
  `native` flavor builds the same tree in galop's own layout, and its
  `ToStringTree` prints what ANTLR's does.
- **Lexing** follows ANTLR's lexer: longest match, the earlier rule wins a tie,
  non-greedy loops stop at the first exit, recursive fragments work, `skip`, `more`,
  `type(...)`, `channel(...)`, and lexer modes (`mode`, `pushMode`, `popMode`; see
  [Lexer](#lexer-lexgen)).

The differential harness (`differential/`) checks all of this against ANTLR
4.13.1 on the GALA corpus, on random sentences `galop-sample` generates from the
grammar and on mutated copies of both; a performance gate keeps the counters of
runtime prediction and the speed ratios from regressing (see
[FUZZ_AND_PERF.md](FUZZ_AND_PERF.md)).

## The ATN and the rule IR (`atn`)

`atn.Compile(g)` returns `atn.Compiled`:

- `Vocab`: token names, literals, implicit flags, indexed by token type.
- `Parser`: the parser ATN. `States[i].Out` is ordered; for a decision state the
  i-th transition starts alternative i+1. `Decisions[d]` names the decision's
  state, rule, kind (`AltBlock`, `OptionalBlock`, `StarEntry`, `PlusBack`),
  greediness, alternative count and source text.
- `Rules`: the rule IR, one `RuleIR` per parser rule. It is the rule as a tree of
  `Step`s (`MatchToken`, `MatchSet`, `CallRule`, `Choose`, `Loop`, `RunAction`,
  `CheckPredicate`) annotated with decision ids and, for each rule call, the ATN
  follow state. Code generators walk the IR; the analysis works on the ATN.
  A call that ends an alternative returns where ANTLR's does: ANTLR's
  `TailEpsilonRemover` points a call whose follow state only leads, by one
  epsilon, to a block end or a loop back straight at that state, and galop does
  the same to its network and the IR once the rules are built. The remover
  walks each alternative of a block from its start when the block is made,
  and follows a rule call into the rule called, never to the state after the
  call: it reaches only the calls some path to which calls no rule, those
  whose right state ANTLR drops (see `dropsRight`), and only those galop
  points at the block's end. Calls ending alternatives of one block then share
  a return state, so two alternatives whose paths meet in such calls have the
  same context, which full-context prediction sees: it takes the lower
  alternative as soon as their configurations agree, as ANTLR does (Milvus's
  `(1 < A < {max)` reads as a range there, not as two comparisons). A call
  after another call keeps its own return state, and the configurations inside
  it stay apart from the other alternative's: in PHP's expression rule,
  `List '(' assignmentList ')' Eq expression` and `leftArrayCreation Eq
  expression` both match `list($a) = $d`, and with `$d $e` full-context
  prediction reads to `$e` and finds no viable alternative
  (`differential/tails`).
  The remover also points the last token of an alternative at the block's end.
  galop's network keeps a state of its own there, which the static lookahead
  relies on, and gives the transition tables of runtime prediction ANTLR's
  target (`ATN.PredictionState`). It matters where paths of one alternative of a
  decision reach the block's end by the same token through different
  alternatives of the block, with different contexts, as with the input
  `a a` in `e : e '*' e | 'a' | 'a' 'a'`. In ANTLR's network they are one
  configuration, whose contexts are merged before the closure goes on, and
  `canDropLoopEntryEdgeInLeftRecursiveRule` drops the way into `e`'s loop only
  if all the merged contexts allow it. With an end state each, the closure
  asked for each context alone and dropped it for some, and full-context
  prediction could settle on an alternative where ANTLR's finds none viable
  (`differential/tails`, entry `s4`).
  galop's network otherwise keeps its own states, numbered
  differently from ANTLR's; `ANTLRStates` gives ANTLR's number for the ones
  the antlr flavor needs (see [ANTLR's state numbers](#antlrs-state-numbers)).
- `Lexer`: the lexer ATN, rules in ANTLR's lexer order (implicit `T__n` rules first),
  `TokensStart` with one alternative per token rule, `RuleTokenType` per rule.
  Lexer commands sit on `LexerActions` transitions at the end of an alternative.

### Rules of single tokens

ANTLR's tool makes a parser block of two or more alternatives, each one token
or literal without a label, into one set transition (its
`BlockSetTransformer`), and the same with a rule's alternatives if the first
is not labeled (`# name`). `altsRule` in `atn/build.gala` does as the tool
does: the rule becomes one alternative that holds the block, so it has one set
match and no decision. A token listed twice, `EOF`, a `tokens {}` name and an
`<assoc>` option do not prevent it; an action, a predicate, a label, a
wildcard, a `~` set, parentheses, an empty or longer alternative and left
recursion do (`TestRuleOfSingleTokensIsOneSet` lists them, checked against ANTLR
4.13.1's ATN). For every grammar in `testdata/grammars` galop then has as many
parser decisions as ANTLR.

It matters most for a rule that lists the keywords usable as names. Through
1.0.1 galop kept an alternative per token there, and every configuration set
that could start a name held a configuration for each: on a MySQL grammar about
1,500 a set where ANTLR's hold 157. `RuleSets.g4` checks such rules' trees,
errors and recovery against ANTLR in every target.

### ANTLR's state numbers

The antlr flavor hands ANTLR's state numbers to whoever reads them: a
context's `invokingState`, the parser's `state` (`GetState()`) when an error
listener runs, and a `RecognitionException`'s `offendingState`, from which
ANTLR's runtime computes `getExpectedTokens()` by reading ANTLR's ATN at that
state and the invoking states of the contexts above it. These are the numbers
ANTLR's generated code sets with `self.state = N` (`p.SetState(N)`) before
each element: a rule call's and a match's left state, a precedence
predicate's, a block's or a `?`'s start state, a `*` loop's entry and, inside
the loop, its loop back, a `+` loop's block start and, inside, its loop back.

galop computes them as it builds its network, without ANTLR's tool or its
ATN: `ANTLRStates` maps each of galop's states to the state of ANTLR's that
the generated code has set when galop's walk is there. ANTLR 4.13.1's tool
numbers states in the order its ATN factory makes them (every rule's start
and stop state first, then each rule's elements in order, a block's start and
end after its alternatives, a loop's states after its block) and then numbers
them again without the ones it dropped (`ATNOptimizer.optimizeStates`). It
drops the right state of a simple element, a token, set, wildcard, rule call,
action or predicate (or a block of one alternative of one), when another
element follows it in its alternative (`elemList`), and the right state of the
element that ends an alternative of a block with a start state, through
blocks of one alternative, when the `TailEpsilonRemover`'s walk from the
alternative's start reaches it: the walk follows a rule call into the called
rule and never to the state after the call, so an element after one that
cannot be passed without calling a rule keeps its right state. A walk starts
at each alternative of every block as the block is made, so several can reach
an element, and an empty alternative, `()`, that ends a block's alternative
after a simple element loses its right state to the first and its left state
to the second: where blocks are nested, or where a later rule's block starts
with a call of the rule. The builder
follows both (`antlrSize` and `spot` in `atn/build.gala`), on ANTLR's view of the grammar:
a block of single tokens is one set, a rule of them one set match, and a
left-recursive rule's rewrite starts its primary block with the empty action
`{}` and each op alternative with its predicate. Where galop's network has
another shape than ANTLR's (a block galop matches as a set that ANTLR does
not), the element's states are numbered as ANTLR's, so the elements after it
are too.

`//differential/python`'s antlr flavor tests first check every state the
walk can be at against ANTLR's ATN (a call of the same rule, a match, a
precedence predicate of the same precedence, a decision of the same kind, a
loop back), as its `states_test` does for the other corpus grammars, then compare the numbers through the parsers (below).

### Left-recursive rules

Status: done. Both flavors generate directly left-recursive rules, with error
recovery and the converter. `//differential/convert` checks them against ANTLR
on a test grammar with each shape of alternative (`Shapes.g4`) and on four
corpus grammars (Milvus's filter expressions, CEL, SigNoz's having expressions,
Grule), and the performance gate holds Milvus's filter expressions to the 10×
target below. They were built in the phases below; in galop 0.4.0 they were
experimental, behind the `-Xleft-recursion` option, which is now accepted and
has no effect.

ANTLR 4.13.1 rewrites a directly left-recursive rule before building its ATN
(`LeftRecursiveRuleAnalyzer`, `LeftRecursiveRules.stg`), and galop must parse
what that rewrite means:

- **Classification.** Each outer alternative is *binary* (`e op… e`: starts and
  ends with a call of the rule, optionally labeled), *suffix* (`e op…`), *prefix*
  (`op… e`: ends with a call of the rule) or *other*. Alternative *i* of *n*
  (from 1) has precedence *n − i + 1*: earlier alternatives bind tighter.
  ANTLR's rewrite reads a call of the rule only when it has no element
  options: `e<x> '+' e` is no binary alternative to ANTLR, and `'-' e<x>` no
  prefix one. galop reports element options on a call of the rule at the start
  or end of an outer alternative of a rule that starts with itself as
  unsupported (error 500), rather than read the alternative either way.
- **Errors.** ANTLR's rewrite takes no rule with an argument list
  (`e[int d]`, even `e[]`): its `LeftRecursiveRuleWalker` leaves arguments out
  of the rules it reads ("shouldn't allow args, right?"), so ANTLR reports
  error 169, "rule e is left recursive but doesn't conform to a pattern ANTLR
  can handle", at the rule's name, in every target. It reports 169 too for a
  rule that starts with itself but has no binary or suffix alternative as
  the walker reads it, where a call with element options or arguments is an
  ordinary element: `e : e | ID`, `e : x=e # A | ID # B`,
  `e : e<p=1> '+' e | ID`, `e : e[1] '+' e | ID`
  (`g4.LeftRecursionConforms`). galop reports the element options of such a
  rule as this error 169, not as unsupported. The walker also fails, and
  ANTLR reports 169, on a left-recursive rule with `throws`, or with a block
  that has options or an action (`( options {...} : ... )`,
  `( @init {...} : ... )`). galop does not support those constructs, and
  reports them as unsupported (error 500) in any other rule; in a rule that
  starts with itself it notes where they are (`g4.Unwalkable`)
  and reports this error 169, with ANTLR's warning 83 for each block option
  (ANTLR 4.13.1 takes none). Such a rule cannot be printed, so `-format`
  reports it as unsupported. A rule whose every
  alternative is binary or suffix is error 147. galop reports both as ANTLR
  does, in rule order. ANTLR checks a combined grammar's lexer first, and
  its errors do not stop the parser's checks. In the parser it runs its
  basic checks, then the rewrite, then the rest, stopping after a step that
  found an error. So galop reports the rewrite's errors with the lexer's
  problems and the parser's basic checks' warnings, and leaves out the
  parser's later checks (missing or unexpected rule arguments, attribute
  references, implicit tokens, the parser's redefined actions). An error
  of a basic check (an undefined rule, a label on a block that is not a
  set) is reported in place of the rewrite's.
  One difference remains: an empty literal in a parser rule (error 174)
  comes with error 169, where ANTLR reports it alone (see
  [Known differences](#known-differences-from-antlrs-diagnostics)).
- **Loops that can match nothing, or EOF.** Building a recognizer's
  network, after its checks, ANTLR reports error 153 for each `*` or `+`
  loop of a rule whose body can match the empty string (`(ID?)*`, `(a)+`
  for a rule `a` that can), and error 148 instead in a rule that starts with
  itself, where the loop its rewrite makes counts too: `e : e ID? | INT`.
  After either it reports error 186 for the loop when the body can start
  with EOF (`EOF*`, `(a)+` for `a : ID? EOF`). The loops of a rule come
  inner first, the rewrite's last. Then, in a parser only, it warns (154)
  about each `?` block with an alternative that can match the empty string
  (`(ID?)?`). All are at the rule's name (`atn.ClosureProblems`).
- **Which errors stop what.** ANTLR reads the grammar first, and an invalid
  escape sequence in a literal or a range (error 156) stops it there: it is
  all ANTLR reports (`atn.LiteralEscapeProblems`; an escape in a set is found
  building the lexer's network and stops nothing). galop does not report a
  range's bad escape as 156 yet, but as a range it cannot read (error 503;
  see [Known differences](#known-differences-from-antlrs-diagnostics));
  such a range stops its loop checks too. It then processes a
  combined grammar's lexer, then its parser, each the same way: checks, then
  the network and its loops, then (in the parser) the analysis that finds
  mutually left-recursive rules (error 119). An error stops only the
  recognizer it is in, and only at the step it is found in. So galop
  reports a lexer's problems before the parser's, and a recognizer's loops
  after its other problems, whenever that recognizer's checks found no
  error: with the other recognizer's errors, with errors found building the
  network (an unknown mode, error 176), and with error 119. It counts a
  problem as the lexer's when it is in a lexer rule. When the loops' errors
  are reported, galop builds the networks then, for the problems found there
  and for error 119.
- **Rewrite.**
  `e[_p] : ( {} prefix-and-other alts ) ( {precpred(_ctx, prec)}?<p=prec> op-alt )* ;`
  The loop's alternatives are the binary and suffix ones in their original order,
  with the leading call of the rule removed. In a binary or prefix alternative the
  rightmost call of the rule gets a precedence argument: a binary one *prec + 1*
  (*prec* with `<assoc=right>` on the alternative), a prefix one *prec*. Every
  other call of the rule, and the entry call, has precedence 0.
- **Trees.** The rule's context starts as for any rule. A labeled prefix or other
  alternative replaces it with the label's context (`recRuleReplaceContext`). Each
  iteration of the loop makes a new context (the alternative label's, or the
  rule's) whose parent is the rule's caller, adds the previous context as its first
  child, stores it in the label of the removed left operand if it had one, and
  makes it the current context (`recRuleAltStartAction`,
  `PushNewRecursionContext`); at the end the outermost of them takes the original
  context's place (`UnrollRecursionContexts`). So `1+2*3` is
  `(e (e 1) + (e (e 2) * (e 3)))`.
- **Prediction.** `precpred(_ctx, prec)` is true when *prec* ≥ the precedence the
  rule was called with. Prediction only evaluates predicates met in the decision's
  own rule before any call: in full-context prediction at once against the current
  precedence, in SLL through ANTLR's precedence DFA (a start state per precedence,
  built by the precedence filter). A predicate that fails after prediction picked
  its alternative is ANTLR's `FailedPredicateException`, "rule e failed predicate:
  {precpred(_ctx, 2)}?".

What ANTLR 4.13.1's Go runtime does with precedence predicates in prediction
(`parser_atn_simulator.go`), which phase 2 reproduces but for the depth after a
return:

- **Which predicates count.** Only those met at closure depth 0, in the decision's own
  invocation of its rule (`inContext`), and only while computing a start
  state (`collectPredicates`); a closure after a token treats them as epsilon. A
  rule call adds one to the depth. A return to a caller on the stack takes one off in
  ANTLR's Java, Python and JavaScript runtimes, and nothing in its Go runtime
  (`closureCheckingStopState` pushes the return states with the depth they were
  reached at). There, a path that has left the decision's invocation for an outer
  one of the same rule is still at depth 0, and the outer invocation's predicates
  are checked against the inner one's precedence, which drops ways on that the
  grammar allows. With

  ```antlr
  prog : e EOF ;
  e : B? | D e n C | e D | e D C e ;
  n : C* ;
  ```

  ANTLR's Go parser reports an error on `dcdc`, which its other parsers accept as
  `(prog (e (e e d c e) d c e) <EOF>)`. Plainer rules do it too: with
  `e : e 'like' e | e 'like' e 'escape' e | ID`, it is an error on
  `x like x escape x like x escape x`. galop's Go target takes one off, as its other
  targets do, and builds that tree (`differential/returns`); 0.17.0 to 1.0.2 did as
  the Go runtime does, while their static lookahead did not, and could reject such
  input or build a tree no ANTLR parser builds. Semantic predicates that refer to
  attributes keep the Go runtime's rule (see "Semantic predicates"): none is
  evaluated in prediction once a path has called a rule, not even after the
  return.
- **Full context** evaluates such a predicate at once against the parser's current
  precedence (`precedenceTransition`): a failing path is dropped.
- **SLL** attaches it to the configuration (`SemanticContextandContext`).
  - A precedence decision (the loop entry) has a start state per precedence
    (`getPrecedenceStartState`), made by `applyPrecedenceFilter`: alternative 1's
    predicates are evaluated and failing configurations dropped, and a
    configuration of another alternative is dropped where an alternative-1
    configuration has the same state and context, unless it is
    `precedenceFilterSuppressed`. Closure sets that flag on a configuration that
    leaves a rule through a rule-stop follow link whose call was the decision
    rule's outermost one (`outermostPrecedenceReturn`: a call of the rule with
    precedence 0).
  - Any other decision with predicated configurations evaluates them when a state
    accepts or conflicts (`predicateDFAState`, `evalSemanticContext`): an
    alternative passes if one of its configurations has no predicate or a passing
    one; none passing is no viable alternative, one is the answer, several give
    the lowest. With LL fallback, a conflict first evaluates its predicates and
    goes to full context only if more than one alternative passes.
- **`canDropLoopEntryEdgeInLeftRecursiveRule`**, on by default
  (`lRLoopEntryBranchOpt`): closure skips a precedence loop entry's first
  transition (into the loop) for a configuration whose every return state is in
  the same rule and returns to the end of the loop's block. ANTLR tests this on its
  own ATN's shapes (the return state is the block's end, or leads to it or to a
  block end that leads to the entry); galop's network puts plain epsilon states
  between elements, so it follows the return state's chain of single epsilon
  transitions instead and accepts it when the chain reaches the loop entry
  (`StateLoopReturn` in the tables). The two differ for a call at the end of an
  alternative inside two or more nested blocks that are a choice, as the last
  `e` of `e : e '*' ('b' | 'c' ('b' | e)) | 'a'`: galop drops the edge there and
  ANTLR keeps it (parentheses around one alternative do not count). The edge
  leads to configurations another invocation mostly duplicates, but without it
  full-context prediction can settle on an alternative where ANTLR's finds none
  viable. So galop can report another syntax error, and recover to another tree.
  An example is `abcb` from `r` in this grammar:

  ```antlr
  r : r C ( | (B | r)) | B | A r D ;
  ```

  ANTLR reports `no viable alternative at input 'b'`, and galop `missing 'd' at
  '<EOF>'`. Of the 5,461 inputs of up to six tokens, 70 differ in their errors,
  36 of those also in the tree recovery builds; valid input parses the same.
- **Code generation.** ANTLR's LL(1) analysis stops at a predicate (`HIT_PRED`),
  so it never makes a decision whose lookahead meets a precedence predicate an
  LL(1) switch, and such a decision is predicted adaptively, Sync included. That
  covers the loop entry and the operator block, and any decision whose exit leads
  out of a rule into the loop of a left-recursive one.

How galop's runtime predictor does the same (`runtime_go.gala`): every decision
of a left-recursive rule gets one SLL start state per precedence, cached without
a lock. While a start state is computed, a precedence predicate met at depth 0
is evaluated at once, as full context does, and the loop entry's start state then
goes through ANTLR's precedence filter, with `precedenceFilterSuppressed` kept
per closure path. For a decision other than the loop entry ANTLR instead carries
the predicate to the state that accepts or conflicts; evaluating it at the start
removes the failing alternative's configurations earlier, which can only change
which token a "no viable alternative" error ends at, and the comparisons below
have found no input where it does. The first-error replay (`errors_go.gala`)
keeps the precedences of the calls on its stack, reports a failing
`CheckPrecedence` as ANTLR's Go runtime words it ("rule e failed predicate:
{p.Precpred(p.GetParserRuleContext(), 2)}?"), and builds its own flagged SLL
states the same way.

Checked against ANTLR 4.13.1: 20,000 random sentences of a grammar with every
kind of alternative (prefix, suffix, binary, right-associative, ternary, labels)
and 20,000 mutated ones give ANTLR's tree and ANTLR's first error, or no error
where ANTLR reports none; so do Milvus's 1,613 filter expressions, ten-expression
conjunctions of them, and 8,065 mutated ones (Milvus's entry rule has no EOF, so
ANTLR accepts many of them by stopping early). The native flavor's error recovery
gives every syntax error ANTLR reports in LL mode, and ANTLR's recovered tree, on
the 4,193 mutated sentences of that grammar ANTLR reports an error in (alternative
contexts, spans, error tokens and labels compared) and on 3,356 mutated Milvus
expressions. The antlr flavor builds ANTLR's contexts (types, spans, error nodes,
exceptions, labels, parent links) and reports ANTLR's errors on 20,000 sentences of
that grammar, half of them mutated, and on Milvus's 1,613 expressions and three
mutated copies of each; the converter turns ANTLR's tree into the native flavor's,
errors recovered, on the same inputs.

The phases, each tested against ANTLR before the next:

1. The rewrite: classification, `<assoc=right|left>` on alternatives, the rewritten
   rule as IR and ATN (`CheckPrecedence`, rule calls with a precedence, the context
   steps above, precedence decisions), and `-report` on it.
2. Prediction: precedence-aware static decisions, and the runtime predictor's
   precedence DFA, filter and full-context evaluation.
3. The native flavor: rule functions with `_p`, ANTLR's tree, the first-error
   replay (failed predicates included).
4. The antlr flavor: ANTLR's recursion contexts.
5. Error recovery in left-recursive rules, both flavors, and the converter.
6. The corpus: test grammars for each shape of alternative, then Milvus `Plan.g4`,
   SigNoz `HavingExpression.g4`, CEL and Grule; benchmarks.

**Performance target.** On Milvus's filter expressions, the native flavor's
throughput on 32 goroutines is at least 10 times ANTLR's, against two baselines:
ANTLR's default LL parse, which galop reproduces, and Milvus's own driver (pooled
lexer and parser, SLL first, LL again after an SLL error). Measured on ANTLR 4.13.1
with 1,613 expressions from Milvus's plan parser tests (about 33 bytes each), one
machine with 32 hardware threads:

| | ANTLR, default LL | ANTLR, Milvus's driver | target for galop |
|---|---:|---:|---:|
| 32 goroutines | 68k expressions/s | 104k expressions/s | ≥ 1.04M expressions/s |
| one goroutine, warm | 20.5 µs | 12.6 µs | reported |

Measured with phase 3, all in one session on the same
machine (the ANTLR numbers vary by about 20% between sessions):

| | ANTLR, default LL | ANTLR, Milvus's driver | galop, native |
|---|---:|---:|---:|
| 32 goroutines | 93k expressions/s | 124k expressions/s | 1.87M expressions/s |
| one goroutine, warm | 22.0 µs | 15.1 µs | 1.6 µs |
| allocations per expression | 308 (24 KB) | 187 (15 KB) | 9 (1.8 KB) |

Since then the native flavor copies trees and token lists out at exactly their
size (see `PFXRun`): a parse allocates 840 bytes, 8 allocations, and on 32
goroutines it parses 2.67M expressions/s, against 105k for Milvus's driver in
the same session. On 32 goroutines the garbage collector had set the pace: with
1.8 KB of garbage per expression, most of the time went to the heap's lock.

On these inputs 8% of the expressions send ANTLR's prediction to full context,
each time over a real ambiguity (19% of ten times longer ones, about 4 times
each). So the precedence decisions are settled at generation time wherever the
analysis can prove ANTLR's answer: the next token and a comparison with the
current precedence, no runtime prediction. The runtime port above is the exact
fallback for the rest, which should be rare. The performance gate times these
expressions on every pull request, against both baselines, and fails when galop's
warm throughput on 32 goroutines is under 10 times either one (see
[FUZZ_AND_PERF.md](FUZZ_AND_PERF.md#the-performance-gate-perfgate)).

## Analysis (`analysis`)

`analysis.Analyze(parserATN, maxK) Analysis` (types in `analysis/plan.gala`):

- `First`, `Follow`, `Nullable` per rule.
- One `DecisionPlan` per decision: its `Lookahead` tree (`Predict`, `Switch` on
  `LA(depth)`, `Adaptive` for the residue, `Conflicting` for entry rules
  without EOF), its class (`LL1`, `LLk`,
  `NeedsAdaptive`) and, for the report, example conflicting lookahead prefixes.

Lookahead sets are computed by walking the ATN from each alternative with an
explicit call stack; reaching a rule's stop state with an empty stack continues at
every caller's follow state (global FOLLOW). EOF is token -1 and is in FOLLOW of
the start rule(s) (rules nothing calls, not even themselves, as in ANTLR; see below). Decisions are independent of each
other and are analyzed concurrently.

Each walk is built from per-state templates: what a state reaches within its own
rule (the consuming transitions, the rules it calls, whether it ends the rule),
computed once per decision, so that a template holds no more than one rule. The
walk pushes return states on the configuration's stack as it enters the rules
called. What a rule left with an empty stack leads to, global FOLLOW, does not
depend on the walk: a decision computes it once per rule and Exit and every
walk that gets there takes it whole.

The lookahead tree is built token by token: after each token, the
configurations reached decide the subtree below, and a decision keeps each
subtree by those configurations so that tokens leading to the same ones share
it. A configuration is known there by a canonical state: a state whose only
way on is one epsilon transition (inside its rule) has its target's template,
so it stands for the state at the end of that chain. The tokens of a rule like
COBOL's `cobolWord : IDENTIFIER | COBOL | PROGRAM | …` each end in a state of
their own, and all of them go on by epsilon to the end of the rule; with
canonical states they share one subtree instead of building one each. A
decision whose clause and enclosing statement list both start with any of
hundreds of such words built hundreds squared subtrees at the third token
before (`differential/perf/grammars/Keywords.g4` guards it).

What a decision's analysis may cost is bounded (`analysisBudget`): in a grammar
like T-SQL's, whose statements have no separator and whose names may be any
keyword, a decision at the end of a statement would build a tree over the first
three tokens of every statement, and hundreds of decisions are like it. The
budget counts the steps of the walks, not time, so a grammar's parser is the
same on every machine. A decision past it gets the tree one token shallower
(down to one token, which has no budget) and no automaton; runtime prediction
decides what those leave open, as it does past three tokens, with the same
result. No corpus grammar reaches the budget.

On input it parses, ANTLR's LL prediction picks the smallest alternative that can
parse the rest of the input; it stops as soon as every group of configurations
with the same state and full stack has the same smallest alternative. The
analysis applies that rule statically, on groups that exist at runtime either
all or none in every calling context: configurations still inside the decision's
rule with equal state and stack, and configurations that left the rule after the
same number of tokens (they all passed through the same runtime configuration,
the rule's end with the caller's stack). So a true ambiguity such as
`typeAlias : identifier | type` resolves statically to alternative 1 after the
identifier, as ANTLR resolves it. A decision whose alternatives start with a
predicate is always adaptive: ANTLR evaluates those predicates while predicting.

That argument needs an entry rule that ends with EOF. Any rule can be an entry,
and where it does not end with EOF, full-context prediction knows that nothing
called it: an alternative that ends the entry rule stays possible whatever token
comes next, until another alternative ends it further on. Static lookahead
follows the rule's end into every call of it instead. ANTLR's SLL prediction
does too, so the two only part where SLL prediction meets a conflict and full
context takes over. The tree marks those places: a node is `Conflicting` where
more than one alternative is left after a token and either the configurations
are an SLL conflict or the stopping rule picks the smallest. A decision whose
alternatives never leave its rule has none, as none of them can end the entry
rule, and the SLL automata below have none, as a conflict stops their
construction. The stopping rule may pick the smallest before any token is read,
where every way on is common to the alternatives; ANTLR's prediction reads a
token all the same, and reports one that no way takes, so such a decision is
`Conflicting` as a whole.

A parse leaves the decision to runtime prediction at a `Conflicting` node when
its entry rule does not end with EOF and an alternative can have ended that rule
by the last token the lookahead reads (`EarlyTests`; `early` in the generated
parsers holds the entry rule). The plan keeps the rules its closures left with an
empty stack (`Ends`): if the parse started at such a rule, it can have ended
there. Every other parse takes the static answer; one whose entry rule ends with
EOF tests one field. A node that leaves every token to runtime prediction anyway
gets no test.

That the static answer is ANTLR's otherwise, where the entry rule can end
later, takes an argument. Let the answer be Y, after n tokens, and say no
alternative has ended the entry rule by then. "By then" includes ending it
exactly on the n-th token: the closure after that token counts.

1. The analysis follows every call of every rule, so its configurations cover
   the ones ANTLR's full-context prediction has after these tokens. None of
   those has ended the entry rule, so ANTLR holds no alternative that ended and
   stays possible whatever comes next.
2. Y is the only alternative left, or every configuration of another
   alternative has one of Y beside it with the same state, stack and Exit. The
   second is what static lookahead relies on everywhere. Two such
   configurations left the decision's rule after the same token, so they
   returned to the same caller. Whatever one does from there, the other does at
   the same token, and that includes ending the entry rule later. So ANTLR's
   stopping rule holds after n tokens, with Y as its answer, and it does not read
   on.
3. ANTLR may have stopped earlier. Its answer then is the smallest alternative
   of every group, which has to be left after n tokens as well, so it is Y.
4. If ANTLR has no configuration left after n tokens, no alternative can read
   them, and none ended before. The input is a syntax error with either answer,
   though the two alternatives may differ.

No input is known on which the closure after the n-th token makes a difference to
a parse; the argument needs it, and `TestEndsOnTheLastToken` keeps it. A
parse that used the static answer wherever this allows, on random grammars, gave
the tree and verdict of one that predicted at every `Conflicting` node.

Without the restriction, Chain.g4's entry rule, `prog : stat* ;`, made every
`a::b` in an expression a full-context prediction, though a statement goes on
after it: 13% more of them on the performance gate's input.

The Go parser of a grammar
without runtime prediction keeps no call stack to predict with. It reads on in
such a parse as well, notes that it did, and afterwards replays ANTLR's parse
(as it does for a syntax error) and parses again with the alternatives ANTLR
chose (`chooseSource` in `golang/errors_go.gala`), so that other parses need not
keep the stack. `Early.g4`, in the parser tests of every target, has three
shapes that need this.

ANTLR's code generator makes a decision a switch on one token where the
alternatives' lookahead sets are disjoint. A token in none of the sets is then
an error in a block, and ends an optional block or a loop, with no prediction
(`SwitchMiss` in `analysis/errorsets.gala`). The Python, TypeScript, Java and Rust
parsers do the same. Runtime prediction, where every other decision sends such a
token, falls back on an alternative that ended the decision's rule, as ANTLR's
prediction does, and an entry rule without EOF would then end there without the
error ANTLR reports (`either` in `Early.g4`). The Go parsers take that fallback
only where their replay of ANTLR's parse did.

ANTLR's tool lets EOF follow only a rule that nothing calls, not even itself, and
so does galop's analysis (`startRules`). A parse can start at a rule that only
calls itself too. What happens at the end of its input depends on the decision
there:

- Where ANTLR's code is a switch, it has no case for EOF: a block reports an
  error (`alone` in `Early.g4`), an optional block or a loop ends.
- Where it predicts, prediction finds nothing that goes on, and falls back on the
  first alternative with a configuration that has ended the rule and waits for a
  token that follows a nested call. It reports an error if there is none.

Input that ends where such an entry rule can end is ordinary, so static lookahead
takes that fallback itself (`fallbackAtEnd`), unless the configurations there are
in an SLL conflict, which runtime prediction settles. At the loop entry of a
left-recursive rule, leaving the loop is the only alternative that can have ended
the rule before the first token. ANTLR's precedence filter first drops its
configurations that wait for an operator of the loop, so what is left waits for
another token, such as the `)` of `'(' e ')'`. Where there is one, the static
lookahead leaves the loop at EOF (`leaveAtEnd`); where there is none, runtime
prediction finds out.

| Entry rule | Input | ANTLR and galop |
|---|---|---|
| `li : X li \| ;` | empty, `x`, `x x` | `no viable alternative at input '<EOF>'` |
| `lo : X lo? ;` | `x`, `x x` | the same |
| `bi : bi Y bi \| X ;` | `x`, `x y x` | the same |
| `e : e Y e \| '(' e ')' \| X ;` | `x`, `x y x` | parsed |

An entry rule that ends with EOF, `whole : bi EOF ;`, takes all of these inputs.

The **conflict report** (`galop -report`) lists every decision that is not
statically decided, with its rule, source text, the alternatives in conflict and an
example lookahead. It is the grammar lint the roadmap describes.

### Runtime prediction

Static lookahead settles most decisions (86 of `gala.g4`'s 107). The rest are
guessed by the first pass from automata built ahead of time, and checked by
finishing the parse; ANTLR's own algorithm, over tables compiled into the
generated file, predicts them only where the first pass does not guess, after a
search that does not settle a failed first pass, and to report errors. Every
answer is ANTLR's. Five additions keep those answers and cut what they cost:

```mermaid
flowchart TD
  d["A decision"] --> k{"Settled by the next<br/>three tokens?"}
  k -- yes --> sw["switch on the tokens"]
  k -- no --> a{"Its SLL automaton settles<br/>every input?"}
  a -- yes --> au["precomputed automaton"]
  a -- no --> e{"First pass of an entry<br/>that may be repaired?"}
  e -- no --> p["SLL prediction at runtime,<br/>bracketed groups read as one symbol"]
  e -- yes --> g{"The generator's plan"}
  g -- "go on or stop" --> gu["guess: go on"]
  g -- "long shared prefix" --> sc["scan the prefix,<br/>guess among the rest"]
  g -- other --> bo["bounded automaton,<br/>guess among the rest"]
  gu --> ok{"The first pass<br/>parses the input?"}
  sc --> ok
  bo --> ok
  p --> ok
  ok -- yes --> tree["ANTLR's tree"]
  ok -- no --> s["Search: replay with the next guesses,<br/>in alternative order"]
  s -- "a replay parses" --> tree
  s -- "budget spent or<br/>no guess left" --> f["First pass again, predicting"]
  f -- parses --> tree
  f -- fails --> r["Repair: replay, checking conflicts<br/>with cached full-context prediction"]
  r --> res["ANTLR's tree, or ANTLR's error"]
```

| | What it does | Off when |
|---|---|---|
| [SLL automata](#sll-automata) | decide a decision without runtime prediction | always tried, and kept only when the automaton settles every input (none in `gala.g4`) |
| [Bracket abstraction](#bracket-abstraction) | reads each bracketed group as one symbol, so prediction stops scanning operands | `-Xno-brackets`; the grammar has actions, predicates or left recursion, or no entry rule may be repaired (the grammar's `repair.Plan`: no bracket families are generated); an entry rule that may not be repaired; after a failed first pass |
| [Guessing first pass](#guessing-first-pass-and-search) | settles every runtime decision of a first pass without predicting: go-on-or-stop decisions guess, others are scanned or read a bounded automaton; searches a failed first pass by replaying it with other guesses | whenever repair is off (below), and after the search; in the Go antlr flavor, which predicts wherever more than one alternative is left and never searches |
| [Repair](#repairing-a-failed-sll-parse) | settles a failed first pass with a few full-context predictions instead of ANTLR's whole-input LL rerun | the grammar has actions, predicates or left recursion, or the entry rule does not end with EOF or can be called again from inside itself: then the parser reruns in LL mode, as ANTLR does; also after 8 passes, or once its replays would cover more tokens than the input holds |
| [Full-context cache](#full-context-cache) | caches full-context prediction per decision and call stack | under call stacks deeper than 64 frames; it starts over past 32,768 states, 2^20 contexts or 2^21 configurations |

The sections below take them in that order: what is decided ahead of time,
how runtime prediction reads the input, what happens when its first pass fails,
and why the result is ANTLR's.

### SLL automata

When static lookahead leaves part of a decision to adaptive prediction, the
analysis tries to build the decision's SLL DFA ahead of time by subset
construction (`Automaton` in `analysis/plan.gala`), and keeps it only if it
settles every input on its own; the decision then needs no runtime prediction
at all. States are sets of SLL configurations with graph-structured contexts
and a wildcard root, as in ANTLR's `ATNConfigSet`; a state is final when one
alternative is left. On EOF, a state leads to the alternative that can end a
start rule, past further EOFs if a rule that ends with EOF is called by one that
reads another: after the first, ANTLR's closure takes EOF as epsilon
(`treatEofAsEpsilon`; `TwoEofs.g4`). Construction gives up at the first SLL conflict
(`hasSLLConflictTerminatingPrediction`), at contexts deeper than 64 frames and
past 50 states, and the decision is predicted at runtime instead, over
bracketed groups (next section). For `gala.g4` that is every adaptive
decision, and the generated parser shrinks from 577 KB to 506 KB. The static
lookahead tree stays in front: its unsettled leaves, and any token past the first that it does not
expect, go to runtime prediction, which finds a syntax error where ANTLR's SLL
prediction finds it.

The Go target writes an automaton as a `switch` per state, with a label and
`goto` between them. Where a loop of the automaton is entered at more than one
state (`isReducible` in `golang/parser_emit.gala`), it writes a loop over a
variable that holds the state instead: Go up to 1.24.7, and 1.25.0 and 1.25.1,
can compile `goto` code with such loops wrongly (golang/go#75569), and the
automaton then rejected valid input or never returned
(`differential/irreducible`). Among the corpus grammars only fileseq's has one.

The Go target writes the tree as nested `switch` statements, one per token
read, and drops what does not change the answer. A case whose code is what
the switch does with a token no case has (its default, or the dead end after
it) is left out, and cases with the same code become one case with all their
tokens. Lookahead only reads tokens, so a switch with no case left is that
one statement. In a decision such as PostgreSQL's `substr_list`, whose
alternatives all start with `a_expr`, every two- and three-token lookahead
after most first tokens leaves the decision to runtime prediction, and the
megabytes of switches that read those tokens become one call. On that grammar
the antlr flavor's parser goes from 38.1 MB to 9.6 MB, the native flavor's
from 34.4 MB to 12.5 MB.

The other targets write the tree the analysis simplifies for them
(`DecisionPlan.WithoutIdleTests`): without the tests past the first token
after which the decision goes to runtime prediction whatever the token is, and
with one case for the first tokens that lead there. The Go generator keeps
the whole tree, as the alternatives a test leaves open are those its native
parser guesses among. In PostgreSQL's TypeScript parser 669 tests of a token
past the first are left of 5,904. The parsers so read no token ahead that
runtime prediction would not, which matters to a grammar with code: reading a
token reports the lexer's errors before it.

A case lists at most 8 tokens. A longer one, such as the 155 keywords that sq's
SQLite grammar lets be names, tests the token against a bitset instead,
after the switch of the short cases (`PFXInLook`): the bitsets of all
decisions are one shared table, `PFXLookSets`, by token type + 1, and
equal sets share a row. The cases are disjoint and each one's code returns,
so the order of the tests does not matter. A bitset is a few words where a
case list is a search over every token, in the source and in the binary.
sq's SQLite parser goes from 4.8 MB to 1.7 MB (native) and its stripped
binary grows 1.21 MB where ANTLR's grows 1.95 MB.

Decisions whose alternatives start with a predicate stay `Adaptive` (always
full LL), because ANTLR evaluates those predicates while predicting.

### Bracket abstraction

Most of the prediction work in a grammar like GALA's is scanning: deciding
whether `f(a, g(b))` continues a call or ends a statement means reading past
the whole argument list, and every nesting deepens the SLL contexts, so the SLL
DFA has no end and a corpus builds tens of thousands of states. Runtime
prediction therefore reads the input with every bracketed group as one symbol:
a configuration about to consume an opening bracket jumps straight to the state
after the matching closing bracket in the same rule alternative. A parse that
reads groups pairs the brackets once, by a stack over the token types
(`PFXBracketMatch`);
an opener without a well-nested closer, which only input outside the language
has, is read as a plain token.

The `brackets` package infers the brackets from the grammar, with nothing
configured:

1. A candidate pair (o, c) is a token o that every path from every transition
   accepting o is followed by c, within the rule (tokens of called rules do not
   count).
2. The candidate openers of one closer form a *family* (`'(' NL_LPAREN … ')'`).
   The family keeps the largest set of openers for which every rule's own
   tokens stay balanced on every path: no closer without its opener, no rule end
   inside a bracket, no crossing with another family, bounded nesting, no token
   set holding brackets of two kinds. An opener in several families stays in
   the one whose closer always comes last.
3. Families that cannot be used together are dropped until the rest keep every
   rule balanced together. For each transition that opens a bracket the
   analysis records the states after its closer (`PFXAfterState`).

`galop -report` lists the families and every candidate pair left out, with the
reason. For `gala.g4` the families are `( NL_LPAREN … )`, `[ … ]` and `{ … }`.

**Why it is sound.** When every rule's own tokens are balanced, every
derivation pairs brackets the way the token stream does: an opener and its
closer sit in one rule alternative, and what lies between is balanced too. So
every path of the SLL simulation over the real tokens has a path over the
abstract stream, ending in the same configuration: abstract configurations
over-approximate SLL ones, which over-approximate LL ones. An alternative dead
in the abstract simulation is dead in LL. The pairing is the stream's own: an
opener's closer is the first point after it where the brackets in between
balance, so any derivation that closes it closes it there; an opener that never
balances is read token by token, which is exact.

The abstract symbols extend the token alphabet (a token edge per token type, a
group edge per opener), so one cached DFA per decision serves both; it is
built lazily and shared by all parses, as before.

On the GALA corpus the abstract DFA has about 1,000 states where the SLL DFA
had 13,500 (30,000 on the held-out code of gala_team, gala_tui and
gala-server, against about 1,100), so runtime prediction over groups builds a
tenth of the cache. With the guessing first pass below, a parse that the first
pass or the search settles builds none.

### Guessing first pass and search

Many runtime decisions are only "go on or stop": a loop of binary operators or
postfix suffixes, an optional type. In a grammar without separators between
statements, like GALA's, the next token can usually start the next statement
too, so SLL prediction reads ahead to a conflict and takes the lowest
alternative, going on, almost every time. In an entry rule that may be repaired
(the same conditions as for repair, below), the first pass skips that work: at
such a decision it guesses going on, without predicting.

**Why it is exact.** On input ANTLR accepts, its tree is the leftmost-choice
derivation: at every decision, the smallest alternative that still lets the
whole input parse (see [Why the first pass is exact](#why-the-first-pass-is-exact)).
A guess takes the smallest alternative no test ruled out, as an SLL conflict
does, so a first pass that reaches EOF has built ANTLR's tree, and a wrong guess
can only make the pass fail. Which decisions guess affects speed, not results:
the generator picks greedy loops and greedy optional blocks of one alternative,
except a block that starts with a rule call and ends with a token, such as
`(simpleStatement ';')?`, which the token after a long prefix decides.

**The other decisions.** A decision that is not go-on-or-stop is settled by
the generator's plan for it (the `guess` package), still without runtime
prediction, by ruling alternatives out and guessing the smallest left:

- *Scanned*, when alternatives share a long prefix and the token after it tells
  them apart: `expression '...'` against `expression`, `simpleStatement ';'`
  before an `if` condition, an assignment against an expression statement, a
  lambda's `( … ) type? =>` against a tuple. An alternative made of rule calls,
  optional blocks and tokens before its first token has a *requirement*: scan
  those steps from the decision's token and stop at that token. The scan of a
  rule runs its automaton (below) until a symbol has no move. The generator
  checks that the requirement is sound: each rule's derivation is followed by
  symbols that are no move from any state where the rule can end (so the scan
  stops exactly where the derivation does), an optional block's first symbols
  differ from what follows it, and no token in it opens a bracket. Then an
  alternative whose scan stops anywhere else is not viable. A requirement that
  fails the check is not used (`e '!' | e` with `e : ID ('!' ID)?` is one: `e`
  can go on with `'!'`).
- *Bounded*, otherwise: an automaton over the decision's next symbols, up to
  16 states; past them, and after EOF, the parse guesses among the
  alternatives the state still holds.


Scans and bounded automata read bracketed groups as one symbol; in a grammar
without bracket families they settle too little, so its other decisions are
left to runtime prediction (go-on-or-stop decisions still guess).

Both kinds of automaton are built ahead of time by an abstract simulation of
the ATN: each bracketed group is one symbol, as runtime prediction reads it,
and the call stack keeps up to 64 return states (1 for a scan); a rule end
with the frames below dropped continues after every call of the rule. Every
path of the parser has a path in the simulation, so what an automaton rules out
is ruled out for the parser, and the guesses stay exact. The tables are static
data in the generated parser. A scanned decision with an alternative that has no
requirement also reads a bounded automaton. For `gala.g4` the plan scans 7
decisions, reads a bounded automaton for 4 and guesses go-on for 10, so no first
pass of `gala.g4` predicts at runtime. In general a first pass still predicts a
decision with more than 63 alternatives or whose alternatives start by
consuming at the decision state itself, and every decision of a parser with
2^20 states or more.

**How.** Every guess point of the first pass, the guesses and the SLL
conflicts, goes through one function that records the alternatives not ruled
out (a conflict's are its conflicting alternatives). When the pass fails, the
search replays the parse, changing the latest guess point with an untried
alternative to its next alternative and keeping the choices before it. This
tries choice sequences in increasing lexicographic order, so the first replay
that reaches EOF is the leftmost-choice derivation, ANTLR's tree, found without
runtime prediction. When the search stops without a parse, the first pass runs
again without guessing, and the parse goes on exactly as it would have without
the search: the pass over tokens, repair or the LL rerun, and ANTLR's syntax
error if the input is not in the language.

**Cost bound.** A replay reads the input from its start. The search stops
after 64 replays, once its replays have read 4 times the input's tokens (at
least 16,384 tokens, so a short input still gets its replays), or after 16
replays in a row that fail no further into the input than the furthest failure
so far: a search that will succeed fixes its wrong guesses one by one and gets
further with each, while on input outside the language every replay fails
about where the first pass did. A file the search does not settle costs at
most about 5 passes more than before (the search and the first pass again),
then what it cost before; an early wrong guess the search does not reach is
found by what follows it. Input whose brackets do not balance is not in the
language (every sentence is balanced, see [Bracket abstraction](#bracket-abstraction)):
it does not guess at all and costs exactly what it cost before. Stopping the
search early is always exact, since what follows it is.

**Searching item by item.** In the Go native flavor, the search no longer
reads the input from its start for every replay when the entry rule is a list
of items: a loop over one rule call among the entry rule's own steps, such as
`topLevelDeclaration*` in `sourceFile : packageClause importDeclaration*
topLevelDeclaration* EOF`. The entry must be one the first pass guesses in (it
ends with EOF, nothing it calls can call it again, and the grammar has no
predicates, actions or left recursion). Its first pass parses each iteration,
an *item*, through one function that records where the item started and ended
in the token list, the tree's arrays and the record of guess points. The
search makes the same replays in the same order, but each parses only from
the item where it changed a guess:

- When an item fails, the replays that change only that item's own guess
  points (the latest ones, so the first the search changes) replay that item
  alone, from where it started, in the middle of the pass. One that parses it
  lets the pass go on.
- When none is left there, the pass fails and the search goes on as before,
  with a replay from the first token. That replay takes each item of the
  previous replay whose guess points all come before the one it changed as it
  was: it made the same choices up to that item's end, so it would build the
  same nodes, and those are still in the tree's arrays, which a pass only
  appends to and takes back only to an item that has not ended. Only replays
  from the first token record their items, so a first pass that succeeds
  allocates nothing for them, and the first such replay parses the items
  before its change again.

A replay is charged the tokens it parses, not those it takes as they were, and
the bound of 64 replays applies to the replays of the whole pass and, apart, to
those of each item: a large input has many items that may each need a few.
The bounds on stalls and wide guess points are unchanged. On a large input
whose items each need a guess or two, the search used to stop after a few
passes over the whole input and leave it to the repair or the LL rerun, several
passes more; now it settles each item where it is (see
[Why a retry of one item is exact](#why-a-retry-of-one-item-is-exact) and
[Performance](#performance)). The antlr flavor searches as before: its
contexts cannot be taken back to an item.

**The antlr flavor does not guess.** In the Go antlr flavor, a first pass
makes no guesses: where a decision's lookahead, scan or bounded automaton
leaves one alternative it takes it, and where more than one is left it
predicts, as ANTLR's SLL pass would. An SLL conflict takes its lowest
alternative, as ANTLR's SLL pass does, rather than becoming a guess point,
and a first pass that fails goes on to the repair or the LL rerun with no
search. Its parse builds ANTLR's contexts as it goes, so every replay of the
search would build them again, and on some grammars wrong guesses are the
rule: openCypher's `Cypher.g4` guessed a property lookup (`n.name`) and a
projection item (`n.name AS x`) wrong, so a query with four of them took 13
passes, and a drop-in parse was slower than ANTLR's. Predicting costs a
little where a guess would have been right and saves a whole pass where it
would have been wrong. A first pass still fails where SLL prediction's
answer is not LL's, as ANTLR's SLL pass would, and the repair settles it
with one replay (in `Cypher.g4`, a predicate before a space and `)`, as in
`count( p IS NOT NULL )`). The native flavor, whose replays build nothing
but arrays it takes back, keeps guessing. The trees and errors are the same
either way (see *Why it is exact* above).

### Repairing a failed SLL parse

When the SLL pass fails, ANTLR parses the whole input again in LL mode, which
runs full-context prediction at every SLL conflict, tens of thousands in a
large file, while the SLL answers that were wrong are a handful. galop's
generated parsers find the same LL parse without most of that work.

**Why it is exact.** At an SLL conflict, ANTLR's LL prediction is the lowest
alternative that can still complete the parse. Configurations with the same
state and stack have the same future, so when LL resolves a conflict every
alternative in a group can finish if any can; and an alternative lower than the
SLL answer was dead already in SLL, whose configurations cover LL's. So a parse
that reaches EOF proves its choice at every conflict where it took the SLL
answer: that alternative completes, the lowest that does. Only where it takes
another alternative does it need full-context prediction, which then decides.

**How.** If the SLL pass met no conflict before its error, every decision it
made is LL's and LL mode fails at the same token, so that is the result.
Otherwise a repair pass replays the parse from the start and records each SLL
conflict: decision, token, the alternative taken and the call stack. After a
syntax error it checks the pass's conflicts with full-context prediction:
first the 8 before the error, backwards, then the rest forwards from the start,
as LL mode meets them. It switches the first one it finds whose LL answer
differs and replays. When none differs, LL fails too: at the earliest conflict
where no alternative is viable, or where the pass failed, with the error and
the position LL mode reports there. The conflict to switch is almost always
within a few of the error (on the GALA and held-out corpora and 10,000 mutants
of them, at most 5 back), so a valid file needs a handful of predictions,
while a file with a real syntax error and nothing to switch costs at most 8
predictions and one replay more than the rerun.

**Cost bound.** Each switch adds a pass, and a file the repair cannot finish
would pay for its passes and then the rerun. So the repair gives up and runs
the whole-input LL rerun once the passes after the first would replay more
tokens than the input holds, or after 8 passes. A file the repair gives up on
costs about two SLL passes more than the rerun (the first pass and the replays
after it), and the rerun itself runs full-context prediction at every conflict,
which costs more than an SLL pass. On the two
corpora and 20,000 mutants of them, a file with a real syntax error needed
at most 4 passes; 5 of the GALA corpus's 14 files that need the LL stage fall
back. On the held-out corpus (see `differential/`) the two
files that needed the LL stage took 2 full-context predictions instead of
about 15,000.

A repair replays the parse, which would run embedded actions more often than
ANTLR's two passes do, and its argument needs a successful parse to end at
EOF and prediction without semantic predicates. So the generator enables it
only for grammars without actions, predicates or left recursion, and an entry rule repairs only if every
way through it ends by matching EOF (others rerun in LL mode, as ANTLR's prefix
parses drop configurations that end early). An entry rule that some rule it
calls can call again also reruns: there a full-context merge can drop the
empty context LL prediction ends with.

### Full-context cache

For a decision and a call stack, full-context prediction depends only on the
tokens ahead, so the predictor caches it like the SLL DFA, as a DFA per
(decision, stack) with its contexts in its generation's pool, which is never
reset and, as the SLL DFA's, keeps only the contexts of its states and start
keys (see "The SLL DFA cache is bounded" below). A start state is keyed by the decision, the precedence (for a
left-recursive rule's decision) and the stack, and found by a hash of the key;
its entry keeps the stack to check the key against, and the stack's context in
that pool (its return states interned as a chain of singleton contexts, so
stacks share their common bottoms). Finding it is one map access and a
comparison of stacks. Finding the stack's context frame by frame instead, as
0.10.2 to 0.14.0 did, cost a dependent map access per frame: recovering from
an error in a GALA file predicts about 2,200 times with full context, under
stacks 18 frames deep on average, and those accesses made the recovering
parse 7% slower.
A start state's configurations hold the stack's context too, so every stack
of deeply nested input gets states of its own that no later prediction meets:
predictions under stacks deeper than 64 frames (`PFXFullMaxDepth`) run
uncached, as ANTLR runs every full-context prediction. (Keying by the stack's
bytes and caching every depth kept 350 MB for good after one Milvus filter
nested 8,000 deep, #118; now it keeps nothing measurable, and the parse takes
1.6 s instead of 1.8 s.) Finding a cached start state takes a read lock and
walking cached edges no lock; new states are built under the write lock.

The cache is bounded as the SLL DFA cache is (see "The SLL DFA cache is
bounded" below, with the parsers' concurrency): once its generation holds
32,768 states, 2^20 contexts, 2^21 configurations or 2^21 start entries,
frames of their stacks and values of their predicates together, it starts over with an
empty one, and a prediction walking the old generation finishes uncached where
it would need a new state. Stopping growth instead, as it once did, kept its
first inputs' states for good, and every later prediction it lacked ran
uncached. `PFXFullStats` reports its states, the most any generation held and
the resets; `PFXFullReset` empties it; `PFXFullMaxStates`,
`PFXFullMaxContexts`, `PFXFullMaxConfigs` and `PFXFullMaxFrames` set the
bounds.

A start state that collects semantic predicates depends on their values,
and no later state collects any, so the cache keys such a start state by the
values of the predicates its closure took as well. An entry records the
predicates its closure took, in the order it first reached them, and what
they evaluated to; a lookup evaluates them in that order, and takes an entry
where all of them agree. Where no entry agrees, the cache computes the start
state with the values known so far; a predicate it meets with no value
stops that computation, and the parser evaluates it and the computation runs
again. The parser evaluates predicates only outside the cache's lock, since a
predicate's code may parse with the same grammar on another parser. The values
a prediction evaluated live on the parser's stack of them for that prediction:
where its walk falls back to an uncached one (the generation was replaced, or
an edge's state passed a bound), that one evaluates none of them again, and a
prediction a predicate's code runs on the same parser keeps its own. Each
generation counts its entries and their predicates' values against the
frames bound, so start states that differ only in values can't grow it
unbounded even under an empty stack.

Why an entry whose values agree holds the start state ANTLR computes:
ANTLR's full-context closure (`closure` from `computeStartState`, the only
one that collects predicates) evaluates a predicate where it reaches it, in
`predTransition`: it seeks the input to the decision's first token and calls
`evaluate(parser, outerContext)`, which passes `outerContext`, the context of
the rule invocation the decision is in, to `Sempred` when the predicate
refers to the rule's attributes or `$ctx` (it is context-dependent), and
nil otherwise. A context-dependent predicate is collected only before the
path has called or left a rule (depth 0 in the Go runtime, which a return does
not restore); one met later is passed as true, without evaluation. A predicate that fails
ends its path, and one that holds continues it. So the closure is a function
of the key (decision, precedence, call stack) and of the values of the
predicates it reaches, and of nothing else: what a predicate reads, the
parser's fields, the input at the decision or `outerContext`, only reaches
the closure through its value. galop's `PFXFullStart` runs at the decision's
first token and evaluates a predicate with `sempred`, under the parser's
current context, which is `outerContext`, so it computes the values ANTLR's
closure would. Now take an entry whose recorded values agree with these. A
closure under the current values runs as the recorded one did up to the
first predicate it reaches; that predicate is the entry's first, and its
value agrees, so the two go on alike up to the next, and so on: the closure
reaches the entry's predicates and no other, and ends with the entry's
configurations. Because the outer context and the input reach the key only
through the values, the key need not hold them, and a parser whose
predicates read its own state can share the cache with another whose
predicates give other values. The same argument says where a lookup stops:
where answers agrees with an entry's first n predicates, ANTLR's closure
reaches the next, so the lookup evaluates that one, and no predicate past the
first that disagrees, which ANTLR's closure would not reach. A prediction
evaluates each predicate once, in its lookup or in a walk that falls back
uncached, where ANTLR evaluates it on every path of the closure that meets
it, so counts of evaluations differ, as they already do
(see [Semantic predicates](#semantic-predicates)). `differential/preds`
checks this on `Flip.g4`, whose predicates take other values from one
statement to the next under the same call stack, read the input and a rule's
argument, and guard one another, on one goroutine, with the cache bounded to
four states, and on eight goroutines that share the cache, against ANTLR with
a DFA per parse. Through 0.16.0 such start
states were not cached. PostgreSQL's grammar (grammars-v4) checks
`OnlyAcceptableOps()` at the end of every expression, so 64% of its
full-context predictions on its 213 examples ran uncached. Warm, on one
machine: the antlr flavor end to end, galop's lexer and parser, took 1.81 s
uncached and takes 1.13 s cached (first pass 3.47 s and 2.86 s), against 2.82 s for
ANTLR's SLL-then-LL route and 4.03 s for its LL mode (first pass 5.53 s and
6.80 s), so 0.40 of ANTLR's faster route, down from 0.64. The parser alone,
on ANTLR's lexer, went from 2.02 s to 1.27 s, 0.45 of that route's time,
down from 0.72.

The cache speeds up the
conflicts the repair checks, and the whole-input rerun where that still runs.

The Python, TypeScript, Java and Rust targets cache full-context prediction
the same way, as a DFA per (decision, precedence, call stack) whose states are
interned by the decision and their configurations, and bound it by start
states (4,096), states (32,768) and configurations (2^21, Go's bound).

A state keeps its configurations only as its key: the decision, then the state,
alternative and context of each, sorted. That is all a full-context
configuration holds. How far it reached into the outer context and whether the
precedence filter is suppressed for it are set where the closure follows a
rule's end into the outer context, which full-context closure does not do: it
stops at the end of the call stack; and it evaluates semantic predicates where
it meets them instead of collecting them. A configuration is then 12 bytes in
Java and Rust, some 15 in TypeScript and three references in Python, and only a
prediction past the cached edges reads them, into the objects the closure works
on. In 1.0.1 a state kept those objects, an index of them and a key besides,
and the bound was 2^19 configurations. A grammar can need more: Hibernate's
`HqlParser.g4` over 1,141 queries needs 3,101 states with 1.0 million
configurations, so every pass over them emptied the cache and computed it
again, and the Java native parser took 60 times as long as 1.0.0's.

A full cache takes no more states, and predictions that need others finish
uncached. It counts what that costs: a credit of 4,096 loses one for each state
refused and gains one back for each prediction the cache answers, and where it
runs out, the cache is emptied. So inputs that need somewhat more than the
bound, parsed over and over, find most of their states and compute only the
rest, where emptying the cache at the bound would compute everything on every
pass (as would dropping the states used least recently, since a repeated pass
always needs the ones it used longest ago), and a process whose inputs change
gets a cache of the new ones. `FullCache.g4`'s `shape` is such a working set,
and the four harnesses check that a repeated pass over it computes no state.

Through 1.0.0 they built a new state for every
token a prediction read past the cached edges, so the automata were tries of
the token sequences read, and only their start states were bounded (4,096).
A decision that full-context prediction settles at the end of a long block
grew them with every block it had not seen: graphql-java's `Graphql.g4` reads
a type's whole field list after `type T {`, since a query's selection set
could follow the type, and in the Java antlr flavor six start states held
219,000 states and 8.6 million configurations, 942 MB, in graphql-java's
test suite, which ran out of a 1 GB heap where ANTLR's parser fits. Interned,
the same parses keep 65 states and 2,458 configurations, as the Go target
does. `differential/fullcache/FullCache.g4` reproduces it, and each of the
four targets' harnesses checks with it that thousands of distinct inputs do
not grow the memory a process keeps (`fullcache_memory_*` tests).

### ANTLR's merge cache

From an entry rule that does not end with EOF, ANTLR can parse the same input in
two ways, depending on whether the process has parsed it before. galop always
parses it as ANTLR does in a later parse, nearly always the second. Of some
330,000 inputs of random grammars, 135 got galop's answer from the second parse
of ANTLR's Python runtime and not from the first, and 8 only from the third or
fourth.

An example is `ababbb` from `r1`. ANTLR's first parse gives `(r1 a b (r1 a b b))`,
and its second, like galop's, `(r1 a b (r1 a b b) b)`:

```antlr
r1 : (A+ B (r1 | B A A? | A? r1?? B))* ;
```

Both are derivations of what they read. Rarely, one of the two parses reports a
syntax error and the other does not.

The cause is ANTLR's cache of merged contexts (`mergeCache`). It lasts for one
prediction, and its keys do not say whether a merge was made for the SLL stage or
for the full-context stage, which merge the empty context differently. In the
first parse the full-context stage finds the SLL stage's merges there. Once the
DFA holds the SLL stage's states, nothing is merged for them, and it finds none.
Emptying the cache between the two stages, in ANTLR's Python runtime, gives the
second tree the first time. galop keeps the two stages apart in every target.

We have seen this only in random grammars with rules that call themselves. On
every input of up to 6 or 9 tokens of three such grammars, galop differed from
the first parse of ANTLR's Java runtime on 76 of 3,136, and from its second on
none. To avoid it, start at a rule that ends with EOF: there all three parses
agreed on every input we tried, 3,136 as well. ANTLR's Java, Python, JavaScript
and Go runtimes do it, though Go's not always on the same input.
`differential/mergecache` pins both answers of each runtime, and galop's in every
target.

### Why the first pass is exact

Reading groups rests on the property the repair uses: on input it parses,
ANTLR's LL prediction picks the smallest alternative that can parse the rest of
the input (LL stops only when one alternative is left or when every group of
configurations with the same state and stack has the same smallest
alternative, and in both cases every smaller alternative is dead). Hence: **a first pass that always takes the smallest alternative not yet ruled
out, and parses the whole input, has built the LL tree.** It succeeded, so every
choice could parse the input, and every smaller choice had been ruled out.

Any sound over-approximation may rule alternatives out, which is what lets the
predictor stop early. At an abstract conflict (`onConflict`) the first pass
takes the smallest alternative left; if that was wrong the parse fails. The
first pass then runs again over tokens alone, and the repair of a failed parse
(or the LL pass) follows exactly as it would without brackets, so it settles
the parse with full-context prediction, and a parse that fails reports the
error ANTLR reports, replayed over tokens alone (see [Reporting syntax errors
as ANTLR does](#reporting-syntax-errors-as-antlr-does), and
[Performance](#performance) for how often that happens). A unique abstract answer is exact in every pass.

The argument needs a first pass that can only succeed on the whole input, so a
parse reads bracketed groups only where it may be repaired: its entry rule ends
with EOF (a rule that can stop early could take a smaller alternative that
ends it sooner), and the grammar has no predicates, no left recursion and no
actions run while parsing (an extra pass would run an action once more than
ANTLR does). Other entries predict over tokens, as without brackets, and pair
no brackets. A grammar that is never repaired, or none of whose entry rules
is, gets no bracket families at all: its `repair.Plan` decides that once, and
`-report` and code generation both follow it.

**Left recursion.** A first pass over tokens alone, with no brackets, guesses
or repair, is exact in a left-recursive grammar too: the Go native flavor runs
one in any grammar whose entry rule ends with EOF, and the Python, TypeScript
and Java native parsers in one whose entry rule may be repaired and whose
grammar runs no code (`repair.Plan.SLLFirst`, their `_SLL_FIRST`). Two things
make such a grammar's SLL prediction more than plain SLL, and neither breaks
the argument above:

- A precedence predicate met while a start state is computed is evaluated
  there, with the precedence the rule was called with. Full-context
  prediction evaluates it the same way, so both drop the same
  configurations. Past the start state both treat it as passing, as ANTLR's
  closure does.
- A loop entry's SLL start state goes through ANTLR's precedence filter,
  which drops a configuration of an alternative above 1 whose state and
  context an alternative-1 configuration also has (unless its path
  suppressed the filter). The two have the same future, so every input the
  dropped configuration can parse, alternative 1 can parse too, and LL,
  taking the smallest alternative that parses the rest, never takes the
  dropped one's alternative over alternative 1. The filter hides from the
  first pass only alternatives LL would not take.

So the first pass still takes, at each decision, the smallest alternative LL
has not ruled out, and a pass that reaches EOF has built the LL tree. On
Quint's grammar, whose `expr` and `type` are left-recursive, the TypeScript
parser had parsed every input in LL mode, 2.5 times ANTLR's SLL time on the
inputs ANTLR's SLL parse accepts; with the pass it takes a quarter of it
(see `differential/quint`, and the TypeScript gate in
[FUZZ_AND_PERF.md](FUZZ_AND_PERF.md#the-typescript-gate)).
`//differential/typescript:quint_test` and its siblings check the trees and
errors against ANTLR's JavaScript runtime on Quint's specifications and 2,640
mutants of them; the Python and Java parsers are checked on the left-recursive
test and corpus grammars (Expr, Calc, CEL, Grule).

### Why a retry of one item is exact

Both native flavors retry a failed item of an entry rule's loop over one rule
call (see [Searching item by item](#guessing-first-pass-and-search)) rather
than the whole input. The entry is one whose first pass is exact by the
argument above: it ends with EOF, nothing it calls can call it again, and the
grammar has no predicates, actions or left recursion. The entry rule's own
steps then run with an empty call stack, so an item is called with the one
return state of its call, wherever it is in the input. Two kinds of retry
build on that.

**The search, item by item (Go).** It makes the replays the search over the
whole input makes, in the same order: the replays that change only the failing
item's guess points come first in that order, and a replay of the whole pass
that takes an earlier item as it was builds exactly what parsing it again
would, since the replay makes the same choices up to that item's end. What a
replay does after its first change is unchanged, so its test of success is the
same: it reaches EOF. The first replay that succeeds is therefore the
leftmost-choice derivation, ANTLR's tree, as for the whole input. Only the
budget differs, counted in tokens parsed rather than tokens read from the
start: it decides when the search gives up, and giving up is exact, since what
follows it is.

**LL mode for one item (Python).** The Python native flavor has no search: its
first pass takes the smallest alternative at an SLL conflict and, if it fails,
the whole parse runs again in LL mode. Now an item that fails in the first pass
is parsed again, from where it started, in LL mode, with full-context
prediction under the item's one return state, the call stack ANTLR's LL parse
has there; the first pass then goes on. If that fails too, the whole parse
runs again in LL mode, as before. A first pass that reaches EOF this way has
built the LL tree. Take its choices in order and suppose some differs from
LL's; at the first that does, the parser is in the state LL's parse is in. A
choice made in LL mode is LL's own prediction from that state. A choice the
SLL pass made is the smallest alternative SLL did not rule out; SLL
over-approximates LL, so every smaller alternative is dead, and the one taken
parsed the rest of the input, so LL, which takes the smallest alternative
that can, takes it too. Either way the choice is LL's, a contradiction.

In both, a parse that fails goes on exactly as without items (the Go parser
after its search, the Python parser with its LL rerun), so syntax errors and
recovery are unchanged. `//differential/nativegala:items_test` and
`//differential/python:items_test` check the trees and errors against the
parse without items on the GALA corpus, mutants of it and large inputs made
from it.

### Reporting syntax errors as ANTLR does

A failed parse reports the same first syntax error as ANTLR 4.13.1's Go runtime
parsing the same tokens in a fresh process: the same message and the same
position. (ANTLR's error text can depend on what the same process parsed
earlier, because its prediction cache is shared; see below.) That error
depends on more than the token where the input stops making sense:

- **The shape ANTLR generates for each decision.** Where the alternatives'
  one-token lookahead sets are disjoint, ANTLR's code generator writes a switch
  on the next token, which fails with "no viable alternative" at that token.
  Elsewhere it calls adaptive prediction, which can fail several tokens later,
  or not at all.
- **Where the generated code syncs.** At choice blocks, loop entries, loop
  backs and before a `+` loop's first iteration, the default error strategy
  checks the next token: it reports "extraneous input" when the token after it
  fits, and otherwise a "mismatched input" for the error check that follows.
- **Token matches.** A failed match reports "extraneous input" when deleting the
  token would let the parse go on, "missing X at Y" when inserting a token
  would, and otherwise "mismatched input ... expecting ...". The expected set
  follows the actual call stack up to EOF.
- **Errors that wait.** In the Go target a failed set match (`('(' | '[')`, or
  a rule ANTLR turns into a set, like `literal : INT | STRING ;`) or a failed
  sync at an optional block only records the error. The parse goes on without
  consuming. The next error check reports the recorded error, a later failure
  replaces it, a successful prediction clears it, and the end of the rule
  reports it.
- **How prediction fails.** When SLL prediction finds no viable
  configuration, ANTLR reports "no viable alternative" for the text from the
  decision's first token to the token where that happened. If a configuration
  had already left the decision's rule by then, ANTLR predicts the lowest such
  alternative instead and parses on. When full-context prediction fails,
  where the error is reported depends on the runtime. ANTLR's Go runtime
  rewinds the input before it builds the error, so the error names only the
  decision's first token and is reported there. Its Java, Python and
  JavaScript runtimes build the error before they rewind, so it runs from
  the decision's first token to the token where prediction failed, and is
  reported at that token. Each galop target reports what its own runtime
  reports: `differential/tails` checks it for Go, both flavors, and the
  Tails.g4 parser tests in `differential/python`, `differential/typescript`
  and `differential/java` for the other targets.

So when the final parse fails (after the repair or the LL rerun), the parser
replays ANTLR's generated parser from the first token over galop's ATN, up to
the first error ANTLR reports (`golang/errors_go.gala`). Where that replay finds
no error, only alternatives ANTLR's prediction fell back on, the parse runs
again taking them. The replay reads token types alone, so that answer holds
for every input with the same types; the parser caches it by entry rule and
token types (`FallbackCache`, for inputs of at most 1,024 tokens), as ANTLR's
DFA caches prediction by token types. Once a generation of it holds 4,096
answers or 4 MB of keys and answers, it starts over with an empty one, and an
answer is counted only when it is stored, so parses racing on one new shape
count it once (#120). `PFXFallbackStats` and `PFXFallbackReset` report and
empty it. An entry rule that does not
end with EOF meets this on ordinary input: prediction that reads to the end of
the input finds nothing after the rule and falls back (37 of Milvus's 1,613
filter expressions). It walks the ATN with
the call stack. It makes each decision with a one-token switch where ANTLR's
code generator would, and with the runtime predictor elsewhere.
Where the predictor fails, the replay finds where SLL prediction ran out, and
which alternatives had left the decision's rule, with a small SLL simulation
on its own context pool. As in ANTLR, "has left the rule" is a flag on a
configuration, not on one of its paths: two configurations with the same state
and alternative merge, and so do their flags, so a configuration that only got
back into the rule through a later statement can mark the one that never
left it, and what that one reaches. The flags also depend on what ANTLR's DFA
already holds. ANTLR keeps each state SLL prediction builds and reuses it for any
later set with the same configurations in the same order. That equality ignores
the flags, so the reused state keeps the flags it was built with, and so does
everything reached from it. The simulation therefore first rebuilds the states
that earlier predictions of the same decision in this parse built, in order,
and gives a set equal to one of them that state's flags. Equality depends on the
order of the configurations, so the simulation builds each set in ANTLR's order.
It merges what a token reaches before the closure, follows a context's return
states last first, and sets `dipsIntoOuterContext` as ANTLR's `Add` does.
galop's ATN is not ANTLR's state for state, though, so now and then two sets
that ANTLR keeps apart look equal to the simulation. Compared with ANTLR's own
DFA on 2,500 rejected mutants, 1,907 of the 1,910 predictions the simulation
rebuilt built and reused the same states as ANTLR. The generator emits the
sets the replay reads: each state's next tokens within its rule, and ANTLR's
lookahead per decision alternative (`analysis.NextTokens`,
`analysis.DecisionLookahead`). It also emits the kinds of states and decisions,
and where ANTLR syncs.

Every parser therefore carries the ATN tables and the runtime predictor, and
keeps a call stack, whether or not a decision needs runtime prediction. Only
grammars with runtime prediction parse again after a failed SLL pass.

The replay runs only on input with a syntax error, and costs about one more
pass over the tokens up to the error. Conflicts the repair already checked
take their recorded LL answer, matched by decision, token and call stack,
instead of full-context prediction again. A failed prediction also rebuilds
the DFA states of the decision's earlier predictions. Like ANTLR's DFA, the
rebuilt states keep their edges, so a walk computes only edges it has not
seen. On 1,500 rejected mutants of the GALA corpus, a broken file takes
0.10 ms at the median and 6 ms at most; on 1,000 of the held-out corpus,
0.70 ms and 17 ms (warm). Without the rebuild it was 0.08 and 3.5 ms, and 0.55
and 9 ms. Valid input costs the
same, also for grammars without runtime prediction: only runtime prediction
reads the call stack during a parse, so only those grammars keep one, and the
replay builds its own.

A state keeps which of its configurations had left the decision's rule from the
first prediction that reached it, so it matters which two are one state. They
are where ANTLR's are (`ATNConfigSet.equals`): with the same configurations in
the same order, each with the same state, alternative, context, semantic context
and `precedenceFilterSuppressed` (whether a path left the left-recursive rule
whose loop is predicted), and with the same `dipsIntoOuterContext` (whether any
path left the decision's rule). `differential/reuse` has an input that depends on
`precedenceFilterSuppressed`. What else ANTLR compares follows from them, but for the
alternatives it has settled on, which are not set on a start state; prediction
stops at such a state.

ANTLR's runtimes do not agree on `precedenceFilterSuppressed`. When a path
returns from a rule call, the Java runtime keeps the flag on the configuration,
and the Go, Python and JavaScript runtimes lose it. galop keeps it in every
target, as Java does, so a Go, Python or TypeScript parser can differ from
ANTLR's parser for the same language where a left-recursive rule is called
before the end of an alternative and what follows the call can match nothing.
With this grammar, from `e` on `ba`, ANTLR's Java parser ends `e` after `b`
without an error, as galop's Go and Python parsers do, and ANTLR's Go and Python
parsers go on with `a` and report an error:

```antlr
e : e A B | e A C | D e n | B ;
n : ;
```

Most of the differences found are in parses from a rule that does not end with
EOF, or in which errors are reported on invalid input. On a few valid inputs
ANTLR's Go parser reports an error where its Java parser and galop do not.

Every target also differs from ANTLR in the precedence predicates of
left-recursive rules. ANTLR keeps those a path passed in a configuration's
semantic context, and galop evaluates them at once. Two configurations that
differ in them alone stay apart in ANTLR and are one in galop. This can change
which errors are reported, the tree after an error and, from a rule without EOF,
whether there is an error at all. It is rare: of 2,355 random grammars, 7 have
shown it.

ANTLR's DFA also outlives a parse, so after earlier parses in the same process
its first error for the same input can differ. No parser can reproduce that from
the input alone. galop matches ANTLR in a fresh process, whose DFA is empty when
the parse starts, and the differential tests compare against that
(`gala.FirstSyntaxError`). The same holds for how far ANTLR's parse reads
the token stream, which the antlr flavors leave their stream at (see
[Where the antlr flavors leave the token stream](#where-the-antlr-flavors-leave-the-token-stream)):
it is how far ANTLR's parse reads in a fresh process, and after earlier
parses ANTLR's can read more or fewer tokens. The replay also assumes that ANTLR's SLL pass
predicted what the replay predicts before the error. That holds unless the SLL
pass took another alternative at a conflict before the error.

From an entry rule that does not end with EOF, earlier parses can also decide
whether ANTLR reports an error at all. With this grammar ANTLR reports a syntax
error on `aac` from `r0` in a fresh process, and after a parse of `ac` it
returns an empty `r0` without an error:

```antlr
top : (r0 A)* r0 EOF ;
r0 : r1 (r2 A r1) | A* ( | r1 B ( | B | ) | r1? r2) ;
r1 : B r2 r1* ;
r2 : r1+ | C (r2 | (r1* r1 r1* | C+ r2??) r2)? A ;
```

galop's parsers report the error both times. The Go parsers keep no flags
between parses; how the other targets' do it is next.

#### Prediction does not depend on earlier parses

The Python, TypeScript, Java and Rust parsers keep their SLL DFAs across parses
(Rust's within a thread), as ANTLR does, and answer each input as ANTLR does in a
fresh process.

**What could depend on them.** Of all a DFA state answers, one thing does. Where
no configuration survives a token, prediction falls back on the lowest
alternative that left the decision's rule on the way, and ANTLR's states do not
tell apart which configurations did: two sets are one state where they have the
same configurations and both, or neither, have one that left
(`dipsIntoOuterContext`). The state keeps the flags of the set that came first,
and so does everything reached from it. A state's edges, where prediction stops
and how far it reads follow from the configurations alone.

**Shared states are pure.** In galop's DFA, which configurations left the rule is
part of a state's key. So a state follows from the decision, the precedence its
rule was called with and the tokens read: the start state from the first two, and
each step from the configurations, flags included, and the token. Sharing such
states between parses is a cache and nothing else. In a grammar with code, the
order of the configurations is part of the key too: where a prediction ends on
semantic predicates, they are evaluated in an order that follows from it, and an
input can reach the same configurations in another order. ANTLR tells such states
apart in every grammar (see below).

**ANTLR's states from pure ones.** That is not ANTLR yet, which shares states
within a parse. For one parse, map each class of sets ANTLR takes for one state
to the first pure state met of it, and walk every prediction through that map, in
ANTLR's order. By induction over the predictions, each state then has the
configurations and flags of ANTLR's: ANTLR returns the first state of a class and
computes its edges from that one's configurations. Start states are in the map,
as ANTLR adds them like the others.

The map needs every prediction ANTLR made for the decision so far. The parser
cannot give them: where galop answers with static lookahead, ANTLR predicts, and
builds states. The walk that replays ANTLR's parser can. It predicts at every
decision that is not LL(1) for ANTLR, which is where ANTLR's code calls
`adaptivePredict`.

**What a fallback does.** So where prediction falls back, the parser stops, and the
walk parses the tokens from the start. Its first error is the parse's error, and
where it finds none, its tree is the result: on valid input it is the parser's.
Nothing has to be detected, and a fallback that would have gone on with the wrong
alternative is caught like one that would have failed. Before the first fallback
the parser is right already, as its static answers are ANTLR's.

**Most fallbacks need no walk.** A small parse followed by a token that fits
nowhere, as where a program parses one statement after another, falls back every
time, and a walk each time made it eight to ten times slower. So the parser looks first
whether the map is the identity. ANTLR predicted the decision only from tokens up
to the current one, with a precedence its rule can be called with: 0, or that of
one of the grammar's calls. The states that the decision's predictions from all
of these tokens, with all of these precedences, go through contain every state
ANTLR can have built for it. Where no two of them are one state to ANTLR, its DFA
consists of the pure states, and the parser's own fallback is ANTLR's. This asks
about the input alone: that earlier parses met two such states only makes the
parser look closer. Where there are two, the walk decides. Within a parse the
scan goes on from where it stopped.

The scan also gives up after 16 steps a token, and after building states of
5,000 configurations together in one parse. Steps along edges the DFA has cost
next to nothing, but a state of a large grammar takes milliseconds to build. That
limit decides only how the answer is found. What the scan built stays, so parsing
the like again gets further until no walk is needed.

A walk repeats the parser's full-context predictions, which are most of a cold
parse in a large grammar. So the parser remembers them, if its entry rule does not
end with EOF, and the walk takes the answers over. It stops remembering once
they take some 16 MB, nearly all of it the call stacks in their keys, and the walk
computes the rest. Such a prediction is a function of the decision, the
precedence, the call stack and the tokens from the current one, and all of these
are the key, so an answer holds wherever the walk asks, also past an error it
repaired. Parsers of grammars with code remember none: there the
walk is the whole parse, and predicates can answer differently the next time. The
answers go when the parse does, and a syntax error a program keeps does not hold
them: in Python, whose exceptions hold the frames they pass, the parser raises it
outside the code that caught the failed parse.

On every input of 2,357 random grammars, parsed in two orders, 620 of 780,964
fallbacks needed the walk. In another measurement on them, 15 of 891,974 parses
would have had another result without it. Scanning from precedence 0 alone
would have changed none; the others are scanned because the argument needs them.

**Measured, not proven.** ANTLR also keeps two sets apart where they have the same
configurations in another order, and in a grammar without code the map does not. In
ANTLR's Python runtime,
ignoring the order changed no tree and no error in 134,772 parses of 2,007 random
grammars, although 689 sets met one that differed in the order alone. Leaving the
start states out changed none either; not mapping the states at all changed 8.

`differential/reuse` has five of the grammars this was found on, and inputs that
went wrong after one another (`Fallback.g4`). The tests parse them in random
orders and compare with ANTLR in a fresh process. `PredOrder.g4`, in the
Python, TypeScript and Java tests, records the order prediction evaluates
predicates in, and `PredAnd.g4` that of conjunctions. In Rust, `RsPredOrder.g4`
only checks that the order does not depend on earlier parses, as ANTLR's Go
runtime, which the target is checked against, evaluates them in a random one.

Valid input can also get another tree from ANTLR the second time it is parsed in
one process (see [ANTLR's merge cache](#antlrs-merge-cache)).

#### Known exceptions: token sets in ANTLR's Go runtime

ANTLR 4.13.1's Go runtime computes some token sets wrongly (`interval_set.go`).
galop's Go parsers keep the right sets, as ANTLR's Java runtime does, so their
answers differ there. `//differential/gosets` pins ANTLR's answer and galop's for
the last two.

- **`~` of a range that starts at the first token type.** `removeRange` drops the
  whole complement, so ANTLR's parser rejects input that matches such a set and
  reports a different first error. gala.g4 has no such set.
- **`~` of a token between the first and the last type.** `removeOne` takes the
  token out of a copy, so the complement still holds it. ANTLR removes an excluded
  token this way unless the token with the next lower or higher number is excluded
  too, as the two are then removed as a range: `~(DOT | LPAREN)` goes wrong with
  another token defined between `DOT` and `LPAREN`, and not with one defined right
  after the other. Recovery then takes the excluded token for one the set matches:
  it stops before it where it should skip it, which gives another tree, and an
  error at the token itself is reported as a mismatch with what comes after the
  set.
- **A token named twice.** `addInterval` merges a range it adds with the next one
  only. A range that covers more of those already in the set leaves the others
  behind, and ANTLR lists their tokens again: `mismatched input 'x' expecting {'a',
  'b', 'c', 'd', 'e', 'f', 'g', 'f'}`. The set is the same, the message's text is
  not.

### Recovering from syntax errors as ANTLR does

An editor needs more than the first error: every error in the file, and a tree
of everything around them for hover and completion. The native flavor's
`Parse<Rule>WithRecovery` gives both as ANTLR 4.13.1's Go runtime gives them
with its default error strategy, parsing in LL mode in a fresh process (as the
GALA compiler parses a file with a syntax error): the same errors in the same
order, with the same messages and positions, and the tree galop's converter
makes of ANTLR's error-recovered tree, error tokens and made-up tokens
included. On input without errors it is `Parse<Rule>`, at no extra cost.

```mermaid
flowchart LR
  p["Parse&lt;Rule&gt;<br/>(first pass, search, repair)"] -- parses --> t["tree, no errors"]
  p -- "syntax error" --> w["recovering walk:<br/>ANTLR's generated parser<br/>and error strategy over the ATN"]
  w --> e["every error ANTLR reports"]
  w --> r["ANTLR's recovered tree,<br/>as the converter converts it"]
```

The recovering walk is the replay of the previous section carried past the
first error, and decides how to recover a match or a `Sync` with the same
functions as that replay (`inlineFix`, `syncFix`). It walks the ATN from the entry rule with the call stack, deciding
where and how ANTLR's generated code decides, syncing where it syncs and
predicting with the same predictor in LL mode, and does at each error what the
generated code and `DefaultErrorStrategy` do next:

| Where | What ANTLR does | The walk |
|---|---|---|
| a token match fails | `RecoverInline`: delete one token if the next one matches, else conjure the missing token if the current one can follow it, else set an input mismatch | the same; a conjured token is an error token of the rule, named from ANTLR's literal names: `<missing ';'>`, `<missing EOF>`, `<missing >` for a type within the literal names that has none, `<missing undefined>` past them. While an error is pending (after a failed set match) `Match` returns nil and adds no conjured token |
| a set match fails | the same, but the conjured token is not added to the tree and the mismatch waits for the next error check | the same |
| a wildcard (`.`) fails, at EOF | `MatchWildcard`: as a token match, but with no error check | the same (ANTLR's runtime then panics on a mismatch; see below) |
| `Sync` at a block or loop start | delete one token, else set an input mismatch | the same |
| `Sync` at a loop back | report the token, skip to what can follow the loop or a rule on the stack | the same |
| an error check finds an error (`goto errorExit`) | report it, `Recover`: skip one token if this token and state failed before, then skip to a token in the follow sets of the rules on the stack; return from the rule | the same, with ANTLR's `lastErrorIndex` and `lastErrorStates` and the state of the generated code's last `SetState` |
| any report | suppressed in error recovery mode, which a report starts and a matched token ends | the same |

The tree is built the way ANTLR's parser builds its contexts, and laid out as
the converter lays it out. A rule's node spans from the token current when it
started to the token before the current one when it ended. A token consumed in
error recovery mode is an error token. Choosing a labeled alternative replaces
the rule's context with the alternative's, and Go's `CopyFrom` keeps none of the
children the rule had, so tokens a `Sync` deleted at the rule's start are not in
the tree. Labels hold what ANTLR's label fields hold: the last assignment of a
label that is not a list (a failed token match, or one while an error is
pending, assigns nil), what each match of a list label ends with (a set
match appends once, after RecoverInline, nil when that fails; a token match
appends nothing when it fails or while an error is pending, as ANTLR's
generated code checks for an error between the match and the append), and no
token ANTLR's recovery made up. A node whose labels the
converter aligns with its alternatives, and that ANTLR did not recover in, is
aligned the same way.

Each error also records what the GALA compiler's error hints read of ANTLR's
parser when the error is reported: the offending token, the node of the rule
being parsed (`GetParserRuleContext()`) and how many children that node had
then. Where ANTLR replaced the rule's context to enter a labeled alternative,
the node is the replacement's. It also records the tokens an error listener's
`GetExpectedTokens()` gives then (`Expected`): the replay's expected set at the
walk's state (the generated code's last `SetState`), through the rules on the
stack, as in ANTLR's `ATN.getExpectedTokens`.

**Left-recursive rules.** The walk goes through a rewritten rule as ANTLR's
generated code for it does. It keeps the precedence each call on the stack
passes, so prediction and the rule's precedence predicates see the precedence
the rule was called with. At an alternative's entry state (`StateContext` in the
tables) it changes the rule's context: a labeled primary alternative's new
context keeps none of the rule's children, as a labeled alternative does
elsewhere, and an op alternative's `PushNewRecursionContext` finishes the rule's
node so far (ending at the last token read, its labels recorded) and starts the
next with it as the first child, at the same token, with no exception, and with
it in the left operand's label (`l=e`). That happens before the precedence
predicate, so a predicate that fails (`rule e failed predicate:
{p.Precpred(p.GetParserRuleContext(), 4)}?`) goes to the rule's error exit in the
new context, which ANTLR then unrolls into the parent as it ends any rule.

#### Rules that never end

ANTLR accepts a rule that no input can end, because every way through it calls it
again:

```antlr
s : a EOF ;
a : b a ;
b : X ;
```

A parse that stops at the first syntax error always stops in such a rule. One that
recovers may not: at the end of the input `b` reports its error, recovers and
returns, `a` calls itself, and so on without reading a token. ANTLR's parser
overflows its stack. The walk keeps the rules being parsed on the heap, so it went on
until memory ran out.

The generator finds these rules (`atn.EndlessRules`): a rule can end if one of its
alternatives calls only rules that can, and the others never do. A grammar with one
gets a check before each call of one. It compares the call with those of its rule still open: if it is made
from the same state at the same token, with the same error recovery mode and the
same states in which errors were met at that token, nothing that decides how the
walk goes on has changed, and it would go on that way forever. It is not a limit on
the nesting, so a deep parse that still reads tokens is not cut short. The walk then
reports one more error, also in error recovery mode, at the current token:

```
parse stopped: rule a can never end, it calls itself again without reading a token
```

and ends every open rule, so the caller gets the errors up to there and the tree
built so far. This is a **difference** from ANTLR, which has no result there. All
targets and flavors do it, and no other grammar's code has any of it. One case is
left: the Python, TypeScript and Java antlr flavors' parser of a grammar with code in
its parser rules is ANTLR's own (see [Code in parser rules](#code-in-parser-rules)),
and overflows as ANTLR's does. `differential/endless` has the grammar, and a test for
each target.

#### Recovering into ANTLR's contexts

The antlr flavor's rule methods run the same walk; only the tree differs. The
walk builds through a few methods each flavor defines (`enter`,
`enterOuterAlt`, `exit`, `take`, `missing`, `label`, `pend`, `report`,
`reportPending`), and the antlr flavor's build ANTLR's contexts as ANTLR's
parser builds them, while it parses:

| ANTLR | The antlr flavor's walk |
|---|---|
| `EnterRule`: the rule's context starts at the current token and joins its parent's children | the same, with the context ANTLR's generated code makes (`newContext`) |
| `EnterOuterAlt` with a labeled alternative's context: it copies the rule's (none of its children) and takes its place in the parent | the same (`newAltContext`) |
| `Consume`: a token node, or an error node in error recovery mode | the same |
| `GetMissingSymbol`: a token from the parser's token factory, added as an error node by `Match` | the same; a set match stores it in its label without adding it |
| label assignments after each match and rule call | the same, through `setLabel`, generated per context type |
| `SetError` makes the exception when the error arises; `errorExit` sets it on the rule's context and reports it | the same: `pend` makes the exception, so it records the token, context and state of that moment |
| A left-recursive rule: `EnterRecursionRule` starts its context without adding it to the parent; a labeled primary alternative's context copies it (`recRuleReplaceContext`); each op alternative makes a context from the rule's parent and invoking state, sets its left operand label, and `PushNewRecursionContext` ends the context so far (stop at the last token read, invoking state the rule's start state) and makes it the new one's first child; `UnrollRecursionContexts` adds the last one to the parent | the same, in the rule methods as in the walk (`recursionStart`) |
| `NotifyErrorListeners`: the error listeners get the `*antlr.BaseParser` as the recognizer | the same, its state, context and current token set to ANTLR's |

A rule method first runs the fast parse, which builds ANTLR's contexts for
input without errors. When that parse fails and the rule ends with EOF, the
method goes straight to the walk: it skips the replay that finds ANTLR's first
error (the walk finds every error), and the LL rerun when the failed pass met
no SLL conflict (every decision it made was LL's, so LL mode fails at the same
token). A rule that does not end with EOF keeps the replay, which finds where
ANTLR falls back on an alternative and stops without an error, and caches that
for inputs of the same shape (`FallbackCache`). The single-use parsers take
the replay's scratch (its SLL simulation's maps and slices) from a pool shared
by all parses, and an error listener's `GetExpectedTokens()` set is built when
the listener first asks for it.

The galop parser embeds an instance of ANTLR's generated parser, which never
parses: it holds the error listeners, the token factory and the parser API a
listener calls (`GetParserRuleContext`, `GetRuleInvocationStack`, the token and
rule names). The galop parser passes it to the contexts it makes, as ANTLR's
code passes itself, and its `*antlr.BaseParser` is the recognizer the error
listeners get, as ANTLR's runtime passes it. Its state while an error listener runs, the contexts'
invoking states and the exceptions' offending states are ANTLR's numbers (see
[ANTLR's state numbers](#antlrs-state-numbers)): the walk keeps its own state
and the call states of the rules being parsed in galop's numbers, and gives
ANTLR's to what it hands out. A failed precedence predicate is a
`FailedPredicateException`, made by ANTLR's runtime at that state. So what a
listener asks of the `BaseParser` (`GetExpectedTokens`, `IsExpectedToken`,
`GetExpectedTokensWithinCurrentRule`, the rule invocation stack) is ANTLR's own
answer, from ANTLR's ATN at ANTLR's state and contexts. Called on the galop
parser, the same methods answer from galop's tables: `GetExpectedTokens` gives the replay's expected set, turned into an
`antlr.IntervalSet` by ANTLR's own `NextTokens` over a throwaway state (the
runtime exports no other way to fill one); `IsExpectedToken` whether that set
holds a token; and `GetExpectedTokensWithinCurrentRule` the state's next tokens
within its rule, with epsilon where the rule's end can be reached
(`StateNext`, `StateReachesEnd`). And `GetNumberOfSyntaxErrors` counts the
errors it reported. **Difference:** a list label's temporary attribute,
which ANTLR's code fills before it appends (`_ID` for `ids+=ID`, `_e` for
`es+=e`, `s<type>` for a literal of that token type, `_tset<n>` for a set,
named after a state of ANTLR's ATN), is left unset (its getter, `Get_ID()`,
gives nil); the list itself is ANTLR's.

The differential tests compare the two parsers through an error listener and
the trees: every call with its message, position, offending token, exception
and the expected tokens (also within the current rule, and whether EOF is),
rule stack and context it reads; and every node of the
tree, with context types, start and stop tokens, exceptions, error nodes and
made-up tokens, and the label fields, through their getters and through the converter.

**Lexical errors among syntax errors.** ANTLR's lexer runs as its token
stream is read, so a token recognition error is reported when the parser first
reads the token after it: often a few tokens past the token a syntax error
names (prediction's lookahead before "no viable alternative", `LA(2)` in
single-token deletion), and never for a token the parse does not reach. The
walk tracks how far ANTLR's stream has read: the current token (consuming one
reads the next), the furthest token each prediction read (`peek`, noted by the
predictor, which in the replay runs every full-context prediction instead of
reusing a repair's recorded answers) and `LA(2)`. Each error records that
extent as `Read`, and the tree records the whole parse's as `Tree.Read`. The
native lexer records, for each token recognition error, the index of the token
after it (`Tokens.ErrorAt`). A lexical error comes before the first syntax
error whose `Read` reaches its `ErrorAt`, and one past `Tree.Read` is not
reported at all. On input with token recognition errors and no syntax error,
`ParseWithRecovery` runs the walk for `Tree.Read` alone, unless every one of
them comes before `Next` (then `Tree.Read` is `Next`: ANTLR reads at least that
far).

`ParseWithRecovery` parses on a pooled parser, as `Parse` does, and the parser
keeps its recovering parse's scratch for the next one: the frames, children,
labels and node numbers of the rules being parsed, the replay's SLL states and
contexts, the repair's records and the first pass's guesses. On a GALA file
with an error, that scratch is about twice the tree the parse returns, and a
new parser for each call grew all of it again: 0.14.0 allocated 2.5 MB and 720
objects for a 30 KB file, and with the smaller caches of 0.13.0 the garbage
collector ran 60% more often than in 0.3.3. Now the parse allocates the tree,
which gets copies of exactly its size of the arrays the parser builds it in,
and little else (about 1 MB and 140 objects there).

Comparing the walk with ANTLR found one place where the first error's replay
decided differently from ANTLR's generated code without changing a first error:
a loop whose body is a block of alternatives is an LL(1) loop wherever its
lookahead sets are disjoint, as for any other loop; it was predicted
adaptively. Recovery reaches such a loop in error recovery mode, where `Sync`
does nothing, and there the two differ.

ANTLR's Go runtime panics in `MatchWildcard` at EOF when single-token deletion
and insertion both fail (it reads the token of the nil `RecoverInline` returns).
The walk leaves the mismatch pending there, as for a set.

**Cost.** The walk runs only after `Parse<Rule>` fails (whose own first-error
replay it then skips, and whose tree arrays it reuses), and costs about one
pass over the tokens with prediction at every runtime decision (no guessing,
LL mode). On 200 corpus mutants and 200 editor-style edits, lexing included,
a broken file takes 0.57 ms on average against 6.6 to 8.0 ms (two runs) for
ANTLR's LL parse with a warm DFA, with a twentieth of the memory.

### Where the antlr flavors leave the token stream

The antlr flavors' parsers (Java, TypeScript, Python and Go) read nothing
before a rule's method is called, as ANTLR's, so what a program sets on the
lexer, the stream or the parser after making the parser counts
(`differential/listen`'s `late_test.go`, and each target's API test). A
rule's method then reads the token
stream to EOF before it parses, and ANTLR's parser reads only as far as its
parse and its prediction look ahead. After a parse that stops before EOF (an
entry rule without EOF on input that goes on after it, such as graphql-java's
`document : definition+ ;`, or a parse `BailErrorStrategy` cancels), the
parser leaves the stream as ANTLR's parse leaves it:

- The stream holds the tokens through the last one ANTLR's parse read, and
  its index is ANTLR's: for `s : 'a'+ ;` on `a a b`, it ends at `b`. Code that
  compares the stream's last token with the context's stop token to find
  input after the parse (graphql-java's does) sees what it sees with ANTLR.
- Reading the stream on (`fill`, `LT`) gives the rest of the tokens, and the
  token recognition errors after them reach the lexer's error listeners as
  the stream reads them, as ANTLR's lexer reports them.
- An exception the token source throws while the stream fills (a limit on
  the number of tokens, say) is held back like a token recognition error:
  the parse reads the tokens before it, then an EOF of its own, and the
  exception is thrown where ANTLR's parse would ask the source for the token
  it failed to make. Where ANTLR's parse never reads that far, the stream
  throws it when it is read on.

How far ANTLR's parse reads is what the recovering walk tracks for token
recognition errors (see
[Lexical errors among syntax errors](#recovering-from-syntax-errors-as-antlr-does)).
A parse that reaches EOF reads to the end, so it changes nothing and costs
nothing more. A parse that stops before EOF without errors runs the walk for
how far it reads (one more pass over its tokens with prediction at every
runtime decision); a parse with errors runs the walk already. The parser then
cuts the stream back and gives it a token source of its own, which hands the
cut tokens out again, reports the errors held back before each, and gives
the stream its own token source back once it has handed out the last. Java's
`BufferedTokenStream` and Go's `CommonTokenStream` keep the fields that
takes unexported (`fetchedEOF`, `tokenSource`), which galop sets through
reflection; in TypeScript and Python galop puts its own `nextToken` on the
token source for that time.

How far ANTLR's parse reads is how far it reads in a fresh process, as for
its first error (see
[Reporting syntax errors as ANTLR does](#reporting-syntax-errors-as-antlr-does)): after earlier
parses in the same process, ANTLR's prediction can read more or fewer tokens.

**Difference:** the token source is still asked for every token, past where
ANTLR's parse stops: it lexes, or panics, where ANTLR's never does, and the
lexer has read the whole input when the parse returns. Until the stream has
read the cut tokens back, its token source (Java, Go) or the source's
`nextToken` (TypeScript, Python) is galop's. The API tests of each target
(`ApiTest.java`, `calc_antlr_api.ts`, `api_test.py`, `calc_api_test.go`) pin
this beside ANTLR's behaviour, and the differential tests compare the
stream's size after each parse, and once filled, with ANTLR's.

### Code in parser rules

ANTLR copies a grammar's code into its generated parser: embedded actions,
rule arguments, return values and locals (fields of the rule's context),
`@init` and `@after`, and attribute references (`$e.v`), which its
`ActionTranslator` rewrites through the target's templates. galop reads and
checks all of it, and the Go target's flavors and the native Python,
TypeScript, Java and Rust parsers run it (Rust: see [Parser code in the
Rust target](#parser-code-in-the-rust-target)).

**Reading.** In a parser rule, `[...]` is an argument list, read with
nested brackets and quotes as ANTLR's lexer reads `ARG_ACTION`; in a lexer
rule it stays a set. The rule keeps its arguments, `returns`, `locals`, rule
actions and each call's arguments as text with their positions, and the
formatter prints them back. `ParseAttrDecls` reads a declaration list as
ANTLR's `ScopeParser` does (`int x`, `x: int`, `x = 0`, commas inside
brackets and quotes), and `SplitActionAt` splits code as ANTLR's
`ActionSplitter` does: comments and strings are text, `\$` is a `$`, and
`$x`, `$x.y`, `$x = e;`, `$x::y` and `$x::y = e;` are references (`$x.y(`
is `$x` then text, as ANTLR reads a method call).

**Resolving.** `ResolveCode` resolves each reference as the
`ActionTranslator` does, against the rule's attributes and the outer
alternative's tokens, rule references and labels (a left-recursive rule's
whole rewrite, which ANTLR makes one alternative): an argument, return
value or local of the rule, a predefined property (`$text`, `$start`,
`$stop`, `$ctx`, `$parser`), then a token, label, list label or rule name;
`$x.y` is a property of a token or rule, or a return value of a rule
reference. `AttributeProblems` reports ANTLR's errors where `AttributeChecks`
reports them, at ANTLR's position: in named actions, rule actions, actions and
predicates (57, 63-67, 135), and for calls of rules with and without
parameters (79, 80). A call's arguments are not checked by
`AttributeChecks`; as in ANTLR, an unknown `$x.y` there is error 63 and other
unknown references are dropped.

**Conflicting names.** `SymbolProblems` reports ANTLR's `SymbolChecks`
errors: a rule's arguments, return values and locals named like a parser
rule or a token the parser uses (136-141; a lexer rule no parser rule
uses is no token here) or like each other (76, 142, 143), each at the
attribute's name; labels named like a rule, a token or an attribute of
their rule (69, 70, 72-74), at the label; and a label defined again with
another type or on a call of another rule (75), within the rule, or within
one alternative when the alternatives are labeled. A left-recursive rule is
checked as ANTLR's rewrite makes it, one alternative whose labels come in
the rewrite's order (the leading calls' labels, then the primary
alternatives', then the binary ones', then the suffix ones'), grouped by
alternative label, and error 75 is at the rule's name, as in ANTLR. One
difference: ANTLR places errors 69, 70 and 72-74 for a label in a
left-recursive rule, other than a leading call's, in the text of the rule
its rewrite makes, a position that depends on the target's templates and
on no place in the grammar; galop places them at the label.

**The network.** Each action and predicate keeps its text on the transition
that runs it (`CodeSite`: state, rule, outer alternative), and each state
its outer alternative, which says what the code there resolves against.

**Running it (Go, antlr flavor).** The code is ANTLR's Go code: references
use the same templates (`ctx(a)` is `localctx.(*XContext)` for the nearest
labeled alternative's context, a getter for a label, a nil-checking closure
for a token's property), the contexts are ANTLR's generated types and the
`@members` are ANTLR's parser's, in the same package. Code that names
`localctx` itself sees it with the type ANTLR's rule function declares it
with, the rule's context interface (`IExprContext`); in a call's arguments it
is the caller's. Both Go flavors rebind it so, only in code that names it. Two orders matter, and
the walk keeps both:

```mermaid
sequenceDiagram
    participant Caller as caller's context
    participant Walk as recovering walk
    participant Rule as callee's context
    Walk->>Caller: evaluate the call's arguments
    Walk->>Rule: NewXContext(parser, parent, invoking state, args)
    Walk->>Rule: EnterRule, then @init
    Walk->>Rule: match tokens, call rules, run actions at their transitions
    Walk->>Rule: set the stop token, then @after (not on an error exit)
    Walk->>Caller: ExitRule, labels and implicit labels set
```

Implicit labels are set as ANTLR's generated code sets them: `_ID` for an
unlabeled token that code of its outer alternative refers to, and for every
token with a list label; `_r` for every call of a rule that code refers to.
A call's arguments count as code of its alternative (`n[$l.text]` stores
`l`'s context in `_l`).
Before running code, the walk brings ANTLR's parser up to date: its state,
current context and token stream position are those ANTLR's parser has
there, so code that reads `p.GetTokenStream().LT(1)` or
`p.GetParserRuleContext()` sees what it sees in ANTLR.

The parse of such a grammar is the recovering walk alone, with LL
prediction (ANTLR's default mode): the first pass's guessing, the repair and
the LL rerun after an SLL failure would each run code a second time. The
rule methods take the rule's arguments; `Parse<Rule>` stops at the first
syntax error, after the code ANTLR runs before reporting it has run. The
generated parser has no rule or decision functions of its own then: the walk
decides with the ATN tables. On
`differential/attrs`, whose actions format strings and read token text,
that walk takes about 15% longer than ANTLR's generated parser (14.3 ms
against 12.4 ms for 500 lines). Semantic predicates are evaluated as the
next section describes. A left-recursive rule takes no arguments: ANTLR
rejects one that declares them (error 169, see "Left-recursive rules"), and
so does galop, before any target.

`differential/attrs` compares the antlr flavor with ANTLR's Go target on a
grammar with every kind of reference: what the actions see, in order, the
tree, the return value and the syntax errors, on valid programs and 2000
mutants, and what `Parse<Rule>` returns and runs before its error.

**Running it (Go, native flavor).** The native Go parser of a code grammar
is ANTLR's Go target as far as the code can see, on a runtime of its own in
the parser file (`golang/code_native_runtime.gala`) that mirrors the parts
of ANTLR's Go runtime the code reads, with the native flavor's prefix in
place of the `antlr.` package (`ExprParserRuleContext` for
`antlr.ParserRuleContext`, `ExprCommonToken` for `antlr.CommonToken`):

- The code is ANTLR's Go translation of it, as in the antlr flavor (the
  same templates), and so are the contexts: `IExprContext` and
  `ExprContext`, the alternatives' `AddContext`, with ANTLR's fields,
  getters (`GetV`, `SetV`, `GetE`, `AllID`, `ID(i)`, `Expr(i)`, ...),
  constructors (`NewExprContext(parser, parent, invokingState, args)`),
  `GetParser`, `GetRuleContext` and `ToStringTree`, built as ANTLR's runtime
  builds them, with their start, stop, invoking state, error nodes and
  exception.
- The parser type is `<Grammar>Parser` (`ExprParser`), which embeds
  `*ExprBaseParser` as ANTLR's embeds `*antlr.BaseParser`, with the
  `@structmembers`, ANTLR's token and rule constants (`ExprParserID`,
  `ExprParserRULE_expr`) and the methods of ANTLR's parser code calls:
  `GetTokenStream()`, whose `LT`, `LA`, `Get`, `Index`, `Size`,
  `GetAllTokens`, `GetTextFromInterval`, `GetTextFromTokens`,
  `GetTextFromRuleContext` and `GetHiddenTokensToLeft/Right` read the tokens
  as ANTLR's `CommonTokenStream` does (hidden tokens included, token indexes
  counting them), `GetCurrentToken`, `GetParserRuleContext`, `GetState`
  (ANTLR's ATN state number), `NotifyErrorListeners`, `Precpred`,
  `GetPrecedence`, `GetInvokingContext`, `GetRuleInvocationStack`,
  `InContext`, `GetNumberOfSyntaxErrors`, `GetRuleNames`, `GetLiteralNames`
  and `GetSymbolicNames`. The `@members` are top-level code of the file and
  the `@header` follows its imports, as in ANTLR's Go target; the file
  imports `fmt`, as ANTLR's does. A token is ANTLR's `CommonToken`, with its
  type, channel, start and stop (code points), token index, line, column
  and text; a token error recovery conjures is ANTLR's (`<missing ID>`,
  index -1).
- `NewExprParser(ts)` makes the parser for the tokens of the native lexer;
  its rule methods (`p.Expr(args)`) take the rule's arguments and return
  the rule's context, as ANTLR's do; the parse recovers from syntax errors,
  and `p.Errors()` and `p.Root()` are its errors and its native tree, built
  together with the contexts (`p.ExprBaseParser.Errors()` and
  `p.ExprBaseParser.Root()` where a rule's method takes the name; see
  [Code generation](#code-generation-codegen-golang)). `p.ParseExpr(args)`
  stops at the first syntax error, once the code ANTLR runs before reporting
  it has run.
  `ParseExpr(ts, args)` and `ParseExprWithRecovery(ts, args)` return the
  native tree, as for a grammar without code; the `Expr` method is new, so a
  rule whose name it shares with another entry point (`parseX` and `x`) is
  rejected as a clash.
- A grammar whose only code is semantic predicates that read no attribute
  and no parser keeps the native flavor's rule functions, which evaluate them
  as plain Go (see [Semantic predicates](#semantic-predicates)), and gets the
  parser it got before. A predicate that names `p` or `localctx`
  (`{p.GetTokenStream().LA(1) != ExprParserID}?`), or code that names ANTLR's
  parser type (a method's receiver `*ExprParser`, a token constant), makes it a
  grammar with code as above (`usesParser`).
- A grammar whose only code is embedded actions that cannot see the parser
  keeps the rule functions too, and its package functions defer the
  actions (see "Deferred actions" below).

The walk, prediction and error recovery are those of grammars without code,
the same templates with lines marked for code grammars only (`/*P*/`) or for
the others (`/*p*/`), so that a grammar without code gets the parser it got
before. The parse of any other grammar with code is the recovering walk in LL mode,
on a pooled parser as `ParseWithRecovery`'s is, after a first pass without the
code where one may do (see below).

**A first pass without the code (Go, native flavor).** The walk is the slow
route, and most of its time goes into ANTLR's contexts, which it builds for
the code to see. Yet much input runs none of a grammar's code: PostgreSQL's
grammar has one action, in `CREATE FUNCTION`, and one predicate, on operators,
and most statements meet neither. So where the caller wants the native tree
alone (`ParseX(ts)`, `ParseXWithRecovery(ts)`), the entry rule allows an SLL
pass (it ends with EOF and cannot be called inside itself) and the lexer
reported no error, the rule functions parse first, as those of a grammar
without code do: in SLL mode, and in LL mode if that fails. They run no code.
Where ANTLR's parse would run some, the pass stops, and the walk parses from
the start as if there had been no pass. What stops it:

- an embedded action where the parse meets it; the start of a rule with an
  `@init` or `@after` action, with an attribute whose initial value is not a
  literal, or one some call passes an argument other than a literal or an
  argument of the calling rule;
- a semantic predicate, where the parse meets it or prediction evaluates it,
  whatever its value; and an SLL conflict of a decision whose start state
  collects a predicate, also where the configurations that carried it are gone,
  since ANTLR's full-context prediction evaluates it again. So does a conflict
  where SLL prediction left out a path that collects predicates, because one
  past an action left the same rule first: full-context prediction follows
  both.

A predicate made of nothing but `LA(n)` and `LT(n)`, n > 0, of the parser's
token stream, the grammar's token constants, literals and operators
(`{p.GetTokenStream().LA(1) != ExprParserID}?`) changes nothing and reads
nothing code can change, so the pass evaluates it, where ANTLR does: in
prediction with the input at the decision's first token, in the parse at the
current one. With a parser superclass, or a named action that mentions a
`GetTokenStream` of its own, it counts as code.

**Why it is exact.** Take a pass that ends. It evaluated every predicate it met
or its predictions collected, as ANTLR does (they only read tokens), and
met no other code. By [Why the first pass is
exact](#why-the-first-pass-is-exact) its choices are LL mode's, and so ANTLR's
parse goes the same way and meets the same rules, elements and decisions: it
too runs no code, and its tree is the pass's. A false predicate cannot be
missed. Where prediction evaluates it, or would in full context, the pass
stops. Where it does not, because one alternative is left without it, ANTLR
takes that alternative just as well, and then meets the predicate in the rule,
where it fails with ANTLR's `FailedPredicateException`: the pass meets it there
and stops. A pass that stops, or fails, has run no code and leaves nothing the
walk reads, so the walk is the parse there was before, and runs each piece of
code once. Only the time of the pass is lost.

A program whose input nearly always runs code would lose it on every parse, so
each entry rule counts its passes: once 16 more were wasted than useful, one
parse in 32 tries a pass, until they are useful again. The count is shared by
the process's parsers (atomic counters). It never changes a result, but it
does make the time of a parse depend on the inputs parsed before it.
`differential/codepass` compares the trees, the errors and the actions' trace
with ANTLR's on a grammar made for the cases above, with inputs only LL mode
accepts, before and after passes are skipped and on several goroutines.

**Deferred actions.** The walk runs each action once, where ANTLR runs it,
but it is the slow route: it builds ANTLR's contexts beside the native tree,
and its prediction simulates ANTLR's afresh on every parse (see [Reporting
syntax errors as ANTLR does](#reporting-syntax-errors-as-antlr-does)).
Before it, the rule functions ran a grammar's actions inline, which is wrong
whenever a parse takes more than one pass: an SLL pass that fails, and each
pass of the search, run the actions of the input they read, and the pass
that succeeds runs them again (on `gala.g4` with one action per top-level
declaration, 16 of the GALA corpus's 723 files ran it 87 times too often).
So where it is exact, the native flavor defers the actions instead. A grammar
defers them (`defers` in `golang/code_native.gala`) when all of its code is
embedded actions that cannot see the parser: no predicate, no rule
arguments, return values, locals, `@init` or `@after`, no attribute
reference, and no name the action could reach the parser through in ANTLR's
rule method (`p`, `localctx`, `_la`, `_alt`, the left-recursion locals, the
`errorExit` label) or a statement that leaves the action (`return`,
`break`, `continue`, `goto`, `fallthrough`, `defer`), read as whole words,
and no word with `Parser`, `Context`, `TokenStream` or `Galop` in it (a
parser type, `*antlr.Parser`, a context or token stream type, or the
generated parser's own package-level names, such as its pool of parsers),
in strings and comments too; nor may the `@members` or `@header`, the
parser's or the lexer's, mention one, as they would to keep a parser in a
package variable. The test is lexical, so it is a rule for the grammar's
author too: an action must not reach the parser indirectly, through a
function or variable of user code outside the grammar that holds one,
since galop cannot see it. Within that rule an action reads and writes only
package state: the `@members`, its own variables, the lexer's state. No
generated code makes a parser reachable from package scope other than
through those names: the parsers live in the pool and in the values the
caller holds. The grammar
keeps its rule functions, and `ParseX` and `ParseXWithRecovery` parse with
them as a grammar without code is parsed, SLL first, with the search and the
LL pass after a failure. Each action logs its number rather than running
(`p.acts`), and each pass starts the log over, so it holds the actions of
the last pass alone; the grammar has actions, so it is never repaired and
has no items, and every pass runs over the input once from its first token.
When the parse succeeds, its last pass built ANTLR's tree (see [Why the
first pass is exact](#why-the-first-pass-is-exact)): it went through the
same alternatives as ANTLR's parse, so it passed the same actions in the
same order, and `PFXRunAction` runs them in the log's order, each once. So
every action runs after the parse has ended, rather than at its place in
the parse: one that reached the parser after all would see it at its end.
Within the rule they cannot tell, since nothing they read changes in
between. A parse that fails, or tokens
with a lexer error, go to the walk with no action run, and the walk runs
them as ANTLR does. The `X(args)` and `ParseX` methods, which return ANTLR's
contexts, always use the walk. `differential/deferred` holds the actions
run to ANTLR's on every GALA corpus file and every Milvus expression, with
two grammars derived from the corpus copies of `gala.g4` and `Plan.g4` by
adding one action, and the performance gate's `gala-actions` and
`plan-actions` inputs time them. A parser superclass (the `superClass`
option) is supported, as below. **Rejected:** the contextSuperClass and
TokenLabelType options (the types they name extend ANTLR's runtime;
flavor=antlr runs them). **Differences
from ANTLR:** the native lexer lexes the whole input before the parse, where
ANTLR's token stream lexes as its parser reads ahead, so a lexer action runs
before every parser action rather than between them (the tokens and their
text are the same): a parser action that reads state the lexer's actions
keep sees all of the input lexed, where ANTLR's sees the tokens read so far
(`differential/lexcode`'s `order_test` shows it on `Order.g4`); a combined grammar's native lexer has ANTLR's lexer
constants (`ExprLexerSTRING`) for its code; the runtime has no listeners or
error strategies to install (`AddErrorListener`), as the parse reports its
errors in `Errors()`.

`differential/attrs` and `differential/preds` compare it with ANTLR's Go
target on the antlr flavor's grammars, Attrs.g4 (every kind of reference)
and Preds.g4 (predicates of every kind with actions that change what they
read): the trace, the contexts' tree and the native tree, the return value
and every syntax error, on valid programs and 3,000 (Attrs) and 5,000
(Preds) mutants, and `Parse<Rule>`'s first error with the trace up to it.
`differential/lexcode` does the same on a grammar with code in its lexer
and parser rules. Tokens the code reads count as read by the parse (`peek`),
as ANTLR's stream lexes them then, which decides where a lexer error comes
among the parser's: `differential/codereads` checks the order on a grammar
whose code looks ahead of the parse. In the antlr flavor the code reads
ANTLR's own stream, so while the walk runs with a lexer error held back, the stream is cut to
its first token and lexes on as it is read (see [Where the antlr flavors leave
the token stream](#where-the-antlr-flavors-leave-the-token-stream)). The performance gate's `attrs` input times it against
ANTLR's generated parser: on 40 Attrs programs of 200 statements, whose
actions format strings on every statement, lexing and parsing take about
15% less time than ANTLR's (see [FUZZ_AND_PERF.md](FUZZ_AND_PERF.md)).

**A parser's superclass (Go, native flavor).** A parser or combined
grammar's `superClass` option (`options { superClass = Base; }`, or
`-DsuperClass=Base`) names a type the parser type embeds, as in ANTLR's Go
target. ANTLR's `ExprParser` embeds `Base` in place of `*antlr.BaseParser`
and its constructor sets `this.BaseParser = antlr.NewBaseParser(input)`, so
`Base` must embed `*antlr.BaseParser`. galop's `ExprParser` embeds `Base` in
place of galop's base parser, `*ExprBaseParser` (`<X>BaseParser`, with the
native flavor's prefix `X`), and `NewExprParser` sets `this.ExprBaseParser`,
so `Base` embeds `*ExprBaseParser`, always by that name. Where a rule's
method has that name too (rule `exprBaseParser`), as ANTLR's parser allows,
it hides the promoted field, and `NewExprParser` sets
`this.Base.ExprBaseParser` instead. The superclass's methods run on the
parser the code sees: `p.Method()` in an action or a predicate calls them.
They read what ANTLR's API gives on galop's types (`GetTokenStream().LT(1)`,
`GetCurrentToken`, `GetParserRuleContext`, the contexts' getters, `GetText`).
A grammar with a superclass is a code grammar whenever it has code at all,
predicates that read no attribute and no parser included: such a predicate is
plain Go to the rule functions, and with a superclass it may call the superclass. A grammar without code has no
`ExprParser` type, so its superclass is not used. The native flavor's
superclass cannot override how the parser parses, since the walk is
galop's: ANTLR's `BaseParser` methods it overrides are not called.

Porting a superclass written for ANTLR's Go target changes three things:
the embedded type, the import of ANTLR's runtime when nothing else uses it,
and the superclass's constructor, which goes, since the generated
constructor sets the base. The methods, and the helper functions that take
the contexts, stay as they are. For the PostgreSQL grammar's Go port
(`PostgreSQLParser.g4`, `superClass = PostgreSQLParserBase`), whose
parser's prefix is `PostgreSQL`, the declaration

```go
import "github.com/antlr4-go/antlr/v4"

type PostgreSQLParserBase struct {
	*antlr.BaseParser
}

func NewPostgreSQLParserBase(input antlr.TokenStream) *PostgreSQLParserBase {
	return &PostgreSQLParserBase{BaseParser: antlr.NewBaseParser(input)}
}
```

becomes

```go
type PostgreSQLParserBase struct {
	*PostgreSQLBaseParser
}
```

and `OnlyAcceptableOps` (`p.GetTokenStream().LT(1)`, `token.GetText()`),
`ParseRoutineBody` and `GetRoutineBodyString(rule *SconstContext)`
(`rule.Anysconst().(*AnysconstContext)`, `StringConstant()`,
`AllDollarText()`) compile unchanged. A method that takes ANTLR's own
types in its signature (`antlr.TokenStream`, `antlr.ParserRuleContext`,
`*antlr.BaseParserRuleContext`) takes galop's of the same name instead
(`*PostgreSQLTokenStream`, `PostgreSQLParserRuleContext`,
`*PostgreSQLBaseParserRuleContext`). `differential/parserbase` checks a
superclass of that shape, `Pg.g4` with `antlr/base.go` for ANTLR's parser
and its port `native/base.go`, which differ only in those three things:
what its methods see, the trees and every syntax error, on valid programs
and 3,000 mutants, and `ParseProg`'s first error with what the methods saw
before it.

**Running it (Python).** The native Python parser of a code grammar is
ANTLR's Python3 target as far as the code can see, on a runtime of its own
in the module (`python/code_runtime.gala`) that mirrors the parts of
`antlr4-python3-runtime` the code reads:

- The code is ANTLR's Python translation of it (Python3.stg): `$x` of an
  argument, return value or local, and a label, is `localctx.x` (an implicit
  label `localctx._ID`), `$x.text` of a token `(None if localctx.x is None
  else localctx.x.text)`, of a rule `(None if localctx.x is None else
  self._input.getText(localctx.x.start,localctx.x.stop))`, `$x::y`
  `self.getInvokingContext(i).y`, `$x = e` `localctx.x = e`. A predicate is
  tested as ANTLR tests it, `not <predicate>`, and a `<fail='...'>` message
  is the literal ANTLR writes, its escapes kept as text (`too\tsmall`).
- ANTLR runs a rule's code in one method, the rule's, whose local variables
  its actions share (an action may set a variable a later one reads). So
  each rule with code has one generator method in the parser class
  (`_galop_r<n>(self, localctx, <arguments>)`), whose body is the rule's
  `@init`, then a loop that runs the action, predicate, fail option, call
  arguments or `@after` the walk names; the walk starts one generator per
  rule invocation and sends it each key where ANTLR's generated code runs
  that code. Prediction evaluates predicates through `_galop_sempred`, which
  has, as ANTLR's `sempred`, no local variables of the rule.
- The parser class is `<Grammar>Parser`, with ANTLR's token and rule
  constants, `literalNames`, `symbolicNames`, `ruleNames`,
  `grammarFileName`, the `@members`, and the members of ANTLR's `Parser`
  code calls: `_input` (also `getTokenStream()`), whose `LT`, `LA`, `get`,
  `tokens`, `getText`, `getTokens` and `getHiddenTokensToLeft/Right` read
  the tokens as ANTLR's `CommonTokenStream` does (hidden tokens included,
  filling the stream where ANTLR's would); `_ctx`, `state` (ANTLR's ATN state
  number), `getCurrentToken`, `notifyErrorListeners`, `precpred`,
  `getPrecedence`, `getInvokingContext`, `getRuleInvocationStack`,
  `getRuleIndexMap`, `buildParseTrees` and `getNumberOfSyntaxErrors`. The
  `@header` is at the top of the module, after the runtime, so that its
  imports (`from antlr4 import *`) do not change what the runtime uses.
- The contexts are classes nested in the parser class and declared as
  ANTLR's (`ExprParser.ExprContext`, `AddContext(ExprContext)`, with the
  attributes and labels as fields), built as ANTLR's runtime builds them,
  with their start, stop, invoking state, error nodes and exception
  (`NoViableAltException`, `InputMismatchException`,
  `FailedPredicateException`). Labels and implicit labels are set as in the
  Go target, where a call's arguments count as code of its alternative.
- `notifyErrorListeners` reports a syntax error where the code calls it, at
  the current token or the one it names; `parse_<rule>` stops there as at
  any first syntax error.

The walk, prediction and error recovery are those of grammars without code,
the same templates with lines marked for code grammars only (`/*P*/`) or
for the others (`/*p*/`), so that a grammar without code gets the module it
got before. The walk predicts in LL mode, as ANTLR's default mode does, but
for a parse that may take an SLL pass first (`sllCode` in
`typescript/code_emit.gala`), which is exact: its tree and errors are LL
mode's, and the code runs as in ANTLR's LL parse, each action once, in
order. A parse may take one where its entry rule ends with EOF and cannot
be called inside itself, as a parse of a grammar without code does (see
[Why the first pass is exact](#why-the-first-pass-is-exact)), and its
tokens have no lexer error (where the lexer's errors are reported depends
on how far the parse reads, which SLL prediction does not decide as LL
prediction does):

- **Only predicates.** In a grammar whose only code is semantic
  predicates (no action, argument, return value, local, `@init` or
  `@after`), the walk runs in SLL mode first, to its first syntax error,
  and where it meets one, in LL mode from the start; as in the Go target's
  walk (see [An SLL pass first](#semantic-predicates)), only predicates run
  twice, as ANTLR's prediction may run them, and nothing the pass runs
  changes what they read.
- **No predicates.** In a grammar with code but no semantic predicate
  (Quint's, whose actions report errors), the code cannot change what the
  walk predicts: prediction reads the tokens, the call stack and the
  precedence, which the code cannot change (`_input` reads the tokens and
  cannot move in them, `_ctx` and `state` are read-only), and no predicate
  reads what the code does. So the module also has the rule functions of
  a grammar without code, in which an action is nothing, and they parse
  the tokens in SLL mode first, without the code. Where they parse the
  whole input, SLL mode gave the LL answer at every decision (see [Why the
  first pass is exact](#why-the-first-pass-is-exact)), and the walk runs
  once, with the code, taking the same SLL answers: the same alternatives
  as LL mode, so the same contexts and the same code, in the same order.
  Where they fail, the walk runs in LL mode, as before; no code has run.
  The code may still report errors (`notifyErrorListeners`); an error's
  `read`, how far ANTLR's LL parse had read, counts the tokens the
  full-context predictions the walk skipped would have read, which it makes
  then, for the SLL conflicts met before; the tree's `read` is -1, as
  where no lexer error needs it. A thrown exception, from the code or the
  input, leaves the walk at the same place as in LL mode.

A grammar with both actions and predicates parses in LL mode alone: an
action may change what a predicate reads, so an SLL pass that failed would
have run code the LL walk runs again. On Quint's 220 specifications, the
grammar with its code parses in 0.27 s instead of 0.82 s, and ANTLR's
SLL-then-LL route in 2.0 s. **Rejected:** the superClass and contextSuperClass options (the
classes they name extend ANTLR's `Parser` and `ParserRuleContext`), the
TokenLabelType option, and a rule or alternative whose context class would be `ParserRuleContext` or
`RuleContext`. An attribute named like a member of every context (`depth`)
is not rejected: Python lets it replace the member, in ANTLR's contexts as
in galop's. **Differences from ANTLR:** a set or wildcard with a list label
(`ops+=('*'|'/')`) is appended directly, so its context has no `_tset<n>`
field nor the `s<type>` fields ANTLR declares and never sets; an action's
first line starts where the code goes, where ANTLR keeps the spaces before
it (and Python then rejects ANTLR's module); and an exception the code
raises ends the parse in both, but the errors reported before it, which
ANTLR's listeners have seen, are lost with galop's parse.

`differential/python` compares it with ANTLR's Python3 target on its own
`Code.g4` (`code_test.py`), the TypeScript check's grammar with its code in
Python: the trace, every context with its class, tokens, invoking state,
exception, attributes and labels, and every error, on its programs and
3,000 mutants, and `parse_<rule>`'s first error with the trace up to it.
On `Code.g4`, whose actions format strings, the parse takes about 25% less
time than ANTLR's Python parser in its default mode.

**Running it (TypeScript).** The native TypeScript parser of a code grammar
is ANTLR's TypeScript target as far as the code can see, on a runtime of
its own in the module (`typescript/code_runtime.gala`) that mirrors the
parts of ANTLR's `antlr4` package the code reads:

- The code is ANTLR's TypeScript translation of it (TypeScript.stg):
  `$x` of an argument, return value or local is `localctx.x`, a label
  `localctx._x`, `$x.text` of a token `(localctx._x != null ?
  localctx._x.text : undefined)`, of a rule `this._input.getText(new
  Interval(...))`, `$x::y` `(this.getInvokingContext(i) as XContext).y`,
  with `localctx` cast to the alternative's context class in a rule with
  labeled alternatives. Each action, predicate, fail option, `@init`,
  `@after` and call's arguments is a case of a method of the parser class
  (`_galopAction`, `_galopSempred`, ...) that the walk calls where ANTLR's
  generated code runs it.
- The parser class is `<Grammar>Parser`, with ANTLR's token and rule
  constants, `literalNames`, `symbolicNames`, `ruleNames`, the `@members`,
  and the members of ANTLR's `Parser` code calls: `_input` (also
  `getTokenStream()`), whose `LT`, `LA`, `get`, `getText` and
  `getHiddenTokensToLeft/Right` read the tokens as ANTLR's
  `CommonTokenStream` does (hidden tokens included, filling the stream
  where ANTLR's would); `_ctx`, `state` (ANTLR's ATN state number),
  `getCurrentToken`, `notifyErrorListeners`, `precpred`, `getPrecedence`,
  `getInvokingContext`, `getRuleInvocationStack`, `buildParseTrees` and
  `syntaxErrorsCount`. A token is ANTLR's `Token`, with its type, channel,
  start, stop, token index, line, column and text (no
  `charPositionInLine`, as in ANTLR's runtime, so `$x.pos` is
  `undefined`).
- The contexts are classes named and declared as ANTLR's (`ExprContext`
  and `AddContext extends ExprContext`, with the attributes and labels as
  fields), built as ANTLR's runtime builds them: `enterRule`,
  `enterOuterAlt`, `enterRecursionRule`, `pushNewRecursionContext` and
  `unrollRecursionContexts`, with their start, stop, invoking state, error
  nodes and exception (`NoViableAltException`, `InputMismatchException`,
  `FailedPredicateException`). Labels and implicit labels are set as in the
  Go target, where a call's arguments count as code of its alternative.
- `notifyErrorListeners` reports a syntax error where the code calls it,
  at the current token or the one it names; `parse<Rule>` stops there as at
  any first syntax error.

The walk, prediction and error recovery are those of grammars without code,
the same template with lines marked for code grammars only (`/*P*/`) or
for the others (`/*p*/`), so that a grammar without code gets the module it
got before. The walk predicts in LL mode, as ANTLR's default mode does, but
for a parse that may take an SLL pass first (`sllCode` in
`typescript/code_emit.gala`), which is exact: its tree and errors are LL
mode's, and the code runs as in ANTLR's LL parse, each action once, in
order. A parse may take one where its entry rule ends with EOF and cannot
be called inside itself, as a parse of a grammar without code does (see
[Why the first pass is exact](#why-the-first-pass-is-exact)), and its
tokens have no lexer error (where the lexer's errors are reported depends
on how far the parse reads, which SLL prediction does not decide as LL
prediction does):

- **Only predicates.** In a grammar whose only code is semantic
  predicates (no action, argument, return value, local, `@init` or
  `@after`), the walk runs in SLL mode first, to its first syntax error,
  and where it meets one, in LL mode from the start; as in the Go target's
  walk (see [An SLL pass first](#semantic-predicates)), only predicates run
  twice, as ANTLR's prediction may run them, and nothing the pass runs
  changes what they read.
- **No predicates.** In a grammar with code but no semantic predicate
  (Quint's, whose actions report errors), the code cannot change what the
  walk predicts: prediction reads the tokens, the call stack and the
  precedence, which the code cannot change (`_input` reads the tokens and
  cannot move in them, `_ctx` and `state` are read-only), and no predicate
  reads what the code does. So the module also has the rule functions of
  a grammar without code, in which an action is nothing, and they parse
  the tokens in SLL mode first, without the code. Where they parse the
  whole input, SLL mode gave the LL answer at every decision (see [Why the
  first pass is exact](#why-the-first-pass-is-exact)), and the walk runs
  once, with the code, taking the same SLL answers: the same alternatives
  as LL mode, so the same contexts and the same code, in the same order.
  Where they fail, the walk runs in LL mode, as before; no code has run.
  The code may still report errors (`notifyErrorListeners`); an error's
  `read`, how far ANTLR's LL parse had read, counts the tokens the
  full-context predictions the walk skipped would have read, which it makes
  then, for the SLL conflicts met before; the tree's `read` is -1, as
  where no lexer error needs it. A thrown exception, from the code or the
  input, leaves the walk at the same place as in LL mode.

A grammar with both actions and predicates parses in LL mode alone: an
action may change what a predicate reads, so an SLL pass that failed would
have run code the LL walk runs again. On Quint's 220 specifications, the
grammar with its code parses in 0.27 s instead of 0.82 s, and ANTLR's
SLL-then-LL route in 2.0 s. **Rejected:** the superClass and contextSuperClass options (the
classes they name extend ANTLR's `Parser` and `ParserRuleContext`), the
TokenLabelType option, a rule or alternative whose context class
would be `ParserRuleContext` or `RuleContext`, and an attribute named like
a member of every context (`depth`, `start`, `children`, ...), which ANTLR
generates and TypeScript rejects. **Differences from ANTLR:** a set or
wildcard with a list label (`ops+=('*'|'/')`) is appended directly, so its
context has no `_tset<n>` field (n is the set's index among the grammar's
tokens, which code cannot name) nor the `_s<type>` fields ANTLR declares and
never sets; `$x::y = e` casts to the rule's context class, where ANTLR's
template writes `yContext` (a cast TypeScript erases, but one that does not
compile with type checks); the parser has `tokenStream` and
`getNumberOfSyntaxErrors()` besides ANTLR's names, as antlr4ng's has; and a
`<fail='...'>` message is the text ANTLR's template writes for it, its
escapes kept as text (`too\tsmall`), as in ANTLR.

**Local variables (TypeScript).** As in Java (see below), ANTLR runs a
rule's code in the rule's method: a `let` or `const` that an action
declares is in scope in the code after it, in the same alternative or in a
subrule inside it, `@init`'s in all of the rule's code, and the code may
name the rule's arguments bare (`n` for `$n`). galop runs each piece of
code in a method of its own (`_galopAction`, `_galopInit`, `_galopAfter`,
`_galopContext` for a call's arguments, `_galopCheck` for a predicate
checked in the rule and `_galopFail` for its fail option). A local that one
piece declares and a later piece in its scope names, and an argument the
code names bare, is a field of a frame object, one per rule invocation
(`_GalopLocals<rule>`, its fields typed as the declaration's annotation,
or `any`): galop reads the code's tokens (strings, template literals with
their substitutions, regular expressions told from divisions, comments),
its declaration assigns the field, and the code reads and writes the field
wherever it names the local, a shorthand property `{x}` as `{x: ...}`. A
name that a parameter, a nested block's `let` or a `for` loop's binds in a
scope galop finds is that name, not the field. A predicate evaluated by
prediction runs in `_galopSempred`, where it sees the members and not the
rule's locals, as in ANTLR's `sempred` method. **Rejected** (error 505,
the module throws and galop warns 509): a kept local or an argument named
inside a function or a class (galop's field is read when the function
runs, where JavaScript reads the binding the function closes over, which
ANTLR's method makes anew for each block it runs), a kept local's name
where galop cannot tell which binding it is (a parameter or nested
declaration whose scope galop does not find, `typeof x` in a type), a name
used before its `let` in the same block (ANTLR's parser throws there; its
`@after` runs in an enclosing block, so naming `@after`'s local in an
action is rejected too), a kept `const` assigned, a kept local declared with
a destructuring pattern, twice in one block, or by `@init` with an
argument's name, a `var` that more than one piece names (JavaScript's
`var` is in scope in the whole method), a local function, class or type
that a later piece names, and code galop cannot tokenize or a declaration
it cannot read whose name a later piece names. Code without such locals
runs as before. `differential/typescript`'s `Code.g4` keeps locals and
arguments this way, and a generator of rules that mix strings, templates,
regular expressions and divisions, comments, arrow and function
expressions, generic, array, union and function types, object literals and
shadowing checked galop against ANTLR, `tsc --strict` and node on 260
grammars of three rules and a left-recursive one: each grammar galop
accepted gave ANTLR's trace, and each it rejected had a construct above.

A grammar may have code in its lexer rules too: the native lexer runs it
(see [actions and predicates in lexer
rules](#actions-and-predicates-in-lexer-rules)),
and the parser's code sees the tokens it made, as with ANTLR's lexer and
parser.

`differential/typescript` compares it with ANTLR's TypeScript target on
`Code.g4`, a grammar with every kind of reference, actions that record
what they see, locals shared across actions, `notifyErrorListeners`, lexer code (an action that rewrites
a token's text and type, a predicate on the column), and predicates of
every kind (on
members, the next tokens, attributes and state that actions change, with
fail options, in SLL, full-context and left-recursive decisions): the
trace, every context with its class, tokens, invoking state, exception,
attributes and labels, and every error, on its programs and 3,000 mutants,
and `parse<Rule>`'s first error with the trace up to it. Quint's grammar,
whose actions report errors, gives ANTLR's contexts and errors on its 220
example and test files and 2,000 mutants. On `Code.g4`, whose actions
format strings, the parse takes about 20% longer than ANTLR's in its
default mode.

**Running it (Java).** The native Java parser of a code grammar is ANTLR's
Java target as far as the code can see, on a runtime of its own nested in
the parser class (`java/code_runtime.gala`) that mirrors the parts of
ANTLR's Java runtime the code reads. It is a port of the TypeScript one:

- The code is ANTLR's Java translation of it (Java.stg): `$x` of an
  argument, return value or local is `_localctx.x`, a label
  `((XContext)_localctx).x`, cast to the context class of the code's
  alternative, `$x.text` of a token `(... .x!=null?... .x.getText():null)`,
  `$x.int` `Integer.valueOf(...)`, of a rule `_input.getText(...)`, and
  `$x::y` `((XContext)getInvokingContext(i)).y`. Each action, predicate,
  fail option, `@init`, `@after` and call's arguments is a case of a method
  of the parser class (`_galopAction`, `_galopSempred`, ...) that the walk
  calls where ANTLR's generated code runs it.
- The parser class is `<Grammar>Parser`, not final, with the `@header`
  after its package line, ANTLR's `@SuppressWarnings` on the class (the
  code may make casts `-Xlint` reports, as in ANTLR's parser), the token
  and rule constants, `ruleNames`, `getRuleNames()`,
  `getGrammarFileName()`, the `@members`, and the members of ANTLR's
  `Parser` code calls: `_input` (also `getTokenStream()` and
  `getInputStream()`), a `CommonTokenStream` whose `LT`, `LA`, `get`,
  `index`, `size`, `getText` and `getHiddenTokensToLeft/Right` read the
  tokens as ANTLR's does (hidden tokens included, filling the stream where
  ANTLR's would); `_ctx`, `getState()` (ANTLR's ATN state number),
  `getCurrentToken`, `notifyErrorListeners`, `precpred`, `getPrecedence`,
  `getInvokingContext`, `getRuleInvocationStack`,
  `getNumberOfSyntaxErrors` and `result`. A token is ANTLR's `Token`, a
  `CommonToken` with its `toString`.
- The contexts are classes named and declared as ANTLR's (`ExprContext`
  and `AddContext extends ExprContext`, with the attributes and labels as
  fields, ANTLR's getters, constructors and `copyFrom`), on
  `ParserRuleContext` and `RuleContext` as ANTLR's runtime has them, built
  as ANTLR's runtime builds them, with their start, stop, invoking state,
  error nodes and exception (`NoViableAltException`,
  `InputMismatchException`, `FailedPredicateException`).
- A parser runs one parse at a time: `new ExprParser(tokens).parseProg(args)`
  and `parseProgWithRecovery(args)` run the code and return the rule's
  node (`result` is ANTLR's context), and the static `parseProg(tokens,
  args)` and `parseProg(src, args)` do the same with a new parser.

The walk, prediction and error recovery are those of grammars without code,
the same templates with lines marked for code grammars only (`/*P*/`) or
for the others (`/*p*/`), so that a grammar without code gets the class it
got before. The walk predicts in LL mode, as ANTLR's default mode does,
with no SLL pass first. **Rejected** (error 505): the superClass,
contextSuperClass and TokenLabelType options, a rule or alternative whose
context class would be `ParserRuleContext` or `RuleContext`, or whose node
class would be `TerminalNode` or `ErrorNode` (the runtime's), and a token
whose constant the native class renames (`Node_` for `Node`, see below),
which the code would name as ANTLR's, and the local variables below that it
cannot keep.

**Local variables.** ANTLR runs a rule's code in the rule's method, so a
local variable that an action declares is in scope in the code after it,
in the same alternative or in a subrule inside it, and `@init`'s in all of
the rule's code; a rule's arguments are the method's parameters, which the
code may name bare (`x` for `$x`). galop runs each piece of code in a
method of its own (`_galopAction`, `_galopInit`, `_galopAfter`, the call
arguments in `_galopContext`, a predicate checked in the rule in
`_galopCheck` and its fail option in `_galopFail`). A local that one piece
declares and a later piece in its scope names, and an argument that the
code names bare, is a field of a frame object, one per rule invocation
(`_GalopLocals<rule>`): galop reads the code's tokens, its declaration
assigns the field (an array initializer as `new T[] {...}`), and the code
reads and writes the field wherever it names the local. A predicate
evaluated by prediction runs in `_galopSempred`, where it sees the members
and not the rule's locals, as in ANTLR's `sempred` method. **Rejected**
(error 505): a kept local named inside a lambda or a class body (galop's
field is read when the lambda runs, where Java captures the value when the
lambda is made, and a class may declare a member of the same name), an
argument named inside a class body, a kept local used as a `case` label
(which must be a constant), a kept local declared with `var`, a local class
that a later piece names, a declaration galop cannot read whose name a
later piece names (a pattern variable, `o instanceof String s`, among
them), and code it cannot tokenize. `differential/java`'s
`Code.g4` keeps locals and arguments this way, and a generator of rules
that mix strings, chars, text blocks, comments, lambdas, generic and array
types, `final` and annotations checked galop against ANTLR and javac on
1,480 rules, each with a callee that names its arguments bare. **Differences from ANTLR:**

- The parser class names the lexer class (`ExprLexer.Tokens`), so the two
  must be in one package: `-package` puts both there, and so does a
  `package` in a combined grammar's unscoped `@header`, but not one in
  `@parser::header` alone, nor different packages in the `@header`s of a
  parser grammar and its lexer grammar, which ANTLR's parser compiles with.
- `RuleContext.toString()` is ANTLR's (`[12 4]`), but the contexts have no
  `toStringTree`.
- A set or wildcard with a list label is appended directly, so its
  context has no `_tset<n>` field, nor the `_s<type>` fields ANTLR declares
  and never sets (as in the TypeScript parser).
- A parser grammar's class is `<Name>Parser` (see below), where ANTLR's is
  the grammar's name.
- Full-context prediction evaluates predicates while it holds the class's
  prediction lock, as it builds the shared DFA: the predictions of other
  threads' parsers of the grammar wait for it, and a predicate must not wait
  for another thread's parse of the same grammar.
- A disjunction of predicates that holds a conjunction (`{a}? {b}? x |
  {c}? y`, met in one prediction) evaluates its operands in the order
  prediction met them. ANTLR's Java runtime keeps the operands in a hash
  set where a conjunction's hash is its object's identity, so its order
  changes from one run to the next. Conjunctions, and disjunctions of
  single predicates, are evaluated in the hash set's order, as ANTLR's
  (see [Semantic predicates](#semantic-predicates)).

`differential/java` compares it with ANTLR's Java target on `Code.g4`
(`code_test`, `CodeTest.java`), the TypeScript check's grammar with its
code in Java: the trace, every context with its class, tokens, invoking
state, exception, attributes and labels, and every error, on its programs
and 3,000 mutants, and `parse<Rule>`'s first error with the trace up to it.

### Named actions in parsers

Where ANTLR 4.13.1 puts a grammar's named actions, run with
`-listener -visitor` for its Java, Go, Python3 and TypeScript targets:

| Grammar | Action | Lexer file | Parser file | Listener and visitor files |
|---------|--------|------------|-------------|----------------------------|
| combined | `@header`, `@members` | header and members | header and members | the `@header` |
| combined | `@parser::header`, `@parser::members` | neither | header and members | neither |
| combined | `@lexer::header`, `@lexer::members` | header and members | neither | neither |
| lexer | `@header`, `@members` or `@lexer::...` | header and members | (no file) | (no file) |
| parser | `@header`, `@members` or `@parser::...` | (no file) | header and members | the unscoped `@header` |

A combined grammar's lexer gets its unscoped and `@lexer::` actions alike,
so an unscoped action and its `@lexer::` form in one combined grammar are
error 94 (redefinition of the lexer's action). The `@header` goes after the
package line and before the imports in Java, after the imports in Go,
Python and TypeScript; the `@members` go into the class (Java, Python,
TypeScript) or at the top level of the file (Go). Only an unscoped
`@header` reaches the listener and visitor files, never `@parser::header`:
Java's `Listener`, `BaseListener`, `Visitor` and `BaseVisitor`, Python's
and TypeScript's `Listener` and `Visitor`, and Go's `visitor` file alone.

galop's lexers place them as ANTLR's do, in every target and flavor (see
[Actions and predicates in lexer rules](#actions-and-predicates-in-lexer-rules)).
Its parsers differ where they do not stand for ANTLR's parser file, or have
no class the code could live in:

- **Java, both flavors.** The parser class has the `@header` (unscoped or
  `@parser::`) after its package line, as ANTLR's: a `package` declared
  there, with no `-package` option, is the parser's package, as it is the
  lexer's (graphql-java's grammars are written so). The native flavor's
  typed API, its listener and visitor included, is nested in that class.
- **Native flavors, a grammar with code in its parser rules.** The parser
  has the `@header` and the `@members`, where ANTLR's parser has them (see
  [Code in parser rules](#code-in-parser-rules)); its listener and visitor
  are in the same file.
- **Native flavors, a grammar without code in its parser rules.** The
  `@members` are left out, in every target, and the `@header` too, but in
  Java: they are code for ANTLR's parser class, which these parsers do not
  have (Java's is a class of static methods), and no code of the grammar
  calls them. A Go `@header` holds the imports the `@members` use, which
  Go rejects once the members are gone, and a Python or TypeScript one may
  name the `antlr4` runtime, which those modules do not load.
- **antlr flavors.** Go's, Python's and TypeScript's parser files are
  written next to ANTLR's own parser file, in its package or importing it,
  and that file has the parser's named actions; galop's file has none.
  Java's has the `@header` (above); its `@members` are left out of a
  grammar without code in its parser rules, as the class extends the
  runtime's `Parser`, not ANTLR's parser, which keeps them, and are
  inherited from ANTLR's parser in a grammar with code, which the class
  then extends.
- **Listener and visitor files.** The native flavors have none (the typed
  API is in the parser file), and the antlr flavors use ANTLR's.

`targets`' `TestNamedActionPlacement` pins the files each named action goes
to in every target and flavor, and `differential/java`'s `header_test` and
`header_antlr_test` compile both Java flavors of a grammar whose `@header`
declares the package, with no `-package` option, and parse with them.

### Semantic predicates

A semantic predicate `{...}?` in a parser rule is checked where the parse
meets it, and evaluated by prediction where ANTLR 4.13.1's Go runtime
evaluates it (`parser_atn_simulator.go`):

- **Which predicates count.** Prediction collects predicates only while it
  computes a start state, and a closure path collects none past an action
  (`continueCollecting`). A predicate that reads `$` attributes
  (`isCtxDependent`) counts only until the path calls or leaves a rule, in the
  decision's own rule invocation, whose context it would read (the Go runtime
  does not count a return, so not after it either); any other counts at any
  depth, through calls and through returns into the caller. ANTLR's rewrite of a
  left-recursive rule puts an empty action before its first primary
  alternative, so prediction collects no predicate there; galop keeps that
  action, with no code, in grammars with predicates.
- **Full context** evaluates a collected predicate at once, with the input
  at the decision's start: a failing path is dropped. (ANTLR's JavaScript
  runtime too seeks its input back to the decision's start, from the token
  where SLL prediction met its conflict.)
- **SLL** ANDs it into the configuration's semantic context. Where a state
  accepts, or conflicts with LL fallback, the predicates are evaluated
  (`predicateDFAState`): an alternative passes if one of its configurations
  has no predicate or one that holds. At an accept state none passing is no
  viable alternative at the decision's first token, and otherwise the lowest
  passing alternative wins; at a conflict exactly one passing alternative
  wins, and otherwise full-context prediction decides. A failed prediction's
  fallback (`getSynValidOrSemInvalidAltThatFinishedDecisionEntryRule`)
  prefers an alternative whose predicates hold.
- **Failing in the parse.** A predicate that does not hold where the parse
  meets it is ANTLR's `FailedPredicateException`: `rule r failed predicate:
  {text}?`, or the `<fail=...>` option's message (a string, or code that
  makes one). A string's message is the literal ANTLR's templates write,
  its escapes kept as text: `<fail='too\tsmall'>` reports `too\tsmall`,
  with a backslash, not a tab.
- **Left recursion.** A path past an action or a predicate does not count
  as one leading straight back to a left-recursive rule's loop entry:
  ANTLR's `canDropLoopEntryEdgeInLeftRecursiveRule` checks fixed shapes,
  which an action ending a binary alternative breaks, so its loop entry
  edge is kept.

**The runtime.** A configuration carries a semantic context, an index into
a table of interned conjunctions of predicate numbers (0 is none). The
static closure lists a predicate as an item of its own (`ClosPred`), and an
action too (`ClosAction`), past which the closure collects no predicate; a
grammar without predicates gets
neither, and its tables are as before. ANTLR's closure keeps a busy set of the
configurations with which a path left a rule with no caller known, by state,
alternative, stack and semantic context, but not by whether the path still
collects predicates. So where one path leaves a rule collecting them and
another past an action, the first keeps the second from going on, and its
predicates decide; each of galop's parsers keeps the same set. The Go parsers'
closure also has a busy set of its own, of every state it goes through, whose
key does tell the two paths apart.
An SLL state that accepts or conflicts keeps its alternatives' predicates,
and every prediction that reaches it evaluates them, as ANTLR evaluates
them on every prediction through a predicated DFA state. The full-context
cache keys a start state that collects predicates by their values too (see
[Full-context cache](#full-context-cache)).

**An SLL pass first.** A parse of a grammar with predicates starts with a
pass in SLL mode, as a parse of one without does, when its entry rule ends
with EOF and the only code the grammar runs is predicates; LL mode parses
only the input that pass fails on. The pass is exact for the reason the
first pass is (see [Why the first pass is exact](#why-the-first-pass-is-exact)):
it evaluates a predicate where ANTLR's prediction does, with the same
result, since nothing the pass runs changes what a predicate reads, and at
an SLL conflict it takes the lowest alternative whose predicates hold, so a
pass that parses the whole input took at every conflict the alternative
full-context prediction takes. It is ANTLR's SLL-then-LL route made exact:
ANTLR's own SLL mode can give a different tree on input it parses. Each
flavor takes it where it can:

- the native flavor's rule functions, in a grammar whose only code is
  predicates that read no attribute (any other code makes it a code grammar,
  parsed as the antlr flavor's is: see [Code in parser
  rules](#code-in-parser-rules)). A pass that fails runs again
  in LL mode only if it met an SLL conflict, as in a grammar without
  predicates, and a conflict counts when its predicates leave more than one
  alternative or none: full-context prediction may decide it otherwise;
- the antlr flavor's walk (see [Code in parser rules](#code-in-parser-rules)),
  in a grammar with no action, attribute declaration, `@init` or `@after`
  action, or rule call arguments: a pass that failed would have run that
  code, and the LL walk would run it again;
- the native TypeScript parser's walk, on the same terms (see [Running it
  (TypeScript)](#code-in-parser-rules)), and, in a grammar with code but no
  predicate, after the code-free rule functions' SLL pass.

The pass stops at an SLL conflict where the SLL stage of ANTLR's default
mode stops, which with predicates is sometimes earlier than ANTLR's SLL
mode: that mode drops the predicates of the configurations before it looks
for a conflict, which merges some of their contexts. Where the lowest
alternative left is then the wrong one, the pass fails and LL mode parses
the input, with the same tree; only the time differs. A program shaped like
the ones the performance gate's `flow` input holds (see
[Performance](#performance)) settles in one pass.

**The flavors.** In the antlr flavor a predicate is ANTLR's translation of
its code, run in ANTLR's context: where the parse meets it, galop's own
function evaluates it, and prediction calls the embedded ANTLR parser's
`Sempred` with ANTLR's rule and predicate numbers, read from ANTLR's ATN
(the fields are unexported, so by reflection, once per process), so a
predicate that reads `$` attributes sees ANTLR's contexts. The native
flavor, in a grammar whose only code is predicates that read no attribute,
runs a predicate's text as Go in a method of its parser (`p`); its
`Parse<Rule>WithRecovery` parses a second time after a syntax error,
evaluating predicates again, so they should have no side effects. In a
grammar with other code, its predicates are evaluated as the antlr
flavor's are, on its contexts shaped like ANTLR's (see [Code in parser
rules](#code-in-parser-rules)), once where the parse meets them. So does a parse whose SLL pass fails, in either flavor. The converter to the native tree (`nativePackage`) aligns ANTLR's
tree without evaluating predicates, so a grammar with them gets none.

**Python.** The native Python parser evaluates predicates as above, where
ANTLR's Python runtime does (its `ParserATNSimulator` follows the Go
runtime's logic), its prediction calling the parser class's
`_galop_sempred` with the context ANTLR passes (the rule's, for a predicate
that reads attributes, else none). A path past an action or a predicate does
not count as one leading straight back to a left-recursive rule's loop entry
(ANTLR's `canDropLoopEntryEdgeInLeftRecursiveRule` checks fixed shapes that
an action breaks).

**TypeScript.** The native TypeScript parser evaluates predicates as above,
where ANTLR's JavaScript runtime does, its prediction calling the parser
class's `_galopSempred` with the context ANTLR passes (the rule's, for a
predicate that reads attributes, else none). A path past an action or a
predicate does not count as one leading straight back to a left-recursive
rule's loop entry (ANTLR's `canDropLoopEntryEdgeInLeftRecursiveRule` checks
fixed shapes that an action breaks), which Quint's grammar, with an action
ending a binary alternative, showed.

**The order of a conjunction or disjunction.** Where SLL prediction
evaluates the predicates a configuration collected (a conjunction, ANTLR's
`AND`) or an alternative's configurations together (a disjunction, `OR`),
it stops at the first that fails (`AND`) or holds (`OR`), so with
predicates that have side effects the order shows. Each of ANTLR's runtimes
keeps the operands in a hash set of its own, built from the operands so far
and the next (a predicate's hash code is that of its rule index, its
predicate index, which is ANTLR's number of it among the parser's
predicates and precedence predicates, and whether it reads attributes), and
evaluates them in the set's order. galop's parsers take that order where it
is the same from one run to the next:

| Target | ANTLR's runtime keeps the operands in | galop |
|--------|----------------------------------------|-------|
| Java | a `java.util.HashSet`; `Predicate.hashCode` is a MurmurHash, `AND.hashCode` the object's identity | the set's order (`_PredKey`), but for a disjunction that holds a conjunction: configuration order (see [Running it (Java)](#code-in-parser-rules)) |
| TypeScript | the `antlr4` package's `misc/HashSet.js` (4.13.2): 16 buckets, doubled past three quarters, by `HashCode` of the predicate, iterated by bucket, then in the order added; `AND`'s hash code hashes the string `"AND"`, whose hash is seeded by `Math.random()` when the runtime loads | the set's order (`_inSetOrder`, `_predHash`), but for a disjunction that holds a conjunction: configuration order |
| Python | a Python `set`; `Predicate.__hash__` hashes the tuple of its numbers, `AND.__hash__` its operands and the string `"AND"`, whose hash changes with `PYTHONHASHSEED` | the set's order, a disjunction that holds a conjunction included: galop builds a `set` of keys hashed as ANTLR's operands (`_SemKey`), so in the same interpreter it has the order ANTLR's parser would have there |
| Go | a `JStore`, a Go map of hash codes, whose `Values()` come in map order, random on each call | a conjunction in ascending predicate number, and a disjunction's conjunctions compared by those numbers, one of the orders ANTLR's runtime can take (see below), whatever the process parsed before (`//differential/predorder`) |
| Rust | (ANTLR has no Rust runtime) | as galop's Go parser: a conjunction in ascending predicate number, a disjunction in configuration order |

The `antlr4` package before 4.13.2 kept a hash set's operands in the order
they were added; galop follows 4.13.2, which `//differential/typescript`
pins. ANTLR's Java runtime's order of a disjunction that holds a
conjunction, and its JavaScript runtime's, change from one run to the
next, and the Go runtime's every order does: galop cannot match them run for
run. The code differential tests of the Java, TypeScript and Python targets
(`Code.g4`'s `ord`, `ors` and, for Python, `orh` statements) record each
predicate's evaluation, on samples whose order is not the predicates'
ascending order.

**Differences from ANTLR.** How often a predicate is evaluated can differ:
ANTLR's closure order and busy set are not galop's. A precedence predicate
is evaluated where the closure meets it (see above), where ANTLR may conjoin
it with the configuration's predicates and evaluate it among them; it reads
no state an action changes. Predicates with side effects can therefore see
different counts; the checks below found none in their grammars.

**ANTLR's Go runtime is not deterministic here.** It builds a combined
predicate (`NewOR`, `NewAND`) from a map, so the operands come in map order,
and two combined predicates with the same operands in different orders are
not equal. Where a grammar's predicates meet in one prediction, the same
input can get different trees or errors from one run to the next. On a C#
grammar whose predicates are Go code, each of 20 inputs got two or three
different results over 100 runs, and galop's result was always one of them.
On the upstream C# grammar (grammars-v4 `csharp/v8-spec`), in a one-off
check on 208 inputs, ANTLR's Go target gave the same result in each of 10
runs, and galop's Go target (antlr flavor) matched it on all 208. galop's
Java target leaves that grammar's parser to ANTLR, since 19 of its rules
hold code (see [The Java target](#the-java-target)); its lexer gave ANTLR's
tokens on the same inputs. `//differential/csharp:csharp_test` checks the
Go target (antlr flavor) against ANTLR's Go target exactly, on the
grammar's 26 examples and 150 mutants of them. The other differential tests
also use grammars where ANTLR's result does not vary.

`differential/preds` compares the antlr flavor with ANTLR's Go target on a
grammar whose predicates read members, the next tokens, labels and
attributes and state that actions change, with fail options of both kinds,
in decisions settled by SLL, by full-context prediction and by a
left-recursive rule's precedence: what the actions see, in order, the tree
and the syntax errors on valid programs and 3,000 mutants, and
`ParseProg`'s first error. It also compares the native flavor with ANTLR on
a grammar of side-effect-free predicates, on 3,000 inputs. Synnax's Arc
grammar, whose predicates read the token stream, gives ANTLR's tree and
errors on the project's 167 test inputs and 835 mutants of them.
`differential/flow` compares the antlr flavor with ANTLR on Flow.g4, a
dataflow language whose predicates decide calls and names, where the SLL
pass settles the parse: the tree, every syntax error and the first, on the
performance gate's 40 programs, which the pass settles alone, and on 3,000
mutants, most of which it leaves to LL mode. ANTLR parses each with a DFA of
its own, as in a fresh process: past 8,000 mutants, ANTLR Go's shared DFA
gives one a tree that depends on the parses before it.

## Lexer (`lexgen`)

Builds a DFA from the lexer ATN by subset construction over ordered configuration
lists (ATN state, alternative/rule, rule-call stack, passed-non-greedy flag, lexer
actions), reproducing ANTLR's `LexerATNSimulator`: closure runs in ANTLR's order,
the first configuration to reach a token rule's stop state decides the token (rule
order breaks ties), an alternative that has accepted stops its configurations that
passed a non-greedy decision, lexer commands travel with the configuration (and are
ignored inside a called rule), and the longest accepted prefix wins.

- **Alphabet.** Code points are partitioned into classes that every transition
  treats alike (62 for `gala.g4`); DFA edges are per class. Classes that no
  state of the finished DFA tells apart are then made one (`DFA.mergeClasses`):
  Gremlin's lexer, whose identifier rule lists some 200 Unicode ranges next to
  a rule call, goes from 300 classes to 74, and its table to a quarter. Only a
  lexer that never matches on the ATN (below) is merged: the ATN's sets are in
  the unmerged classes, and there is always one that tells two of them apart.
- **Rules of sets.** A lexer rule whose every alternative matches one symbol
  from a set (`'a'..'z' | 'A'..'Z' | '_'`) compiles to one set transition, as
  ANTLR's ATN optimizer merges them (`optimizeSets`). A Unicode category
  fragment of hundreds of ranges would otherwise put one configuration per
  range in every DFA state that can call it: goflow's contact-query lexer,
  which calls such fragments, took 70 s to generate and now takes 3 s.
- **Recursive fragments.** Rule-call stacks are unbounded (`BRACE_CONTENT` calls
  itself), so the static DFA keeps stacks up to a depth (`lexerDepth`, default 12:
  274 states for `gala.g4`, about 8 more per level). An edge that would need a
  deeper stack is *dynamic*: the generated lexer then re-matches that token on the
  ATN, from the token's start, with a small simulator over emitted ATN tables. The
  answer is ANTLR's at any depth; only deeply nested tokens pay for it. A
  recursive fragment called from several places can multiply the states at
  every level (moto's JSONPath lexer has 173 states at depth 2 and 1,054 at
  depth 8), so without `-DlexerDepth` the depth is halved until the DFA has at
  most 2,000 states; `-DlexerDepth=N` keeps depth N whatever the size. A depth
  that holds every rule call the build made builds the same states, so the
  halving skips it (a lexer that only calls fragments three deep is built once,
  not again at 6 and 3). When no depth fits, the least depth the start states
  allow keeps growing to at most 4,000 states, and an edge to a state past that
  is dynamic too. Some lexers have no DFA of useful size at any depth:
  earthly's shell arguments nest strings and substitutions where `$(` may be
  text or a substitution and a backslash an escape or a line continuation, so
  the DFA keeps every reading open and its states double with each character;
  galop used to build that DFA with no bound and never finished. ANTLR builds its lexer DFA
  lazily at runtime, from the input it meets. The lexers are ANTLR's on every
  input either way: only the tokens that reach past the static DFA pay for the
  ATN (`differential/perf/grammars/Shell.g4` guards the generation time).
- **The runtime DFA.** The ATN simulator that matches a dynamic edge's token
  fills a DFA of its own as it goes, as ANTLR's lexer does: a state is the
  set of ATN configurations the match has reached, with the token it would
  accept, and each state keeps its edges by input class. A state is interned
  by its configurations, so a token that reaches a set again steps through
  the cached edges and computes no closure; a mode's start state is cached
  too. Edges are filled once and never dropped. This matters for lexers whose
  static DFA stops at the 4,000-state cap: grammars-v4's `PlSqlLexer.g4` has
  2,000 keywords, breadth-first construction spends the cap on their first
  three letters, and nearly every word went to the ATN. Without the cache
  that cost each such token a closure per code point: 1,614 ms for the perf
  gate's PL/SQL input in Go against ANTLR's 13.8 ms; with it, the default
  settings beat ANTLR in every target (see
  [FUZZ_AND_PERF.md](FUZZ_AND_PERF.md)). An edge whose closure evaluated a
  predicate, or attached a custom action at a position past the token's
  start, is not stored, as ANTLR suppresses such edges: its target state is,
  and the next token that meets it computes it again. The Go cache is shared
  by the lexers of a process: its edges are atomic pointers, and new states
  are interned under a mutex; Java's interns under a lock, and its edges are
  written without one, as ANTLR's are, in a flat table (see "The Java
  lexer's tables" below); Python's and TypeScript's are plain maps, as their
  lexers run on one thread.
- **Resuming at a dynamic edge.** At a dynamic edge the match doesn't start
  over on the ATN: it goes on from where the static DFA stopped, in the
  runtime DFA's state with the same configurations, and keeps the static
  scan's longest match unless the runtime DFA finds a longer one. A static
  state is the configuration list it was built from, and a runtime state is
  interned by its configuration list, so every match that reaches a static
  state reaches the same runtime state there. Each static state's runtime
  state is found once, by matching the token's text so far on the runtime
  DFA, and then kept by static state (in Go, in atomic pointers). The
  exception is a runtime state whose configurations hold a custom action: it
  records the action's offset from the token's start, which can differ
  between matches that reach the same static state, so it is never kept and
  the text is matched again each time. At the end of the input, and for a
  static match whose embedded actions run before its end, the token is
  matched from its start as before. Starting over from the token's start
  read every keyword of `PlSqlLexer.g4` twice, once on each DFA; in Java that
  was a third of the lexer's time.
- **The Java lexer's tables.** Three choices make the Java lexers' scan cheap
  where the static DFA is large; on `PlSqlLexer.g4` they take the antlr
  flavor from about 0.82 of ANTLR's warm time to about 0.70.
  - *Edges that say whether they accept.* `_EDGES[s * _NUM_CLASSES + c]` holds
    the next state `t` as `t * 2`, plus 1 when `t` accepts, so a step learns
    both from one load, where it read `_ACC_TYPE[t]` too; negative edges
    (stop, `_DYNAMIC`, predicate decisions) are as they were. The table is
    an `int[]` (see below for `short[]`).
  - *A flat runtime DFA.* Each state of the runtime DFA has an id, and its
    edges live in one `int[]` by id and input class: 0 until a match takes
    the edge, then the target's id plus 1, times 2, plus 1 when it accepts.
    A match past the static DFA walks ints and looks a state's object up
    only for the token it accepts. The table is shared by the lexers of a
    process: a new state is added under the lock that interns states, and
    when it is full the table is replaced by one twice as large, published
    through a volatile field. An edge written to the table being replaced
    may be lost, and is computed again; a state's slot is set before any
    edge to it, and a reader that finds the slot empty reads it again under
    the lock.
  - *Reading the text.* The antlr flavor reads a stream's code points into
    their input classes once per stream. From ANTLR's `CodePointCharStream`,
    which only the runtime's own classes extend, it takes the text in one
    `getText` call when the text has one char per code point (always, unless
    the stream holds a code point past U+FFFF), and counts each token's
    lines from it; any other stream is read through `LA` and `consume`, as
    ANTLR's lexer reads it, with tables of where its lines are.

  Three others did not pay. A comb-compressed static table (a template row
  and each state's exceptions, 12,000 entries in place of 300,000) was
  slower, since every step then takes two loads and a branch that is hard to
  predict. Reading the stream with one `seek` and `LA(i)` instead of a
  `seek` per code point changed nothing. A `short[]` edge table, used when
  every edge fit a short, halved the table (PlSql's 4,000 states by 75
  classes in 600 KB, not 1.2 MB), but HotSpot's scan ran slower on it.
  Against `int[]` in alternating JVMs, the native lexer of `gala.g4` (274
  states) took about 5% more warm time, 1.05 of ANTLR's time against 1.00.
  The `antlr` flavor's PlSql lexer took about 3% more, 0.64 against 0.62
  warm and 0.72 against 0.69 on a fresh JVM, where decoding the shorts
  also costs time.
- **Reference.** `DFA.Tokenize` runs the DFA the way `BaseLexer.NextToken` runs
  ANTLR's simulator (skip, more, type, channel, EOF, error recovery). The unit
  tests use it, and the generated Go lexer follows it.
- **EOF.** `EOF` in a lexer rule is a transition on ANTLR's EOF symbol, which
  gets an input class of its own (only in grammars that use it, so other
  grammars' tables are unchanged). As in ANTLR's `execATN`, once the input runs
  out the scan takes EOF edges, consuming nothing, until a state accepts or no
  edge follows, and on that step the closure takes further EOF transitions as
  if they were epsilon (`treatEofAsEpsilon`). Where states that do not accept
  form an EOF cycle, ANTLR's lexer loops forever; galop stops after as many
  steps as there are states.
- **Modes.** A lexer grammar's `mode NAME;` sections are modes, numbered as
  ANTLR numbers them (`DEFAULT_MODE` first, then each name in the order it is
  first declared; a name declared again goes on with the same mode). The ATN
  has a start state per mode, with the mode's token rules as alternatives,
  and the one DFA has a start state per mode too, so modes that share
  fragments share states. A token's `mode(X)`, `pushMode(X)` and `popMode`
  run in order once it is matched, as ANTLR's lexer actions do, skip and more
  included; each accepting DFA state carries its list of them. The `antlr`
  flavors run them on ANTLR's runtime (Go's `BaseLexer` keeps its mode
  unexported, so the Go lexer keeps a copy and mirrors every change), the
  native lexers keep the mode and its stack themselves. `popMode` with no
  mode saved fails as in ANTLR ("Empty Stack") in the `antlr` flavors; the
  native lexers, which have no ANTLR contract to keep there, end lexing with a
  located error instead, after the token recognition errors met before it: in
  Go a `SyntaxError` at the end of `Errors`, read with an EOF where the
  popping token starts, and `Stopped` set; in Python `LexerModeError`, whose
  `errors` hold them all. The checks are ANTLR's: 120
  (modes outside a lexer grammar), 145 (a declaration followed by no
  non-fragment rule), 162 (a channel named like a mode), 170 (a mode named
  like a token) and 176 (an unknown mode in a command), and the syntax errors
  ANTLR's grammar gives a mode before any rule or a parser rule in a mode.
- **Literal rules.** A rule that is exactly a literal gives the literal its
  token, as in ANTLR, which matches each lexer rule's tree against fixed
  patterns (`Grammar.getStringLiteralAliasesFromLexerRules`). The rule's one
  alternative is the literal, with no element options, and either one action
  or predicate after it (`OPEN : '(' {n++;} ;`), or no command, one, or two
  that do not both take an argument. ANTLR's pattern for two commands does
  not match two command calls (`-> type(X), pushMode(M)`), which modes made
  common, and none matches an action and a command, two actions, an action
  before the literal, a fragment, or more than one alternative. A literal two
  rules give this way belongs to neither. In a parser grammar whose
  `tokenVocab` names the lexer, and in a combined grammar's parser rules, the
  literal is that token; anywhere else it needs a token of its own: an
  implicit one in a combined grammar, error 126 in a parser grammar. A rule
  with an `options {}` section matches no pattern either, so
  `SELECT options { caseInsensitive = true; } : 'select' ;` is no alias.
- **The `caseInsensitive` option** is expanded when the ATN is built; see
  [below](#the-caseinsensitive-option).
- **Unicode property escapes** (`\p{...}`, `\P{...}`) in sets become code
  point sets when the ATN is built; see [below](#unicode-property-escapes).
- **Code.** Embedded actions `{...}` and predicates `{...}?` in lexer rules,
  and the lexer's named actions, are run as ANTLR runs them; see
  [below](#actions-and-predicates-in-lexer-rules).

ANTLR's Go runtime compares two lexer configurations with no actions as equal
whenever their hashes collide, whatever their states; galop compares them in full.
This only matters on a 32-bit hash collision inside one configuration set.

### The caseInsensitive option

ANTLR 4.10's `caseInsensitive` option makes lexer rules match letters in
either case: `options { caseInsensitive = true; }` on a lexer or combined
grammar applies to all its lexer rules, and a lexer rule's own
`options { caseInsensitive = ...; }` overrides it for that rule. ANTLR
expands the rule's sets in its ATN (`LexerATNFactory`), and so does galop
(`atn/case.gala`, used by `atn/build.gala`): the lexer DFA and the generated
code see larger sets and nothing else, so lexing costs what it costs without
the option, and a token's text is the input's, in the case it was written.

What a character or a range matches is ANTLR's `RangeBorderCharactersData`:
only the bounds are case-mapped, with Java's `Character.toLowerCase` and
`toUpperCase`, Unicode's simple case mappings (Go's `unicode.ToLower` and
`ToUpper` are the same mappings). A range `lo..hi`, a character being a
range of one, becomes `lower(lo)..lower(hi)` plus `upper(lo)..upper(hi)`,
unless its bounds have no case (`0-9`), are of different cases (`A-z`), or the
two ranges would differ in length (`0-z`); then it stays as written. So:

- `'select'` matches `SELECT`, `Select`, ...; `[a-z]` and `'a'..'z'` match
  both cases; a character without case pair (`ß`) only itself.
- A titlecase letter matches its lowercase and uppercase forms and not itself
  (`'ǅ'` matches `ǆ` and `Ǆ`); `'k'` matches `k` and `K`, not the Kelvin sign,
  which matches itself and `k`; `'ı'` (dotless) matches `ı` and `I`; `'ς'` and
  `'σ'` each match themselves and `Σ`, which matches `Σ` and `σ`.
- Only the bounds of a range are mapped, not the characters between them:
  `'x'..'à'` matches `x`-`à` and `X`-`À`.
- A set's ranges are expanded one by one, as written, before they are
  merged: `[A-Z[-\]]` matches both cases of `A-Z`.
- `~` complements the expanded set: `~'a'` matches neither `a` nor `A`.
  `.` and `EOF` are unchanged, as are Unicode property escapes (`[\p{Lu}]`
  matches upper case letters only), as in ANTLR.
- Each rule uses its own setting where its elements are written: a fragment
  with `caseInsensitive = false` stays case sensitive when a case-insensitive
  rule calls it. A combined grammar's implicit literal tokens (`T__0` for a
  parser rule's `'select'`) have the grammar's setting, as ANTLR copies the
  option to the lexer it extracts.

The options are checked as ANTLR's `BasicSemanticChecks` checks them: a value
other than `true` or `false` (unquoted) is warning 84 at the value, and is
ignored; a lexer rule's option with the grammar's value is warning 187; any
other rule option, and any option of a parser rule, is warning 83. ANTLR
checks a combined grammar's lexer rules in the lexer it extracts (when there
are lexer rules or literals), before the parser, and that lexer has a copy of
the grammar's `caseInsensitive`, so a bad grammar-level value is reported
twice, as galop reports it. A parser grammar takes the option and ignores it.
`-DcaseInsensitive=...` is taken and changes nothing: ANTLR reads the option
from the grammar's tree only.

Two differences remain, both documented here rather than hidden:

- **Unicode version.** Which letters have a case pair depends on the Unicode
  version: galop's is Go's, 15.0; ANTLR's that of the JDK running it (Java 17:
  13.0, Java 21: 15.0, Java 25: 16.0). The mappings of Java 17 and Go differ
  only on the 80 code points that gained a case pair in Unicode 14 and 15
  (Glagolitic `Ⱟ`/`ⱟ`, a few Latin letters `Ꟁ`-`ꟙ`, Vithkuqi), those of Java 25
  on 54 more from Unicode 16. A grammar gets a different set only where such
  a letter is a literal's character or a range's bound.
- **Warnings 180 and 185.** ANTLR warns about a character a set lists twice
  (180, which the option makes common: `[a-zA-Z]` lists `a-z` twice once
  expanded) and about a range of mixed case such as `A-z` (185), with or
  without the option. galop reports neither, as before: they change nothing
  the lexer matches.

### Unicode property escapes

In a lexer set, `\p{name}` is every code point with a Unicode property and
`\P{name}` every other one: `[\p{L}_][\p{L}\p{N}_]*`. ANTLR resolves the name
when it builds its ATN, from a table its build generates with ICU
(`org.antlr.v4.unicode.UnicodeData`), so the sets are fixed by the tool's
version and not by the runtime's: ANTLR 4.13.1 has ICU4J 72.1's, Unicode 15.0.
galop ships the same table and resolves names in `atn` the same way, so a
set is a set of code points like any other by the time `lexgen` sees it, in
every target and flavor; a code point beyond the BMP is matched as one
character, as in a `\u{1F600}` escape.

```mermaid
flowchart LR
    ICU["ICU4J 72.1"] --> GEN["atn/unicodegen<br/>(ANTLR's generator code)"]
    ANTLR["ANTLR 4.13.1 tool jar<br/>(its UnicodeData)"] -->|"checked name by name"| GEN
    GEN --> TABLE["atn/unicode_data.gala"]
    TABLE --> ATN["atn: set escapes to code point sets"]
    ATN --> LEX["lexgen: Go, Python, TypeScript lexers"]
```

`atn/unicodegen/UnicodeGen.java` computes the table with ANTLR's own code
(`UnicodeDataTemplateController`, copied) over ICU4J 72.1, then compares every
name with the ANTLR 4.13.1 jar's `UnicodeData` and fails on any difference
before it writes `atn/unicode_data.gala`; `//atn/unicodegen:unicodegen_test`
fails when the committed table is not what it would write. The licenses of
ANTLR's code and of the Unicode data are in `atn/unicodegen/NOTICE.md`.

The names are ANTLR's, quirks included:

- Matching ignores case and reads `-` as `_` (`\p{white-space}`), as
  `UnicodeData.normalize` does with Java's `toLowerCase(Locale.US)`; the
  Kelvin sign lowers to `k` there, and `İ` to `i` and a combining dot.
- General categories by short or long name (`Lu`, `Uppercase_Letter`), the
  one-letter groups (`L`, `Letter`, `N`, ...), and `gc=Lu` or
  `General_Category=Uppercase_Letter`.
- Binary properties by short or long name (`Alpha`, `Alphabetic`, `Emoji`,
  `ID_Start`, `White_Space`).
- Scripts by short or long name (`Grek`, `Greek`) or as
  `Script=Latin`, `Script=Latn`, `sc=Latn`; `sc=Latin` is not a name ANTLR
  knows (the short property name takes only the short value name).
- Blocks as `In` and the block's name (`InBasic_Latin`, `InASCII`), not
  `InBasicLatin`.
- Every other enumerated property ICU has, as `name=value`
  (`Line_Break=Alphabetic`, `lb=AL`).
- ANTLR's own sets: `Extended_Pictographic` (and `EP`) is ANTLR's hand-written
  list from Unicode's TR35 data, not ICU's `ExtPict`, which `\p{ExtPict}`
  gives; `EmojiRK`, `EmojiNRK`, `EmojiPresentation=EmojiDefault`,
  `EmojiPresentation=TextDefault`, `EmojiPresentation=Text`.

`\P` complements over 0..U+10FFFF. With the `caseInsensitive` option a
property's set is used as it is, while the set's characters and ranges are
expanded. A property cannot be either end of a range: `[a-\p{L}]` and
`[\p{L}-z]` are ANTLR's error 182, while a `-` first or last in the set is
itself. An unknown name, or a malformed escape, is error 156 quoting what
ANTLR quotes (`\p{Foo}`, `\pL`, `\p{L` up to the end of the set). A string
literal has no property escapes: `'\p{L}'` is error 156 on `\p`, as in ANTLR.

`differential/unicodeprops` checks a grammar of every kind of name against
ANTLR's Go, Python and TypeScript lexers, on inputs from all planes (letters,
digits and emoji beyond the BMP, which are surrogate pairs in JavaScript), and
in Go on every code point outside the surrogates.

### Actions and predicates in lexer rules

A lexer rule may hold embedded actions (`{...}`) and semantic predicates
(`{...}?`), written in the target's language, and the lexer gets the
grammar's named actions: `@lexer::header` and `@lexer::members`, and in a
lexer grammar, or for a combined grammar's lexer, the unscoped `@header` and
`@members` too (ANTLR's `Grammar.defineAction` gives a combined grammar's
lexer every named action of the grammar). Go also takes
`@lexer::structmembers`, which ANTLR's Go target puts in the lexer's struct,
and so does Rust (see [lexer code in the Rust target](#lexer-code-in-the-rust-target)).
galop generates them the way ANTLR 4.13.1's Go, Python3, TypeScript and Java
targets do, in every flavor of every target (Rust, which ANTLR has no
target for, as its Go target does): the code is pasted verbatim
into methods of the lexer, `action` and `sempred` dispatch on the rule as
ANTLR's do, and a method per rule (`ID_action`, `ID_sempred`; in Go
`Id_Action`, `Id_Sempred`) switches on the action's or predicate's index,
which ANTLR numbers across the whole grammar, each kind on its own, in rule
order and within a rule in the order they are written. Python code is laid
out as ANTLR's template lays it out: each line indented to the block it is
in, keeping its indentation relative to the others. A lexer without code is
generated exactly as before, so its speed is unchanged.

**Predicates** are evaluated where ANTLR's `LexerATNSimulator` evaluates
them: at the token's start for one the start state's closure meets, and
after each code point for one met while matching it, with the input
position, line and column there (its `evaluatePredicate` consumes the code
point speculatively, then restores the input). ANTLR never caches a DFA edge
whose closure met a predicate. galop's static DFA keeps such an edge as a
decision tree (`PredNode`): each node names a predicate and the edge to take
when it holds or fails, and the leaves are states. The tree is built by
computing the closure under each outcome of the predicates in the order the
closure meets them, so a predicate is evaluated only where its outcome
decides which configurations are reached; outcomes that reach the same set
collapse. A tree deeper than `MaxPredDepth` (8) predicates makes the edge
dynamic: the token is matched on the ATN, which evaluates them as ANTLR
does. Mode start states are decision trees too.

**Actions** run once the token is matched, in order with its commands, as
ANTLR's `LexerActionExecutor` runs them: with the line and column at the
token's end, and the input there, or, for an action something can still be
matched after in its rule, where the action was met (ANTLR's
`LexerIndexedCustomAction`). `getText()` is the text from where the match
started (after a `more`, where that command left off) up to the input, or
what the code set. An accepting DFA state whose actions include embedded
ones carries the whole action list, commands included, and the lexer runs
it one by one; the type the code sets wins over the rule's, as in ANTLR. A
token whose actions need where they were met is matched again on the ATN,
whose configurations note that place; tokens whose actions all come at the
end of the rule run straight from the DFA. As in ANTLR, actions in a rule
the token's rule calls (a fragment) never run; their predicates are
evaluated. As in ANTLR, the input goes back to the token's end after its
actions only when the last embedded action was met before the end, so in
the `antlr` flavors an action at the end of a rule may move the input
(PostgreSQL's grammar gives back the dots of `1..`), and the token ends and
lexing goes on where it left the input, with the line and column of the
token's end (`differential/actions:Seek.g4`, `differential/python/PySeek.g4`,
`differential/typescript/TsSeek.g4`, `differential/java/JavaSeek.g4`).
The native lexers' input has no `seek` among its members, so the Java
native lexer of `JavaSeek.g4` does not compile.

The `antlr` flavors' lexers are ANTLR lexers, so code calls ANTLR's runtime as
it does in ANTLR's lexer. The Go lexer overrides `SetMode`, `PushMode`,
`PopMode` and `SetChannel` to keep the copies it scans with. The TypeScript
lexer declares the members of the runtime's `Lexer` that the antlr4
package's type declarations leave out and code uses (`_channel`, `_text`,
`_mode`, `_modeStack`, `type`, `getCharIndex`), with `declare`, which adds no
field, so that the code compiles with TypeScript's strict checks; ANTLR's own
lexer compiles only unchecked. The Java lexer of a grammar with code gets
what ANTLR's Java lexer class has around it: the `@lexer::header` after the
package declaration, ANTLR's imports (`org.antlr.v4.runtime.*` and the
rest), and ANTLR's `@SuppressWarnings` annotation on the class, so that the
grammar's code compiles as it does in ANTLR's lexer; so does the native Java
lexer of a grammar with code. The native
flavors have no runtime; their lexer is a type with the members of ANTLR's
lexer that make sense without one, named as ANTLR names its lexer class
(`<Grammar>` for a lexer grammar, `<Grammar>Lexer` for a combined one; in Go
`<Prefix>Lexer`; in Rust `Lexer`, in the grammar's module), and the module's
lex function lexes with a new one each time; a program that wants what the
members keep makes one and calls its `Lex`/`lex` method (Java: `tokenize`,
as `lex` is the class's static function). While a predicate runs, the input position, line and
column are where it is met; while an action runs, as above. The members:

| | Go `native` | Python `native` | TypeScript `native` | Java `native` | Rust |
|---|---|---|---|---|---|
| Text so far, or set | `GetText()`, `SetText(s)` | `text` (get/set) | `text` (get/set) | `getText()`, `setText(s)`, `_text` | `text()`, `set_text(s)` |
| Type | `GetType()`, `SetType(t)` | `type`, `_type` | `type`, `_type` | `getType()`, `setType(t)`, `_type` | `token_type()`, `set_type(t)` |
| Channel | `SetChannel(c)` | `_channel` | `_channel` | `getChannel()`, `setChannel(c)`, `_channel` | `channel()`, `set_channel(c)` |
| Skip, more | `Skip()`, `More()` | `skip()`, `more()` | `skip()`, `more()` | `skip()`, `more()` | `skip()`, `more()` |
| Modes | `SetMode`, `PushMode`, `PopMode` | `mode`, `pushMode`, `popMode`, `_mode`, `_modeStack` | `setMode`, `getMode`, `getModeStack`, `pushMode`, `popMode`, `_mode`, `_modeStack` | `mode`, `pushMode`, `popMode`, `_mode`, `_modeStack` | `mode()`, `set_mode(m)`, `push_mode(m)`, `pop_mode()`, `mode_stack()` |
| Position | `GetLine()`, `GetCharPositionInLine()`, `GetCharIndex()` | `line`, `column`, `getCharIndex()` | `line`, `column`, `getCharIndex()` | `getLine()`, `getCharPositionInLine()` and their setters, `getCharIndex()` | `line()`, `column()`, `char_index()` |
| Token start | `TokenStartCharIndex`, `TokenStartLine`, `TokenStartColumn` | `_tokenStartCharIndex`, `_tokenStartLine`, `_tokenStartColumn` | `_tokenStartCharIndex`, `_tokenStartLine`, `_tokenStartColumn` | `_tokenStartCharIndex`, `_tokenStartLine`, `_tokenStartCharPositionInLine` | `token_start_char_index()`, `token_start_line()`, `token_start_column()` |
| Input | `GetInputStream()`: `LA`, `Index`, `Size`, `GetText` | `_input`: `LA`, `index`, `size`, `getText` | `_input`: `LA`, `index`, `size`, `getText` | `_input`, `getInputStream()`: `LA`, `index()`, `size()`, `getText(Interval)` | `input()`: `la(i)`, `index()`, `size()`, `text(start, stop)` |
| Constants | the token types (`<Prefix><Token>`) | the class's: token types, modes, channels, `SKIP`, `MORE`, `HIDDEN`, ... | the class's statics: token types, modes, `EOF`, `SKIP`, `MORE`, `HIDDEN`, ... | the class's: token types, modes, channels, `EOF`, `SKIP`, `MORE`, `HIDDEN`, `DEFAULT_MODE`, ... | the module's: `token::X` (with `token::EOF`), `mode::X`, `channel::X` (with `channel::HIDDEN_CHANNEL`) |

Positions count code points, as ANTLR's do. A text an action sets is the
token's text in the native token arrays too (Go `Texts`/`HiddenTexts`,
Python `texts`/`hidden_texts`, TypeScript and Java `texts`/`hiddenTexts`,
Rust `texts`/`hidden_texts`), and
`popMode` with no mode saved, from code or a command, ends lexing with the
native lexers' located mode error, as a command's does.

The differential tests generate a grammar with the same rules and its code
in each language (`differential/actions`, `differential/python/PyActions.g4`,
`differential/typescript/TsActions.g4`, `differential/java/JavaActions.g4`,
`differential/rust/RsActions.g4`):
predicates on the column, on the
text so far, on lookahead and on a flag the actions set; actions that change
the type, text and channel, skip, and push and pop modes; actions met before
the end, in a loop; predicates and actions in fragments; and a recursive
fragment with a predicate matched on the ATN. Every flavor's tokens, errors
and the log the actions write must be ANTLR's, on the inputs and mutants of
them (Java: `javaactions_test` and `javaactions_native_test`; Rust, which
ANTLR has no target for: `rsactions_test`, whose reference is ANTLR's Go
lexer of `differential/actions/Actions.g4`).

What differs from ANTLR, each covered by a test:

- **Where an earlier action was met, on a cached DFA state.** ANTLR's lexer
  DFA keeps one action executor per accepting state, made the first time the
  state was reached. Two tokens that end in the same state but met an action
  at different places (`TAG : '<' [a-z]+ ( '/' {...} )? '>' ;` on `<ab/>`, then
  `<a/>`) share it, so the second runs its action at the first one's place
  (offset 4, past its end). galop gives each token the place it met the action
  in (`TestActionPlacesArePerToken`), which is what ANTLR gives the first.
- **How often a predicate runs.** galop evaluates a predicate only where its
  outcome decides the match, and ANTLR wherever its closure meets it, so a
  predicate with side effects can run a different number of times.
- **Predicates at the end of the input.** ANTLR fails with "cannot consume
  EOF" when a predicate is met on the end-of-input step (`A : 'a' ({p}? EOF)? ;`
  at the end); galop evaluates it with the input at the end
  (`TestPredicateAtEndOfInput`).
- **Attribute references.** ANTLR rejects `$text` and other `$` references in
  lexer code (error 128) and turns `\$` into `$`; galop pastes the code as it is
  (`TestEmitGoWithCode`).
- **Warning 158** ("fragment rule F contains an action or command which can
  never be executed") is not reported.
- **What the code may name.** The Go `antlr` flavor's type is
  `<Grammar>GalopLexer`, not ANTLR's `<Grammar>Lexer`, so code that names
  ANTLR's type does not compile. The TypeScript `antlr` flavor's class is
  `<Base>GalopLexer` too, and its module declares ANTLR's class name as a
  constant and a type naming it, so code such as `TsActions.BLOCK` compiles
  (`TestAntlrLexerCode`); its `action` and `sempred` take an `unknown`
  context, not a `RuleContext`, as the lexer passes `null`. The Java `antlr`
  flavor's class is `<base>GalopLexer` too; it holds a nested abstract class
  named as ANTLR's lexer class (`<Grammar>` for a lexer grammar,
  `<Grammar>Lexer` for a combined one) that extends it, so the code may name
  the lexer's constants and static members through ANTLR's name
  (`JavaActions.BLOCK`), but cannot cast the lexer to it. A superclass that
  names ANTLR's lexer class (grammars-v4's `JavaScriptLexerBase` reads
  `JavaScriptLexer.StringLiteral`) compiles against ANTLR's generated lexer,
  kept beside galop's: the constants are the same. Nor does it declare
  ANTLR's ATN fields (see [the Java antlr flavor](#the-java-antlr-flavor)).
  The native lexers have only the members
  above, and pass `nil`/`None`/`null` as `sempred`'s and `action`'s context,
  as ANTLR's lexer does; the Java one's `action` and `sempred` take an
  `Object` context, as there is no `RuleContext`, and its class holds the
  nested class named as ANTLR's lexer class too, where the names differ. In the native flavors, `emit()` and overriding
  `nextToken` are not supported (see the next section).

### A lexer's superclass

A lexer grammar's `superClass` option (`options { superClass = Base; }`, or
`-DsuperClass=Base`) names the class its lexer extends, as in ANTLR. As in
ANTLR, a combined grammar's `superClass` is its parser's: its lexer has none.
galop generates it as ANTLR 4.13.1's targets do, in every flavor of every
target:

| | ANTLR's lexer, and galop's | the superclass is |
|---|---|---|
| Go `antlr` | the struct embeds `Base` in place of `*antlr.BaseLexer`; the constructor sets `l.BaseLexer` | a struct embedding `*antlr.BaseLexer`, in the lexer's package |
| Python `antlr` | `class L(Base)`, `Base` imported with `from .Base import Base` inside a package, `from Base import Base` outside | a subclass of `antlr4.Lexer`, in the module `Base` |
| TypeScript `antlr` | the class extends `Base`, imported with `import Base from "./Base.js"` (see TypeScript `native`); its constructor passes the input to `Base`'s | the default export of the module `Base`, a subclass of antlr4's `Lexer` |
| Go `native` | the lexer type embeds `Base` | any type, in the lexer's package |
| Python `native` | the class extends `Base`, imported as above; its `__init__` calls `super().__init__()` | a class whose `__init__` takes no arguments |
| TypeScript `native` | the class extends `Base`, imported with `import Base from "./Base.js"` (ANTLR's has `'./Base'`; galop's modules import each other with the extension, so that Node.js runs them) | the default export of the module `Base`, constructed with no arguments |
| Java `antlr` | `public class LGalopLexer extends Base`, with no import, as ANTLR's: `Base` is in the lexer's package, or qualified (`-DsuperClass=pkg.Base`), or imported in `@lexer::header` | a subclass of the runtime's `Lexer` with a constructor that takes a `CharStream` |
| Java `native` | `public class LLexer extends Base`, named as above | a class with a constructor that takes no arguments |
| Rust | the `Lexer` struct has a field `pub base: Base` and derefs to it (`Deref`, `DerefMut`) | a type that implements `Default`, named as the lexer's module names it (`Base`, `crate::base::Base`) |

A superclass often overrides `NextToken`/`nextToken` (to insert tokens, or to
track the last token) and calls the runtime's. So in the `antlr` flavors the
lexer leaves the token loop to the runtime, as ANTLR's does: it has no
`NextToken`, and replaces only the simulator, the lexer's `Interpreter`
(Go) or `_interp` (Python, TypeScript, Java). In Go the constructor sets
`l.Interpreter`, as ANTLR's does, to the `*antlr.LexerATNSimulator` galop's
simulator embeds, which keeps the line and column and consumes code points,
and then `BaseLexer`'s `Interpreter` to galop's simulator. So a superclass
that declares an `Interpreter` field of its own, as PHP's `PHPLexerBase`
does, finds a simulator in it at the lexer's line and column, as with
ANTLR's lexer; only matching on it differs, since its ATN has no token rules
and the matches are `BaseLexer`'s simulator's. `differential/superclass`'s
superclass declares such a field, records its line and column after each
token, and hands it to `BaseLexer` when `BaseLexer`'s is nil, as PHP's does.
`BaseLexer.NextToken`/`Lexer.nextToken` call its
`Match`/`match` as they call ANTLR's `LexerATNSimulator`: it runs one match on
the DFA from the input's position, runs the token's commands, actions and
predicates on the lexer (through its methods, so a superclass's overrides of
them run), leaves the input, line and column at the token's end, and returns
the rule's type, or raises ANTLR's `LexerNoViableAltException` where the match
stopped, which the runtime reports and recovers from. Its `GetText`/`getText`
reads from where the match started, as ANTLR's simulator's does. The
superclass's overrides of `NextToken`, `Emit` and the rest work as with
ANTLR's lexer, and its members are the grammar's code's. The lexer is slower
than one without a superclass, as each token goes through the runtime's loop;
it is still the DFA that matches.

The native flavors have no runtime lexer to extend: their superclass adds
members the grammar's code may use (fields, methods, constants), and the token
loop stays galop's, so a superclass cannot override how tokens are made. In
Java, a superclass's methods that read the lexer's members (`_input`,
`_tokenStartCharIndex`) reach them through the lexer class, `((LLexer)
this)._input.LA(1)`, compiled with it: the members are the subclass's, and
the input's type is a class nested in it. `differential/java`'s
`PlSqlLexerMembers` is such a superclass, for grammars-v4's
`PlSqlLexer.g4`, whose tokens `plsql_native_test` checks against ANTLR's.
In Rust a struct has no superclass: the lexer holds its superclass as a
field and derefs to it, so the code reaches the superclass's fields and
methods as the lexer's (`self.count`), and a method that needs the lexer's
members is written on the `Lexer` itself, in `@lexer::members`
(`impl<'a> Lexer<'a> { ... }`).

The differential tests (`differential/superclass`, `superclass_test` in
`differential/python`, `superclass_test` and `superclass_antlr_test` in
`differential/typescript`, `javaactions_superclass_test`,
`javaseek_superclass_test` and `javaactions_native_superclass_test` in
`differential/java`, and `rsactions_superclass_test` in
`differential/rust`) generate the actions
grammars of the previous section with a `superClass` option. In the `antlr`
flavors the superclass overrides `NextToken`/`nextToken` to insert a token
before each newline and to record the lexer's text, line, column and token
start after each token; galop's tokens, errors, the actions' log and what the
superclass recorded must be ANTLR's. The native lexers' superclass adds a
member, and their tokens must be those of ANTLR's lexer without it. The Go,
TypeScript and Java tests also lex the seek grammar with the superclass
(`differential/actions:Seek.g4`, `differential/typescript:tsseek_superclass_test`,
`differential/java:javaseek_superclass_test`), whose actions move the input.

What differs from ANTLR, each covered by a test:

- **Type commands.** A token whose actions are only commands has them
  folded into its DFA state, and in the `antlr` flavors the simulator runs
  them as the lexer's methods, as ANTLR's does (`Skip()`, `More()`,
  `SetChannel()`, `SetMode()`, `PushMode()`, `PopMode()`; a superclass that
  overrides `Skip` sees each skip, which `differential/superclass` checks),
  except `type(T)`: the simulator returns `T` rather than calling
  `SetType(T)` and returning the rule's type, which gives the same token but
  does not call a superclass's `SetType` (`TestSuperTypeCommand`). With an
  embedded action in the token, every command is a call, in order.
- **Held-back errors.** galop's Go `antlr` flavor parser reads all the
  tokens before it parses and has galop's lexer hold token recognition
  errors back until the parse reaches them (see the Go lexer below). A lexer
  with a superclass reports them as it lexes, as any other token source does.

### The Go lexer, `antlr` flavor

`lexgen.GoLexerFile` writes `<grammar>_galop_lexer.go` into the package of ANTLR's
generated code. The type embeds `*antlr.BaseLexer` and implements `antlr.Lexer`, so
it replaces ANTLR's lexer without an adapter: a token source that wraps an
`antlr.Lexer` (as GALA's line-break rule does), `antlr.CommonTokenStream`, error
listeners and token factories all work unchanged. Tokens are created by the lexer's
token factory (`*antlr.CommonToken` by default) with ANTLR's type, channel,
code-point start/stop, line and column; after each token the input stream sits
where ANTLR's lexer leaves it, so `GetInputStream().LA(1)` still reads the next
character. Token recognition errors go to the error listeners with ANTLR's message
and position, and recovery skips the same characters. As in ANTLR, the listeners
get the lexer's `*antlr.BaseLexer` as the recognizer, with the input, line and
column at the character the match failed on, and lexing goes on one character
past where they leave them: a listener that moves the input back to lex the
failed-on character again (neilotoole/sq's does) works as with ANTLR's lexer.
`//differential/listen` checks what listeners see and the tokens after their
moves against ANTLR's lexer.

Its `LiteralNames` and `SymbolicNames` are those of ANTLR's Go lexer: each
list ends at its last name (with no literals at all, `LiteralNames` is nil),
and a combined grammar's lexer has no names of tokens only the parser defines
(a `tokens {}` name, a token nothing defines, a fragment rule a parser rule
uses). `//differential/literals` checks both lists against ANTLR's lexer.

The lexer matches the input as the stream's `LA` gives it, as ANTLR's lexer does,
so a stream that overrides `LA` (ANTLR's documented `CaseChangingStream`, for
case-insensitive grammars) is honored. It reads the stream once, when it is set:
ANTLR's own `*antlr.InputStream` and `*antlr.FileStream` through their text, any
other `antlr.CharStream` as ANTLR's lexer reads it, with one `LA(1)` and one
`Consume` for each code point, so a stream that overrides `Consume`, to stop a
lexer when its caller gives up, say, works too. **Difference:** the whole stream is
read when it is set, in `NewXLexer` or `SetInputStream`, so that is where a panic
of the stream comes out, not in `NextToken`; and each code point is consumed once,
where ANTLR's lexer goes back after the longest match and consumes what it read
past it again.
Token texts come from the stream's `GetTextFromInterval`, in the input's own case,
as with ANTLR (`//differential/caseless` checks both against ANTLR's lexer and
parser).

A standalone token source is not an option: `antlr.TokenSource` has an unexported
method, so only a type embedding an antlr type can implement it.

Both antlr-flavor files import `github.com/antlr4-go/antlr/v4`, the module ANTLR's
Go target has used since 4.13.0 (before, its code imported
`github.com/antlr/antlr4/runtime/Go/antlr/v4`), so they need ANTLR's code generated
by ANTLR 4.13.0 or later and that module at v4.13.0 or later. The Go code has no
version check to disagree, as ANTLR's Go code has none; `//differential/errors`
passes with the ANTLR 4.13.0 tool and v4.13.0 of the module (checked by hand; CI
runs 4.13.1).

ANTLR's token stream lexes as its parser reads, so a token recognition error
reaches the error listeners when the parse first reads past it, and not at all
past where the parse stops; the antlr flavor's parser reads every token before
it parses. Under a `CommonTokenStream`, the parser asks galop's lexer to hold
the errors back (`galopDeferErrors`). The lexer keeps them in runs, not one by
one: a run is where lexing started (position and mode) and where it ended,
over errors and skipped tokens with no mode command between two tokens, and
`galopReportErrors` lexes it again to report its errors. However many invalid
characters there are, they cost a run between two tokens (an error after a
`more` token's mode command, in the same chain, keeps its own report). The
parser notes, for each run, the first on-channel token lexed after it, as the
native lexer's `ErrorAt` does. It reports each run as the native flavor places
lexical errors (see
[Lexical errors among syntax errors](#recovering-from-syntax-errors-as-antlr-does)):
before the first syntax error reported once the parse has read that token,
and at the end of a recovering parse up to how far it read. A parse without
syntax errors reports them all if they come before the token after it, which
every parse reads, and otherwise runs the recovering replay for how far
ANTLR's parse read. `Parse<Rule>` reports them all first. Another token source
(GALA's line-break rule wraps the lexer) reports its errors as it lexes, while
a rule's method reads the tokens: before the parser's errors, and also those
past where the parse stops.

After a parse that stops before EOF (an entry rule without EOF that stops
early, or a syntax error), the stream holds what ANTLR's holds, and reading on
reports the errors held back after it; the next call of a rule's method puts
back the tokens lexed already and goes on from the stream's position, in
ANTLR's error recovery mode if the last parse ended in it. A token source that
panics while a rule's method reads the tokens panics where ANTLR's parse would
meet it (see
[Where the antlr flavors leave the token stream](#where-the-antlr-flavors-leave-the-token-stream)).

**Difference:** reading every token first, the antlr flavor's parser lexes the
whole input, also past where ANTLR's parse stops, so on such input it calls
the token source for tokens ANTLR's parse never asks for (see the section
above).

**Difference:** the parser never calls the embedded parser's error strategy
(`SetErrorHandler`). A rule method recovers as ANTLR's `DefaultErrorStrategy`
does whatever strategy is set, so a strategy of the program's own is not
called, one that embeds `*antlr.DefaultErrorStrategy` and overrides its
methods included; and under `BailErrorStrategy` too. ANTLR's Go parse does not
stop under that strategy either: the generated rule clears the strategy's
`ParseCancellationException` after `Recover`, so the parse goes on and
`GetError()` is nil after it. With the strategy's no-op `Sync`, though, ANTLR's
parser reports a failed prediction (`no viable alternative at input ';'`)
where galop's reports the mismatch ANTLR's default strategy reports
(`mismatched input ';' expecting ...`).

In ANTLR the strategy object keeps the error recovery state (whether the parse
is in error recovery mode, and where the last error was). Its fields are not
exported, so galop's parser keeps them itself, for each strategy the program
sets: a new strategy starts without an error, one set again goes on where it
was, and `SetTokenStream` clears the state of the one that is set. **Two
differences** follow: the strategy's own `InErrorRecoveryMode(parser)` stays
false, and a parser remembers only the last 16 strategies that were replaced
while recovering, so that a program that sets a new one for each call does not
make it grow.
`//differential/calls:calls_test` compares several calls of rule methods, with
each of these between them, to ANTLR's parser.
`TestANTLRFlavorStrategies` in `calc_api_test.go` pins both.

**Difference:** for the same reason, under the antlr flavor's parser an error
listener on the lexer cannot change the tokens. When the listener runs, the
tokens after the error are lexed already: the lexer reports the run again, as
it lexed it, and puts the input, line, column and token start back afterwards.
So a listener that moves the input (`Seek`, or the simulator's `Line` and
`CharPositionInLine`) changes nothing; with ANTLR's parser, the lexer goes on
from where the listener left the input. Lexing alone (`NextToken`, or a token
stream with no galop parser over it) follows the move, as ANTLR's lexer does.
Honoring it under the parser would take lexing as the parse reads, which the
parser's whole-input prediction and repair do not allow
(`//differential/listen` pins this).

As in ANTLR's lexer, the line and column live in `Interpreter`, a
`*antlr.LexerATNSimulator`; callers may set its `Line` and `CharPositionInLine`
before the first token (GALA does for `ParseExpressionAt`). That simulator only
counts. `BaseLexer.GetText` reads where it started its last match, so at each
error the lexer has it start a match where ANTLR's failed one started (the
token's start, or where a `more` command left the token): its ATN has no token
rules, so that match fails at once and moves nothing. `GetATN()` returns that
ATN. **Difference:** outside an error listener, `BaseLexer.GetText` reads the
last error's start (before the first error it panics, as its start is -1); the
galop lexer's own `GetText`, which the `antlr.Lexer` interface reaches, gives
what `SetText` set, or the input from the token's start to the input's
position.

The lexer scans the input's text directly with tables indexed by class (an ASCII
table, binary search above it). All tables are immutable package-level data;
the one shared mutable thing is the runtime DFA of the ATN simulator (see
"The runtime DFA" above), which lexers on different goroutines fill safely.

### The Go lexer, `native` flavor

`lexgen.NativeGoLexerFile` writes `<grammar>_lexer.go`, which imports only the
standard library. Its exported names start with the grammar's base name (`Gala`),
so several grammars can share a package:

- `GalaLex(src)` and `GalaLexAt(src, line, column)` (for text cut from a larger
  input, as GALA lexes interpolations) return a `*GalaTokens`, scanning with the
  same DFA tables as the `antlr` flavor (`goMatchTemplate` is shared).
- `GalaTokens.Tokens` holds the default-channel tokens, ending with EOF. A
  `GalaToken` is 20 bytes: type, the byte span `[Start, End)` of its text, and the
  line and column ANTLR gives it (columns count code points). Its text is a slice
  of the source, so lexing allocates almost nothing. Where the source is not valid
  UTF-8, the text is ANTLR's, whose input stream reads each byte that is not part
  of a valid encoding as U+FFFD. Spans and `Src` stay on the source's bytes, so
  `Src[Start:End]` is the raw text. The lexer notes an invalid byte as it decodes
  it, at no extra pass, and only then fills `Texts` and `HiddenTexts` with each
  token's ANTLR text (the converter from ANTLR's trees fills them too, through
  `ReadTexts`). `GalaTokens.Text(i)` and `HiddenText(i)` read the slice of `Src`,
  or those texts, with no check, and inline. `GalaToken.Text(src)`, which sees
  only `src`, checks the slice on each call and copies only invalid text.
- Off-channel tokens (comments on `HIDDEN`, or a `channels {}` channel) go to
  `Hidden`, each with its channel and `Next`, the index of the default-channel
  token after it. `HiddenBefore(i)` is the comments in front of token `i` by
  binary search: a doc comment costs nothing until it is asked for, and the
  parser never sees it.
- Token recognition errors go to `Errors` with ANTLR's message, line and column,
  and lexing goes on past them exactly as ANTLR's lexer does, so it always
  reaches EOF. Skipped tokens are dropped; `more` and `type(...)` behave as in ANTLR.
  A `more` token that runs into the end of the input (an unterminated string)
  becomes ANTLR's EOF token: it starts where that token started, and its text
  (`Text`, in trees and error messages) is the token's text, not `<EOF>`. All
  three targets' lexers, native and antlr flavor, do the same
  (`differential/more`).
- `GalaLexStopAtError(src, line, column)` stops at the first token recognition
  error instead: `Tokens` are those before it, then an EOF where it starts,
  `Errors` holds it alone, and `Stopped` is set. A caller that needs only the
  first error (to reject an input) then pays nothing for the rest: a run of
  131,072 invalid characters records one error instead of 131,072.
- A token whose `popMode` finds no saved mode, where ANTLR's lexer panics with
  "Empty Stack", ends lexing too: a located `popMode with no saved mode at:
  '<text>'` error after the errors before it, an EOF where the token starts,
  and `Stopped` set. The native flavor has no ANTLR contract to keep there,
  and a panic on input text is no way to report it.
- `GalaLexWith(src, line, column, mode, stopAtError)` starts in lexer mode
  `mode`, as ANTLR's lexer does after `SetMode` (`differential/modes`).
- The token types are `GalaIDENTIFIER`-style constants, numbered as ANTLR numbers
  them, with `GalaLiteralNames`, `GalaSymbolicNames` and `GalaTokenName(t)`. The
  modes are `GalaDefaultMode` and a `GalaMode<NAME>` per other mode, as the
  channels are `GalaDefaultChannel`, `GalaHiddenChannel` and `GalaChannel<NAME>`;
  a token named `Mode...` or `Channel...` gets a trailing underscore so that it
  cannot clash with them.

A program may change token types before parsing, as GALA's line-break rule does.

### The Python lexer

`-Dlanguage=Python3` (ANTLR's name for the language) picks the Python target
(`python`). It writes lexers only, so far: `lexgen.PythonLexerFile` writes
`<base>GalopLexer.py`, a class that subclasses the ANTLR Python runtime's
`antlr4.Lexer` (4.13.1) and overrides `nextToken`. Like the Go `antlr` flavor's
lexer, it replaces ANTLR's generated lexer in front of ANTLR's generated
parser, with the same tokens (type, channel, start, stop, line, column, text,
through EOF), the same token recognition errors sent to the error listeners,
and the input stream and line and column left where ANTLR's lexer leaves them.
That is the `antlr` flavor, the default; the `native` flavor is below. For a
combined grammar the target writes the lexer and leaves the parser to ANTLR; a
parser grammar is error 505.

```mermaid
flowchart LR
    G[grammar.g4] --> A[ANTLR: ExprParser.py]
    G --> L[galop: ExprGalopLexer.py]
    L -->|tokens| S[CommonTokenStream] --> A
```

The class declares what ANTLR's Python lexer declares: a constant per token
type (names Python's target reserves get a trailing `_`, `None_`), the
`channels {}` constants, and `literalNames`, `symbolicNames`, `ruleNames`,
`channelNames`, `modeNames` and `grammarFileName`. Two of ANTLR's Python
quirks are kept: `literalNames` and `symbolicNames` list only the names a type
has, so they are not indexed by type, and a combined grammar's lexer has no
names of tokens only the parser defines (a `tokens {}` name, a token nothing
defines, a fragment rule a parser rule uses).

Matching runs the DFA the Go lexers run, from tables written as Python tuples
(the ATN simulator for edges past the DFA's rule-call depth too). Python
spends its time per bytecode, so the lexer does as little as it can per code
point:

- It maps the whole input to input classes once, with `str.translate` over a
  table of the ASCII classes that learns other code points as it meets them,
  into a `bytes` object when there are at most 256 classes.
- The scan loop is two indexings and a comparison per code point
  (`_EDGES[s][classes[i]]`, then the accept table).
- Lines and columns are not counted per code point: each token's line and
  column come from `str.count` and `str.rfind` over its text, which run in C.
  That is what ANTLR's simulator counts: a line at each `\n`.
- A simulator put in `_interp` in place of the lexer's own (any object that
  is not exactly a `LexerATNSimulator`), such as a subclass whose `consume`
  also counts a lone `\r` as a line break, counts the lines, as in ANTLR's
  lexer: the lexer still matches with its DFA, and then sets the
  simulator's line and column to the token's start and calls its `consume`
  once for each code point of the token, as ANTLR's simulator does while it
  matches, so the token's line and column, and the next token's, are the
  simulator's. The check reads an attribute and calls nothing, so a lexer
  whose `_interp` is its own does not pay for it. A lexer grammar with a
  superclass, whose `_interp` is galop's `_GalopSimulator` (the runtime's
  `nextToken`, or the superclass's, matches with it), keeps that simulator:
  `_interp` is a property whose getter and setter are the runtime's own
  functions (`operator.attrgetter` and a slot's setter), so setting and
  reading it call no Python function; the simulator set is kept aside, and
  galop's simulator counts through its `consume`. **Difference:** so in
  such a lexer, reading `_interp` gives galop's simulator, not the one set.
  `lexer_test.py`, `actions_test.py` and `superclass_test.py`
  compare every token's line and column with ANTLR's lexer's, both with
  such a simulator (`CrLines`), on every input and on the input with its
  line feeds turned into carriage returns.
- The position lives in locals and reaches the input stream and the simulator
  only before a token is emitted or an error reported.

The lexer matches the code points the stream's `LA` gives, as ANTLR's lexer
does, and reads them once per stream. The runtime's
`InputStream` and its subclasses that keep its `LA` and `consume` (`FileStream`,
`StdinStream`) it reads through the list of code points that `LA` reads
(`data`), not through the text `getText` reads (`strdata`): a subclass may
upper-case the one and leave the other, to lex case insensitively and keep the
tokens' texts. Any other stream, such as ANTLR's documented
`CaseChangingStream`, which overrides `LA`, or one that overrides `consume`, it
reads as ANTLR's lexer does, with one `LA(1)` and one `consume` for each code
point, but all of it before the first token. Token texts come from the stream's `getText` either way.
`differential/python/streams.py` has each kind of stream, which the lexer tests
read their inputs through, as `differential/streams` (Go), `Streams.java` and
`streams.mjs` do for the other targets.
Tokens are still made by the lexer's `emit`, through its token factory, so a
subclass that overrides `emit` or sets a factory works as with ANTLR's lexer;
that object creation is most of what is left of the time.

**Runtimes.** The lexer runs on `antlr4-python3-runtime` 4.7.2 and later
(checked with 4.7.2, 4.8, 4.9.3, 4.10, 4.11.1, 4.12.0 and 4.13.0 to 4.13.2,
each against the lexer and parser that version's ANTLR tool generates). It
calls no `checkVersion`: ANTLR's generated code checks the runtime's version
because it holds a serialized ATN whose format changed between versions, and
galop's lexer holds none, so it prints no "ANTLR runtime and generated code
versions disagree" warning on any runtime. Runtime 4.7.1 and 4.7.0 fail on
ANTLR's own parsers for some grammars (a crash sorting precedence predicates,
`<INVALID>` in expected-token sets), and 4.6's `Lexer` takes no output stream.
One difference shows next to code an ANTLR tool before 4.10 generated: that
tool copied a literal's escapes into the Python strings of `literalNames` as
they are (`"'\t'"`, which Python reads as a tab), where ANTLR 4.10 and later,
and galop, escape the backslash (`"'\\t'"`, a backslash and a t). So the
lexer's `literalNames` differ from that tool's lexer's for literals with
escapes; the parser's, which its error messages use, are that tool's.

`//differential/python` checks it against ANTLR's Python lexer with a hermetic
Python 3.12 and `antlr4-python3-runtime` 4.13.1 (`rules_python`): galop-sample
sentences and mutants of them for each corpus and test grammar, the GALA corpus
for `gala.g4`, and `Commands.g4`, a lexer grammar for commands, channels,
reserved names, code points above ASCII and nesting past the DFA's depth
(generated with `-DlexerDepth=2`). The class attributes are compared too. On
the GALA corpus (1.8 MB) it lexes in about a third of ANTLR's time.

The **native flavor** (`-Dflavor=native`, `lexgen.NativePythonLexerFile`)
writes `<base>_lexer.py`, a module that needs no runtime, the first step of
the native Python parser (see the [roadmap](ROADMAP.md#the-python-parser)). It
runs the same scanner, and its `lex(src, line=1, column=0, mode=0)` returns
`Tokens`, as the Go native lexer does:

- the default-channel tokens as parallel lists (`types`, `starts`, `ends`,
  `lines`, `columns`), spans in code points, ending with EOF, so lexing
  creates no object per token;
- `hidden`, the off-channel tokens, each a `HiddenToken` with its channel and
  `next`, the index of the default-channel token after it (`hidden_before(i)`
  finds a token's comments by binary search);
- `errors`, the token recognition errors (`LexError`, with the message ANTLR's
  Python runtime gives, which shows newlines, carriage returns and tabs
  escaped, unlike its Go runtime), and `error_at`, for each, the index of the
  first default-channel token after it.
- `stopped`, set when `lex(src, stop_at_error=True)` stopped at the first
  token recognition error: the tokens before it, then an EOF where it starts,
  with that error alone in `errors`, as the Go lexer's `LexStopAtError`.

Where a token's `popMode` finds no saved mode, ANTLR's Python runtime raises a
bare `Exception("Empty Stack")`, which tells neither where nor what came
before. The native lexer raises `LexerModeError`, an `Exception` (so code that
caught ANTLR's still catches it) whose `errors` are the token recognition
errors met before it and then the mode error itself, `popMode with no saved
mode at: '<text>'` at the start of the popping token, in input order; its
`line`, `column` and `msg` are the mode error's. Both came from OmegaConf's
evaluation of the native flavor
([omry/omegaconf#1466](https://github.com/omry/omegaconf/issues/1466)).

The module declares every token type of the grammar, the parser's
`tokens {}` names included, with `LITERAL_NAMES` and `SYMBOLIC_NAMES` indexed
by type and `token_name(t)`, since the native parser will share them. The
parser module imports the lexer's names and declares its own after them, so
a token, channel or mode named like a name either module declares or
imports for every grammar (`Tokens`, `LexerModeError`, `Node`, `ParseError`,
`walk`, the runtime classes of a grammar with code; `lexgen.NativePyName`),
or like a built-in they use (`Exception`; `lexgen.PyGlobals`), gets a
trailing `_` (`Node_`), as a reserved word does; `SYMBOLIC_NAMES` and error
messages keep the grammar's name. A token named like a name the parser
module declares for the grammar (`ProgNode`, `RULE_prog`, `ALT_Assign`,
`LABEL_stat_target`, `CalcListener`, the parser or lexer class of a grammar
with code), and two constants that escaping gives one name (`Node` and
`Node_`), are a generation error: the module would declare the name twice.
The same differential test checks it on every input against ANTLR's tokens,
split into default-channel and hidden ones; on the GALA corpus it lexes in
about a sixth of ANTLR's time.

### The native Python parser

For a combined grammar the native flavor also writes `<base>_parser.py`
(`python/parser_emit.gala`). It is built in the steps of the
[roadmap](ROADMAP.md#the-python-parser); it reports ANTLR's first syntax
error, and recovers from errors as ANTLR does. A grammar with code in its
parser rules gets ANTLR's parser and context classes, and its code runs as in
ANTLR (see [code in parser rules](#code-in-parser-rules)); one with what that
rejects gets a module that raises `NotImplementedError`, with the reasons,
when imported, so that its lexer module is still written; generation and
`-check` say so (warning 509).

- `parse_<rule>(tokens)` takes the lexer's `Tokens` (or a string, which it
  lexes) and returns the rule's `Node`. The tree keeps its nodes in parallel
  lists (rule, labeled alternative, first and last token, children, label);
  a child is a node index, or a token as `-1 - index`. `Node` and `Terminal`
  are handles on it, with `children`, `get_text()` (ANTLR's `getText`, EOF
  as `<EOF>`) and `to_string_tree()` (ANTLR's `toStringTree`).
- Each rule is a method that appends its children and finishes its node; each
  decision is a method that reads the lookahead the analysis computed:
  comparisons and `frozenset` tests on the next tokens, or a lookahead
  automaton as dicts. Labels are recorded as in the Go native tree: a rule
  label's number on the child, a token label as (node, token, number).
- A left-recursive rule is parsed as ANTLR rewrites it, as the Go native
  flavor parses it: its method takes the precedence it is called with, each
  loop iteration makes the node so far the first child of the next one
  (ANTLR's `pushNewRecursionContext`), and a decision that picks by
  precedence reads it.
- The decisions the analysis leaves to runtime (`predict_runtime.gala`) are
  predicted as ANTLR's Python runtime predicts them in its default LL mode:
  SLL prediction over a DFA cached per decision across parses, and on an SLL
  conflict full-context prediction from the parser's call stack (the follow
  states of the rule calls being parsed), with ANTLR's closure, reach,
  conflict checks and prediction-context merging over ATN tables in the
  module. Contexts are interned, so equal contexts are one id. Within a
  rule, what a state reaches without consuming a token does not depend on
  the context, so the closure reads it from the state's static closure
  (`_CLOS`, the Go target's tables), in the order ANTLR's closure meets it,
  and follows only rule calls, rule ends, precedence predicates and loop
  entries itself. A state met again on another path within the rule is
  listed once: following it again adds nothing. This cuts the function calls
  of a cold first pass by about a third on Grule's rules. Precedence
  predicates are evaluated while a start state is computed, as the Go target
  does, and a left-recursive rule's decisions keep a start state per
  precedence; a loop entry's SLL start state gets ANTLR's precedence filter.
- Two speedups keep the results ANTLR's. **An SLL first pass**: where the
  grammar's `repair.Plan` allows it (a grammar without actions or
  predicates, an entry rule that ends with EOF and cannot be called again
  from inside itself; `_SLL_FIRST`, `repair.Plan.SLLFirst`; left recursion
  is allowed, see [Why the first pass is exact](#why-the-first-pass-is-exact)), a parse first
  takes the smallest alternative left at an SLL conflict instead of
  predicting with full context, as ANTLR's SLL mode does. If that parses the
  whole input, it built the LL tree, by the property the Go target's first
  pass rests on (see [Why the first pass is exact](#why-the-first-pass-is-exact));
  if it fails, the parse runs again in LL mode. In an entry rule with a loop
  over one rule call, an item of the loop that fails is first parsed again on
  its own in LL mode, and the first pass goes on (see
  [Why a retry of one item is exact](#why-a-retry-of-one-item-is-exact)). **A full-context cache**:
  full-context prediction is a function of the decision, the precedence, the
  call stack and the tokens it reads, so it is cached as an automaton per
  (decision, precedence, call stack), as the Go target caches it. A key gets
  its automaton the second time it is predicted: building states for
  predictions that never repeat costs memory and collector time. The
  automata are DFAs, as the Go target's are: their states are interned by
  decision and configurations, so a prediction that reaches configurations
  another reached along other tokens goes on from that one's state. The
  cache holds at most 4,096 start states, 32,768 states and 2^21
  configurations; a prediction that would pass a bound goes on uncached, and
  a full cache that answers too little is emptied. The Java, TypeScript and Rust targets cache
  it the same way (see [Full-context cache](#full-context-cache)).
- **Not ported: guessing and bracket abstraction.** In the Go target they
  make the first pass predict less: a decision the guess plan lets guess
  takes its smallest alternative, and a wrong guess is searched for; a
  scanned or bounded decision reads a small automaton that skips a bracketed
  group as one symbol. In Python they could save at most the time runtime
  prediction takes, and that is small. Measured on the Python perf gate's
  workloads on CPython 3.12, with every prediction (`_adaptive`) of a warm
  pass recorded with its inputs and replayed alone:

  | Workload | Predictions per pass | Share of a warm pass | Decisions the Go guess plan covers |
  |---|---|---|---|
  | gala (241 files) | 32,793 | 6.4% | all of them |
  | plan (300 expressions) | 1,529 | 9.6% | none: precedence decisions |
  | grule (200 rule sets) | 4,331 | 27.7% | none: precedence decisions, nearly all predicted with full context |
  | cel (300 expressions) | 0 | 0% | none |

  Only gala.g4 has decisions the plan covers. Over the same lookahead, a scan
  that steps an automaton per symbol and skips groups (57% fewer steps than
  tokens) took 11 ms, against prediction's 52 ms, in an 882 ms pass. That
  saves at most 5% of the parse, before the search's replays and the
  per-decision dispatch, which is not worth the plan, the automata and the
  search in every generated module. Grule's and Plan's prediction time was in
  precedence decisions predicted with full context, which neither speedup
  changes. In Grule, whose entry rule ends with EOF, the SLL first pass now
  runs too, left recursion and all, and takes the smallest alternative there
  instead (the table is from before that).
- **Threads.** Parses may run on several threads at once, into one module.
  The caches they share (the interned prediction contexts, their merges, the
  SLL DFAs and the full-context cache) are filled as parses run. Interning
  gives a context its index in `_CTX` as its id, which takes several steps
  that two threads must not interleave, so adding a context takes a lock
  (`_CTX_LOCK`); finding one does not. Every other shared cache only
  memoizes answers: threads that race to fill one entry store equal values,
  and keep no lock. A warm parse takes no lock, and the parses' results do
  not depend on how threads interleave, also on free-threaded CPython.
  `//differential/python:concurrency_test` forces the interleaving that gave
  two contexts one id before the lock, and parses from 8 threads at once
  from empty caches.
- Where a decision the analysis settled meets a token none of its cases
  takes, it is predicted at runtime too. That finds the alternative ANTLR's
  prediction falls back on, one that left the decision's rule (so a parse of
  a rule that does not end with EOF can stop early, as ANTLR's does), or
  fails where ANTLR's does. Every parser module carries the predictor for
  this, and so keeps its call stack.
- A syntax error raises `ParseError` with the first error ANTLR's Python
  parser reports: its line, column and message (`errors_runtime.gala`).
  ANTLR's first error depends on where its generated code calls the error
  strategy and on how its prediction fails, so when the parse stops, the
  module replays ANTLR's generated parser from the first token over its ATN
  tables, as the Go target's error emulator does: LL(1) switches where
  ANTLR's code generator makes them, adaptive prediction (the module's
  predictor) elsewhere, sync where the generated code calls it, and the
  default strategy's single-token deletion and insertion. The tables of how
  ANTLR decides and syncs are shared with the Go target
  (`analysis.ErrorTables`). The Python runtime raises or reports every error
  at once, where the Go runtime leaves some pending until its next error
  check, so the replay stops at the first one it meets. A valid parse never
  runs it.
- `parse_<rule>_with_recovery(tokens)` recovers from syntax errors as ANTLR's
  Python runtime does with its default error strategy
  (`recover_runtime.gala`): `_Recovery` carries the replay past the first
  error, as the Go target's recovering walk does, and builds the tree as the
  runtime builds its contexts (error tokens, tokens single-token insertion
  makes up, named as the runtime's `getMissingSymbol` names them from the
  parser's `literalNames` and `symbolicNames`). It follows four ways the
  Python runtime differs from the Go one: an error raises and ends the rule
  at once (reportError, recover, return), where Go's may stay pending; a
  labeled alternative's context keeps the error nodes of the one it replaces
  (`copyFrom`); reporting "no viable alternative" builds its message with
  `BufferedTokenStream.getText`, which lexes the whole input, so every lexer
  error left comes before it; and the `nextTokens` leak below, which within
  one parse changes later syncs and messages, is followed for that parse.
  ANTLR's prediction falls back on an alternative by flags its cached DFA
  states keep from when they were built, so what it reports can depend on
  what the same process parsed before. The first-error replay and the
  recovering parse go through ANTLR's states as the one parse builds them, made
  of those of the shared DFAs (see [Prediction does not depend on earlier
  parses](#prediction-does-not-depend-on-earlier-parses)),
  so they report what ANTLR reports for the tokens in a fresh process, as the
  Go target's errors do; the differential test compares them with ANTLR
  parsing the input again with its DFAs and caches emptied.
  Each `ParseError` records how far ANTLR's token stream had read (`read`),
  and the tree how far the whole parse read, so `merge_errors` puts the
  lexer's errors (`Tokens.errors` with `error_at`) where ANTLR reports them.
- **Difference:** ANTLR's Python runtime (4.13.1) carries a change from a
  parse with a syntax error into later parses. Its sync at a loop back adds
  the error-recovery set to `getExpectedTokens`' result, which for a state
  whose next tokens do not reach the rule's end is the ATN's cached
  `nextTokens` set itself (`IntervalSet.addSet` changes it in place and
  ignores `readonly`; Java's `or` returns a new set). Later syncs at that
  state then let more tokens pass, and later messages list them. It cannot
  change a parse's first error, only its later errors (which the recovering
  parse follows) and those of later parses in the same process; galop
  reports what ANTLR reports without it from one parse to the next, as a
  fresh process does. The differential test clears that cache after each
  input ANTLR reports an error on.

`//differential/python` runs ANTLR's Python parser (LL prediction, default
error strategy) and the native parser on galop-sample sentences, mutants of
them and pairs of them joined, for every grammar the Go target's differential
tests
has (the test grammars, the corpus grammars, and `gala.g4` on the GALA
corpus too): where ANTLR reports no syntax error the trees must be equal, and
where it reports one the native parser must raise `ParseError` with ANTLR's
first error, at the same line and column. Where ANTLR reports any error, the
recovering parse must build ANTLR's recovered tree, and its errors merged with
the lexer's must be every error a listener on ANTLR's lexer and parser gets,
in order.

### The Python parser, antlr flavor

The antlr flavor writes `<base>GalopParser.py` (`python/antlr_emit.gala`,
`python/antlr_runtime.gala`) for code that walks ANTLR's trees: a subclass of
the parser ANTLR generates for the grammar, used in its place. A rule method
fills the token stream, parses its default-channel tokens with the native
parser's code (in the same module), and then builds ANTLR's contexts from the
native tree:

```mermaid
flowchart LR
    S["ANTLR token stream<br/>(filled; lexer errors recorded)"] --> N["native parse:<br/>first pass, or the<br/>recovering walk"]
    N --> D{"errors, listeners,<br/>overridden methods?"}
    D -->|no| F["direct build:<br/>contexts and fields"]
    D -->|yes| R["replay through ANTLR's<br/>enterRule, consume, exitRule ..."]
    F --> C["ANTLR's contexts,<br/>stream and parser state"]
    R --> C
```

- **The replay** drives the parser's own methods over the native tree:
  `enterRule`, `enterOuterAlt`, `consume`, `exitRule`, and for a
  left-recursive rule `enterRecursionRule`, `pushNewRecursionContext` and
  `unrollRecursionContexts`, in the order ANTLR's generated code calls them,
  with the labels it sets. ANTLR's code then builds the contexts, tells the
  parse listeners and moves the token stream, so a parser that overrides one
  of these methods (omegaconf's does) sees ANTLR's calls. Errors go to the
  error listeners where ANTLR's parse reports them: a syntax error once its
  rule has as many children as when ANTLR reported it, with the
  `RecognitionException` ANTLR raises (also set as the context's exception
  for an error ANTLR's recovery does not report); a lexer error where ANTLR's
  stream reads the token after it, which the recovering walk records
  (`Tree.lexer_points`: a prediction's lookahead, or a consume). Two more
  things the walk records follow ANTLR's generated code: a set match sets its
  label to the current token before matching, so a match that raises leaves it
  there; and a left-recursive rule's loop tells the listeners the context so
  far exits as an iteration begins, also when an error then ends the
  iteration before it makes a context (`Tree.open_iterations`).
- **The direct build** makes the same contexts without calling the parser's
  methods for each node and token, where nothing can observe the calls: a
  parse without syntax or lexer errors, by a parser with no parse listeners
  whose class overrides none of the tree-building methods. It sets the
  fields the methods set (start and stop tokens, parents, invoking states,
  children, labels), the parser's state, and moves the stream past the
  parse.
- **`BailErrorStrategy`**: a replay of ANTLR's generated code whose sync does
  nothing and whose recoverInline raises finds the error ANTLR's bail
  strategy cancels at. A failed prediction or precedence predicate is still
  reported first (the rule's except clause reports it before the strategy's
  recover cancels), and its message lexes the whole input, which reports
  every lexer error before it. Otherwise ANTLR's stream has read only to the
  token the parse stopped at, and its lexer reports the later errors when
  the stream is read on (`fill()` after the exception). So the bail cuts the
  filled stream back to that token, and the lexer hands out the rest again
  as the stream reads on, reporting each later error as it hands out the
  token it was made at. The stream's position is where ANTLR's parse left
  it: a failed prediction back at the decision's first token, otherwise at
  the token that failed.
- **Several rule calls on one parser.** ANTLR's `DefaultErrorStrategy` keeps
  `errorRecoveryMode`, `lastErrorIndex` and `lastErrorStates` from one call
  of a rule method to the next. Until a token matches, a second call reports
  no error, and it skips a token that the first call failed at in the same
  state. The recovering walk starts from the
  fields of the parser's strategy and writes them back, a parse without errors
  that matched a token clears them, and the bail replay reports nothing in
  error recovery mode. As the state is on ANTLR's own object,
  `parser.reset()`, `setTokenStream` and another strategy count as they do in
  ANTLR. `calls_test.py` compares all of these for every input of up to 5
  tokens of a small grammar (`//differential/calls:Calls.g4`).
- **`parse_<rule>()`**, the first-error entry, as the Go antlr flavor's
  `Parse<Rule>()`: the lexer's errors go to its error listeners first, all
  of them, as the stream fills; then the first pass. On a syntax error the
  native parser's replay finds the first error ANTLR reports, raised as
  `<base>GalopSyntaxError` with ANTLR's offending token and message, and no
  context is built nor anything else reported, whatever the error strategy.
  Otherwise the contexts are built as the rule method builds them. The
  module's `__all__` lists the parser class and that error; the native
  parser's classes and constants it holds for its own use are private there
  (`_Node`, `_Tree`, `_ParseError`). Its token constants are named as the
  native modules' are (`Node_`), and a token named like the parser class or
  the syntax error gets a trailing `_` too; a token named like a rule's
  number (`RULE_prog`) is a generation error.
- A grammar with code in its parser rules, which the antlr flavor does not
  run, gets a subclass that is ANTLR's parser, unchanged, with the reasons in
  the module's docstring (the native flavor runs it). Its `parse_<rule>()`
  fills the stream (the lexer reports its errors), then runs ANTLR's rule
  method with ANTLR's default error strategy and an error listener that
  raises `<base>GalopSyntaxError` at the first error reported.
- **State numbers** are ANTLR's (see [ANTLR's state
  numbers](#antlrs-state-numbers)). The antlr flavor's rule methods record
  each node a rule call makes with the call's state in ANTLR's numbers
  (`calls[child] = N`, a dictionary store, which the native flavor's code does
  not have), for the context's invoking state. The recovering walk is the
  native parser's, at galop's states; a subclass records, through the table
  `_ANTLR_STATE`, the call state of each node, and the parser's state at each
  error it reports and at each error that ends a rule. The replay sets the
  parser's `state` to the call's before building a called rule, and to the
  error's before making its exception and reporting it, so the exception's
  `offendingState` and `getExpectedTokens()` are ANTLR's. After a
  left-recursive rule, `state` is its loop's entry or loop back, where
  ANTLR's code decided last. After an error a sync at a loop back reports,
  the replay does what ANTLR's sync does next: it adds the recovery set to
  what `getExpectedTokens()` returns, which is the ATN's cached set of the
  state's next tokens when they do not reach the rule's end, so later
  errors at that state see the tokens ANTLR's see (in the same parse and
  the next, as in ANTLR). The bail replay tracks the state the same way, and
  the states of the rule calls being parsed (`calls`, which only the antlr
  flavor's replay keeps), from which it makes the contexts of the rules
  being parsed (each rule's context class, parent and invoking state) for
  the exception and the listeners.

`//differential/python`'s `<grammar>_parser_antlr_test` checks it against
ANTLR's parser on the inputs of the native parser's test: the parse listener
events with the lexer's and parser's errors among them (position, message,
exception with its offending state and expected tokens, offending token, and
the parser's state and expected tokens), every context (class, start and stop
tokens, invoking state, exception, labels, children, error nodes and made-up
tokens), the stream's position and the number of syntax errors; and with
`BailErrorStrategy`, the errors and the exception, the stream's position,
then the lexer's errors and the stream's size after filling the stream. It first checks every
state the walk can be at against ANTLR's ATN.

The parser module names no ANTLR version: it subclasses the parser of
whichever ANTLR tool generated it, whose constructor checks that version
against the runtime's as usual, and it runs on the runtimes the lexer runs on
(above), 4.7.2 and later. `//differential/python`'s tests whose names end in
`_4_7_2` run the antlr flavor's lexer and parser on runtime 4.7.2, against
ANTLR 4.7.2's lexers and parsers (literal names compared with their escapes
interpreted, as that tool wrote them); the other versions were checked by hand
the same way, with each version's ANTLR tool and `lexer_test.py` and
`antlr_parser_test.py` over the test grammars.

**Differences**, none of which a parse listener, visitor or error listener
sees in a valid parse:

- The parser's `state` is ANTLR's where an error listener, a context's
  `invokingState` or an exception (`offendingState`, `getExpectedTokens()`)
  reads it, and after the parse; a parse listener that reads it between
  errors sees the state of the last rule call or error (see [ANTLR's state
  numbers](#antlrs-state-numbers)).
- The parse is the one ANTLR's default LL prediction mode makes. A parser set
  to SLL mode gets the LL tree, which differs from ANTLR's SLL one only for a
  grammar SLL cannot parse; error listeners' `reportAmbiguity`,
  `reportAttemptingFullContext` and `reportContextSensitivity` are not
  called.
- A list label leaves the temporary attribute ANTLR fills first unset
  (`_ID` for `ids+=ID`, `_e` for `es+=e`, `s<type>` for a literal,
  `_tset<n>` for a set match, named after a state of ANTLR's ATN); the
  list itself is ANTLR's.
- Under `BailErrorStrategy`, parse listeners hear nothing of a parse that
  fails, and the contexts the strategy marks with the exception are not
  built.
- **The error strategy is not called.** A rule method recovers as ANTLR's
  `DefaultErrorStrategy` does whatever the parser's `_errHandler` is, so a
  strategy of the program's own, a subclass of `DefaultErrorStrategy` that
  overrides its methods (`sync`, `reportError`, `recover`, ...) included, is
  never called; and under `BailErrorStrategy`, or a subclass, the parse
  raises ANTLR's `ParseCancellationException` itself, without the
  strategy's `recover` or `recoverInline`. A grammar with code in its parser
  rules gets ANTLR's parser, which calls the strategy as ANTLR's does.
  `api_test.py` pins both (`ANTLRFlavorStrategyTest`).
- A rule method's precedence argument (`expr(_p)`) is ignored: a parse from
  outside starts at precedence 0.
- As with the native parser, errors are those ANTLR reports in a fresh
  process (see above).

**Difference:** the token stream is filled before the parse, so the lexer's
errors are recorded as it fills and handed to the lexer's error listeners
later, with the arguments the lexer gave. A listener that reads the lexer
(its input's position, its token start) sees it where the input ends, not at
the error, and one that moves the input changes no token; with ANTLR's
parser, the lexer goes on from where the listener left it. Lexing alone
(`nextToken`) follows ANTLR's lexer here.

After a parse that stops before EOF (an entry rule without EOF, on input that
goes on after it), the stream holds what ANTLR's holds, and an exception the
token source raises comes where ANTLR's parse would meet it (see
[Where the antlr flavors leave the token stream](#where-the-antlr-flavors-leave-the-token-stream)).
**Difference:** the token source is still asked for every token, past where
ANTLR's parse stops, and until the stream has read the rest back the token
source's `nextToken` is galop's own attribute on it, which hands the rest
out. `api_test.py` pins this.

### The TypeScript target

`-Dlanguage=TypeScript` (`typescript/`, and `lexgen/native_typescript.gala`
for the lexer) writes the native flavor by default: `<base>_lexer.ts` and,
for a combined grammar or a parser grammar with `tokenVocab`,
`<base>_parser.ts`, ES modules with no dependency that pass `tsc --strict`.
It is a port of the native Python target, module for module, and its tables
and runtime follow the Python ones; what differs is below. `-Dflavor=antlr`
writes classes for ANTLR's TypeScript target instead (see [the TypeScript
antlr flavor](#the-typescript-antlr-flavor)).

```mermaid
flowchart LR
    G[grammar .g4] --> L[lexgen: DFA and lexer ATN]
    G --> A[analysis: decisions, repair plan]
    L --> LX["&lt;base&gt;_lexer.ts: lex(src) → Tokens"]
    A --> PX["&lt;base&gt;_parser.ts: parse&lt;Rule&gt;(tokens) → Node"]
    LX --> PX
```

- `lex(src, line, column, mode, stopAtError)` returns `Tokens`: the
  default-channel tokens' types, starts, ends, lines and columns as arrays,
  the off-channel tokens, and the token recognition errors with the index of
  the token a parser reads when ANTLR reports each. The tables are
  `Int32Array`s (the DFA's edges flat, by state and input class). One of more
  than 64 numbers is written as a string that the module decodes when it loads
  (`lexgen.EncodeRuns`: runs of numbers a constant step apart), and so is a
  token set where that is shorter: compiling the numbers as source was most of
  a large grammar's load time. The Python modules keep their tables as tuples:
  Python reads those from its `.pyc` file faster than it could decode a string.
- `parse<Rule>(tokens)` returns the rule's `Node`, and throws `ParseError`
  with ANTLR's first error; `parse<Rule>WithRecovery(tokens)` returns ANTLR's
  error-recovered tree and its errors, and `mergeErrors` adds the lexer's.
  The tree keeps its nodes in parallel arrays, and every node's children in
  one flat array, with an offset per node.
- Runtime prediction, the SLL first pass with its retry of one item, the
  replay that reports ANTLR's first error and error recovery are those of
  the Python parser (see [the native Python
  parser](#the-native-python-parser)). JavaScript runs one parse at a time
  in a thread, so the caches shared across parses take no lock.
- Prediction does not depend on earlier parses, as in the Python parser (see
  [Prediction does not depend on earlier
  parses](#prediction-does-not-depend-on-earlier-parses)): the replay and the
  recovering parse make ANTLR's states of the shared DFAs', so a parse with a
  syntax error does not build its decisions' DFAs from nothing. A state's key
  marks the configurations that left the decision's rule, and its class is the
  key without the marks. The `ParseError`s `parse<Rule>WithRecovery` returns
  carry no stack trace, which made recovering from an error several times slower
  than ANTLR's SLL parse.
- The prediction caches (`_Caches`) keep only the contexts their states hold, as
  the Java target's do (see [the Java target](#the-java-target)), in a pool each
  for the SLL DFAs and the full-context automata (`_Pool`), and a step's other
  contexts are gone when it ends. They are stored in numbers rather than objects:
  a pool's contexts and the configurations of the SLL DFAs' states, four numbers
  each (five in a grammar with code), lie in a row in one growing `Int32Array`
  each, and hash tables of ids find them. Before, every context was an array and
  had a string as its key, every merge had one too, and so had each configuration
  of a state. A program can catch the `RangeError` of a deeply nested input and go on
  parsing, as in Java: what prediction keeps is stored only when it is complete.

  After one pass over Snowflake's inputs, a process held 1,374 MB before, and 43
  MB now; with the chain input of the performance gate 1,275 and 80 MB, with
  PL/SQL's 698 and 110 MB. The first pass takes a quarter to half of the time it
  took, as the collector has far less to look at, and later ones are no slower.
- The caches are bounded, as the Java target's are (see [the Java
  target](#the-java-target)), and for the same reasons a walk keeps its own to its
  end and lets go of them then. The bound is 2^23 contexts, or a quarter of the
  largest heap V8 may have (`heap_size_limit`), read once, when the module is
  loaded, for each parser module on its own. The module has no dependency, so it
  asks for `node:v8` through `process.getBuiltinModule`, which Node.js has since
  20.16 and 22.3, and not with an import that bundlers and browsers could not
  follow. Where the runtime has no such function, in a browser or an older Node.js,
  the bound is 256 MB, however large the heap may be: the sets of Snowflake, PL/SQL
  and two other grammars we measured need 28 to 146 MB. Deno gives V8's number, as
  Node.js does. Bun has the function too, but no V8, and returns ten times what the
  process has used so far, so it gets the 256 MB. So does a Cloudflare Worker, which
  returns 0; it may use only 128 MB, so there the bound protects from nothing. There
  is no option for it; the number is in `_cacheBytes`.

  `Int32Array`s are not on V8's heap, so `--max-old-space-size` does not stop a
  process whose arrays grow, as it did when the caches were objects: the bound of
  the caches takes its place. They are most of what the caches take, so it counts
  them and the objects together. It is at least 16 MB and at most 2 GB, whatever
  the heap's limit, as an array can only be indexed by its own numbers up to
  2^31. Where an array cannot grow, as a runtime may allow less, the caches start
  over as if they were full, and the prediction is made again. Only a walk fails
  then, with the runtime's `RangeError`, and the parses after it do not.

  What the objects take is estimated, by how V8 grows an array: on 554 Dart files
  853 MB were counted and 848 MB taken. With a heap limit of 512 MB, so 140 MB
  for the caches, these files start them over 9 times and take 32 s in every
  pass, where 23 s and then 1.3 s are enough with room for all.
- A grammar with code in its parser rules gets ANTLR's parser and context
  classes, and its code runs as in ANTLR (see [code in parser
  rules](#code-in-parser-rules)); one with what that rejects gets a parser
  module that throws an `Error`, with the reasons, when imported, and
  generation and `-check` say so (warning 509).

It is checked against ANTLR 4.13.1's TypeScript target on the `antlr4` npm
package (4.13.2) by `//differential/typescript`, with a hermetic Node.js
(see the [differential README](../differential/README.md)). ANTLR's
JavaScript runtime differs from its Python one in places, and galop's
TypeScript output follows the JavaScript runtime where it does:

- A loop's sync copies the expected set; it does not add to the set ANTLR's
  Python runtime caches (the Python target reproduces that leak, the
  TypeScript target has no leak to reproduce).
- A token recognition error shows the text as it is: `token recognition
  error at: '\n'` holds a real newline, where Python's escapes it.
- A token conjured by recovery is named from the parser's `literalNames`
  only: `<missing null>` for a type up to the last one with a literal and
  none of its own, `<missing undefined>` past it.
- A failed precedence predicate reads `rule e failed predicate:
  {this.precpred(this._ctx, 2)}?`.
- ANTLR's JavaScript lexer reads code points (`CharStreams.fromString`), as
  galop's does: a token's start and end in `Tokens` (ANTLR's start and stop
  + 1), its column and the columns of errors count code points, not UTF-16
  units, so past the Basic Multilingual Plane `src.slice(start, end)` is not
  its text; `text(i)` is. `Tokens` keeps each code point's string index
  (none when every code point is one unit) to slice the text.

One known exception: the JavaScript runtime's `IntervalSet.removeRange`
drops the whole complement of a `~` set in the parser when the excluded
types start with a run from type 1 that spans two types or more (`~(';' |
'x')` with `';'` type 1 and `'x'` type 2). Its sync, expected sets and
recovery then lose the set: for `stat : ~(';' | 'x')+ '!' | ';' ;` and the
input `a !`, ANTLR reports `mismatched input 'a' expecting {<EOF>, ';'}`
where galop parses `(stat a !)`. galop keeps the correct set. The test
grammar `differential/typescript/Neg.g4` has such sets; its test compares
galop with ANTLR's runtime with `removeRange` corrected, and checks that the
runtime as it is still differs on some inputs, so the exception stays
covered.

A token, channel or mode named like a name the modules declare, a global
they use (`Error`, `Map`, `Math`, `Int32Array`; `lexgen.TsGlobals`) or a
reserved word gets a trailing underscore (`Error_`). Rule `x`'s entry
functions are `parseX` and `parseXWithRecovery`, so rules `x` and
`xWithRecovery` would declare one function twice: galop reports that as an
error and writes no parser module (see [Code generation](#code-generation-codegen-golang)).

### The TypeScript antlr flavor

`-Dlanguage=TypeScript -Dflavor=antlr` writes, for code that uses the
lexer, parser, contexts, listener and visitor ANTLR 4.13's TypeScript target
generates on the `antlr4` npm runtime, `<base>GalopLexer.ts`
(`lexgen/emit_typescript.gala`) and `<base>GalopParser.ts`
(`typescript/antlr_emit.gala`, `typescript/antlr_runtime.gala`). It is the
Python antlr flavor (see [the Python parser, antlr
flavor](#the-python-parser-antlr-flavor)) in TypeScript, file for file.

```mermaid
flowchart LR
    G[grammar.g4] --> A["ANTLR: ExprParser.ts,<br/>ExprListener.ts, ExprVisitor.ts"]
    G --> L[galop: ExprGalopLexer.ts]
    G --> P[galop: ExprGalopParser.ts]
    A -->|"contexts, parser class"| P
    L -->|tokens| S[CommonTokenStream] --> P
    P -->|"ANTLR's contexts"| W["the program's listeners<br/>and visitors"]
```

- **The lexer** is a default-exported subclass of the runtime's `Lexer` that
  overrides `nextToken`, with what ANTLR's lexer declares: a static constant
  per token type and mode (no `DEFAULT_MODE`, no channels, as ANTLR's
  TypeScript target writes them), `EOF`, the static `channelNames`,
  `literalNames` and `symbolicNames` (escaped as ANTLR escapes them, trailing
  nulls left out), `modeNames` and `ruleNames`, and their getters. It runs
  the native TypeScript lexer's DFA. It reads the stream's code points
  directly when the stream is the runtime's own `CharStream`, and through
  `LA` and `consume` otherwise, all of it before the first token, so a stream that
  overrides either (ANTLR's documented `CaseChangingStream` overrides `LA`) works
  unchanged. Lines and columns live in
  `_interp`, a `LexerATNSimulator` with no ATN that only counts, at `\n` as
  ANTLR's simulator does. A simulator put in `_interp` in place of it (one
  whose constructor is not `LexerATNSimulator`), such as a subclass whose
  `consume` also counts a lone `\r` as a line break, counts the lines, as
  in ANTLR's lexer: the lexer matches with its DFA, then calls the
  simulator's `consume` once for each code point of the token from the
  token's start, so the token's line and column, and the next token's, are
  the simulator's; a lexer whose `_interp` is its own pays one constructor
  check per token. In a lexer with code the lexer keeps its own simulator
  and wraps the replacement's `match` (`_interp` is an accessor on the
  class). `lexer_test.mjs` and `actions_test.mjs` compare every token's
  line and column with ANTLR's lexer's with such a simulator (`CrLines`),
  on every input and on the input with its line feeds turned into
  carriage returns. A token recognition error is the runtime's `LexerNoViableAltException`, which the
  package exports only in its default export's `error` namespace. A grammar
  with lexer code gets ANTLR's `action` and `sempred` methods, its members
  and its header, and a lexer grammar with a superclass extends it and
  leaves the token loop to the runtime (see
  [actions](#actions-and-predicates-in-lexer-rules) and
  [superclass](#a-lexers-superclass)); a lexer without either is generated
  as before.
- **The parser module** imports ANTLR's generated parser module
  (`./ExprParser.js`), re-exports all of it (the context classes the
  program's code names), and default-exports `ExprGalopParser`, a subclass
  of `ExprParser` whose rule methods return `_galopParse(this, rule)`. The
  native parser's code, in the same module, is not exported. The build is the
  Python flavor's: the direct build for a parse without errors, parse
  listeners or overridden tree-building methods; the replay through the
  parser's `enterRule`, `enterOuterAlt`, `exitRule` and left-recursion
  methods otherwise, with the stream consumed and the terminal nodes added
  as `Parser.consume` adds them; errors to the error listeners where ANTLR
  reports them, with ANTLR's exceptions and state numbers.
- **The direct build happens during the parse.** Where the direct build
  applies (known before parsing: no lexer errors, no parse listeners, no
  overridden methods), the native parse runs as `_CtxParser`, which makes
  each context as its node is finished instead of a tree to walk afterwards.
  The rule code finishes a node with its rule's `_fin<rule>`; the tree
  parser forwards that to the generic `_finish`, and `_CtxParser` has one
  written per rule: it calls the rule's context class (or its labeled
  alternative's) directly, adds the children's contexts and tokens, sets
  labels through a per-rule `_set<rule>` that names the fields, and for a
  left-recursive iteration takes the context before it as its first child,
  as `pushNewRecursionContext` does. A child's parent and invoking state are
  set when its parent finishes, the root's when the parse ends, so contexts
  of an SLL pass that fails or of an item the parse retries are dropped
  without trace. Each call site stays monomorphic. Where the SLL pass fails,
  the LL pass makes contexts too: on valid input SLL cannot parse (one
  Quint specification in ten) that costs less than a tree and a replay.
- **`BailErrorStrategy`**: the bail replay finds the error, and the parser's
  own strategy throws: its `recover` for a failed prediction or predicate
  (reported first, as ANTLR's rule reports it), its `recoverInline` for a
  failed match. The exception is the strategy's `ParseCancellationException`,
  which the runtime does not export, with the contexts of the rules being
  parsed marked with the `RecognitionException`, and the stream where ANTLR
  leaves it.
- **Several rule calls on one parser** go on from the error strategy's state
  and leave it as ANTLR's parser does, as in the Python flavor (see above).
  `calls.ts` checks it.
- **Types.** ANTLR's generated TypeScript does not type-check against the
  `antlr4` package's declarations, so it is compiled with `tsc --noCheck`.
  galop's modules pass `tsc --strict` against the declarations of ANTLR's
  modules (`--declaration`). The runtime's declarations cover its public API
  only; the parser module handles the parser, its stream and its contexts as
  `any` where it reads their other fields (`_ctx`, `_errHandler`,
  `_parseListeners`).
- A grammar with code in its parser rules (actions, predicates, arguments,
  return values, locals, `@init`, `@after`) gets a parser class that is
  ANTLR's, unchanged, with the rules in the module's comment: ANTLR's
  parser runs the code, on the `antlr4` runtime's contexts that the
  flavor's callers and the code expect. Its `parse<Rule>(args)` methods,
  as Java's and Python's fallbacks have them, fill the token stream (the
  lexer reports its errors), then run ANTLR's rule method with ANTLR's
  default error strategy and, in place of the parser's error listeners,
  one that throws `<base>GalopSyntaxError` at the first error reported;
  the listeners and the strategy are put back after. An argument's type is
  that of ANTLR's rule method's parameter (`Parameters<...>`), so the
  module needs none of the `@header`'s imports. The native flavor runs such a
  grammar's code itself (see [code in parser rules](#code-in-parser-rules)),
  on contexts of its own that mirror ANTLR's, which the flavor does not
  build its parse on: `-Dflavor=antlr` changes who runs the code, never
  what it means.

`//differential/typescript`'s `<grammar>_antlr_test` checks it against
ANTLR's lexer, parser, listener and visitor on the inputs of the native
flavor's test, each test grammar and corpus grammar of the native test (see
`antlr_parser_test.mjs`): parse listener events with the lexer's and
parser's errors among them (each with its exception, offending token, and
the parser's state and expected tokens), every context (class, start and
stop tokens, invoking state, exception, fields, children), `toStringTree`,
the events of `ParseTreeWalker` walking the grammar's listener, the visits
of its visitor, the stream's position, the parser's state and its count of
syntax errors; the same without a parse listener; and with
`BailErrorStrategy`, the errors, what is thrown, the exception the strategy
sets on the contexts, and the stream's position; and `parse<Start>`'s
first error or tree. `code_parser_antlr_test` and `tspreds_parser_antlr_test`
do the same for `Code.g4` and `TsPreds.g4`, whose parser is ANTLR's with
`parse<Rule>(args)`, in front of galop's lexer. `<name>_test` of the lexer
tests compares the antlr flavor's lexer with ANTLR's too, read directly and
through a `CaseChangingStream`.

**Differences** from ANTLR's TypeScript parser, beyond the Python flavor's
(the parser's state between errors, LL prediction in SLL mode, the lexer's
errors recorded while the stream fills, the precedence argument ignored):

- A list label's set match leaves the temporary field ANTLR's code fills
  first unset: `__tset<n>`, which ANTLR's tool numbers by the set's position
  in the grammar's text. The list itself is ANTLR's, and so are the other
  temporary fields (`_ID`, `_expr`, `_s<type>`).
- A terminal node has no `invokingState`: ANTLR's JavaScript
  `Parser.consume` sets that field, which `TerminalNode` does not declare, to
  the parser's state.
- Under `BailErrorStrategy`, parse listeners hear nothing of a parse that
  fails.
- **The error strategy is called only to throw.** As in the Python flavor, a
  rule method recovers as ANTLR's `DefaultErrorStrategy` does whatever the
  parser's `_errHandler` is, and never calls a strategy of the program's
  own, a subclass of `DefaultErrorStrategy` that overrides its methods
  included. Under `BailErrorStrategy`, or a subclass, it calls the
  strategy's `recover` after a failed prediction or predicate (reported to
  the error listeners first, through `notifyErrorListeners`, not the
  strategy's `reportError`) and its `recoverInline` after a failed match
  (see `BailErrorStrategy` above), and none of its other methods (`sync`,
  `reportMatch`, `reportError`). `calc_antlr_api.ts` pins both.
- **The token stream is read to EOF before the parse**, as in the Java
  flavor, then left as ANTLR's parse leaves it (see
  [Where the antlr flavors leave the token stream](#where-the-antlr-flavors-leave-the-token-stream)):
  the stream's `tokens` are ANTLR's, and an exception the lexer's
  `nextToken` throws comes where ANTLR's parse would meet it. The lexer is
  still asked for every token, past where ANTLR's parse stops, and until the
  stream has read the rest back the lexer's `nextToken` is galop's own
  property on it, which hands the rest out. `calc_antlr_api.ts` pins this.

### The typed API of the TypeScript and native Python trees

Code written against ANTLR's contexts (`ctx.expr(0)`, `ctx._op`, a
`CalcVisitor`, a `ParseTreeWalker`) ports to the TypeScript and native Python
trees with its names kept: the classes are renamed (`AssignContext` to
`AssignNode`) and little else. The API mirrors the Go native flavor's
[typed view, visitor and listener](#typed-view-visitor-and-listener) and is
built from the same model (`codegen/accessors.gala`: the handles of each
rule and labeled alternative, their getters and labels). Each module gets:

- **A class per rule and labeled alternative**, `XNode`, extending `Node`; a
  labeled alternative's class extends its rule's, as ANTLR's contexts do.
  `parse<Rule>`/`parse_<rule>` return the root as its class, and `children`,
  `getChild`/`get_child`, `parent` and every getter give nodes of theirs, so
  `instanceof`/`isinstance` reads as it does on ANTLR's contexts. A labeled
  rule's own class is what ANTLR's recovery leaves before it chooses an
  alternative (as in Go, alternative 0).
- **ANTLR's getters.** An element that may occur more than once gets a list
  and an indexed getter, one that occurs at most once a single one, and an
  implicit literal token none, as ANTLR decides. In TypeScript the list and
  indexed getters are one overloaded method, as in antlr4ng and antlr4ts:
  `expr(): ExprNode[]` and `expr(i): ExprNode | null` (ANTLR's `antlr4`
  target names the list `expr_list()`); in Python they are ANTLR's
  `expr(i=None)`. A label is `_op` in TypeScript (ANTLR's field name) and
  `op` in Python, a getter rather than a field: a single label is its last
  match, `| null`/`None` when there is none; a list label (`+=`) all of its
  matches. A getter named like a reserved word or one of `Node`'s members
  gets a trailing underscore. Nodes also have `childCount`/`child_count` and
  `getChild(i)`/`get_child(i)`, and tokens `text`, `line` and `column`.
- **Constants.** `RULE_x` (already there), `ALT_X` per labeled alternative
  (`Node.alt`), `ALT_NAMES` by rule and alternative, and `LABEL_x_l` per
  label, the numbers `Tree.nodeLabel` and `Tree.tokenLabels` hold.
- **A visitor** with `-visitor` (`CalcVisitor`): `visit`, `visitChildren`,
  `visitTerminal`, `visitErrorNode`, `defaultResult`, `aggregateResult` and
  `shouldVisitNextChild`, as ANTLR's `AbstractParseTreeVisitor`
  (antlr4ng's, which folds the children's results; ANTLR's `antlr4` runtime
  returns an array of them instead), and a `visitX` per kind that visits the
  children by default. TypeScript's is generic in its result
  (`CalcVisitor<R>`), with `defaultResult` abstract.
- **A listener** by default (`-no-listener` leaves it out): `CalcListener`,
  whose `enterX`/`exitX`, `enterEveryRule`/`exitEveryRule`, `visitTerminal`
  and `visitErrorNode` do nothing, and `walk(listener, tree)`, which calls
  them in `ParseTreeWalker`'s order with a stack of its own.

The nodes have no `accept`: `visit` and `walk` dispatch through a table by
rule and alternative (of arrow functions in TypeScript, of method names in
Python), as the Go flavor switches on `Kind`. As in ANTLR and Go, a labeled
rule's own class has no visitor or listener method.

The API costs the parse nothing. The tree is built as before; a node handle
is made when it is asked for, from a table of classes indexed by rule and
alternative (`_NODE_CLASSES`), which replaces the one `Node` the root was
made of. The getters scan the node's children (by rule, token type or label
number; a label's records are found by binary search in `tokenLabels`), and
`parent` builds an array of parents on its first call, a lazy field that a
parse never sets. The perf gates measure the parse with the API in the
module.

Two TypeScript classes with the same members are the same type, so each
class declares a private brand (`declare private readonly __XNode:
undefined`), which emits no code. The helpers the getters call start with
two underscores (`__kids`), so no label's getter (`_kids`) can meet one.
Names of the API that meet (rule `mul` and labeled alternative `Mul` both
give `MulNode`, a rule `children` whose `visitChildren` is the visitor's own,
rules `start` and `start_` whose getters are both `start_` once `start` is
escaped) are a generation error, as clashing entry functions are.

The differential tests compare every getter, label, visit and walk event
with ANTLR's contexts on every node of the test corpora
(`differential/typescript/parser_test.mjs`,
`differential/python/parser_test.py`), and a visitor and a listener ported
from ANTLR's contexts (`calc_port.ts`, compiled with `tsc --strict`, and
`port_test.py`) must print what the originals print on ANTLR's trees.

### The Java target

`-Dlanguage=Java` (`java/`, and `lexgen/native_java.gala` for the lexer)
writes the native flavor: `<Grammar>Lexer.java` and, for a combined grammar
or a parser grammar with `tokenVocab`, `<Grammar>Parser.java`, classes with
no dependency, in the package `-package` names. It comes in stages, each
checked against ANTLR's Java runtime before the next: the lexer, the native
parser and its error recovery (done), the `antlr` flavor (its lexer done;
then a drop-in for the parsers ANTLR generates for Java, building its
`ParserRuleContext`s, see [below](#the-java-antlr-flavor)), and
the prediction speedups of the Go target where they pay on the JVM.

```mermaid
flowchart LR
    G[grammar .g4] --> L[lexgen: DFA and lexer ATN]
    G --> A[analysis: decisions, repair plan]
    L --> LX["&lt;Grammar&gt;Lexer.java: lex(src) → Tokens"]
    A --> PX["&lt;Grammar&gt;Parser.java: parse&lt;Rule&gt;(tokens) → Node"]
    LX --> PX
```

- The class is named as ANTLR names a combined grammar's lexer: the
  grammar's name and `Lexer` (`CalcLexer` for `grammar Calc;` and for
  `lexer grammar CalcLexer;`, `ModesLexer` for `lexer grammar Modes;`). Its
  token, channel and mode constants are `public static final int`s, as in
  ANTLR's lexer class.
- `lex(src)` and `lex(src, line, column, mode, stopAtError)` return
  `Tokens`, as the TypeScript lexer does: the default-channel tokens'
  types, starts, ends, lines and columns as `int[]`s, the off-channel tokens
  (`List<HiddenToken>`), and the token recognition errors with the index of
  the token a parser reads when ANTLR reports each. A `popMode` with no
  saved mode throws `LexerModeError` (ANTLR's runtime throws
  `EmptyStackException`). Starts and ends are `String` indexes, so that
  `src.substring(start, end)` is a token's text; lines and columns count code
  points, as ANTLR's do.
- A Java class's static initializer cannot pass 64 KB of bytecode, which an
  array initializer of a large DFA would. The tables (the DFA's edges, the
  input classes, the lexer ATN) are strings instead, decoded once when the
  class loads, as ANTLR's own serialized ATN is: each number zigzag-encoded
  in digits of five bits, written in printable ASCII without the backslash,
  in string constants of at most 10,000 characters (the class file format
  limits one to 65,535 bytes).
- All the scanner's state is in an object of one `lex` call, so any number
  of threads may lex at once.
- The generated code compiles with `javac -Xlint:all -Werror` for Java 11,
  the oldest Java ANTLR 4.13's runtime runs on.
- A token, channel or mode named like a name the class declares, a type it
  names (`String`, `Math`, `List`; `lexgen.JavaGlobals`), a Java keyword, or
  a name starting with an underscore gets a trailing underscore (`String_`),
  in the lexer and the parser class.
- Both flavors' lexers run lexer code and extend a lexer grammar's
  `superClass` (see [lexer code](#actions-and-predicates-in-lexer-rules)).
  The native flavor's parser runs code in parser rules (embedded actions,
  semantic predicates, rule arguments, return values, locals, `@init` and
  `@after`) as ANTLR's Java parser does (see [Running it
  (Java)](#code-in-parser-rules)). The `antlr` flavor's parser of a
  grammar with code in its parser rules is ANTLR's own (see
  [below](#the-java-antlr-flavor)).

The parser class is a port of the TypeScript target's parser module, and
its tables and runtime follow the TypeScript ones; what differs is below.

- The class is named as the lexer class is: the grammar's name and
  `Parser`, without a parser grammar's own trailing `Parser` (`CalcParser`
  for `grammar Calc;` and for `parser grammar CalcParser;`). A parser
  grammar reads the tokens of the lexer class its `tokenVocab` option names
  (`ExprLexer`, or `VocLexer` for `tokenVocab = Voc`); without the option it
  is an error for the Java target.
- `parse<Rule>(tokens)` (or `parse<Rule>(src)`, which lexes first) returns
  the rule's node, and throws `ParseError` with ANTLR's first syntax error:
  its `line`, `column` and `msg`, and `kind()`, the `RecognitionException`
  ANTLR reports it with. The tree keeps its nodes in parallel `int[]`s, as
  the TypeScript tree does, and has the typed API of the TypeScript tree
  (see [below](#the-typed-api-of-the-typescript-and-native-python-trees)):
  a class per rule and labeled alternative, `XNode`, with ANTLR's Java
  getters (`expr()` for one child, or the list, and `expr(i)`), a getter per
  label (`op()`, ANTLR's field), the `ALT_`, `ALT_NAMES` and `LABEL_`
  constants, a listener (`CalcListener`, and `walk`) and with `-visitor` a
  visitor (`CalcVisitor<R>`, whose `defaultResult` gives `null` as
  `AbstractParseTreeVisitor`'s does). A getter named like a Java keyword or
  a method of `Node` or `Object` gets a trailing underscore (`start_()`).
- Runtime prediction, the SLL first pass with its retry of one item, and the
  replay that reports ANTLR's first error are the TypeScript parser's. Their
  caches (the decisions' SLL DFAs, the full-context automata, and the
  prediction contexts of their states) are shared by every parse of the process, on any
  thread: what builds or reads their insides holds one lock, and a parse
  reads a DFA state's answer and edges without it. The answer is in final
  fields, set before the state is published, and an edge, once set, never
  changes, so a warm parse takes no lock except for a fallback or a
  full-context prediction. Any number of threads may parse at once.
  Prediction does not depend on earlier parses, as in the Python and
  TypeScript parsers (see [Prediction does not depend on earlier
  parses](#prediction-does-not-depend-on-earlier-parses)). A program can
  catch the `StackOverflowError` of a deeply nested input and go on parsing:
  what prediction keeps is stored only when it is complete.
- The caches keep only the contexts their states hold, as the Go target's do
  (see [Concurrency](#concurrency)), in a pool each for the SLL DFAs and the
  full-context automata (`_Pool`). The contexts a step makes come after the kept
  ones in the pool, are found through a table of their own, and are gone
  with the step's merges when it ends. Where the step built a state, `keep` first
  adds those the state's configurations reach to the kept ones, one by one and
  parents first, and the state is stored after them: an error that ends this
  anywhere leaves complete contexts that nothing holds, and the next step drops
  the rest. A full-context prediction that is not cached has a pool of its own,
  which goes with it. Semantic predicates are only evaluated in such a
  prediction or between steps, so one whose code parses with the same grammar
  builds states of the shared caches in no other step's way.

  Before, both caches shared one pool that kept every context and every merge,
  and each state kept the index its configurations were found by while it was
  built. 554 Dart files of the Flutter repository, parsed recovering by the
  native parser of a Dart 2 grammar that a SonarQube plugin uses, left 5.8 GB in
  one process: 19.0 million contexts, of which the states held 6.9 million. Now
  they leave 0.7 GB, half of what ANTLR's parser does, with the same trees and
  errors.

  Part of that is how the caches store them. A pool keeps its contexts in two
  `int` arrays, the pairs of return state and parent of all of them in a row and
  where each context's begin, and finds a context by its pairs through a hash
  table of ids. A DFA state keeps its configurations in one `int` array, four
  numbers each (five in a grammar with code), which is its key as well: two sets
  are compared as they are and sorted only where their order differs. As objects
  and maps with keys of their own, the same states and contexts took 2.3 GB. Only
  a parse that holds the lock reads or writes these arrays, or replaces one with a
  larger one. What a parse reads without it, a state's answer, edges and class
  number, is where it was.
- The caches are bounded (`_Caches`), as the Go target's are: at a quarter of the
  largest heap the JVM may have (`Runtime.maxMemory()`, read once, when the
  parser's class is loaded) or 2^23 contexts, whichever they reach first. What
  they take is added up from the sizes of their arrays as they grow, and was 2%
  less than the heap they took on the Dart files. Each parser class has caches and
  a bound of its own, so two in one process can take half the heap. There is no
  option for it; the numbers are `_CACHE_BYTES` and `_CACHE_CONTEXTS`.

  Caches that reach the bound are replaced by empty ones, and freed when no parse
  uses them any more. A prediction ends with the ones it began with. A parse goes
  over to the new ones at its next prediction, and the check before a walk (see
  [Prediction does not depend on earlier
  parses](#prediction-does-not-depend-on-earlier-parses)) then looks at its input
  from the start again. No answer depends on any of this, only the time: the Dart
  files need 0.7 GB, and where they do not fit, each pass over them takes about as
  long as the first, 8 to 10 s instead of 0.3 s. Keeping what the last parses used
  would not change that, as a replacement itself costs 0.5 s there; the rest is
  that each file's own states are gone when it comes round again.

  **What the bound does not promise.** A walk goes through ANTLR's states by which
  it met first, which only means something within one set of caches, so it keeps
  its own to the end. It is what parses input with a syntax error and, in a grammar
  with code, every input. One very large such input can therefore take more than
  the bound, as it does in ANTLR, whose DFA has none. The caches it used are freed
  after it, also where the program keeps the parser, its tree or an exception: a
  walk lets go of them when it ends (`_release`).

  Walks that run at the same time add up. Each keeps the caches it began with, so
  `N` of them can hold up to `N` replaced ones beside the current ones. With the
  Dart grammar made a grammar with code, and 16 threads that parse the files in
  random order, at most 3 were replaced and still in use, and all together took
  some 300 MB more than the bound, whether that was 64, 128 or 256 MB. About 100
  MB of it were states those walks had met themselves, and the rest what other
  parses had left in the same caches. With a heap of 1 GB no parse failed (129 did
  without a bound), with 512 MB 68 of 1,922 ran out of memory (1,985 of 2,307
  without). A program with many threads and a small heap has to leave room for
  that. Replacing the caches only once no walk uses the ones before them was tried:
  fewer sets, but more in them, and in the end more memory. Not built: a walk could
  go over to new caches by copying the states it met first into them, which would
  save at most the other 200 MB there.

  **Not a soft reference.** With one in place of the bound, the JVM would clear the
  caches only when the heap is short. But the parse that then runs out of memory
  is the one that uses them, so they cannot be cleared for it: with a heap of 512
  MB, or of 1 GB with 60% of it taken by other data, the Dart files ended in an
  `OutOfMemoryError`. With a bound of half the heap as well they did not, but that
  gained much only at 2 GB, and a server would lose its caches when idle for long
  (17 minutes with 1 GB free).
- `parse<Rule>WithRecovery(tokens)` recovers as ANTLR's default error
  strategy does, as the TypeScript parser's does, and returns a
  `Recovered<XNode>`: `root`, the tree ANTLR's recovery builds, and
  `errors`, every syntax error ANTLR reports, in order, as `ParseError`s
  without a stack trace. Its error tokens (ANTLR's `ErrorNode`s, a made-up
  `<missing ID>` among them) have `isError` set, and reach a listener's and
  a visitor's `visitErrorNode`. `mergeErrors(recovered)` puts the lexer's
  errors among them, where ANTLR reports them.
- A recovering parse is a first pass, SLL where the rule allows it, and a
  recovery only where that pass fails. The recovery takes the LL pass's
  place: until its first error it parses as the LL pass would, and where it
  finds none it returns that pass's tree. Its expected-token sets are bit
  sets over token types, as a set's error message lists them in type order.
  Where a prediction fails, the replay's fallback (ANTLR's
  `getAltThatFinishedDecisionEntryRule` over the configurations a DFA built
  by this parse alone holds) depends only on the decision and the edges the
  replay took from the start state, precedences and tokens; a cache under
  the DFAs' lock keeps it by them (at most 4,096 answers), so a later parse
  that fails the same way reads it instead of building the configurations
  again.
- Exceptions that stop a parse (`_Stop`, and the replay's) carry no stack
  trace, so a failed SLL first pass costs no more than in TypeScript.
- The tables are strings decoded when the class loads, as the lexer's are;
  the token sets are tables by token type.
- `LITERAL_NAMES` and the token names in error messages hold literal names
  as ANTLR's Java code holds them (`atn.LiteralNameUTF16`, see "Token types"
  under [Compatibility with ANTLR](#compatibility-with-antlr)): `'\n'` is a
  backslash and an `n`, as ANTLR's error messages show it, and `'é'` is
  `'\u00E9'`. `differential/java/Literals.g4` checks them.

ANTLR's Java runtime reports errors and recovers as its JavaScript one does
(a loop's sync copies the expected set, so the Python runtime's leak is not
there), but for four things, which galop's Java parser follows:

- The expected tokens of a "mismatched input" error can differ. The Java
  runtime's `DefaultErrorStrategy` has two fields the JavaScript and Python
  ones do not, `nextTokensState` and `nextTokensContext`. A sync that passes
  only because the rule can end there (the state's next tokens hold
  EPSILON, not the current token) notes its state and context, unless one
  is noted already; a sync whose state's rule can match the current token
  next forgets them; in error recovery mode, sync does neither. When
  `recoverInline` can neither delete nor insert a token, the
  `InputMismatchException` it throws expects what can follow the noted
  state in the noted context, rather than what can follow the current
  state. So for one input the Java runtime's message can name a larger set
  than the JavaScript one's: with `s : e ';' ; e : ID ('+' ID)* ;`, the
  input `a b` is `mismatched input 'b' expecting {';', '+'}` in Java, as
  the loop's sync in `e` noted its state, and `expecting ';'` in
  JavaScript. The generated code syncs twice before the first iteration of a
  `+` loop over several alternatives, once for the loop and once for the
  block, so where the first sync deletes a token, the second forgets the noted
  state (`differential/java/PlusLoops.g4`). galop's replay and recovery note
  and forget as the Java runtime does, and keep the call stack the context
  stands for.
- The token single-token insertion makes up is named by the vocabulary's
  display name, as error messages name tokens (`<missing ID>`); the
  JavaScript runtime reads its literal names alone (`<missing null>` for a
  token without one).
- Writing a "no viable alternative" message reads the tokens up to the
  offending one (`BufferedTokenStream.getText(start, stop)` syncs to
  `stop`), where the JavaScript runtime's lexes the whole input first, so
  the Java runtime reports a lexer error past that token after the syntax
  error, not before it.
- A failed precedence predicate reads `rule e failed predicate:
  {precpred(_ctx, 2)}?`.

ANTLR's Java runtime lexes as its Python one does, and so does galop's Java
lexer: it reads code points (`CharStreams.fromString`, a lone surrogate a
code point of its own), and a token recognition error escapes newlines,
carriage returns and tabs in the text it shows (`Lexer.getErrorDisplay`).

It is checked against ANTLR 4.13.1's Java lexers and parsers on ANTLR's
Java runtime (4.13.2, from Maven) by `//differential/java`, with
rules_java's JDK: the lexers of the corpus grammars and the test grammars on
galop-sample's sentences and mutants of them, the lexer grammars on their
inputs, and `gala.g4` on the GALA corpus; the parsers on the grammars the
TypeScript parsers are checked on, the split grammars and the GALA corpus
included: the tree, the first error (against a parse with fresh DFAs, as in
a fresh process), the tree and every error of `parse<Rule>WithRecovery`
on every input (where ANTLR reports an error, against a parse with fresh
DFAs), and every getter, label, walk event and visit
of the typed API, on the recovered trees too (see the
[differential README](../differential/README.md)).
`differential/java/Globals.g4` names its tokens like the types the classes
use and its rules like `Node`'s methods.

### The Java antlr flavor

`-Dlanguage=Java -Dflavor=antlr` writes, for code that uses the lexer,
parser, contexts, listener and visitor ANTLR 4.13's Java target generates on
ANTLR's Java runtime, `<base>GalopLexer.java` (`lexgen/emit_java.gala`) and
`<base>GalopParser.java` (`java/antlr_emit.gala`, `java/antlr_runtime.gala`):
`CalcGalopLexer` and `CalcGalopParser` for `grammar Calc;`, and for `lexer
grammar CalcLexer;` and `parser grammar CalcParser;`. The parser is the
TypeScript flavor's (see [the TypeScript antlr
flavor](#the-typescript-antlr-flavor)) in Java, with what Java's runtime and
generated code make different.

```mermaid
flowchart LR
    G[grammar.g4] --> A["ANTLR: CalcParser.java,<br/>CalcListener.java, CalcVisitor.java"]
    G --> L[galop: CalcGalopLexer.java]
    G --> P[galop: CalcGalopParser.java]
    A -->|"context classes, ATN, names"| P
    L -->|tokens| S[CommonTokenStream] --> P
    P -->|"ANTLR's contexts"| W["the program's listeners<br/>and visitors"]
```

- **The lexer** is a public subclass of the runtime's `Lexer` that overrides
  `nextToken`, with what ANTLR's lexer class declares: a `public static
  final int` per token type, channel (but the first two) and mode (but the
  first), named as ANTLR names them (a Java keyword gets a trailing
  underscore), `channelNames`, `modeNames`, `ruleNames`, `VOCABULARY`, the
  deprecated `tokenNames`, and their getters. It runs the native Java
  lexer's DFA and, past the DFA's rule-call depth, its ATN simulator; the
  two classes share that code (`javaMatchTemplate`, `javaHelpersTemplate`).
- **Lexer code and a superclass.** The lexer of a grammar with embedded
  actions, predicates or named actions, or of a lexer grammar with the
  `superClass` option, has the shape of ANTLR's Java lexer class
  (`lexgen/code_java.gala`): the grammar's code in `action`, `sempred` and
  a method per rule, its `@lexer::members` in the class, its
  `@lexer::header` before the imports, and `extends Base`. It has no
  `nextToken`: the runtime's `Lexer.nextToken`, or the superclass's
  override, calls `_interp.match`, and `_interp` is a `_GalopSimulator`,
  a `LexerATNSimulator` whose `match` runs the DFA, evaluates the
  predicates and runs the token's commands and actions on the lexer as
  ANTLR's simulator does (see
  [a lexer's superclass](#a-lexers-superclass)). The lexer without code
  keeps its own `nextToken`, and its speed.
- It reads the stream's code points through `LA` and `consume`, as ANTLR's
  lexer does, so a stream that overrides `LA` (to match case insensitively, say)
  or `consume` works unchanged. It reads them once per stream, when the stream or its size
  changes, so the stream must support `seek` and `size`, as the runtime's
  `CharStreams` do; an `UnbufferedCharStream` does not.
- Lines and columns live in `_interp`, a `LexerATNSimulator` with no ATN
  that only counts, as the TypeScript flavor's does. `getATN` returns null,
  and the class declares none of ANTLR's ATN fields (`_serializedATN`,
  `_ATN`, `_decisionToDFA`, `_sharedContextCache`): code that reads them
  from the lexer class reads them from ANTLR's parser class instead.
- The lexer counts lines at `\n` itself, as ANTLR's simulator does. An
  interpreter set with `setInterpreter` in place of the lexer's own (one
  whose class is not exactly `LexerATNSimulator`), such as a subclass whose
  `consume` also counts a lone `\r` as a line break, as some projects'
  lexers set, counts the lines, as in ANTLR's lexer: the lexer still
  matches with its DFA, then sets the interpreter's line and column to the
  token's start and calls its `consume` once for each code point of the
  token, as ANTLR's simulator does while it matches, so the token's line
  and column, and the next token's, are the interpreter's. A lexer whose
  interpreter is its own pays one class comparison per token. A lexer with
  code keeps its `_GalopSimulator`: `getInterpreter()`, which the runtime's
  `nextToken`, `getLine` and `recover` call, returns it after copying in
  the replacement's line and column, and it counts through the
  replacement's `consume`. **Difference:** so in a lexer with code
  `getInterpreter()` returns galop's simulator, not the one set, though
  `_interp` holds the one set. `TokensTest.java` and `ActionsTest.java`
  compare every token's line and column with ANTLR's lexer's with such an
  interpreter (`CrLines`), on every input and on the input with its line
  feeds turned into carriage returns, for lexers with and without code and
  with a superclass.
- A token recognition error is the runtime's `LexerNoViableAltException`,
  reported to the lexer's error listeners with ANTLR's message and position,
  and the lexer skips what ANTLR's skips (`Lexer.recover`); a `popMode` with
  no saved mode throws `EmptyStackException`, as in ANTLR.
- **The parser** is a public subclass of the runtime's `Parser`, not of
  ANTLR's `CalcParser`: ANTLR's Java target makes every rule method `public
  final`. It declares what `CalcParser` declares, reading it from there:
  the token and `RULE_` constants, `ruleNames`, `VOCABULARY`, the deprecated
  `tokenNames`, `_serializedATN` and `_ATN`, and their getters; and a rule
  method per rule, `public final CalcParser.ExprContext expr()`, which
  returns `_galopParse(this, rule)`. The contexts are ANTLR's classes, made
  with their constructors (`new CalcParser.ExprContext(parent,
  invokingState)`, `new CalcParser.MulContext(ctx)` for a labeled
  alternative); labels are set through reflection on their public fields,
  each class's fields looked up once. The native parser's code, in the same
  class, is not public.
- The build is the TypeScript flavor's: the direct build for a parse without
  errors, parse listeners or overridden tree-building methods; the replay
  through the parser's `enterRule`, `enterOuterAlt`, `exitRule` and
  left-recursion methods otherwise; errors to the error listeners where
  ANTLR reports them, with ANTLR's exceptions and state numbers; and
  `BailErrorStrategy` through the parser's own strategy. Two things are
  Java's own: once a rule has matched EOF (`Parser.matchedEOF`), `exitRule`
  makes EOF the stop token of every context it ends, and the build sets that
  field as `match` and a set match do; and the `InputMismatchException` of
  a failed match after a sync noted a state is in the noted state and
  context (`DefaultErrorStrategy.nextTokensState` and
  `nextTokensContext`), which the recovering walk records.
- **Building as it parses.** Where the direct build applies (no lexer
  errors, no parse listeners, the runtime's own tree-building methods, and
  `getBuildParseTree()`), the native parse makes the contexts itself as it
  finishes each node (`_Fuse`), rather than leaving arrays for a build
  afterwards: a context gets its children, labels, start and stop tokens
  when its node ends, and its parent and invoking state when its parent's
  does; a left-recursive node whose first child is a node of its rule takes
  that child's context as its first child, as `pushNewRecursionContext`
  does. A retry of one item (see [Why a retry of one item is
  exact](#why-a-retry-of-one-item-is-exact)) drops what the failed item
  built; where the parse has already matched EOF, it gives up the first
  pass instead, since `matchedEOF` cannot be taken back. Where the first pass
  fails, its contexts are dropped: under `BailErrorStrategy` the LL pass
  builds them again, and with the default strategy the recovering walk
  runs at once, since it parses as the LL pass would until the first error.
- **Replaying without the stream's walks.** The replay of a parse without
  syntax or lexer errors, by a parser with the runtime's own tree-building
  methods, on a `CommonTokenStream` or `BufferedTokenStream` (the classes
  themselves, not subclasses), knows which token each of `LT(1)`, `LT(-1)`
  and `consume` gives: the stream holds every token, and the parse's
  tokens are its default-channel ones, in order. It does what
  `enterRule` and `exitRule` do itself, with those tokens as the start and
  stop tokens, calling the parser's `triggerEnterRuleEvent` and
  `triggerExitRuleEvent`, and moves the stream past each token with `seek`
  to the next one's index, where `consume` reaches the same position by
  walking the off-channel tokens between them. A parse listener sees the
  contexts, the parser's state and the stream's position as `consume`
  leaves them. The left-recursion methods, and every replay with an error,
  still go through the parser's methods.
- The native parse's node arrays, and the recovering walk's, are kept per
  thread (`_Buffers`) and reused by the next parse on that thread; a parse
  allocates its tokens and contexts and little else. Arrays that grew past
  `_KEPT_NODES` are not kept, but their sizes are: the thread's next parse
  makes its arrays that large (an eighth more) at once, instead of doubling
  them from 64 again, and `_Fuse` sizes its contexts the same way. The token stream is
  read into an array once, without swapping the lexer's error listeners
  where it has none.
- The classes declare the grammar's tokens, channels and modes as ANTLR
  names them, so a token named `Math` or `Arrays` is a field that hides the
  class of that name: the flavor's code writes the classes it calls static
  members of with their packages (`java.util.Arrays.copyOf`,
  `javaQualify` in `java/`), the grammar's lexer code included, outside its
  comments and string and character literals. A token's name starts with an upper-case letter, so
  none hides `java` or `org`; a lexer mode or channel named `java` or `org`
  does, and the lexer class does not compile.
- A grammar whose parser rules have code (actions, predicates, arguments,
  return values, locals, `@init`, `@after`) gets `CalcGalopParser extends
  CalcParser`, ANTLR's parser unchanged, with the rules in its comment, as
  the Python and TypeScript antlr flavors do: ANTLR's parser runs the code,
  on the runtime's contexts that the flavor's callers and the code expect.
  So the parser of such a grammar is ANTLR's, at ANTLR's speed, and only
  its lexer is galop's. It is the flavor's design, not a shortfall, and
  `-check` reports nothing for it. `code_parser_antlr_test` checks it on
  `differential/java/Code.g4`, the TypeScript check's `Code.g4` with its
  code in Java, whose lexer has code too: galop's lexer in front of the
  class against ANTLR's lexer and parser, as below.

`//differential/java`'s lexer tests check the lexer beside the native lexer
(`TokensTest.java`): on every input, the same tokens as ANTLR's lexer
(type, channel, text, start and stop index, line and column, through EOF),
the same errors after the same tokens, and one lexer instance reused through
`setInputStream`; and the same constants, names, vocabulary and grammar file
name. `ActionsTest.java` checks the lexers of grammars with code, with and
without a superclass, against ANTLR's (see the two sections above); their
classes compile with `javac -Xlint:all -Werror` once ANTLR's
`@SuppressWarnings` is taken off, the grammar's code included.
`<grammar>_parser_antlr_test` checks the lexer and parser against
ANTLR's lexer, parser, listener and visitor on the inputs and grammars of
the native parser's test (`AntlrParserTest.java`), as the TypeScript
flavor's test does: parse listener events with the lexer's and parser's
errors among them, every context, `toStringTree`, the grammar's listener
walked and visitor visiting, the stream's position, the parser's state and
its count of syntax errors; the same without a parse listener; and with
`BailErrorStrategy`; and that the class declares `CalcParser`'s public
static fields, with the same values, and its public methods. One of them,
`javacode_parser_antlr_test`, has a lexer with code and a superclass
(`JavaCodeLexer.g4`), whose tokens the parser reads.

**Differences** from ANTLR's Java parser:

- A program declares the parser as `CalcGalopParser` (or the runtime's
  `Parser`), not `CalcParser`, which it does not extend. A program that
  subclasses `CalcParser` to override its methods keeps ANTLR's parser.
- The Python and TypeScript flavors' differences hold: the parser's state
  between errors, LL prediction where the parser is in SLL mode, the
  lexer's errors recorded while the stream fills (and reported where
  ANTLR's stream would read the token after them), the temporary field of a
  list label's set match (`_tset<n>`) left unset, and nothing for parse
  listeners under `BailErrorStrategy` when a parse fails.
- The error strategy is the TypeScript flavor's: a rule method recovers as
  ANTLR's `DefaultErrorStrategy` does whatever `getErrorHandler()` is, so a
  strategy of the program's own, a subclass of `DefaultErrorStrategy`
  included, is never called; under `BailErrorStrategy`, or a subclass, only
  its `recover` (after a failed prediction or predicate, which the parse
  reports itself) or its `recoverInline` (after a failed match) is. A
  grammar with code in its parser rules gets ANTLR's parser, which calls the
  strategy as ANTLR's does. `ApiTest.java` pins both.
- **Several rule calls on one parser** go on in the error recovery state the
  last one ended in, as in the Python flavor. `DefaultErrorStrategy`'s fields
  are protected, so the parser keeps them itself, for each strategy it has had
  (`_Kept`), and clears them in `reset()`, which `setTokenStream` calls. What it
  keeps for a strategy goes when the program no longer has that strategy. Two
  differences from ANTLR follow:
  - `strategy.inErrorRecoveryMode(parser)` is false after such a parse, where
    ANTLR's strategy says true.
  - The strategy also remembers the context a sync noted (`nextTokensState`,
    `nextTokensContext`), which neither a later call nor `reset()` clears.
    galop carries over what a parse with errors noted, but a parse without
    errors does not track it. After a valid call, the expected tokens in the
    message of a later call's error can differ from ANTLR's, or only the
    exception's state and context. `CallsTest.java` pins the inputs: 4 of the
    19,531 of up to 6 tokens where one rule is called three times (the
    exception's state), and 8 of 3,906 where another rule is called between
    (the message).
- The parser's interpreter (`getInterpreter()`) has DFAs of its own, which
  only the error strategy reads; galop's prediction fills neither them nor
  `CalcParser`'s.
- **The token stream is read to EOF before the parse.** A rule method fills
  the stream (`BufferedTokenStream.fill`) and parses what it holds, where
  ANTLR's parser reads tokens only as far as its parse and its prediction
  look ahead. It then leaves the stream as ANTLR's parse leaves it (see
  [Where the antlr flavors leave the token stream](#where-the-antlr-flavors-leave-the-token-stream)),
  so `getTokens()` and `size()` are ANTLR's, and an exception the token
  source throws comes where ANTLR's parse would meet it. Two differences
  remain: the token source is still asked for every token, past where
  ANTLR's parse stops, and until the stream has read the rest back its
  `getTokenSource()` is galop's, which hands the rest out. `ApiTest.java`
  pins this.

### The Rust target

`-Dlanguage=Rust` (`rust/`, and `lexgen/native_rust.gala` for the lexer)
writes the native flavor only: ANTLR has no maintained Rust runtime to build
an `antlr` flavor on. It comes in stages, each checked against ANTLR's Go
runtime (the reference the other native targets share) before the next: the
lexer (done), the native parser with its tree, typed API, listener and
visitor (done; see [The Rust parser](#the-rust-parser)), error recovery
(done, in the same section), code in grammars (done; see [Lexer code in the
Rust target](#lexer-code-in-the-rust-target) and [Parser code in the Rust
target](#parser-code-in-the-rust-target)) and the prediction speedups of
the Go target (done; see [The Rust parser](#the-rust-parser)), each with a
performance gate from the start.

```mermaid
flowchart LR
    G[grammar .g4] --> L[lexgen: DFA and lexer ATN]
    L --> LX["&lt;grammar&gt;_lexer.rs: lex(src) → Tokens"]
    G --> A[analysis: lookahead plans, ATN tables]
    A --> PX["&lt;grammar&gt;_parser.rs: parse_&lt;rule&gt;(src) → Tree"]
    PX -- "use super::&lt;grammar&gt;_lexer" --> LX
    LX --> C["the user's crate: mod, include! or a Bazel rust_library"]
    PX --> C
```

**The module.** A lexer or combined grammar gets one file,
`<grammar>_lexer.rs`: the grammar's name in lower case and `_lexer`,
without a lexer grammar's own trailing `Lexer` (`calc_lexer.rs` for
`grammar Calc;` and for `lexer grammar CalcLexer;`), as ANTLR's Go target
names its lexer file. It needs only `std`, so there is no runtime crate to
version alongside it. A Rust module's path is where the crate declares it,
so `-package` does not apply; the usage text says the Rust target ignores
it. The file has no inner attributes (`#![...]`) and no `//!` comments, so
a crate can use it in any of three ways:

- check it in and declare it, `pub mod calc_lexer;`;
- generate it from a `build.rs` into `OUT_DIR` and include it,
  `pub mod calc_lexer { include!(concat!(env!("OUT_DIR"), "/calc_lexer.rs")); }`;
- with Bazel and rules_rust, make it a crate of its own: a `rust_library`
  whose `crate_root` is the genrule's output (as `//differential/rust`
  does).

In a library the module is `pub`, and every item it declares is used. A
binary that uses part of the API declares it `#[allow(dead_code)] mod
calc_lexer;`, as for any generated module.

**The API.** Names follow ANTLR's where ANTLR has them:

- `pub mod token` holds a `pub const NAME: i32` per token type, numbered as
  ANTLR numbers them, `EOF` (-1) first, a literal's text in a comment;
  `pub mod channel` holds `DEFAULT_CHANNEL`, `HIDDEN_CHANNEL` and the
  `channels {}` names from 2; `pub mod mode` holds `DEFAULT_MODE` and the
  other modes, as `usize`. Grammar names keep their case
  (`#[allow(non_upper_case_globals)]`); one that is a Rust keyword, or a
  channel named `DEFAULT_CHANNEL` or `HIDDEN_CHANNEL`, gets a trailing `_`
  (`Self_`, `type_`).
- `LITERAL_NAMES` and `SYMBOLIC_NAMES` are `[&str; N]` indexed by type, as
  ANTLR's Go lexer lists them, and `token_name(kind) -> &'static str` is how
  ANTLR names a type in messages: its literal name, else its symbolic name,
  `<EOF>` for EOF and `<INVALID>` for a type the grammar does not define. As
  the native Python module does, the module declares every token type of
  the grammar, the parser's `tokens {}` names included, since the parser
  will share them: ANTLR's Go lexer has no names past its own types.
- `lex(src: &str) -> Tokens<'_>` lexes from line 1, column 0, in the default
  mode, going on past errors; `lex_with(src, opts)` takes `LexOptions`: the
  line and column the text starts at (text cut from a larger input), the
  mode to start in (it panics on a mode the lexer does not have), and
  `stop_at_error`.
- `Tokens` holds `src`, `tokens` (the default-channel tokens, ending with
  EOF), `hidden` (the other channels' tokens, each a `HiddenToken` with its
  `channel` and `next`, the index of the default-channel token after it),
  `errors` and `stopped`. `text(i)`, `hidden_text(i)` and
  `hidden_before(i)` (the comments in front of token `i`, by binary search)
  read them.
- A `Token` is 20 bytes, `Copy`: `kind`, the byte span `start..end` of its
  text (`span()`, and `text(src)`, `<EOF>` for an empty EOF), and the
  `line` (from 1) and `column` (in code points, from 0) ANTLR gives it.
- A `LexError` has a `kind` (`LexErrorKind`), the `line` and `column`, the
  `message` and `token_index`, the index in `tokens` of the token a parser
  reads when ANTLR reports it. `Display` writes ANTLR's console line,
  `line L:C message`, and it is a `std::error::Error`.

A `more` token that runs into the end of the input becomes ANTLR's EOF token
with that token's text, as in every target. A token recognition error has
ANTLR's Go runtime's message (`token recognition error at: '...'`, the text
not escaped), and lexing goes on past it exactly as ANTLR's lexer does,
unless `stop_at_error` is set: then the tokens end with an EOF where it
starts, it is the only error, and `stopped` is set. A token whose `popMode`
finds no saved mode, where ANTLR's lexer panics with "Empty Stack", ends
lexing with a located `PopModeWithNoSavedMode` error (`popMode with no
saved mode at: '<text>'`), an EOF where the token starts and `stopped` set,
as the Go native lexer does: a panic on input text is no way to report it.

**Positions are `u32`.** A token's offsets, line and column are `u32`s, so
a `Token` is 20 bytes rather than 32 on a 64-bit machine, which halves the
memory a large input's tokens take. An input whose positions could pass
`u32::MAX` must never get wrong positions or a panic: `lex_with` checks,
before lexing, that the input's length in bytes plus the larger of the
starting line and column is at most `u32::MAX` (every offset, line and
column the lexer reaches is at most that), and otherwise lexes nothing:
`errors` holds one located `InputTooLarge` error (`input too large: N bytes
from line L, column C pass the tokens' 32-bit positions`) at the start, the
tokens are an EOF there, and `stopped` is set. Positions inside the lexer
are `usize`, so the check holds on 32-bit targets too. The API test builds
the boundary cheaply: two bytes from line `u32::MAX - 2` lex, the last EOF
on line `u32::MAX`; from line `u32::MAX - 1` they are `InputTooLarge`, and
the same for the column.

**What is frozen.** The API above is the 1.0 contract, and Rust makes
adding to a type a breaking change unless the type says otherwise:

- `Token` and `HiddenToken` are plain `Copy` structs with `pub` fields, and
  frozen: a token is its type, span and position, and a hidden token that
  and its channel and place. What later stages add (a parser's view of a
  token, texts that lexer actions set) goes in `Tokens`, not in a token, so
  a program can build and match tokens freely.
- `LexErrorKind` is `#[non_exhaustive]`: lexer code adds kinds of error
  (and the parser's error enums will be too).
- `LexError`, `Tokens` and `LexOptions` are `#[non_exhaustive]` structs
  with `pub` fields: a program reads every field, but only the lexer makes
  one, so a later field (an error's byte offset, the texts lexer actions
  set, a new option) is not a breaking change. `LexOptions` has `Default`
  and `#[must_use]` setters (`LexOptions::default().line(3).stop_at_error(true)`),
  so a program never needs its fields to make one.

`#[non_exhaustive]` binds only other crates, and the generated module is in
the program's own crate, so there rustc does not stop a struct literal or a
`match` without a wildcard arm. The promise covers programs that make
`LexOptions` with `Default` and its setters and match `LexErrorKind` with a
`_` arm; one that does otherwise may need a change when a later release
adds a field or a kind. A program that keeps the lexer in a crate of its own
(the Bazel way above) gets the compiler's check.

**Toolchain.** The code is edition 2021, and its minimum supported Rust
version is 1.70 (June 2023): it needs nothing newer, and CI builds every
lexer `//differential/rust` generates, and the API test, with Cargo and
Rust 1.70 (`.github/scripts/rust-msrv.sh`), each lexer included into a
module of one crate. Raising it will be a breaking change in the CHANGELOG.
Bazel builds the lexers with the latest stable Rust (1.101 in
`MODULE.bazel`), where `cargo clippy` at its default lint level passes with
no warning (`rust_clippy` targets, which rules_rust builds with
`-Dwarnings`, so `bazel test //...` fails on a lint), both in a library that
declares the modules `pub` (`<name>_clippy`) and in a binary that declares
them privately (`<name>_private_clippy`, `mod calc_lexer;` with
`#[allow(dead_code)]`): Clippy exempts a crate's exported API from some
lints (`enum_variant_names`, `wrong_self_convention`), which only the
binary meets. And `rustfmt` leaves
each file unchanged (each lexer's test runs `rustfmt --check`): the emitter
writes the code as rustfmt lays it out, arrays included
(`lexgen.RustArray`: on one line when the elements take at most 60 columns,
on the next when only that fits, else one element to a line, or packed into
lines of at most 99 columns when every element takes at most 10). Strings
escape every code point outside printable ASCII (`\u{202e}`), so no text
direction control reaches the source.

**No `unsafe`, no lock.** The tables are `static` arrays read in place;
there is nothing to decode when the program starts. A lexer with rules past
the DFA's rule-call depth matches them on the lexer ATN at run time (as the
other targets do), filling a DFA as the input meets it: that DFA is
per thread (`thread_local!` with a `RefCell`; in a lexer with code, a
`Cell` the match takes the DFA out of while it runs, so that code that
lexes on the same thread gets a DFA of its own rather than a panic), so
lexing takes no lock and any number of threads may lex at once; a thread's
DFA grows with the input it has met. The generated code has no `unsafe`
block (a unit test checks it).

**What the target rejects.** The lexer runs its code (below), and so does
the parser (see [Parser code in the Rust
target](#parser-code-in-the-rust-target)), but for what a grammar with code
in its parser rules names of ANTLR's runtime or leaves untyped, which is
error 505 from `-check` too. In a grammar without code in its parser
rules, the parser's named actions (`@members`, `@header`) are left out, as
by the native Go, Python and TypeScript parsers: they hold code for ANTLR's
parser class, which that parser does not have (see [Named actions in
parsers](#named-actions-in-parsers)). A parser grammar needs the `tokenVocab`
option, naming the lexer grammar whose module its parser reads (error 505
otherwise), and names the parser module would declare twice are error 505
(below).

**Differences** from ANTLR's Go lexer, each covered by a test:

- Spans are byte offsets into the `&str`, so `&src[t.span()]` is a token's
  text, where ANTLR's start and stop are code-point indexes; lines and
  columns count code points as ANTLR's do. The differential test checks
  that each span, as code points, is ANTLR's.
- The input is a `&str`, valid UTF-8 by construction, where ANTLR's Go
  input stream reads an invalid byte as U+FFFD. The differential test
  leaves out inputs that are not valid UTF-8.
- `popMode` with no saved mode and input too large for `u32` positions are
  located errors that stop lexing (above); ANTLR's lexer panics on the
  first and has no second.
- The vocabulary holds the parser's `tokens {}` names past ANTLR's lexer's
  types (above).

It is checked against ANTLR 4.13.1's Go lexers on ANTLR's Go runtime by
`//differential/rust` (`rustlex.Check`, over a `dump` program per lexer):
the lexers of the corpus grammars and the test grammars on galop-sample's
sentences, the sentences joined, and mutants of them, the lexer grammars on
their inputs, and `gala.g4` on the GALA corpus: every token (type, channel,
text, line, column, span), every error with its message, position and token
index, the vocabulary and `token_name`, and against the same run, lexing
that stops at the first error and lexing from line 3, column 4.
`api_test.rs` checks what ANTLR's lexer has no counterpart for.
`//differential/rust:perfgate` is the Rust performance gate, against ANTLR's
Go lexers and parsers (see [FUZZ_AND_PERF](FUZZ_AND_PERF.md#the-rust-gate)).

#### Lexer code in the Rust target

The Rust lexer of a grammar with lexer code (embedded actions and
predicates in lexer rules, the lexer's named actions, or a lexer grammar's
`superClass`) runs it, as the other native lexers do (see [actions and
predicates in lexer rules](#actions-and-predicates-in-lexer-rules) and [a
lexer's superclass](#a-lexers-superclass)); a grammar without any is
generated byte for byte as before. ANTLR has no Rust target, so the layout
is galop's, modelled on ANTLR's Go target, whose `@lexer::structmembers`
it takes too:

- **The `Lexer`.** The module has `pub struct Lexer<'src>`, which derives
  `Default`: a private field with the token loop's state, then the
  `@lexer::structmembers`, pasted as its fields (`pub log: Vec<String>,`).
  `Lexer::new()` makes one with every field's `Default`, so each field's
  type implements `Default`; a field that needs another first value gets it
  from its type's `Default`, or from the superclass's. `lex(src)` and
  `lex_with(src, opts)` lex with a new `Lexer`; a program that wants what
  the fields keep makes one and calls its `lex`/`lex_with`, which lex one
  input at a time, each from `opts.mode` with no saved modes, the fields as
  the code left them. A `Lexer<'src>` keeps a borrow of the input it lexes,
  as the members read it, so the inputs one `Lexer` lexes live as long as
  it does; a program whose inputs live shorter makes a `Lexer` per input
  and carries what it keeps from one to the next itself.
- **The named actions.** `@lexer::header` follows the module's `use` lines
  (`Cow`, `fmt` and `Range`, which it does not import again);
  `@lexer::members` ends the module, at its top level, as Go's are: free
  functions, types, and `impl<'a> Lexer<'a> { ... }` blocks for methods on
  the lexer. The module's own private names are generic ones (`Pos`,
  `Match`, `Config`, `Sim`, `part`, `accept`, `match_atn`, `SKIP`, `MORE`,
  ...) that the members do not declare again, as in a Rust module, while
  the `Lexer`'s own private methods start with `galop_`, as the Go
  lexer's members do. In a lexer grammar the unscoped `@header` and
  `@members` are the lexer's, and in a combined grammar they reach its
  lexer too, as in ANTLR and the Go and Java native lexers: a combined
  grammar whose unscoped named actions hold another language's code is
  generated with that code in its Rust lexer, which then does not build.
- **How the code borrows the lexer.** Each embedded action is an arm of
  `fn action(&mut self, rule_index: usize, action_index: usize)`, each
  predicate (an expression) an arm of `fn sempred(&mut self, rule_index:
  usize, pred_index: usize) -> bool`, matched on (rule, index), numbered as
  ANTLR numbers them; ANTLR's targets have a method per rule, which in Rust
  would only add names. Both take the lexer as `&mut self`, as ANTLR's
  predicates may change the lexer too, so the code reads and changes the
  fields and calls the members through `self` (`self.depth += 1`,
  `self.set_type(token::BANG)`). `text()` borrows the lexer: an action
  that changes the lexer with it copies it first
  (`self.set_text(self.text().to_lowercase())`, which two-phase borrows
  allow, as they allow `self.log.push(note(self, "tag"))`).
- **The members** are those of the table in [actions and predicates in
  lexer rules](#actions-and-predicates-in-lexer-rules), named in Rust's
  style. Token types and channels are `i32`, modes `usize`, as the module's
  constants are; lines and columns `u32`, as a `Token`'s are; code-point
  indexes `usize`. `input()` is a `CharStream` at the input position:
  `la(i)` (`i: isize`, `token::EOF` past either end), `index()`, `size()`
  and `text(start, stop)`, the code points `start` through `stop` as a
  slice of the source. `set_text("")` sets an empty text, as ANTLR's Java
  lexer does; ANTLR's Go runtime reads an empty text as none set.
- **Texts.** `Tokens` of a lexer with code has `texts` and `hidden_texts`,
  the texts the actions set, each with its token's index, in index order,
  and its `text(i)` and `hidden_text(i)` read them first. So in such a
  module they return `&str` borrowed from the `Tokens`, where a lexer
  without code returns `&'src str`; the parser module reads them either
  way.
- **The superclass.** `superClass = Base` gives the `Lexer` a field `pub
  base: Base` and `Deref`/`DerefMut` to it, so the code and the program
  reach `Base`'s fields and methods as the lexer's (`lexer.count`).
  `Base` implements `Default` and is named as the lexer's module names it
  (`Base` from the `@lexer::header`, `crate::base::Base`). A method that
  needs the lexer's members goes on the `Lexer`, in `@lexer::members`.
- **Writing the code.** ANTLR's action lexer, and galop's, reads a quote as
  the start of a character literal, so an action with one lifetime
  (`impl Lexer<'_>`) ends the grammar with error 50. The code elides
  lifetimes where Rust lets it (`fn note(lx: &Lexer, what: &str)`), and
  writes them in pairs where it does not: `impl<'a> Lexer<'a>`, whose two
  quotes the action lexer reads as one literal. The code is pasted as it is
  written, with each line after the first indented to its place, so a
  grammar whose code is laid out as rustfmt lays it out there gets a
  lexer rustfmt leaves unchanged, as `RsActions.g4`'s.

The scan evaluates predicates on the `Lexer` through the same decision
trees as the other targets, and hands an accepted token with embedded
actions to it, which runs them with the input where each was met. The
lexer ATN simulator, when a token needs it, evaluates predicates and notes
the places of embedded actions, and keeps no DFA edge whose closure did
either. ANTLR keeps none whose closure evaluated a predicate, but keeps
those whose closure met an embedded action, with the place where the
action was first met; galop gives each token its own place, as its other
lexers do (see `differential/actions/Actions.g4`). The superclass adds members only: there is no
`emit` or token loop to override, and the input has no `seek`.

`rsactions_test` checks the lexer of `differential/rust/RsActions.g4`, the
rules of `differential/actions/Actions.g4` with its Go code written in
Rust, against ANTLR's Go lexer of `Actions.g4`, on its inputs and mutants
of them: the tokens (their texts ANTLR's, set or not), the errors, and the
log the actions write, in the same format (`rustlex`'s `-code`). It
generates the lexer with `-DlexerDepth=2`, so that the recursive fragment
is matched on the ATN; `rsactions_superclass_test` generates it with its
superclass, at the default depth. The code may read the line and column,
so lexing from line 3, column 4 is not compared with the shifted run there.
`code_api_test.rs` checks a `Lexer` that lexes two inputs and keeps its
fields, the texts the actions set, the superclass the `Lexer` derefs to,
and `popMode` with no saved mode from an action. The differences from
ANTLR's lexer are those of the other targets (see [actions and predicates
in lexer rules](#actions-and-predicates-in-lexer-rules)).

#### The Rust parser

A combined grammar, or a parser grammar with the `tokenVocab` option, also
gets `<grammar>_parser.rs`, named as the lexer module is (`calc_parser.rs`
for `grammar Calc;` and for `parser grammar CalcParser;`). It reads its
lexer as `use super::calc_lexer::...`, so a crate declares the two modules
side by side, by any of the three ways above. Like the lexer it needs only
`std`, has no `unsafe` code and no inner attributes, and is laid out as
rustfmt lays it out and passes Clippy with no warning.

**Prediction** is the native Java parser's: decisions galop settled when it
generated the code read the lookahead it computed (one token, a few, or an
automaton over several), and the others run ANTLR's adaptive prediction
over the parser ATN's tables. As the Java parser does, an entry whose rule
the analysis marks for it parses first with SLL prediction alone, and only
where that fails again from the first token with full-context prediction. Its caches (prediction contexts, a DFA per decision,
the full-context automata) are per thread, a `thread_local!` with a
`RefCell` that a parse borrows for its whole run, as the lexer's DFA is: no
lock, any number of threads may parse at once, and a thread's DFAs grow
with the input it meets.

Three things make it faster without changing an answer:

- **The SLL pass reads bracketed groups**, as the Go native parser's first
  pass does (see [Bracket abstraction](#bracket-abstraction)): where the
  analysis found bracket families (`gala.g4`'s `( … )`, `[ … ]` and
  `{ … }`), the pass pairs the input's brackets, and prediction reads an
  opener with its closer and everything between as one symbol, a DFA edge
  of its own after the tokens' edges, which moves a configuration from the
  opener's transition to the states after the closer (the tables `BRACKET`,
  `BRACKET_CLOSER` and `AFTER`). Where the brackets do not all pair, the
  pass reads tokens. Groups over-approximate the tokens, so a pass that
  parses the whole input has built the LL tree, by the argument in [Why the
  first pass is exact](#why-the-first-pass-is-exact); one that fails is
  followed by an SLL pass over tokens alone, then the LL pass. On every
  third file of the GALA corpus a fresh thread's SLL DFAs end with 3,090
  states instead of 10,451; 15 of the 240 files fall back to tokens, and 9
  of those to the LL pass.
- **Its hash tables hash with FxHash** (`FastHash`), the hash rustc keeps
  its own tables with, in place of std's SipHash: the keys are the
  parser's own small integers, and SipHash took most of a prediction's
  time. FxHash is not built to resist keys chosen to collide; the keys are
  states, alternatives and context ids, which input chooses only through
  the grammar's ATN. Contexts are found without allocating (a singleton by
  its parent and return state), and the conflict checks sort a state's
  configurations instead of building a set per group.
- **A parse works in buffers the thread keeps** (`Pool`): the nodes of a
  pass, the children and labels of the rules being parsed, the call stack
  and the bracket pairs. A pass that succeeds copies its tree out at its
  size, so a tree's vectors are allocated once each and a pass that fails
  allocates none. The pool keeps a buffer only up to `POOL_MAX` (65,536)
  entries, so a thread that once parsed a large input does not keep its
  memory.

**The tree** is flat: a `Tree<'src, R>` owns the tokens and, per node,
its rule, labeled alternative, start and end tokens, and its children as
indexes into one array, nodes and tokens apart by sign. A node is a
`Node<'t>`, a `Copy` handle of a reference to the tree and an index; a
token is a `Terminal<'t>`, the same for a token; a child is a `Child<'t>`,
either. The handles borrow the tree, so the borrow checker keeps them from
outliving it, and there is no `Rc`, `RefCell` or parent pointer to keep
alive: `parent()` reads a table built the first time it is asked for. A
parse makes a few vectors, not an allocation per node.

- `Node` has ANTLR's context's tree methods under Rust names: `rule`,
  `rule_name`, `alt` (the labeled alternative, from 1), `start` and `stop`
  (ANTLR's start and stop tokens: `stop` is `None` before the first token,
  and a rule that matched EOF stops before it), `parent`, `child_count`,
  `child(i)`, `children()` (a double-ended, exact-size iterator), `text`
  (ANTLR's `getText`), `to_string_tree` and `Display` (ANTLR's
  `toStringTree`), and `tokens`. `Terminal` has the token, `kind`, `text`
  (`<EOF>` for EOF, as ANTLR gives it), `line`, `column` and
  `hidden_before` (the comments in front of it). Handles compare and hash
  by identity, so a program can key a map by node.
- Each rule and labeled alternative has a node type, `ExprNode<'t>` for
  rule `expr` and `MulNode<'t>` for a labeled alternative `Mul`: a `Copy`
  newtype of `Node` that derefs to it, with `cast(node)` and the getters
  ANTLR's context has. A rule child is `expr()`, or `expr_all()` (an
  iterator) and `expr(i)` where the rule may occur more than once, in snake
  case, with a trailing `_` for a Rust keyword, a node method
  (`start_()`) or `new`, which Rust keeps for constructors (Clippy's
  `new_ret_no_self`). A getter named like a std trait's method (`not()`,
  `next()`, `add()`) keeps its name and allows Clippy's
  `should_implement_trait` on itself alone: it is the rule's child, which
  takes no operand and cannot be the trait's method, and renaming it would
  part it from the rule's name for a lint that has nothing to fix. The
  conversion prefixes `as_`, `into_`, `to_` and `is_` mostly need
  nothing: a node is `Copy`, which `wrong_self_convention` accepts `self`
  for. Where a name wants another `self` than its method takes, the method
  allows `wrong_self_convention` on itself and keeps the rule's name, for
  the same reason: a node's getter named `from_...` (`from_x()`,
  `from_x_all()`; the lint wants no `self`, as a constructor takes) or
  `to_..._mut` (it wants `&mut self`), and the Parser's attribute getter
  of a rule named `from_...` or `into_...` (`into_x_attrs(&self)`; it wants
  `self` by value). The lint skips a crate's exported API, so it fires
  only where the module is private, as in a binary. `RsNames.g4` covers
  these names, its crate linted with Clippy as a library and as a binary. A label is a getter of its own: the last match for `x=`,
  as ANTLR's field holds it, and every match, in order, for `xs+=`. A
  labeled rule's node type has `typed()`, an enum of its alternatives'
  node types, `#[non_exhaustive]`, which allows Clippy's
  `enum_variant_names`: the variants are named as the grammar names the
  alternatives, and the last as the rule (`Stat::Stat`), which
  ends with the enum's name, so the lint fires on every such enum in a
  private module (and on an alternative named after its rule, `exprAdd`
  in `Expr`), and renaming a variant would part it from the alternative
  it is. For the same reason an enum with a variant Clippy's
  `upper_case_acronyms` takes for an acronym, over 3 capital letters (a
  label `CALL`, as ANTLR's `CALLContext` keeps it), allows that lint too,
  which also skips a crate's exported API.
- Token getters keep ANTLR's names, `ID()` and `ID_all()`, with
  `#[allow(non_snake_case)]` on the impl. Snake case would make them meet
  the rule getters: six corpus grammars have a rule and a token whose
  names differ only in case (FilterQuery's `key` and `KEY`), and `key()`
  for both cannot be. ANTLR's names keep code ported from ANTLR's targets,
  antlr4rust's included, reading the same.
- Each rule has two entries: `parse_expr(src: &str)`, which lexes with the
  lexer module and parses, and `parse_expr_tokens(tokens: Tokens<'_>)`,
  for tokens lexed already (with `lex_with`, say). Both parse from the
  first token, as ANTLR's rule method does, and return `Result<Tree<'_,
  ExprNode<'static>>, ParseError>`: `tree.root()` is an `ExprNode`. The
  tree keeps the tokens, the lexer's errors with them.
- With `-listener` (ANTLR's default) the module has `CalcListener<'t>`, a
  trait with an empty default `enter_`/`exit_` method per node type and
  `enter_every_rule`, `exit_every_rule` and `visit_terminal`, and
  `walk(listener, node)`, ANTLR's `ParseTreeWalker` on a stack of its own,
  so a deep tree cannot overflow the thread's. With `-visitor`,
  `CalcVisitor<'t>` has an `Output` type, a required `default_result`,
  `aggregate_result` and `should_visit_next_child` as ANTLR's
  `AbstractParseTreeVisitor` has them, `visit` (dispatch by node type),
  `visit_children`, `visit_terminal`, and a `visit_` method per node type
  that visits its children by default.

Names the module would declare twice are error 505, as in the other native
targets: two node types (a labeled alternative named like a rule), an enum
and one of the module's own types (`Tree`, `Node`, ...), two getters of a
node type, two listener or visitor methods. Two rules are not: Rust's lints
want runs of underscores to become one and trailing ones to go, so `exprList`,
`expr_list` and `expr_list_` are one name in Rust, but ANTLR accepts a grammar
with all three. The one in snake case keeps its names, and everything named after
another ends with an underscore more (`ExprListNode_`, `expr_list_()`,
`parse_expr_list_tokens_`, `visit_expr_list_`, then `ExprListNode__` and so on,
in the grammar's order). A grammar without such rules has no such names. A keyword's constant
(`rule::type_` for rule `type`) gives way to a rule of that name.

**The first syntax error.** `ParseError` has a `kind`, the `line` and
`column` of the offending token, ANTLR's `message`, the token's index in
`Tokens::tokens` and, for "no viable alternative", the index of the token
where the prediction started; `Display` writes `line L:C message`. It is
the first error ANTLR 4.13.1's Go runtime reports for the same tokens in a
fresh process, because that runtime is what the target is checked against:
when a parse fails, the parser replays ANTLR's generated parser from the
first token over its tables, as the Go native parser does (see [Reporting
syntax errors as ANTLR does](#reporting-syntax-errors-as-antlr-does)). So
it follows the Go runtime where ANTLR's runtimes differ: a failed set match
or a failed sync at an optional block holds the error, which the next
error check reports, a later failure replaces and a successful prediction
clears; and when full-context prediction fails, the error names only the
decision's first token and is reported there, where ANTLR's Java runtime
reports it at the token where prediction failed. Prediction does not depend on
earlier parses, as in the other targets (see [Prediction does not depend on
earlier parses](#prediction-does-not-depend-on-earlier-parses)): the replay and
the recovering parse go through ANTLR's states, made of those of the thread's
DFAs, and a parse whose prediction falls back may be parsed again by the
recovering walk, which then stops at the first error.
Tokens that do not end with EOF are `NoEof`; `Internal` is a failed parse
where the replay found no error, a bug in galop.

**What is frozen** for 1.0, by the reasoning of the lexer's API:

- The handles' layout is private, so the tree can change how it stores
  nodes (wider indexes for huge inputs, a different children table)
  without a breaking change; a program sees only methods, and a later
  release only adds them. `Tree`, `Node`, `Terminal` and `Child` stay
  `Copy` where they are (all but `Tree`) and borrow the tree: no handle
  will need an `Rc` or a lock later.
- The node types are newtypes of `Node`; a grammar change that adds a
  getter adds a method, and one that adds a labeled alternative adds a
  variant to a `#[non_exhaustive]` enum.
- `ParseError` and `ParseErrorKind` are `#[non_exhaustive]`: code in
  grammars will add fields and kinds.
- The listener's and visitor's methods have default bodies, so a rule
  added to the grammar adds a method no implementation must write; the
  error-node methods recovery brought (below) have defaults too.
- Recovery added entries, methods and an enum variant, and changed none of
  the entries, types or methods before it.

As for the lexer, `#[non_exhaustive]` binds other crates only.

**Recovering from syntax errors.** Each rule also has
`parse_expr_with_recovery(src)` and `parse_expr_with_recovery_tokens(tokens)`,
which return a `Tree` whatever the input, not a `Result`: the tree ANTLR's
parser builds with its default error strategy, and `tree.syntax_errors()`,
every syntax error it reports, in order, each a `ParseError` as above.
Input without an error takes `parse_expr`'s path and gives its tree with no
errors; lexer errors stay with the tokens (`tree.tokens().errors`), and
`tree.merged_errors()` lists them among the syntax errors where ANTLR
reports them. ANTLR's token stream lexes as the parser reads, so it reports
a lexer error once the parser has read the token after it (`token_index`):
the recovering walk notes the furthest token it has read (prediction's
lookahead, and the token after the current one that single-token deletion
looks at) at each syntax error and at its end, where it has read at least
to the token it stopped at; a lexer error past that is never reported. So
that a parse spends nothing on it, `merged_errors` works it out when asked:
where the tokens have no error, or the tree no syntax error and no lexer
error past the token the parse ended at, it needs nothing more, and
otherwise it runs the recovering walk again. A code grammar's parser runs
the walk anyway, and records it as it goes, the tokens its code reads with
`lt` included. `//differential/rust` and `rscode` check the merged list
against the errors ANTLR's lexer and parser report to their listeners. A
`Tree` with an empty error list is not the same as a `Result`, so the two
pairs of entries stay apart: `parse_expr` keeps its `Result` for a program
that wants the input or nothing, and the recovering pair does not make
every caller unwrap a tree it may not want.

A parse that fails runs again, from the first token, as ANTLR's generated
parser and `DefaultErrorStrategy` run in a fresh process on Go's runtime:
the replay that finds the first error goes on past it, as the Go native
parser's recovering walk does (see [Recovering from syntax errors as ANTLR
does](#recovering-from-syntax-errors-as-antlr-does)). A token match that
fails deletes the token when the one after it matches (single-token
deletion), makes up the missing token when the current one can follow it
(single-token insertion), or leaves the error pending; a sync at a block
start deletes one token or leaves a mismatch pending, and at a loop back
reports the token and skips to what can follow the loop or a rule being
parsed; a pending error at an error check is reported, the input is
skipped to a token that can follow a rule on the stack (after one token
where the last error was at the same token and state), and the rule
returns. Errors are reported only outside error recovery mode, which a
report starts and a matched token ends, so each error ANTLR reports is
reported once, with its kind, message and position.

The tree is the one ANTLR builds. A token recovery skips is an error node,
and so is one single-token insertion makes up: a `Terminal` whose
`is_error()` is true, and for a made-up token `is_missing()` too. A
made-up token has the type ANTLR's `GetMissingSymbol` gives it (the first
type it expects), ANTLR's text (`<missing ';'>`, `<missing EOF>`), the
line and column of the token it was made up at (of the one before it at
EOF), an empty span, and no hidden tokens; its `index()` is the index of
the token it was made up at, as it has none of its own. Getters, labels
included, return error nodes where ANTLR's do, and a label holds what
ANTLR's field holds: the last assignment for `x=` (none where recovery
stored nil), every one for `xs+=`. The listener's `visit_error_node` and
the visitor's `visit_error_node` (by default `default_result()`) get the
error nodes, as ANTLR's do; `visit_terminal` gets the rest. Whether a
token is an error token is a property of the token, so a `Terminal` got
from `start()`, `stop()` or a label says so too. EOF is the exception:
ANTLR never consumes it, so recovery can add it as an error node and the
start rule then match it, and the tree holds two terminals of the one
token; the error one has an index of its own past the tokens, as a
made-up token does, and `start()` and `stop()` give the other. A node of a
labeled rule whose decision failed has no labeled alternative: ANTLR keeps
the rule's own context there, with no `enter`/`exit` method of an
alternative, and `typed()` gives it as the rule's own variant of the enum
(`Stat::Stat(StatNode)`), which every labeled rule's enum has. The enum is
`#[non_exhaustive]`, so that variant broke no match, and no labeled
alternative can take its name. ANTLR rejects one named like a rule (error 124),
but accepts `line_condition : ... # lineCondition`, which are one name in Rust: the
type, variant and methods of such an alternative end with an underscore
(`LineConditionNode_`, `LineCondition::LineCondition_`,
`visit_line_condition_`), and the rule's keep their names. Tokens that do not end with EOF give the entry rule's node
alone, with a `NoEof` error (without tokens, the node starts at a made-up
EOF, so that `start()` has a token to give).

**Differences** from ANTLR's Go parser, each covered by a test:

- An entry parses from the first token, and a tree's root is always the
  entry rule's node: there is no parse from the middle of a token stream.
- ANTLR 4.13.1's Go runtime computes the complement of a `~` set wrongly in
  one case (see [Reporting syntax errors as ANTLR
  does](#reporting-syntax-errors-as-antlr-does)); galop keeps the correct
  set, so Neg.g4, a test grammar with such a set, is left out of the
  comparison. Where ANTLR's Go parser panics (`MatchWildcard` at EOF), it
  reports no error to compare with; the comparison checks only that galop
  rejects the input, and leaves out the parse with recovery. The Rust
  parser does not panic there: it recovers as at any failed match, and
  where it can neither delete nor make up a token, it leaves the error
  pending, as after a failed set match, as the Go native parser does; the dump
  program parses those inputs with recovery too, so a panic would fail the
  test.

It is checked against ANTLR 4.13.1's Go parsers by `//differential/rust`
(`rustparse.Check`): the corpus and test grammars the Java parsers are
checked on, over galop-sample's sentences, mutants of them, the sentences
in pairs, and `gala.g4` over the GALA corpus. Rust has no reflection, so
`rustapi` writes a dump program for each parser, which calls every getter
of every node type. Where ANTLR reports no error, the trees must be the
same, and so must every node's type, start and stop, parent, child count
and text, every getter of ANTLR's context, a walk's events and a visitor's
calls; where it reports one (in a fresh process), the parse must fail with
its kind, position, message and token. Every input is parsed with recovery
too, against ANTLR's parser with its default error strategy in a fresh
process: the same errors, every one in order, and the same tree, compared
as above, with error nodes in the walk and the visit and made-up tokens by
their type; `parser_api_test.rs` covers what that comparison cannot reach
(tokens without EOF, the API of a made-up or skipped token, EOF in the
tree twice). Each parser is
also linted with Clippy, checked with rustfmt, and built with Rust 1.70.

#### Against antlr4rust

ANTLR ships no Rust target; antlr4rust, a community fork of ANTLR 4.8's tool
with a Rust runtime (`antlr-rust` 0.3.0-beta, 2022), is the one Rust users
have. `//differential/antlr4rust` builds its parsers of `FilterQuery.g4` and
`gala.g4`, and `bazel run //differential/rust:vs_antlr4rust` times galop's
against them (see [the comparison](FUZZ_AND_PERF.md#against-antlr4rust)).
Bazel fetches the fork's tool jar from its GitHub release (pinned by version
and checksum) and the runtime from crates.io (pinned by `Cargo.lock`); nothing
of antlr4rust is copied into the repository.

`agree_test` compares the two's trees (ANTLR's `toStringTree`) on every SigNoz
expression and every GALA corpus file, and the comparison counts its inputs'
trees and errors again. Where they differ, antlr4rust departs from ANTLR:

- **Rules named like Rust keywords.** The tool names a parser rule's method
  after the rule, and `gala.g4`'s rule `type` gives `fn type`, which does not
  compile (the tool reports error 134 and writes it anyway). The build gives
  the tool a copy of the grammar with such rules renamed (`type_`, by
  `rename`), and the dump program prints the tree with the grammar's names.
  galop's Rust target names such a getter `type_()` itself.
- **A comment first.** antlr4rust's `CommonTokenStream` gives its parser the
  token at the stream's start as the first token without skipping the tokens
  off the parser's channel, as ANTLR's runtimes do when they first fill the
  stream. An input that starts with a comment (three GALA corpus files) is a
  syntax error there. The test accepts exactly this: galop parses the input,
  antlr4rust rejects it, and the input starts with a comment. The timing
  leaves out the inputs antlr4rust rejects and says how many.
- **Recovery.** Its runtime's error strategy is ANTLR 4.8's. On the 131
  SigNoz mutants with a syntax error, the two build the same recovered tree
  for 120, and report the same errors for 57: antlr4rust's messages often
  list a wider set of expected tokens (`expecting {'(', ')', NOT, …}` where
  ANTLR 4.13 says `expecting ')'`). galop's recovery is checked against ANTLR
  4.13's (above), so the comparison reports these counts and judges nothing.

#### Parser code in the Rust target

The Rust parser of a grammar with code in its parser rules (embedded
actions, semantic predicates, arguments, return values, locals, `@init` and
`@after`) runs it once, where ANTLR's generated code runs it, in ANTLR's
order, on valid input and on input with syntax errors, as the Java and Go
native parsers do (see [Code in parser rules](#code-in-parser-rules) and
[Semantic predicates](#semantic-predicates)); a grammar without any is
generated byte for byte as before. ANTLR has no Rust target, so the code's
API is galop's, modelled on ANTLR's Go target:

- **The `Parser`.** The module has `pub struct Parser<'src>`, which derives
  `Default`: a private field with the parse's state, then the
  `@parser::structmembers` as its fields. `Parser::new(tokens)` makes one
  with every field's `Default`, and the code reaches the fields and the
  `@parser::members` through `self` (`self.trace.push(...)`). A rule's
  `parser.parse_<rule>(args)` and `parse_<rule>_with_recovery(args)` parse
  the parser's tokens and return a `Parsed`, the tree and the entry rule's
  context; a `Parser` parses its tokens as often as it is asked, its fields
  as the code left them. The free entries (`parse_<rule>(src, args)`, ...)
  take the rule's arguments and parse with a new `Parser` (where an
  argument is named `src` or `tokens`, the entry's own parameter is
  `galop_src` or `galop_tokens`; where one is named `lex`, the entry calls
  the lexer as `self::lex`). The members of
  ANTLR's parser the code calls are methods in Rust's style: `lt(i)` and
  `la(i)` (`i: isize`, behind for `i < 0`), `current_token()`, `context()`,
  `state()` (ANTLR's ATN state number), `number_of_syntax_errors()`,
  `notify_error_listeners(msg, token)`, `invoking_context(rule)`,
  `rule_invocation_stack()` and `in_context(name)`; a token is a
  `CommonToken`, owned, with ANTLR's type, channel, text, line, column,
  index and code-point start and stop, and Go's `String()` as its
  `Display`. An error the code reports is a `ParseErrorKind::Notified`.
- **Contexts and attributes.** A context is a `Ctx`, a `Copy` handle into
  the parser that parsed it, valid until it parses again, with ANTLR's
  `start`, `stop`, `parent`, `invoking_state`, `rule_index`,
  `child_count` and `text` (`GetText`). A rule's arguments, return values,
  locals and labels are the `pub` fields of a struct per rule
  (`ExprAttrs`), declared `name: Type` as in ANTLR's TypeScript target; the
  parser keeps one per context, which `parser.expr_attrs(ctx)` and
  `expr_attrs_mut(ctx)` reach after the parse. A return value or local
  without an initializer starts at its type's `Default`, where ANTLR's Go
  context starts at the zero value; a label is an `Option<CommonToken>` or
  `Option<Ctx>`, a list label a `Vec` of them.
- **`$x` is a place.** An attribute reference is the place of its field,
  `self.galop.attrs.expr[galop_ctx.slot()].v`, which code reads, assigns
  (`$v = e;` and `$v += 1`) and borrows; `$e.v` is the field of the
  context label `e` holds; `$x::y` that of the innermost context of rule `x`
  being parsed; `$ID.text`, `.line`, `.pos`, `.type`, `.index`,
  `.channel` and `.int` are Go's zero values where the label holds no
  token, as ANTLR's Go code gives; `$e.start`, `.stop` and `.ctx` are
  `Option`s; `$text`, `$e.text` are ANTLR's `GetTextFromTokens`; `$ctx` is
  the code's `Ctx`, `$parser` is `self`. A label or rule reference that
  holds no context where `$e.v` reads it panics ("galop: the label holds
  no context"), where ANTLR's Go code panics on a nil context.
- **Where the code runs.** Each action, predicate, fail option, `@init`,
  `@after` and call's arguments is an arm of a method of the `Parser`
  (`galop_action`, `galop_sempred`, ...), matched on its number, which the
  walk calls where ANTLR's code runs it. So each piece of code is a block of
  its own: a local variable one action declares is not in scope in the
  next, where ANTLR's rule method keeps it, and code names an argument as
  `$x`, not bare. The `@parser::header` follows the module's `use` lines,
  and the `@parser::members` end the module, at its top level: free
  functions, types and `impl<'a> Parser<'a>` blocks (two quotes, as in the
  lexer's code). A combined grammar's unscoped `@members` reach both the
  lexer and the parser module, so code for one type goes in a scoped
  action (`@parser::members`).
- **Fail messages.** A `fail` option's string is the message ANTLR's
  targets write (`codegen.FailLiteral`), but for a character outside the
  BMP: ANTLR writes its first UTF-16 half as text and its second as a
  character, a lone surrogate no Rust string holds, so the message has
  U+FFFD there.
- **What differs from ANTLR's contexts.** A labeled alternative's context
  is its rule's `Ctx`, its children kept, where ANTLR copies the rule's
  context into a new object: `$ctx` in `@init` and in the alternative is
  the same handle. Where ANTLR's Go code appends a nil token to a list
  label, the `Vec<CommonToken>` gets nothing.

**Rejected** (error 505): the `superClass`, `contextSuperClass` and
`TokenLabelType` options in a grammar with parser code (they name classes
of ANTLR's runtime), an argument, return value or local declared without a
type, and a label of one rule with two types (a token in one alternative, a
context in another, or `x=` and `x+=`).

**Running it.** The walk is the recovering walk of grammars without code,
from the same templates with lines marked for code grammars (`/*P*/`, and
blocks between `/*P{*/` and `/*}*/`) or for the others (`/*p*/`), so the
rule functions, the SLL pass and the error replay of a grammar without code
are left out of a code grammar's module. The walk predicts in LL mode as
ANTLR's parser does in a fresh process, every parse, evaluating predicates
with the parser's code; `parse_<rule>` stops at the first syntax error,
once the code ANTLR runs before reporting it has run, and no code runs
after it. A parse takes its thread's prediction cache for as long as it
runs, so code that parses with another `Parser` on the same thread does so
with a cache of its own rather than a panic. The generated module passes
Clippy with no warning (the methods with the grammar's code allow
`unused_variables`, `unused_braces` and `clippy::all`, as the code is the
grammar's); rustfmt leaves all but the grammar's code unchanged, which is
pasted as written, its `$x` references expanded (an arm of one line that
fits is written `n => code,`, as rustfmt writes it).

`//differential/rust/rscode:rscode_test` checks the parsers of
`differential/rust/RsAttrs.g4` and `RsPreds.g4`, the rules of
`differential/attrs/Attrs.g4` and `differential/preds/Preds.g4` with their
Go code written in Rust, against ANTLR's Go parsers of those, each with
empty DFAs: on their programs and 2,000 and 3,000 mutants, the trace the
actions write, the trees, prog's return value and every syntax error, and
`parse_prog`'s first error with the trace up to it. The predicates' texts
differ, so the test puts the Go texts in the Rust parser's failed-predicate
messages before comparing. `parser_code_api_test.rs` checks what ANTLR's
parser has no counterpart for there: a `Parser` that parses twice, the
attributes and contexts after a parse, `notify_error_listeners`, a parse an
action runs, the members that read where the parse is, and `$stop` in a
left-recursive rule's `@after`, set as ANTLR's Go code sets it once the
rule's loop made a new context (`RsCodeApi.g4`).

#### Where the Rust target differs from ANTLR

Every difference between the Rust target and ANTLR, each documented where it
arises and covered by a test there. The reference is ANTLR 4.13.1's Go
runtime, as for the other native targets, since ANTLR has no Rust runtime:

- **The target.** The native flavor only: there is no ANTLR runtime for an
  `antlr` flavor (error 508 for `-Dflavor=antlr`). `-package` does not apply;
  a crate places the modules ([The Rust target](#the-rust-target)).
- **Names.** A token type, channel, mode, rule, label or getter named like a
  Rust keyword gets a trailing `_` (`type_`); rules, labels and node methods
  are snake case, token getters keep ANTLR's names (`ID()`), and names the
  module would declare twice are error 505 ([The Rust
  target](#the-rust-target), [The Rust parser](#the-rust-parser)).
- **Tokens.** Spans are byte offsets into the `&str`, where ANTLR's start and
  stop are code-point indexes; the input is valid UTF-8, where ANTLR's Go
  input stream reads an invalid byte as U+FFFD; the vocabulary holds the
  parser's `tokens {}` names too ([The Rust target](#the-rust-target)).
- **Lexer errors.** `popMode` with no saved mode, where ANTLR's lexer
  panics, and input too large for `u32` positions are located errors that
  stop lexing ([The Rust target](#the-rust-target)).
- **Lexer code.** The differences of every target's lexer code ([Actions and
  predicates in lexer rules](#actions-and-predicates-in-lexer-rules)); a
  superclass is a field the `Lexer` derefs to, with no `emit` or token loop
  to override ([A lexer's superclass](#a-lexers-superclass), [Lexer code in
  the Rust target](#lexer-code-in-the-rust-target)).
- **Parsing.** An entry parses from the first token, and the root is the
  entry rule's node; the first syntax error is the one ANTLR's Go runtime
  reports in a fresh process, which follows the Go runtime where ANTLR's
  runtimes differ; a `~` set keeps its correct complement where ANTLR
  4.13.1's Go runtime computes it wrongly; a wildcard at EOF recovers where
  ANTLR's Go parser panics ([The Rust parser](#the-rust-parser), [Reporting
  syntax errors as ANTLR does](#reporting-syntax-errors-as-antlr-does)).
- **Parser code.** Each piece of code is a block of its own, so a local
  variable one action declares is not in scope in the next; return values
  and locals start at their type's `Default`; a labeled alternative's
  context is its rule's; a nil token is not appended to a list label; a
  label that holds no context panics with galop's message; a `fail`
  message has U+FFFD for the second half of a character outside the BMP;
  and the `superClass`, `contextSuperClass` and `TokenLabelType` options
  and untyped attributes are error 505 in a grammar with parser code ([Parser
  code in the Rust target](#parser-code-in-the-rust-target)). In a grammar
  without parser code, the parser's named actions are left out, as by the
  native Go, Python and TypeScript parsers ([Named actions in
  parsers](#named-actions-in-parsers)).

antlr4rust, the community's Rust target, departs from ANTLR in other ways,
which galop does not share ([Against antlr4rust](#against-antlr4rust)).

## Code generation (`codegen`, `golang`)

`codegen.Target` (in `codegen/target.gala`) is the extension point for languages:
`Language()` matches `-Dlanguage=…` and `Generate(Input, Options)` returns
`OutputFile`s; `Flavors()` lists the values its `flavor` option takes, and the
tool rejects any other with error 508 before generating. The Go target has two
**flavors**, chosen with `-Dflavor=…`:

- **`native`** (the default): generates `<grammar>_parser.go` and
  `<grammar>_lexer.go` with galop's own tokens (above) and tree, and no
  dependency. This is the fast one, and the one GALA moves to.
- **`antlr`**: generates `<grammar>_galop_parser.go` and `<grammar>_galop_lexer.go`
  into the same Go package as ANTLR's own output for the grammar. The parser
  constructs ANTLR's generated context types (`NewXxxContext`, labeled-alternative
  subtypes, label setters) and consumes an `antlr.TokenStream`; the lexer produces
  `antlr.CommonToken`s. Code that walks ANTLR trees keeps working unchanged. The
  parser embeds ANTLR's generated parser for its error listeners and the rest of
  ANTLR's parser API, so it is a drop-in for it: only the constructors change
  (see [Recovering into ANTLR's contexts](#recovering-into-antlrs-contexts)).

Both flavors run the same decision functions and runtime predictor (SLL first,
LL from the start on a syntax error), so they choose the same alternatives.
`Parse<Rule>` stops at the first syntax error and reports the same first error
as ANTLR in a fresh process, with its message, line and column (see
[Reporting syntax errors as ANTLR does](#reporting-syntax-errors-as-antlr-does)).
The replay reads the tokens alone, so bracket abstraction does not change the
error. Both flavors can also recover from errors as ANTLR does (see
[Recovering from syntax errors as ANTLR does](#recovering-from-syntax-errors-as-antlr-does)):
the native flavor's `Parse<Rule>WithRecovery`, and the antlr flavor's rule
methods, which do as ANTLR's do.

Rules whose generated entry points would have the same name are an error
(`codegen.NameClashes`), not code that fails to compile or, in Python,
silently keeps the second definition: in Go's native flavor rules `x` and
`xWithRecovery` (both give `ParseXWithRecovery`), in its antlr flavor `x` and
`parseX` (`ParseX`), in Python `x` and `x_with_recovery`
(`parse_x_with_recovery`), in TypeScript `x` and `xWithRecovery`.

A Go rule's method may have the name of a method of the parser's runtime,
as in ANTLR, whose parser's rule method then shadows `BaseParser`'s: rule
`root` gives the native parser's `Root` method, which parses the rule, and
`errors` its `Errors`. galop's own code reads the tree and errors through
the base's unexported `galopRoot` and `galopErrors`, which no rule's
method, exported, can hide, so `ParseRoot` and `ParseRootWithRecovery`
return the parser's tree and errors and run the rule once;
`p.ExprBaseParser.Root()` is the tree for a caller. The native parser is the
contexts' `GetParser()`, an `ExprRecognizer`, whose methods are those of
ANTLR's `antlr.Parser`, so a rule named like another of its methods
(`getNumberOfSyntaxErrors`) still parses. The antlr flavor's parser answers
`GetExpectedTokens`, `IsExpectedToken`, `GetExpectedTokensWithinCurrentRule`
and `GetNumberOfSyntaxErrors` itself (see
[Code in parser rules](#code-in-parser-rules)), but not one a rule's method
takes. A rule named like a method of ANTLR's `antlr.Parser`
(`getTokenStream`) does not compile in ANTLR's Go target, nor in galop's
code flavors.

galop's parser embeds a type ANTLR's does not: the antlr flavor's ANTLR's
`ExprParser`, a native code grammar's galop's base parser `ExprBaseParser`.
A rule whose method has that type's name (`exprParser`, `exprBaseParser`),
which ANTLR accepts, would clash with the embedded field, so there the
parser embeds the type under an alias with an underscore appended, more
while a method of the parser has the name (`type ExprBaseParser_ =
ExprBaseParser`, and `p.ExprBaseParser_.Root()` is the tree). The type
keeps its name, which a superclass embeds (see "A parser's superclass"
under [Code in parser rules](#code-in-parser-rules)). `differential/rulenames`
checks both flavors against ANTLR on rules named `root`, `errors`,
`getNumberOfSyntaxErrors`, `getExpectedTokensWithinCurrentRule`,
`inContext`, `getInvokingContext`, `namesParser` and `namesBaseParser`, and
`differential/parserbase` a superclass grammar with a rule `pgBaseParser`.

### The native tree

A parse produces one `GalaTree`: the tokens, a flat array of nodes and an array
of child references. A node (`GalaNodeData`, 20 bytes) holds its rule, which
labeled alternative it is, the label it is stored under in its parent, its range
of child references and its first and last token. A child reference is an
`int32`: a node index, or a negated token index. Children are finished before
their parent, so the root is the last node, and a parse allocates a handful of
arrays rather than an object per node.

The API is typed handles over that array, generated per rule as ANTLR generates
its context types, so code written against ANTLR's trees ports by renaming:

| ANTLR | native |
|---|---|
| `p.SourceFile()` on a parser over a token stream | `ParseSourceFile(toks)` |
| `ctx.(*ExpressionContext)`, `IExpressionContext` | `ExpressionNode` |
| `ctx.Expression()`, `ctx.AllExpression()`, `ctx.Expression(i)` | the same |
| `ctx.IDENTIFIER()`, `ctx.AllIDENTIFIER()` | the same, a `GalaTerminal` |
| `ctx.GetGuard()` (a label) | the same; a label that matches more than once gives its last match, as in ANTLR |
| `switch c := ctx.(type) { case *TypedPatternContext: ... }` | `switch c := n.Typed().(type) { case *TypedPatternNode: ... }`, or `n.AsTypedPattern()` |
| `ctx.GetText()`, `ctx.GetStart().GetLine()`, `ctx.GetStop()` | `n.GetText()`, `n.Start().Line`, `n.Stop()` |
| `ctx.GetChildCount()`, `ctx.GetChild(i)`, `ctx.GetParent()` | `n.ChildCount()`, `n.Child(i)`, `n.Parent()` |
| `ctx.GetToken(ttype, 0)` | `n.Token(ttype)` |
| `antlr.TreesStringTree(ctx, ...)` | `n.ToStringTree()` |

A missing child is a handle whose `Ok()` is false, not nil. Every handle embeds
`GalaNodeRef`, which also has `Walk`, `SourceText` (the source between a node's
first and last token, as ANTLR's input stream reads it: U+FFFD for each invalid
UTF-8 byte) and `HiddenBefore` (the comments in front of a node).
Token positions are byte offsets where ANTLR's are code-point indexes; lines and
columns are ANTLR's. `GalaRuleNames` and `GalaAltNames` name rules and labeled
alternatives.

A tree can hold **error tokens**, which the converter below produces from
ANTLR's error-recovered trees and a recovering parse makes the same way;
parsing without errors makes none. As ANTLR's
`ErrorNode` is a `TerminalNode`, an error token is a token child like any
other, so token accessors (`n.RPAREN()`, `n.Token(t)`) and `ToStringTree` see
it as ANTLR's do; `Child(i).IsError()` tells it apart. `Tree.ErrorKids` lists
the positions in `Kids` of the error tokens, in order, and is empty for a
native parse, so the check costs nothing there. An error token is one ANTLR's
recovery skipped or made up (`<missing ')'>`). Made-up tokens are not in the
source, so they live in `Tree.Conjured` and `Tree.ConjuredText`, after the
real ones: token reference `len(Tokens)+k` is `Conjured[k]`, which sits,
empty, at the start of the real token after it. `Tree.Token(i)` and
`Tree.Text(i)` read either kind of token.

### Typed view, visitor and listener

Code written against ANTLR's trees dispatches on node kind with type switches,
visitors and listeners. The native flavor generates all three over the same
handles, for every rule and every labeled alternative (`gala.g4`: 83 rules and
3 labeled alternatives, 86 kinds):

- **`n.Typed()`** returns a pointer to the node's most specific handle, as
  a `GalaHandle` interface that every handle pointer satisfies (`Ref()` gives
  the `GalaNodeRef` back), so a type switch reads like ANTLR's:
  `switch p := n.Parent().Typed().(type) { case *PrimaryNode: … case *TypedPatternNode: … }`.
  A handle is two words, and putting one in an interface would allocate, so
  the first `Typed` call on a tree builds its handles: one array of every
  node as a handle, 16 bytes a node, in one allocation. Every handle type has
  the element's underlying type, so `Typed` converts a pointer into the array
  to the node's handle type: 0 allocations per call. On the GALA corpus the
  array costs about 6% of a native parse's time and 28% of its memory.
- **`n.Kind()`** is the node's kind, a `GalaKind` constant per rule and
  labeled alternative (`GalaKIND_primary`), read from a table. A switch on it
  needs no handles: `switch p := n.Parent(); p.Kind() { case GalaKIND_primary:
  c := PrimaryNode{p}; … }`. It is the dispatch for hot paths, at no memory
  cost; `Typed` is the one that reads like ANTLR's type switches.
- **`GalaVisitor[R]`** (with `-visitor`) has a `VisitX(n XNode) R` per kind.
  `GalaAccept(n, v)` calls the method for `n`'s kind;
  embedding `GalaBaseVisitor[R]` gives methods that return the zero value.
  Go has no virtual dispatch from an embedded base to the outer type, so an
  override reaches its children with `GalaAccept` or
  `GalaVisitChildren(n, v, zero, merge)`, which folds the children's results.
- **`GalaListener`** (by default; `-no-listener` leaves it out) has
  `EnterX`/`ExitX` per kind, `EnterEveryRule`/`ExitEveryRule`, `VisitTerminal`
  and `VisitErrorNode` (for error tokens), and `GalaBaseListener` gives
  no-ops. `GalaWalk(n, l)` calls them in the order ANTLR's `ParseTreeWalker`
  does, with an explicit stack, so a deep tree cannot overflow Go's.

`Typed`, `GalaAccept` and the listener's dispatch are one generated switch on
`Kind`, so walking and visiting allocate nothing.

ANTLR's labeled rules have a context type for the rule itself, which only an
error-recovered tree uses (ANTLR's recovery can leave a node before choosing
its alternative). The native flavor keeps that kind too: alternative 0 of a
labeled rule is the rule's own handle. As in ANTLR, it has no visitor or
listener methods: its nodes get only the `EveryRule` pair, and `GalaAccept`
returns the zero value.

### From ANTLR's tree to the native tree

The antlr flavor, given `-DnativePackage=<import path of the native flavor's
package>`, also writes `<grammar>_galop_native.go` into ANTLR's package (the
option is an error with the native flavor, or when empty):

```go
func GalaToNative(root antlr.ParserRuleContext, stream *antlr.CommonTokenStream, src string) (*native.GalaTree, native.GalaNodeRef)
```

It converts a tree of ANTLR's context types, built by ANTLR's own parser
(error-recovered or not) or by galop's antlr flavor, to the native tree over
`src`. Living in ANTLR's package, it reads the context types statically,
including the label fields ANTLR leaves unexported, so it needs no reflection
and works for any grammar.

`GalaToNativeContexts` converts the same way and also returns the context each
native node came from, indexed by node (the root's last), recorded as the node
is added. It is the bridge for code that holds both trees while it moves from
one to the other.

```mermaid
flowchart LR
    src[source text] --> antlr[ANTLR parser<br/>with error recovery]
    src --> flavor[galop antlr flavor]
    src --> nat[galop native flavor]
    antlr --> ctx[ANTLR context tree]
    flavor --> ctx
    ctx --> conv["GalaToNative<br/>(generated, ANTLR's package)"]
    conv --> tree[native GalaTree]
    nat --> tree
    tree --> api[typed handles, Typed,<br/>visitor, listener]
```

The mapping:

- **Tokens.** The stream's default-channel tokens become the native tokens and
  the others the hidden ones, each pointing at the next default-channel token,
  as the native lexer does. ANTLR's positions are code-point indexes; an
  offset table turns them into byte offsets, built only when the source is not
  ASCII. An index map takes each stream token to its native one.
- **Nodes.** Children are converted before their parent, so nodes come in the
  native order (the root last). A context's type gives its rule and labeled
  alternative (one generated type switch); its start and stop tokens give its
  span. A context with no start token, which recovery leaves, begins at the
  token after the last one converted; an empty span ends one before it starts.
  `Next`, the token after the parse, is EOF when the root ends at EOF.
- **Labels.** For each context type with labels, generated code reads the
  label fields: a rule label sets its child's `Label`, a token label adds to
  `TokenLabels` (sorted by token, as native parsing records them), `+=` labels
  walk their list and the children together. The numbering is the native
  flavor's. A field holds a list label's every match but another label's
  last match only, while the native tree records every match. So where a
  non-list label can match more than once in a node (`a=ID ',' a=ID`, a label
  in a loop), the converter first aligns the node's children with its
  alternatives' steps, generated as a small table per context type. The
  alignment tries each choice's and loop's alternatives in ANTLR's order
  (the lower alternative first), which is how ANTLR's parser chose between
  matches of the same children. A state that failed at a child is not tried
  there again, so the search is polynomial. A node whose rule ANTLR's parser
  recovered an error in, or that does not align, falls back to the fields.
  The aligner runs no semantic predicates, so a grammar with them gets no
  converter.
- **Errors.** ANTLR's error nodes become error tokens. A made-up token (token
  index -1) becomes a conjured token.

Where native parsing accepts the input, the conversion is exactly the tree
native parsing builds: the same tokens, hidden tokens, nodes (rule,
alternative, label, span), child references, token labels and `Next`. On
rejected input it gives native consumers ANTLR's recovered tree, which is what
an editor needs for hover and completion in a file being typed. The
differential tests check both (see [Fuzzing and performance](FUZZ_AND_PERF.md#parity-tests)).
Converting costs about as much as a native parse; most of it is the garbage
collector scanning the ANTLR tree being read.

Generated parsers are safe to use from many goroutines at once: all tables are
immutable package-level data and all parse state lives in the parser instance.
The one shared structure is the SLL DFA cache of adaptive decisions (see
[Compatibility](#compatibility-with-antlr)): reading it takes no lock, adding a
state takes one.

The SLL DFA cache is bounded, so a long-lived process such as a language
server does not grow it without end. Its states and their contexts make up a
generation, and only the current generation grows. Once it holds 65,536
states or 2^21 contexts, it is replaced by an empty one. A prediction that was
walking the old generation keeps reading its cached edges, but where it would
need a new state it finishes uncached, with the parser's own predictor; so no
generation ever passes the bound (its contexts by at most one prediction
step), and a state is never read against another generation's contexts. An
old generation is freed once no prediction holds it. Each prediction holds
one generation, so the cache keeps at most one full generation per goroutine
that is predicting, and in practice the current one and, for a moment after
a reset, the one before. Starting over changes no answer, only speed.

A generation's context pool keeps only the contexts its states hold. Building
a state makes many more: the closure interns a context at every rule call,
and merging two configurations' contexts interns a new one at every level the
two differ, while most of these belong to configurations a later merge
replaces, or to a step that ends the prediction with an answer and caches no
configurations at all. So each step that builds a state, a start state or an
edge, works in the generation's pool with its new contexts marked temporary
(`PFXCtxPool.begin`): they live past the pool's end and are found through
hash maps of their own, so the step reads the states' contexts where they are
and copies nothing in. When the step is done, `keep` walks the new state's
configurations to the temporary contexts they reach, moves those down over
the rest in the order they were made, renumbering their parents, and enters
them in the pool's own maps; the rest are dropped, and so are the step's
merge results. A kept context's content is unchanged but for its parents'
new ids, and equal contexts still have equal ids, so a state's
configurations, its key and every answer are what they were. The
full-context cache does the same.

Before, the pool kept every context it made. On a JLS-style grammar (Java 20
from grammars-v4, its expression chain written without left recursion,
galop#132) parsing one 4,000-token Java file built 6,382 states and 13.1
million contexts, of which the states held 248,000 (1.9%). The pool reached
its 2^21 bound every one or two thousand tokens, at a few hundred states, and
the cache started over 122 times on 38 files, so later predictions rebuilt
states or ran uncached; the full-context cache started over 18 times. Now
neither starts over on those files, and they parse in 22 s instead of 157 s
(one warm process, the same trees, predictions and passes). The performance
gate's `chain` input reproduces it (see docs/FUZZ_AND_PERF.md).

The bounds are three to four times what parsing the GALA corpus and the
held-out code over tokens alone (`-Xno-brackets`) leaves in the cache (about
16,000 states and, when the pool kept every context it made, 740,000 contexts,
100 MB); with bracketed groups, valid code
leaves a few hundred states. On a stream of 27,700 parses of distinct code
(the GALA corpus, held-out code and generated sentences, each round with 200
new deeply nested sentences and 1,000 new broken files), a whole process
peaks at the memory below:

| 1 goroutine | unbounded | starting over | stopping growth |
|---|---:|---:|---:|
| time per parse | 254 µs | 259 µs | 317 µs |
| peak memory of the process | 1.6 GB | 0.8 GB | 0.8 GB |
| time per parse, `-Xno-brackets` | 498 µs | 902 µs | 1,637 µs |
| peak memory, `-Xno-brackets` | 4.9 GB | 0.8 GB | 0.8 GB |

Over tokens alone that stream needs more states than the bound, and starting
over costs 1.8 times the time; stopping growth costs 3.3 times, since every
prediction the full cache lacks runs uncached. The full-context cache starts
over too (see [Full-context cache](#full-context-cache)). With eight goroutines, where new states wait for one lock,
stopping growth was the faster of the two. `PFXDFAMaxStates` and
`PFXDFAMaxContexts` set the bounds, and `PFXDFAStats` reports the current
states, the most any generation held, and the resets.


## Command line (`cmd/galop`)

`galop` behaves like the `antlr4` tool:

```
galop [options] grammar1.g4 grammar2.g4 ...
  -o <dir>              output directory
  -lib <dir>            where to find imported grammars and .tokens files
  -package <name>       package of the generated code
  -listener / -no-listener, -visitor / -no-visitor
  -D<option>=<value>    set a grammar option, e.g. -Dlanguage=Go, -Dflavor=antlr
  -Xexact-output-dir    write all output to -o, ignoring the grammar's directory
  -depend               print the files that would be generated
  -message-format antlr|gnu|vs2005
  -Werror               treat warnings as errors
  -atn                  write each rule's ATN as a Graphviz .dot file
galop-only:
  -report               print the decision report
  -check [-roundtrip]   validate only, write nothing
  -format               print the grammar in canonical form
  -version, -help
```

The README lists the options exactly as `galop -help` prints them.

**`-check` and generation agree.** A target's `Check` lists what its
`Generate` would reject, without analyzing the grammar, and `Generate` starts
with `Check`, so the two report the same errors (505, at the grammar's name)
by construction. What a target accepts but leaves out of its output (a
parser module that raises when loaded) comes
from its `Shortfalls`, which the tool reports as warning 509 under `-check`
and after generating alike; the target decides what to leave out with the
same function. Nothing a rejection needs comes from the analysis: the lexer
problems are found on the lexer ATN and the start states of its DFA, which
`lexgen.Problems` computes without building the DFA, and the parser problems
on the grammar and its networks. So `-check` stays as fast as the front end
(well under a second on the whole corpus). What can still stop generation
after `Check` is a galop bug, not a property of the grammar: Go output that
`gofmt` cannot read. `//targets:targets_test` runs `-check` and generation
over the corpus and the differential grammars for every target and flavor
and compares what they report.

```mermaid
flowchart LR
    G[grammar] --> FE[front end]
    FE --> C["target.Check"]
    C -->|errors| E["error 505"]
    C -->|none| S["target.Shortfalls"]
    S -->|any| W["warning 509"]
    S --> K{-check?}
    K -->|yes| OK["ok"]
    K -->|no| GEN["target.Generate<br/>(starts with Check)"]
```

One deliberate difference: like ANTLR, galop drops a trailing `/` or `\` from
`-o` and `-lib`, but not from a lone separator. ANTLR turns `-o /` into the
empty path, the current directory; galop keeps it as the root directory.

**Diagnostics** (`diag`) carry a code, a severity, a file and a 1-based line and
column. They are rendered in ANTLR's three layouts (`antlr`, `gnu`, `vs2005`),
byte for byte as ANTLR lays them out, including its 0-based column and the
double space where a tool error has no location:
`error(56): gala.g4:12:4: reference to undefined rule: foo`,
`error(7):  cannot find or open file: x.g4`. Where the problem is one ANTLR
reports, the code and wording are ANTLR 4.13.1's (`diag/kinds.gala` lists them);
problems only galop has use codes from 500 up:

| Code | Problem |
|---|---|
| 500 | a construct galop does not support yet (rule arguments, ...) |
| 501 | no longer reported: it was a parser rule's reference to a fragment rule, which is now warning 125, as in ANTLR (below) |
| 502 | `-check -roundtrip`: the formatter does not preserve the grammar |
| 503 | an element that cannot appear in this kind of rule (a `[set]` in a parser rule) |
| 504 | a set that matches nothing |
| 505 | the target rejected the grammar (`-check` asks the target too, so it reports everything generation would reject) |
| 506 | a command line galop cannot act on (missing value, conflicting actions, no files) |
| 507 | a reversed range in a lexer set (`[z-a]`) |
| 508 | a `flavor` option the target does not have |
| 509 | a warning: the target generated the grammar but left part of the output out (a parser module that raises an error when loaded); `-check` reports it too |

Three places follow ANTLR where galop used to be stricter: a token a parser rule
uses but nothing defines is warning 125 (ANTLR then defines it, and so does
`atn.BuildVocabulary`); a fragment rule a parser rule uses is such a token too,
since a fragment defines none (warning 125 at its first use, then a token type
numbered after the lexer's that no lexer rule makes, so the parser expects it
and never matches it; the lexer of a combined grammar does not know it), where
galop reported error 501; and an unknown `-D` or grammar option is warning 83. The
exit code is 1 when any error was reported; `-Werror` adds ANTLR's one-time
error 10 after the first warning and stops that grammar before code generation.

**Named actions and `tokens {}`.** A named action defined twice in one scope
is error 94, found as ANTLR's `SymbolChecks` finds it, quirks included:

- ANTLR checks a combined grammar's actions twice: in the lexer it extracts
  (when the grammar has lexer rules or literals), which gets every action, and
  in the parser, which keeps the actions not scoped to the lexer. A repeat both
  see is reported twice.
- An action written without a scope is in the scope of the last action written
  with one, not always in the default scope. The lexer's default is `lexer`.
  So, in a combined grammar, `@members` then `@lexer::members` is a repeat.

A `tokens {}` name that is already a token is warning 108: EOF, a name listed
before it, or, in a combined grammar, a token of its lexer (a non-fragment lexer
rule or an implicit literal token, `T__0` ...). A repeated name is one token,
in the vocabulary as in ANTLR. ANTLR does not check a lexer grammar's
`tokens {}`. A name a grammar's `tokenVocab` vocabulary supplies is a token
like any other (see [Token vocabularies](#token-vocabularies)).

**Repeated sections.** A second `options`, `import` or `tokens` section is
error 54, at its keyword; a third is not reported. ANTLR reads only the first
section of each kind in places, and so does galop. Only a grammar's first
`import` statement is loaded, the root's included. An imported grammar
contributes only its first `tokens {}` section, and its first `options {}`
section is the one compared for warning 109. ANTLR reports no 54 in an
imported grammar. `-format` prints one section of each kind, so formatting
merges the repeated sections.

ANTLR checks in stages and skips later checks after an error. After an
undefined or repeated rule (errors 56, 51), for example, it does not check the
actions in the parser or the `tokens {}` names. galop runs every check and
reports what it finds in source order. So, on a grammar with several errors,
galop can report more than ANTLR, in a different order. On a grammar with no
other error, the diagnostics are ANTLR's, but for the
[known differences](#known-differences-from-antlrs-diagnostics) below.

**Positions.** The grammar model records where the grammar name, each option,
each `tokens {}` name, each named action, each rule name and each element start (`Rule.Located`, in the pre-order of
`Rule.Nodes`). They place diagnostics; they do not change what a grammar means,
so equality that matters (the formatter round trip) compares
`g4.StripPositions` of both sides. `atn.Compile` places its errors at the
element being compiled.

**Pipeline** (`tool`). `tool.Run(args, Toolkit)` is the whole command line;
`main` only wires a `Toolkit` (the targets, the file system, the version) and
prints the `Outcome`. A target is added to `main`'s list; there is no global
registry. For each grammar file the front end (read, parse, check, compile,
analyze) runs in its own `Future`; generation and writes then run in
command-line order, so output and diagnostics are deterministic and an error
in one grammar does not stop the others.

### Known differences from ANTLR's diagnostics

These are the places where what `galop -check` (and generation) reports for
a grammar is not what the ANTLR 4.13.1 tool reports, accepted as known
differences for 1.0. Each row is a case of `TestKnownDifferencesFromANTLR`
(`targets/differences_test.gala`), which runs `-check` with the targets galop
ships and checks both columns: galop's output, and that it still differs from
ANTLR's, taken from the ANTLR jar run with `-Dlanguage=Go`. A change that
makes galop report what ANTLR reports fails that test; the case then moves to
the tests of the check, and its row leaves this table. galop's
codes 500-509 are its own (see the table [above](#command-line-cmdgalop)).

**Positions.**

| Input | ANTLR 4.13.1 | galop |
|---|---|---|
| `e : e '+' a=e \| ID ; a : ID ;` | 69 placed in the text of the rule its rewrite makes (line 5, column 77 here), which depends on the target's templates | 69 at the label `a` |
| `s : x=(ID ID) EOF ;` | 130 at the label `x` | 130 at the block |

**Another code for the same problem.**

| Input | ANTLR 4.13.1 | galop |
|---|---|---|
| `A : 'a'..'\q' ;` (a bad escape in a range bound) | 156 at the escape | 503 at the range |
| `A : [z-a] ;` | 174 twice, for `'z'..'a'` and `[]` | 507 |
| `A : 'b'..'a' ;` | 174 | 504 |
| `A : ~[\u0000-\u{10FFFF}] ;` | nothing | 504: the set matches nothing |
| `A : ~('ab' \| 'c') ;` | 144 at `'ab'` | 503 at the set |
| `A : ~(B \| 'c') ;` with a rule `B` | 183 at `B` | 503 at the set |
| `-> foo`, `-> pushMode`, `-> skip(X)`, `-> type(Q)`, `-> channel(Q)` | 149, 150, 151, 175, 177 at the command | 505 at the grammar's name, from the target |

**Syntax.** galop stops at the first syntax error and words it as "expected
..., found ...", where ANTLR goes on and words each error its own way
(`tokens { A; B; }`: galop's one error 50 is at ANTLR's first error's
position). galop reads two things ANTLR's grammar rejects:

| Input | ANTLR 4.13.1 | galop |
|---|---|---|
| `A : ~('a' \| ~[ab]) ;` | 50 twice | accepted |
| `A : x='a' ;` (a label in a lexer rule) | 50 | accepted |

**Checks galop does not run.** ANTLR reports these and galop reports
nothing:

| Input | ANTLR 4.13.1 |
|---|---|
| `tokens { a }` | 60: token names must start with an uppercase letter |
| `s : ID # a \| ID ;` | 122: rule s: must label all alternatives or none |
| `s : ID # a \| ID # b ; t : ID # a \| ID # c ;` | 123: rule alt label a redefined |
| `s : ID # t \| ID # b ; t : ID ;` | 124: rule alt label t conflicts with rule t |
| `A : 'a' {$x} ;` | 128: attribute references not allowed in lexer actions |
| `s : (.)* EOF ;` | warning 131: greedy block contains wildcard |
| `A : 'a' -> skip \| 'b' ;` | 133: ->command must be last element of single outermost alt |
| `A : 'a'* ;` | warning 146: non-fragment lexer rule A can match the empty string |
| `fragment B : 'a' -> skip ;` | warning 158: fragment rule contains an action or command |
| a rule `EOF : 'a' ;` | 159: cannot declare a rule with reserved name EOF (then ANTLR fails with an exception) |
| `channels { A }` and a rule `A` | 161: channel A conflicts with token |
| `channels { A }` in a parser grammar | 163 |
| `channels { A }` in a combined grammar | 164 |
| `channels { HIDDEN }` | 172: reserved channel name |
| `-> skip, skip` | warning 178: duplicated command |
| `-> skip, more` | warning 179: incompatible commands |
| `[aa]` | warning 180: chars used multiple times in set |
| `A : 'a' ; B : 'a' ;` | warning 184: token B unreachable |
| `[A-z]` | warning 185: range probably contains not implied characters |

**What an error stops.** ANTLR checks in stages, and an error stops later
stages; galop's stages are not all ANTLR's:

| Input | ANTLR 4.13.1 | galop |
|---|---|---|
| a lexer error (`X : s ;`, 160) in a combined grammar whose parser uses `A`, defined by a lexer rule, and `B` | 160, then 125 for `A` and `B`: with its lexer failed, every token the parser uses is implicit | 160, and 125 for `B` only |
| an empty lexer literal (`Q : '' ;`, 174) in a grammar with mutually left-recursive rules | 174, 125 for each token the parser uses, then 119 | 174 alone |
| `s : '' EOF ;` (an empty literal in a parser rule) | 174 twice, the first without a position (`Empty.g4:0::`) | 174 once |
| the same in a grammar with a left-recursive rule its rewrite cannot take (`e : e \| t ; t : '' ;`) | 174 twice, as above | 174, then 169 |
| `s : X.y EOF ;` | 56 alone: it stops there | 125 for `X`, then 56 (galop runs every check; see above) |

Elsewhere, and covered by their own tests:

- Imported grammars: which file a diagnostic names, when 111 is reported,
  and `-depend` (see [Grammar imports](#grammar-imports),
  `tool/imports_test.gala`).
- Several errors in one grammar: galop runs every check where ANTLR stops
  after a stage with an error, so it can report more, in another order (see
  above; `g4/g4_test.gala`'s `TestCheck`).
- Constructs galop does not support, which ANTLR accepts: error 500 (see
  [Supported `.g4` syntax](../README.md#supported-g4-syntax) and
  [Token vocabularies](#token-vocabularies); `g4/g4_test.gala`'s
  `TestParseErrors`, `tool/vocab_test.gala`).

### Memory limit

Static analysis of a large grammar can need gigabytes. With GOGC alone, Go's
collector lets the heap grow to about twice what is live before it collects,
so under a memory cap a process can die with `fatal error: out of memory`
although a collection would have freed enough; on Windows the dying process
can then hang for minutes writing its crash report. Before `tool.Run`, `main`
calls `memlimit.Apply`, which sets a soft limit (`runtime/debug.SetMemoryLimit`)
when it finds a cap:

- **Linux:** the lowest memory limit of the process's cgroup and of its
  ancestors the cgroup mounts show. `/proc/self/mountinfo` gives the cgroup v2
  mount and the v1 memory controller's mount, `/proc/self/cgroup` the path in
  each, and the limit files are v2's `memory.max` (`max` is no limit) and
  v1's `memory.limit_in_bytes` (a number near the largest int64 is no limit).
- **Windows:** the process memory limit and the job memory limit of the job
  object the process is in (`QueryInformationJobObject` with
  `JobObjectExtendedLimitInformation`), the lower one when both are set.
  When jobs nest, Windows reports the innermost, so a lower limit on an outer
  job is not seen. The call is in `memlimit/job_windows.go`, through the
  standard library's `syscall`, so galop takes no dependency on
  `golang.org/x/sys`; it is built for 64-bit Windows only, where Go lays the
  structure out as Windows does.

The limit is 85% of the cap. The rest is headroom: the collector runs
alongside the program, which keeps allocating while a cycle runs, and the cap
also counts memory Go's limit does not (the executable's code, the operating
system's thread stacks). Java 20 from grammars-v4 peaks at 2.1 GB with no limit;
under a 2 GB Windows job it ran out of memory, and with the limit it generates
in a peak of 1.7 GB.

With no cap, galop sets no limit. A limit taken from physical memory would
guard against nothing the operating system does not: without a cap, galop
fails only when the machine as a whole runs out, and how much of it galop may
take depends on what else runs. It would only make the collector work harder.

A soft limit never makes galop fail where it succeeded before. GOGC is
unchanged, the heap may still grow past the limit when that much is live, and
Go keeps the collector to at most about half the CPU near the limit, so a
grammar that needs more than the limit runs slower, not out of memory. A
`GOMEMLIMIT` environment variable, which Go applies itself, overrides the
default: `memlimit` then does nothing (`GOMEMLIMIT=off` means no limit). An
empty `GOMEMLIMIT` counts as not set, as it does for Go.

### Grammar imports

`import A, B = C;` works as in ANTLR 4.13.1 (`tool/imports.gala`). A
`Future` cannot use the file system, so `tool.Run` splits the front end in
two. One `Future` parses the grammar. On the main goroutine, the grammars it
imports are read, only for a grammar with an `import` statement. A second
`Future` merges them into the grammar, checks, compiles and analyzes it. Each
grammar is still parsed once, and files still run concurrently.

- **Finding a grammar.** `import C` (or `B = C`) loads `C.g4`, then
  `C.g`, each looked for in the working directory, the importing grammar's
  directory and the `-lib` directory, in that order. Imported grammars are
  loaded depth first, each grammar once; an import back to a grammar on the way
  there is ignored, as ANTLR ignores it. A grammar that cannot be found is
  reported at every import of it.
- **Merging.** The root grammar's rules come first. Each imported grammar, in
  order, adds its rules whose names were not taken before (by the root, an
  earlier imported grammar or itself), its channels and `tokens {}` names, and
  its named actions. An action the root grammar has (`@members`, say) gets the
  imported text after its own, on a new line. Any other is added before every
  action merged so far, in ANTLR's order: grouped by scope, then reversed. That
  order decides which of two imported grammars' `@members` the merged
  grammar's check reports (error 94). A name in `tokens {}` twice is one token
  (warning 108).
- **Diagnostics.** ANTLR's wording and positions for:
  - error 110: the grammar cannot be found;
  - error 11: it cannot be read; like ANTLR, galop names the grammar where a
    file name goes;
  - error 111: a kind of grammar that cannot import that kind;
  - error 113: a combined grammar `G` imports `GLexer` or `GParser`;
  - warning 109: the imported grammar's options are ignored. Options are
    compared as ANTLR compares them: a `-D` option first, then the grammar's
    value without quotes, then ANTLR's default (`language` is Java);
  - error 94 while merging: an imported grammar's action repeated in it, and
    the root grammar's, which ANTLR reports once for each imported grammar.

  A syntax error in an imported grammar stops that grammar, as in ANTLR.
- **Printing.** `-format` and `-roundtrip` work on the grammar as written,
  imports and all; `-check`'s rule counts are of the merged grammar.

Where galop differs, and its tests (`tool/imports_test.gala`) say so:

- **Which file a diagnostic names.** galop names the imported grammar's file
  for a diagnostic about an imported rule, action or `tokens {}` name. ANTLR
  does too for some (error 56, error 94 while merging). For others it names
  the root grammar's file with the imported file's line and column (warning
  125, error 147, warning 108, error 94 in the merged grammar).
- **Order and stopping.** The import problems are reported with the rule
  checks. ANTLR stops after an undefined or duplicate rule (errors 51, 56),
  before it checks which grammar kinds may import which, so it reports 111
  only on a grammar without them.
- **`-depend`.** ANTLR 4.13.1 never loads imports for `-depend`, so it lists
  no imported grammar and reports no problem with one. galop does the same,
  but merges the imported grammars it finds, because its `-depend` checks the
  grammar.

### Token vocabularies

A parser grammar with `options { tokenVocab = L; }` takes its tokens from
`L`'s vocabulary, as in ANTLR 4.13.1 (`tool/vocab.gala`); so does a combined
grammar without a lexer of its own (below).

- **Finding it.** ANTLR reads `L.tokens` from the `-lib` directory, the `-o`
  directory or the grammar's own directory, in that order. It writes a lexer
  grammar's `.tokens` file to the `-o` directory before the parser grammars
  that read it, so a lexer grammar on the same command line is found there.
  galop writes no `.tokens` files: after the `-lib` directory, it looks for a
  lexer grammar named `L` on the command line, and uses the vocabulary ANTLR
  would have written for it, imports included; then it reads `L.tokens` from
  the `-o` directory and the grammar's directory. So `tool.Run` parses every
  grammar on the command line before it checks any.
- **The vocabulary.** A `.tokens` file's lines are `NAME=type` and
  `'literal'=type`, split at the last `=` (`g4.ParseTokensFile`). The parser
  grammar's tokens keep their types; `tokens {}` names and tokens its rules
  only use (warning 125) are numbered after them, in that order
  (`atn.BuildVocabulary`). A literal the vocabulary does not define is error
  126, as in any parser grammar.
- **Not found.** Error 114, at the option's value, names the file in the
  grammar's directory (`.\L.tokens` on Windows), as ANTLR prints it. As in
  ANTLR, the grammar is still checked, with every token it uses implicit.
- **Order.** As in ANTLR, problems found loading the grammar (its name,
  unknown options) come first, then error 114, then the checks'.
- **Code.** In Go, a parser grammar is generated into the same package as the
  lexer grammar its `tokenVocab` names, and both flavors' parsers read that
  lexer's tokens. The native parser of `ExprParser` with
  `tokenVocab = ExprLexer` uses the lexer's token types, which have its own
  prefix (`ExprTokens`); a parser grammar `P` reading `L` declares its token
  types as aliases of the lexer's (`type PTokens = LTokens`), so
  `ParseS(LLex(src))` works. Each keeps its own token type constants. In Python, the native flavor writes `expr_parser.py`,
  which imports `expr_lexer.py`. In both, the parser's file declares the tokens
  only the parser grammar has (`Vocabulary.Added`); a program gives tokens those
  types before parsing (`differential/addedtokens`). The `antlr` flavor writes nothing for a parser
  grammar, whose parser is ANTLR's. A parser grammar without `tokenVocab` has
  no lexer to read, and the native Python flavor reports it.
- **`-depend`.** ANTLR lists `P.g4: L.tokens` for a parser grammar that reads
  `L.tokens`; galop writes no `.tokens` files and lists none.
- **Combined grammars.** `grammar P; options { tokenVocab = L; }` with no
  lexer rules and no literals in its parser rules (FHIR's `FSH.g4`,
  numscript's `Numscript.g4`) is, to ANTLR, a parser grammar: it makes no
  lexer, and the parser takes `L`'s types. galop does the same, in every
  target and flavor, and generates its code as for a parser grammar reading
  `L`. **Difference:** where the combined grammar's own lexer defines tokens
  (a lexer rule that makes one, or a literal in a parser rule, which gets a
  `T__n` rule), ANTLR does not pass the option to that lexer: it numbers the
  lexer's tokens from 1, then gives the parser the vocabulary's types too,
  so one type stands for two tokens (`C=2` from the lexer and `A=2` from
  `L`) and the parser expects types neither lexer produces. galop rejects
  such a grammar with error 500 at the option's value instead of generating
  that parser. A lexer of fragments only defines no token and is allowed.

`//differential/omegaconf` and `//differential/python:omegaconf_parser`
check omegaconf's split grammar (its lexer has five modes) in both Go flavors
and the native Python flavor against ANTLR's Go and Python parsers.

## Bazel (`rules_gala`)

`rules_gala` provides `galop_parser(name, grammar, package, flavor, kind, ...)`,
the counterpart of the usual ANTLR genrule: it runs galop on a `.g4` and
yields the generated Go sources (declared outputs named like ANTLR's Go
target) for a `go_library`.

rules_gala gets galop from a **toolchain of prebuilt release binaries**, not by
building galop from source with `gala_binary`. The GALA compiler is built from
source in Bazel and will generate its own parser with galop; building galop
from source inside `galop_parser` would need the GALA toolchain, which needs
the GALA compiler, which needs its parser: a cycle. A prebuilt binary breaks it,
and users who only want Go parsers need neither Go nor GALA toolchains for the
generator. galop's own repository (or anyone else) can still register a
`galop_toolchain` pointing at a from-source build.

## Performance

From `bazel run -c opt //differential/cmd/bench` (lexing included; ANTLR
driven as the GALA compiler drives it, SLL then LL; galop repairing a failed
SLL parse), Go 1.25 on Windows, one machine with 32 hardware threads that other
work shared during the run, so compare columns rather than runs.
`-Xno-brackets` is the native flavor generated without bracket abstraction.
Each row is measured in its own process, so warm passes don't pay for the
garbage collector scanning another parser's heap, such as ANTLR's DFA caches.
(Earlier tables timed every warm row in one shared process, which inflated
them: the native flavor's warm pass took 70 ms there and 44 ms on its own.)

GALA corpus (723 files, 1.8 MB):

| | ANTLR 4.13.1 | galop, `antlr` flavor | galop, `native` | `native`, `-Xno-brackets` |
|---|---:|---:|---:|---:|
| Warm, 1 goroutine | 466 ms | 163 ms | 43.8 ms | 39.9 ms |
| Warm, 32 goroutines | 325 ms | 45.2 ms | 7.7 ms | 4.9 ms |
| Fresh process, 1 goroutine | 1.48 s | 174 ms | 48.9 ms | 154 ms |
| Fresh process, 32 goroutines | 773 ms | 66.5 ms | 11.7 ms | 145 ms |
| Allocations per warm pass | 6.84 M, 526 MB | 4.13 M, 325 MB | 23 k, 75 MB | 22 k, 73 MB |

The `antlr` column predates its first pass predicting where more than one
alternative is left (see [the antlr flavor does not guess](#guessing-first-pass-and-search)):
side by side on one machine, that made its warm pass 17% faster (304 to
251 ms, 4.14 M to 3.75 M allocations) and its fresh process 8% slower (317 to
341 ms; 84 to 114 ms on 32 goroutines), against 2,459 ms for ANTLR's.

Held-out code (gala_team, gala_tui and gala-server; 247 files, 3.5 MB, not
used to tune galop):

| | ANTLR 4.13.1 | galop, `antlr` flavor | galop, `native` | `native`, `-Xno-brackets` |
|---|---:|---:|---:|---:|
| Warm, 1 goroutine | 5.76 s | 227 ms | 59.3 ms | 57.2 ms |
| Warm, 32 goroutines | 3.26 s | 60.8 ms | 11.4 ms | 9.3 ms |
| Fresh process, 1 goroutine | 6.79 s | 239 ms | 59.4 ms | 276 ms |
| Fresh process, 32 goroutines | 2.89 s | 72.2 ms | 15.5 ms | 256 ms |

Where the `antlr` flavor's warm time goes (profiled on one goroutine): about
half builds ANTLR's context objects, their child slices and terminal nodes, and
about a fifth creates `CommonToken`s and fills the `CommonTokenStream`. Those
are the costs the `native` flavor drops. What is left in it is the lexer and
the line-break rule, the cached prediction walks and the static decisions, and
building the tree.

A fresh process used to pay for the runtime prediction cache: over tokens alone
about 13,500 DFA states for the GALA corpus, mostly for decisions that scan whole
operands, and with bracketed groups read as one symbol about a tenth of that.
The [guessing first pass](#guessing-first-pass-and-search) builds no cache at
all. A fresh process now builds 55 SLL DFA states for the whole GALA corpus,
all in the one file the search does not settle, the file ANTLR rejects, and none
for the held-out corpus.

Guesses read bracketed groups as one symbol, and where a group hides what
decides an alternative the first pass guesses wrong, chiefly composite literals
(`Home{Name: "flat"}`, where only the group's content tells it from an
identifier followed by a block) and tuple patterns after `case`
(`case (true, code) =>`, which reads like a lambda until the group's content).
36 of the GALA corpus's 723 files and 9 of the 247 held-out files fail their
first pass. The search settles 35 and 9 of them by replaying, without runtime
prediction, most of them one item at a time
([Searching item by item](#guessing-first-pass-and-search)); the other one, the
file ANTLR rejects, takes the fallback (the first pass again, predicting, then
repair).

## Concurrency

galop is written in GALA and uses `concurrent.Future`:

- the CLI runs each grammar file's front end (parse, check, compile, analyze)
  concurrently. Generation and writes stay on the main goroutine: GALA's
  data-race check never lets an interface or a function value (an injected
  target or file system) cross into a `Future`;
- the lexer DFA computes the rows of each frontier of new states concurrently;
- decisions are analyzed concurrently, as many at a time as `GOMAXPROCS` (a
  decision's analysis holds its tables until it ends), and the precedence
  levels of a left-recursive rule's decision concurrently too; rules are
  emitted concurrently and joined in rule order, so output is deterministic.

Generated lexers have no shared mutable state, and generated parsers share only
the prediction caches (the abstract and SLL DFAs), which are safe for concurrent use; callers can parse files in
parallel without the cache isolation ANTLR's Go runtime needs.
