# Go target API

`-Dlanguage=Go`, the default target. Two flavors, picked with `-Dflavor`:
`native` (the default) and `antlr`. What the code means (tokens, trees,
errors, recovery) is ANTLR's, as [DESIGN.md](../DESIGN.md#compatibility-with-antlr)
describes; this page lists the names and signatures 1.0 promises. See
[the index](README.md) for the conventions, and [STABILITY.md](../STABILITY.md)
for what "promised" means.

The examples are what galop generates for
[`Calc.g4`](../../differential/convert/grammars/Calc.g4) with
`galop -visitor -package calc Calc.g4`. Replace `Calc` with the grammar's name
and `prog`, `stat`, `Assign`, ... with its rules and labeled alternatives.

## Native flavor

Files: `calc_lexer.go` (a lexer grammar: `<name>_lexer.go`, with a trailing
`Lexer` dropped from the name) and `calc_parser.go` (a parser grammar:
`<name>_parser.go`, with a trailing `Parser` dropped), in the package
`-package` names (`parser` by default). No dependency but the standard library;
the code needs Go 1.21 or later (it uses the `min` and `max` builtins).

Every exported name starts with the grammar's name (`Calc`), except the node
types (`ProgNode`, `AssignNode`) and the entry functions (`ParseProg`), so two
grammars can share a package only if their rules and labels do not clash. The
code's internals are unexported (`calcGalop...`, `galopCalcLexer...`).

### Lexer

| Item | What it is |
|---|---|
| `CalcLex(src)` | Lexes the whole input. Never fails: token recognition errors are recorded in `Errors`, as ANTLR's lexer reports them, and lexing goes on. |
| `CalcLexAt(src, line, column)` | Lexes text cut from a larger input, counting lines from `line` and the first line's columns from `column`. |
| `CalcLexStopAtError(src, line, column)` | Stops at the first token recognition error: the tokens before it, then EOF, with `Stopped` set. |
| `CalcLexWith(src, line, column, mode, stopAtError)` | Lexes from lexer mode `mode` (a mode constant), counting from `line` and `column`; with `stopAtError` it stops as `CalcLexStopAtError` does. It panics for a mode the lexer does not have. |
| `CalcTokens` | The result: `Src`, `Tokens` (the default channel's tokens, ending with EOF), `Hidden` (the other channels' tokens), `Errors`, `ErrorAt`, `Stopped`. A `popMode` with no saved mode ends lexing with a located error and `Stopped` set, where ANTLR's lexer panics. |
| `CalcToken` | `Type`, `Start`, `End` (byte offsets into `Src`), `Line` (from 1), `Column` (code points, from 0). `Text(src)` is its text as ANTLR gives it. |
| `CalcHiddenToken` | A `CalcToken` with its `Channel` and `Next`, the index of the first default-channel token after it. |
| `CalcSyntaxError` | `Line`, `Column`, `Msg`; `Error()` is ANTLR's `line L:C msg`. |
| `CalcEOF`, `CalcT__0`, `CalcID`, ... | The token types, numbered as ANTLR numbers them. |
| `CalcDefaultChannel`, `CalcHiddenChannel`, and `CalcChannelNOTES` per `channels {}` name | The channels. |
| `CalcDefaultMode`, and `CalcModeISLAND` per `mode` | The lexer modes, numbered as ANTLR numbers them (`CalcDefaultMode` is 0). A token whose name starts with `Mode` or `Channel`, or is one of the lexer's own names (`DefaultMode`, `Tokens`), gets a trailing underscore (`CalcModeX_`). |
| `CalcLiteralNames`, `CalcSymbolicNames`, `CalcTokenName(t)` | Token names as ANTLR lists them and names them in messages. |

<!-- api-check: -visitor -package calc differential/convert/grammars/Calc.g4 => calc_lexer.go -->
```go
CalcEOF = -1
CalcID = 15
CalcDefaultChannel = 0
CalcHiddenChannel = 1
var CalcLiteralNames = []string
var CalcSymbolicNames = []string
type CalcToken struct
Type int32
Start, End int32
Line int32
Column int32
func (t CalcToken) Text(src string) string
func CalcTokenName(t int32) string
type CalcHiddenToken struct
Channel int32
Next int32
type CalcSyntaxError struct
Line, Column int
Msg string
func (e *CalcSyntaxError) Error() string
type CalcTokens struct
Src string
Tokens []CalcToken
Hidden []CalcHiddenToken
Errors []CalcSyntaxError
Stopped bool
ErrorAt []int32
func (ts *CalcTokens) Text(i int) string
func (ts *CalcTokens) HiddenText(i int) string
func (ts *CalcTokens) HiddenBefore(i int) []CalcHiddenToken
CalcDefaultMode = 0
func CalcLex(src string) *CalcTokens
func CalcLexAt(src string, line, column int) *CalcTokens
func CalcLexStopAtError(src string, line, column int) *CalcTokens
func CalcLexWith(src string, line, column, mode int, stopAtError bool) *CalcTokens
```

A lexer with modes, [`Modes.g4`](../../differential/modes/Modes.g4) (`mode TAG;`, ...):

<!-- api-check: -package modes differential/modes/Modes.g4 => modes_lexer.go -->
```go
ModesDefaultMode = 0
ModesModeTAG = 1
ModesModeVALUE = 2
func ModesLexWith(src string, line, column, mode int, stopAtError bool) *ModesTokens
```

### Parser

| Item | What it is |
|---|---|
| `ParseProg(ts)` | Parses as rule `prog`: the tree's root, or the first syntax error ANTLR reports (a `*CalcSyntaxError`) and no tree. One function per rule. |
| `ParseProgWithRecovery(ts)` | Recovers as ANTLR's default error strategy does: the tree ANTLR's recovery builds, with its error tokens and the tokens it made up (`<missing ';'>`), and every syntax error ANTLR reports, in order. Without a syntax error it is `ParseProg`'s tree. |
| `ParseProgString(src)`, `ParseProgStringWithRecovery(src)` | Lex `src` with `CalcLex` and parse its tokens as `ParseProg` and `ParseProgWithRecovery` do. The lexer's errors are not among the returned errors: they are the root's `Tree().Errors` (see `CalcMergeErrors`). A parser grammar whose tokens come from no `tokenVocab` lexer has no lexer to call, and no string functions. |
| `CalcParseWithRecovery(ts, rule)` | The same, for the rule with index `rule`. |
| `CalcMergeErrors(ts, root, errs)` | The lexer's errors (`ts.Errors`) and those of a recovering parse that returned `root` and `errs`, in the order ANTLR reports them, as `CalcSyntaxError`s. |
| `CalcParseError` | An error of a recovering parse: a `CalcSyntaxError`, with `Token`, `Node`, `Kids`, `Read` (how far ANTLR's parse had read; with `CalcTokens.ErrorAt` it places the lexer's errors among the syntax errors) and `Expected` (ANTLR's `GetExpectedTokens()`). See [DESIGN.md](../DESIGN.md#recovering-from-syntax-errors-as-antlr-does). |
| `CalcRULE_prog`, ..., `CalcRuleNames`, `CalcAltNames` | Rule indexes and names, and each rule's labeled alternatives. |

Any number of goroutines may lex and parse at once.

### Tree

The tree is flat: a `*CalcTree` holds the tokens and the nodes, and nodes are
`CalcNodeRef` values (a tree and an index). Each rule and labeled alternative
has a handle type, a struct embedding `CalcNodeRef`, with ANTLR's getters:

| ANTLR (Go target) | galop native |
|---|---|
| `ctx.AllStat()`, `ctx.Stat(i)` | `n.AllStat()`, `n.Stat(i)` |
| `ctx.ID()`, `ctx.AllID()`, `ctx.ID(i)` | `n.ID()` (a `CalcTerminal`), and for a token that occurs more than once, `n.AllID()`, `n.ID(i)` |
| `ctx.GetTarget()` (label) | `n.GetTarget()`; a list label `args+=` is `n.GetArgs()` |
| `*AssignContext` (labeled alternative) | `AssignNode`, from `StatNode.AsAssign()`, or `n.Typed()` in a type switch |
| `ctx.GetStart()`, `GetStop()`, `GetText()`, `GetParent()`, `GetChildCount()`, `GetChild(i)`, `ToStringTree` | `Start()`, `Stop()`, `GetText()`, `Parent()`, `ChildCount()`, `Child(i)`, `ToStringTree()` |

A getter returns a handle whose `Ok()` is false where ANTLR's returns nil.

<!-- api-check: -visitor -package calc differential/convert/grammars/Calc.g4 => calc_parser.go -->
```go
CalcRULE_prog = 0
var CalcRuleNames = []string
var CalcAltNames = [][]string
type CalcTree struct
func (t *CalcTree) Root() CalcNodeRef
func (t *CalcTree) Node(i int) CalcNodeRef
func (t *CalcTree) Token(i int) CalcToken
func (t *CalcTree) Text(i int) string
type CalcNodeRef struct
func (n CalcNodeRef) Ok() bool
func (n CalcNodeRef) Tree() *CalcTree
func (n CalcNodeRef) Index() int
func (n CalcNodeRef) Rule() int
func (n CalcNodeRef) Alt() int
func (n CalcNodeRef) StartIndex() int
func (n CalcNodeRef) StopIndex() int
func (n CalcNodeRef) Start() CalcToken
func (n CalcNodeRef) Stop() CalcToken
func (n CalcNodeRef) GetText() string
func (n CalcNodeRef) SourceText() string
func (n CalcNodeRef) HiddenBefore() []CalcHiddenToken
func (n CalcNodeRef) ChildCount() int
func (n CalcNodeRef) Child(i int) CalcChild
func (n CalcNodeRef) Parent() CalcNodeRef
func (n CalcNodeRef) Token(ttype int32) CalcTerminal
func (n CalcNodeRef) Tokens(ttype int32) []CalcTerminal
func (n CalcNodeRef) Walk(visit func(CalcNodeRef) bool)
func (n CalcNodeRef) ToStringTree() string
type CalcTerminal struct
func (t CalcTerminal) Ok() bool
func (t CalcTerminal) Index() int
func (t CalcTerminal) Token() CalcToken
func (t CalcTerminal) GetText() string
type CalcChild struct
func (c CalcChild) IsToken() bool
func (c CalcChild) IsError() bool
func (c CalcChild) Node() CalcNodeRef
func (c CalcChild) Terminal() CalcTerminal
type ProgNode struct{ CalcNodeRef }
func (n ProgNode) AllStat() []StatNode
func (n ProgNode) Stat(i int) StatNode
func (n ProgNode) EOF() CalcTerminal
type StatNode struct{ CalcNodeRef }
func (n StatNode) AsAssign() (AssignNode, bool)
type AssignNode struct{ CalcNodeRef }
func (n AssignNode) ID() CalcTerminal
func (n AssignNode) Expr() ExprNode
func (n AssignNode) GetTarget() CalcTerminal
func (n AssignNode) GetValue() ExprNode
type PrintNode struct{ CalcNodeRef }
func (n PrintNode) AllExpr() []ExprNode
func (n PrintNode) Expr(i int) ExprNode
func (n PrintNode) GetArgs() []ExprNode
type ExprNode struct{ CalcNodeRef }
func (n ExprNode) GetOps() []CalcTerminal
type CalcKind uint16
CalcKIND_prog CalcKind = 0
CalcKIND_Assign CalcKind = 2
func (n CalcNodeRef) Kind() CalcKind
type CalcHandle interface
func (n CalcNodeRef) Ref() CalcNodeRef
func (n CalcNodeRef) Typed() CalcHandle
type CalcVisitor[R any] interface
VisitProg(n ProgNode) R
VisitAssign(n AssignNode) R
type CalcBaseVisitor[R any] struct{}
func CalcAccept[R any](n CalcNodeRef, v CalcVisitor[R]) (r R)
func CalcVisitChildren[R any](n CalcNodeRef, v CalcVisitor[R], zero R, merge func(acc, next R) R) R
type CalcListener interface
EnterEveryRule(n CalcNodeRef)
ExitEveryRule(n CalcNodeRef)
VisitTerminal(t CalcTerminal)
VisitErrorNode(t CalcTerminal)
EnterProg(n ProgNode)
ExitProg(n ProgNode)
EnterAssign(n AssignNode)
type CalcBaseListener struct{}
func CalcWalk(n CalcNodeRef, l CalcListener)
func ParseProg(ts *CalcTokens) (ProgNode, error)
func ParseProgWithRecovery(ts *CalcTokens) (ProgNode, []CalcParseError)
func ParseStat(ts *CalcTokens) (StatNode, error)
func ParseProgString(src string) (ProgNode, error)
func ParseProgStringWithRecovery(src string) (ProgNode, []CalcParseError)
type CalcParseError struct
CalcSyntaxError
Token int
Node int32
Kids int
Read int
Expected []int32
func CalcParseWithRecovery(ts *CalcTokens, rule int) (CalcNodeRef, []CalcParseError)
func CalcMergeErrors(ts *CalcTokens, root CalcNodeRef, errs []CalcParseError) []CalcSyntaxError
```

### Listener and visitor

- **Listener** (by default; `-no-listener` leaves it out): `CalcListener`, with
  `EnterEveryRule`, `ExitEveryRule`, `VisitTerminal`, `VisitErrorNode` and an
  `Enter`/`Exit` pair per rule and labeled alternative; `CalcBaseListener`
  does nothing, for embedding; `CalcWalk(n, l)` walks as ANTLR's
  `ParseTreeWalker` does.
- **Visitor** (with `-visitor`): `CalcVisitor[R]`, with a `Visit` method per
  rule and labeled alternative; `CalcBaseVisitor[R]` returns the zero value;
  `CalcAccept(n, v)` calls the node's method; `CalcVisitChildren(n, v, zero,
  merge)` folds the children's results, as ANTLR's `VisitChildren` does.

## Antlr flavor

Files: `calc_galop_lexer.go` and `calc_galop_parser.go`, beside the code
ANTLR's Go target generates for the same grammar, in the same package. They
need ANTLR's Go runtime, `github.com/antlr4-go/antlr/v4` v4.13.0 or later, and
ANTLR's generated code from ANTLR 4.13.0 or later.

| Item | What it is |
|---|---|
| `NewCalcGalopLexer(input antlr.CharStream)` | Stands in for `NewCalcLexer`: an `antlr.Lexer` with ANTLR's tokens and errors. |
| `NewCalcGalopParser(input antlr.TokenStream)` | Stands in for `NewCalcParser`; `*CalcGalopParser` embeds ANTLR's `*CalcParser`, so error listeners and the rest of ANTLR's parser API work as before. |
| `p.Prog()` | ANTLR's rule method: ANTLR's context (`IProgContext`), error-recovered as ANTLR recovers, every error reported to the error listeners. |
| `p.ParseProg()` | The first-error entry, one method per rule: parses as rule `prog` and returns ANTLR's context, or the first syntax error ANTLR reports (a `*CalcGalopSyntaxError`) and no tree, calling no error listener. It is the native flavor's `ParseProg` on ANTLR's tokens and contexts. |
| `CalcToNative(root, stream, src)`, `CalcToNativeContexts(root, stream, src)` | With `-DnativePackage=<import path>`, in `calc_galop_native.go`: convert any tree of ANTLR's context types to the native tree of that package. See [DESIGN.md](../DESIGN.md#from-antlrs-tree-to-the-native-tree). |

The contexts, listener and visitor are ANTLR's own. What differs from
ANTLR's parser (an error strategy, parse listeners or a prediction mode set on
the embedded parser are not used: a rule method recovers as ANTLR's default
error strategy does, also under `BailErrorStrategy`, so its messages are the
default strategy's) is in
[DESIGN.md](../DESIGN.md#the-go-lexer-antlr-flavor) and the README's
[Flavors](../../README.md#flavors) section. `NewCalcGalopParser` reads nothing,
as ANTLR's constructor: listeners set on the lexer after it hear every error,
and `SetTokenStream` gives the parser another stream. A rule's method reads
the stream from its position to EOF before it parses; after a parse that
stops before EOF the parser leaves it holding what ANTLR's parse read, so the
next call goes on from there, and a token source that panicked panics
where ANTLR's parse would meet it. After a `ParseProg` that failed, the next
call parses from where that one started. The token source is still asked for
every token (see [DESIGN.md](../DESIGN.md#where-the-antlr-flavors-leave-the-token-stream)).

<!-- api-check: -Dflavor=antlr -package calc differential/convert/grammars/Calc.g4 => calc_galop_lexer.go -->
```go
type CalcGalopLexer struct
*antlr.BaseLexer
func NewCalcGalopLexer(input antlr.CharStream) *CalcGalopLexer
```

<!-- api-check: -Dflavor=antlr -package calc differential/convert/grammars/Calc.g4 => calc_galop_parser.go -->
```go
type CalcGalopParser struct
*CalcParser
func NewCalcGalopParser(input antlr.TokenStream) *CalcGalopParser
type CalcGalopSyntaxError struct
Token antlr.Token
Msg string
func (p *CalcGalopParser) Prog() IProgContext
func (p *CalcGalopParser) ParseProg() (IProgContext, error)
func (p *CalcGalopParser) Stat() IStatContext
func (p *CalcGalopParser) ParseStat() (IStatContext, error)
```

<!-- api-check: -Dflavor=antlr -DnativePackage=example.com/calc/native -package calc differential/convert/grammars/Calc.g4 => calc_galop_native.go -->
```go
func CalcToNative(root antlr.ParserRuleContext, stream *antlr.CommonTokenStream, src string) (*galopnative.CalcTree, galopnative.CalcNodeRef)
func CalcToNativeContexts(root antlr.ParserRuleContext, stream *antlr.CommonTokenStream, src string) (*galopnative.CalcTree, galopnative.CalcNodeRef, []antlr.ParserRuleContext)
```

## Grammar code

Code in a grammar (actions, predicates, `@members`, rule arguments, return
values, locals, `@init`, `@after`) is Go, run as ANTLR's Go target runs it.
The README's [Code in parser rules](../../README.md#code-in-parser-rules)
and DESIGN's [Code in parser rules](../DESIGN.md#code-in-parser-rules) and
[Actions and predicates in lexer rules](../DESIGN.md#actions-and-predicates-in-lexer-rules)
say what the code sees.

- **Antlr flavor.** The code is ANTLR's own, on ANTLR's contexts. The entry
  methods take the rule's arguments (`p.Prog(5)`, `p.ParseProg(5)`).
- **Native flavor.** A grammar with code in its parser rules also gets
  `<Grammar>Parser` (`AttrsParser` for
  [`Attrs.g4`](../../differential/attrs/Attrs.g4)), ANTLR's parser type with
  the `@members`, on contexts shaped like ANTLR's (`IProgContext`, `GetE()`).
  `NewAttrsParser(ts).Prog(args)` runs the code and returns the context;
  `Errors()` and `Root()` are then the syntax errors and the native tree.
  `ParseProg(ts, args)` and `ParseProgWithRecovery(ts, args)` take the rule's
  arguments and return the native tree, as for a grammar without code.
- **superClass.** A lexer grammar's `superClass` is a type the lexer
  embeds, in both flavors (see
  [DESIGN.md](../DESIGN.md#a-lexers-superclass)). A parser grammar's, in the
  native flavor, embeds galop's base parser (`*AttrsBaseParser`) where
  ANTLR's embeds `*antlr.BaseParser`. `contextSuperClass` and
  `TokenLabelType` are rejected in the native flavor.

<!-- api-check: -package attrs differential/attrs/Attrs.g4 => attrs_parser.go -->
```go
func (b *AttrsBaseParser) Root() AttrsNodeRef
func (b *AttrsBaseParser) Errors() []AttrsParseError
type AttrsParser struct
*AttrsBaseParser
func NewAttrsParser(ts *AttrsTokens) *AttrsParser
func (p *AttrsParser) Prog(depth int) IProgContext
func (p *AttrsParser) ParseProg(depth int) (IProgContext, error)
func ParseProg(ts *AttrsTokens, depth int) (ProgNode, error)
func ParseProgWithRecovery(ts *AttrsTokens, depth int) (ProgNode, []AttrsParseError)
```

## Options

| Option | Effect |
|---|---|
| `-package name` | The Go package (`parser` by default). |
| `-listener` / `-no-listener`, `-visitor` / `-no-visitor` | The native flavor's listener (on by default) and visitor (off), in `calc_parser.go`. The antlr flavor uses ANTLR's. |
| `-Dflavor=native\|antlr` | The flavor; error 508 for another. |
| `-DnativePackage=path` | Antlr flavor only: also write the converter to the native tree of the package at `path`. |
| `-DlexerDepth=n` | The lexer DFA's rule-call depth (12 by default); a lexer that needs more is error 505. |

## Not part of the API

The unexported names (the native flavor's `calcGalopParse`, `calcGalopParser`,
the tables `calcGalopStateRule`, ...), the antlr flavor's exported names that
contain `Galop` after the grammar's name (`CalcGalopCtxPool`, the tables
`CalcGalopStateRule`, ...) other than those listed above, and the fields of
`CalcTree` and `CalcNodeData` are internal: they may change in any release.
