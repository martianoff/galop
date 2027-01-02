# TypeScript target API

`-Dlanguage=TypeScript`. Two flavors, picked with `-Dflavor`: `native` (the
default) and `antlr`. What the code means is ANTLR's, as
[DESIGN.md](../DESIGN.md#the-typescript-target) describes; this page lists the
names and signatures 1.0 promises. See [the index](README.md) for the
conventions and [STABILITY.md](../STABILITY.md) for what "promised" means.

The examples are what galop generates for
[`Calc.g4`](../../differential/convert/grammars/Calc.g4). Replace `Calc`,
`prog`, `stat`, `Assign`, ... with the grammar's names.

## Native flavor

Files: `calc_lexer.ts` and, for a combined grammar or a parser grammar with
`tokenVocab`, `calc_parser.ts`: ES modules with no dependency that pass
`tsc --strict`. The parser module re-exports the lexer module
(`export * from "./calc_lexer.js"`), so one import gives both.

The native flavor mirrors the [Python native flavor](python.md#native-flavor)
module for module, with TypeScript's names (`stopAtError`, `errorAt`,
`hiddenBefore`, `parseProgWithRecovery`, `mergeErrors`).

### Positions

Every position the native flavor gives counts **code points**, as ANTLR's
JavaScript runtime does (`CharStreams.fromString` decodes the string): a
token's `starts[i]` and `ends[i]`, its `columns[i]`, and the columns of
`LexError` and `ParseError`. They are not UTF-16 indexes into the
JavaScript string, so for text outside the Basic Multilingual Plane (an
emoji, for one) `src.slice(starts[i], ends[i])` is not the token's text: use
`text(i)` (or index `Array.from(src)`). Lines count from 1, columns from 0.
The antlr flavor's tokens are ANTLR's own, with ANTLR's positions. (The Go
and Rust targets count a token's offsets in bytes; see their pages.)

### Lexer (`calc_lexer.ts`)

| Item | What it is |
|---|---|
| `lex(src, line = 1, column = 0, mode = 0, stopAtError = false)` | Lexes `src`, counting from `line` and `column`, starting in lexer mode `mode` (`DEFAULT_MODE`, or another mode's constant). Token recognition errors are recorded in `errors` and lexing goes on; with `stopAtError` it stops at the first. A `popMode` with no saved mode throws `LexerModeError`. |
| `Tokens` | `types`, `starts`, `ends`, `lines`, `columns` (code points, see [Positions](#positions); lines from 1, columns from 0), ending with EOF; `hidden`, `errors`, `errorAt`, `stopped`, `src`; `length`, `token(i)`, `text(i)`, `hiddenText(i)`, `hiddenBefore(i)`. |
| `Token`, `HiddenToken` | Interfaces: `type`, `start`, `end`, `line`, `column`; and `channel`, `next`. |
| `LexError` | `line`, `column`, `msg`; `toString()` is ANTLR's `line L:C msg`. |
| `LexerModeError` | `errors`, `line`, `column`, `msg`. |
| `EOF`, `T__0`, `ID`, ..., `DEFAULT_CHANNEL`, `HIDDEN_CHANNEL`, a constant per channel, `DEFAULT_MODE` and a constant per other `mode` | Token types, channels and modes, numbered as ANTLR numbers them (`DEFAULT_MODE` is 0). |
| `LITERAL_NAMES`, `SYMBOLIC_NAMES`, `tokenName(t)` | Token names. |

<!-- api-check: -Dlanguage=TypeScript -visitor differential/convert/grammars/Calc.g4 => calc_lexer.ts -->
```ts
export const EOF = -1;
export const ID = 15;
export const DEFAULT_CHANNEL = 0;
export const HIDDEN_CHANNEL = 1;
export const DEFAULT_MODE = 0;
export const LITERAL_NAMES: readonly string[] = [
export const SYMBOLIC_NAMES: readonly string[] = [
export function tokenName(t: number): string {
export interface Token {
readonly type: number;
readonly start: number;
readonly end: number;
readonly line: number;
readonly column: number;
export interface HiddenToken extends Token {
readonly channel: number;
readonly next: number;
export class LexError {
readonly line: number;
readonly column: number;
readonly msg: string;
export class LexerModeError extends Error {
readonly errors: readonly LexError[];
export class Tokens {
readonly src: string;
readonly types: number[];
readonly starts: number[];
readonly ends: number[];
readonly lines: number[];
readonly columns: number[];
readonly hidden: HiddenToken[];
readonly errors: LexError[];
readonly errorAt: number[];
readonly stopped: boolean;
get length(): number {
token(i: number): Token {
text(i: number): string {
hiddenText(i: number): string {
hiddenBefore(i: number): HiddenToken[] {
export function lex(src: string, line: number = 1, column: number = 0, mode: number = 0, stopAtError: boolean = false): Tokens {
```

### Parser (`calc_parser.ts`)

| Item | What it is |
|---|---|
| `parseProg(tokens)` | Parses `tokens` (a `Tokens`, or a string to lex first) as rule `prog` and returns its node; throws `ParseError`, the first syntax error ANTLR reports. One function per rule. |
| `parseProgWithRecovery(tokens)` | Recovers as ANTLR's default error strategy does: `[node, errors]`. |
| `mergeErrors(tokens, root, errors)` | The lexer's errors and a recovering parse's, in the order ANTLR reports them. |
| `ParseError` | `line`, `column`, `msg`, `token`, `kind` (`NO_VIABLE_ALT`, `INPUT_MISMATCH`, `FAILED_PREDICATE` or 0); from a recovering parse also `node`, `kids`, `read`, `expected`, `start`, `lexed`. |
| `RULE_prog`, `RULE_NAMES`, `ALT_Assign`, `ALT_NAMES`, `LABEL_stat_target`, ... | Rule, labeled-alternative and label numbers. |

### Tree

A class per rule (`ProgNode`) and labeled alternative (`AssignNode extends
StatNode`), all extending `Node`, with ANTLR's getters as the `antlr4`
package's declarations give them: a list getter is overloaded, `stat()` for
the list and `stat(i)` for the i-th (or `null`); `ID()` is a `Terminal` or
`null`; a label is a getter with ANTLR's underscore, `_target`. See
[DESIGN.md](../DESIGN.md#the-typed-api-of-the-typescript-and-native-python-trees).

| `Node` | `Terminal` |
|---|---|
| `rule`, `ruleName`, `alt`, `start`, `stop` (token indexes), `children`, `childCount`, `getChild(i)`, `parent`, `getText()`, `toStringTree()`, `tree`, `index` | `type`, `text`, `getText()`, `line`, `column`, `index`, `isError`, `toStringTree()` |

### Listener and visitor

- **Listener** (by default): `CalcListener`, with `enterEveryRule`,
  `exitEveryRule`, `visitTerminal`, `visitErrorNode` and `enterX`/`exitX`;
  `walk(listener, tree)`.
- **Visitor** (with `-visitor`): the abstract class `CalcVisitor<R>`, with
  `visit`, `visitChildren`, `visitTerminal`, `visitErrorNode`, the abstract
  `defaultResult`, `aggregateResult`, `shouldVisitNextChild` and `visitX`.

<!-- api-check: -Dlanguage=TypeScript -visitor differential/convert/grammars/Calc.g4 => calc_parser.ts -->
```ts
export * from "./calc_lexer.js";
export const RULE_prog = 0;
export const RULE_NAMES: readonly string[] = [
export const NO_VIABLE_ALT = 1;
export const INPUT_MISMATCH = 2;
export const FAILED_PREDICATE = 3;
export class ParseError extends Error {
readonly line: number;
readonly column: number;
readonly msg: string;
readonly token: number;
readonly node: number;
readonly kids: number;
readonly read: number;
readonly expected: readonly number[];
readonly start: number;
readonly lexed: number;
get kind(): number {
export class Terminal {
readonly tree: Tree;
readonly index: number;
readonly isError: boolean;
get type(): number {
getText(): string {
get text(): string {
get line(): number {
get column(): number {
toStringTree(): string {
export class Node {
readonly tree: Tree;
readonly index: number;
get rule(): number {
get ruleName(): string {
get alt(): number {
get start(): number {
get stop(): number {
get children(): (Node | Terminal)[] {
get childCount(): number {
getChild(i: number): Node | Terminal | null {
get parent(): Node | null {
getText(): string {
toStringTree(): string {
export const ALT_Assign = 1;
export const ALT_NAMES: readonly (readonly string[])[] = [
export const LABEL_stat_target = 1;
export class ProgNode extends Node {
stat(): StatNode[];
stat(i: number): StatNode | null;
EOF(): Terminal | null {
export class StatNode extends Node {
export class AssignNode extends StatNode {
ID(): Terminal | null {
expr(): ExprNode | null {
get _target(): Terminal | null {
get _value(): ExprNode | null {
export class PrintNode extends StatNode {
expr(): ExprNode[];
expr(i: number): ExprNode | null;
get _args(): ExprNode[] {
export abstract class CalcVisitor<R> {
visit(tree: Node | Terminal): R {
visitChildren(node: Node): R {
visitTerminal(node: Terminal): R {
visitErrorNode(node: Terminal): R {
protected abstract defaultResult(): R;
protected aggregateResult(aggregate: R, nextResult: R): R {
protected shouldVisitNextChild(node: Node, currentResult: R): boolean {
visitProg(node: ProgNode): R {
visitAssign(node: AssignNode): R {
export class CalcListener {
enterEveryRule(node: Node): void {}
exitEveryRule(node: Node): void {}
visitTerminal(node: Terminal): void {}
visitErrorNode(node: Terminal): void {}
enterProg(node: ProgNode): void {}
exitProg(node: ProgNode): void {}
enterAssign(node: AssignNode): void {}
export function walk(listener: CalcListener, tree: Node): void {
export function mergeErrors(tokens: Tokens, root: Node, errors: readonly ParseError[]): { line: number; column: number; msg: string }[] {
export function parseProg(tokens: Tokens | string): ProgNode {
export function parseProgWithRecovery(tokens: Tokens | string): [ProgNode, ParseError[]] {
export function parseStat(tokens: Tokens | string): StatNode {
```

## Antlr flavor

Files: `CalcGalopLexer.ts` and `CalcGalopParser.ts`, next to the modules
ANTLR's TypeScript target generates (generate them as before), on the
`antlr4` npm package, ANTLR 4.13's runtime.

| Item | What it is |
|---|---|
| `CalcGalopLexer` (default export) | A subclass of the runtime's `Lexer` that stands in for ANTLR's `CalcLexer`. Its modes are ANTLR's: `CalcGalopLexer.DEFAULT_MODE` (the runtime's) and a static constant per other mode; start in one with the runtime's `mode(m)` or `pushMode(m)`. |
| `CalcGalopParser` (default export) | A subclass of ANTLR's `CalcParser`; the module re-exports `CalcParser.js`, so the contexts come from the same import. |
| `parser.prog()` | ANTLR's rule method: ANTLR's context (`ProgContext`), error-recovered as ANTLR recovers, every error reported to the error listeners. Listeners, visitors and error listeners see what they see with ANTLR's parser, error recovery and `BailErrorStrategy` included. |
| `parser.parseProg()` | The first syntax error ANTLR reports, thrown as a `CalcGalopSyntaxError`, reporting nothing to the parser's error listeners and using no error strategy; without one, what `prog()` returns. The lexer's errors all go to the lexer's error listeners first. One method per rule, as Go's `ParseProg()`. |
| `CalcGalopSyntaxError` | An `Error`: `token` (ANTLR's offending `Token`) and `msg` (ANTLR's message); `message` is ANTLR's `line L:C msg`. |

For a grammar with code in its parser rules, the parser subclass is ANTLR's
parser, unchanged but for the `parse<Rule>` methods and the syntax error class
(see [Grammar code](#grammar-code)). Rules `x` and `parseX` are an error: both
would get a method `parseX`. What differs from ANTLR's parser is in
[DESIGN.md](../DESIGN.md#the-typescript-antlr-flavor). A rule method reads the
token stream to EOF before it parses, then leaves it holding what ANTLR's
parse read, and an exception the lexer throws comes where ANTLR's parse would
meet it; the lexer is still asked for every token (see
[DESIGN.md](../DESIGN.md#where-the-antlr-flavors-leave-the-token-stream)). A
simulator put in the lexer's `_interp`, such as one whose `consume` counts a
lone `\r` as a line break, counts the lines as in ANTLR's lexer. A
difference matters to a program with an error strategy of its own: a rule
method recovers as ANTLR's `DefaultErrorStrategy` does whatever the parser's
`_errHandler` is, and calls none of its methods, a subclass of
`DefaultErrorStrategy` that overrides them included; under a
`BailErrorStrategy` (or a subclass) it calls only the method that throws, its
`recover` (after a failed prediction or predicate, which it reports itself,
not through `reportError`) or its `recoverInline` (after a failed match). A
grammar with code in its parser rules gets ANTLR's parser, which calls the
strategy as ANTLR's does.

<!-- api-check: -Dlanguage=TypeScript -Dflavor=antlr differential/convert/grammars/Calc.g4 => CalcGalopLexer.ts -->
```ts
export default class CalcGalopLexer extends Lexer {
constructor(input: CharStream) {
nextToken(): Token {
```

<!-- api-check: -Dlanguage=TypeScript -Dflavor=antlr differential/convert/grammars/Calc.g4 => CalcGalopParser.ts -->
```ts
export * from "./CalcParser.js";
export class CalcGalopSyntaxError extends Error {
readonly token: Token;
readonly msg: string;
export default class CalcGalopParser extends _ANTLRParser {
prog(): _A.ProgContext {
parseProg(): _A.ProgContext {
stat(): _A.StatContext {
parseStat(): _A.StatContext {
```

## Grammar code

Code in the grammar is TypeScript, run as ANTLR's TypeScript target runs it
(see the README's [Code in parser rules](../../README.md#code-in-parser-rules)
and [DESIGN.md](../DESIGN.md#code-in-parser-rules)).

- **Lexer code** (actions, predicates, `@lexer::header`, `@lexer::members`,
  `superClass`) runs in both flavors' lexers (see
  [DESIGN.md](../DESIGN.md#actions-and-predicates-in-lexer-rules)).
- **Parser code** runs in the native flavor: such a grammar also gets
  `<Grammar>Parser` (`CodeParser` for
  [`Code.g4`](../../differential/typescript/Code.g4)), with the `@members`
  and ANTLR's context classes. `new CodeParser(tokens).parseProg(args)` runs
  the code and returns the tree's root (`parser.result` is ANTLR's context);
  the module's `parseProg(tokens, args)` does the same with a new parser. The
  parser's `superClass`, `contextSuperClass` and `TokenLabelType` are
  rejected. In the antlr flavor, ANTLR's parser runs the code:
  `CodeGalopParser` extends `CodeParser`, and its `parseProg(level)` takes
  the rule's arguments, with the types `CodeParser.prog` declares, and
  behaves as a code-free grammar's `parseProg()`: the lexer's errors all go
  to the lexer's error listeners first, then ANTLR's rule method runs with
  ANTLR's default error strategy and throws the first syntax error it
  reports (the code's own `notifyErrorListeners` included) as a
  `CodeGalopSyntaxError`; the parser's error listeners hear nothing, and
  they and its error strategy are back after it.

<!-- api-check: -Dlanguage=TypeScript differential/typescript/Code.g4 => code_parser.ts -->
```ts
result: ParserRuleContext | null = null;
export class CodeParser extends _CodeParser {
parseProg(level: number): ProgNode {
parseProgWithRecovery(level: number): [ProgNode, ParseError[]] {
export function parseProg(tokens: Tokens | string, level: number): ProgNode {
export function parseProgWithRecovery(tokens: Tokens | string, level: number): [ProgNode, ParseError[]] {
```

<!-- api-check: -Dlanguage=TypeScript -Dflavor=antlr differential/typescript/Code.g4 => CodeGalopParser.ts -->
```ts
export * from "./CodeParser.js";
export class CodeGalopSyntaxError extends Error {
export default class CodeGalopParser extends _ANTLRParser {
parseProg(level: Parameters<_ANTLRParser["prog"]>[0]): _A.ProgContext {
```

## Options

| Option | Effect |
|---|---|
| `-Dflavor=native\|antlr` | The flavor (`native` by default); error 508 for another. |
| `-listener` / `-no-listener`, `-visitor` / `-no-visitor` | The native flavor's listener (on by default) and visitor (off). |
| `-DlexerDepth=n` | The lexer DFA's rule-call depth (12 by default). |
| `-package` | Ignored. |

## Toolchain

The generated modules are ES modules for ES2022, compiled in galop's tests
with `tsc --strict --target ES2022 --module ES2022 --moduleResolution
Bundler`. galop tests them with TypeScript 5.9.3 on Node.js 22.23.4; the
antlr flavor with the `antlr4` npm package 4.13.2 and ANTLR 4.13.1's
TypeScript target. Those are the versions known to work, not floors that
older versions were checked against.

A program that starts often, such as a command-line tool, spends most of its
start-up compiling the generated modules, above all for a large grammar.
Node.js 22 and later can keep the compiled code on disk: set
`NODE_COMPILE_CACHE=<directory>`, or call `module.enableCompileCache()` (from
`node:module`) before importing the parser with `import()`. For a grammar of
85 KB, importing the native flavor's lexer and parser took 32 ms without the
cache and 19 ms with it, from the second run on.

## Not part of the API

Names starting with `_` (`_galopItems` included), the protected `__` methods
of `Node`, and the arrays `Tree` holds (`rule`, `kidList`, `tokenLabels`,
...) are internal.
