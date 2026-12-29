# Java target API

`-Dlanguage=Java`. Two flavors, picked with `-Dflavor`: `native` (the
default) and `antlr`. What the code means is ANTLR's, as
[DESIGN.md](../DESIGN.md#the-java-target) describes; this page lists the
names and signatures 1.0 promises. See [the index](README.md) for the
conventions and [STABILITY.md](../STABILITY.md) for what "promised" means.

The examples are what galop generates for
[`Calc.g4`](../../differential/convert/grammars/Calc.g4) with
`-package calc`. Replace `Calc`, `prog`, `stat`, `Assign`, ... with the
grammar's names.

## Native flavor

Files: `CalcLexer.java` and, for a combined grammar or a parser grammar with
`tokenVocab`, `CalcParser.java`, in the package `-package` names (none by
default). No dependency; both compile with `javac -Xlint:all -Werror` for Java
11 and later (see [Toolchain](#toolchain)). Any number of threads may lex and
parse at once.

The API mirrors the [TypeScript native flavor](typescript.md#native-flavor),
with Java's types: lists are `List`, nodes' getters are methods, and the
classes are nested in `CalcLexer` and `CalcParser`.

### Lexer (`CalcLexer`)

| Item | What it is |
|---|---|
| `CalcLexer.lex(src)`, `CalcLexer.lex(src, line, column, mode, stopAtError)` | Lexes `src`, from line 1, column 0, in `DEFAULT_MODE`; or from `line` and `column` (for text cut from a larger input), starting in lexer mode `mode` (`DEFAULT_MODE` or another mode constant). Token recognition errors are recorded in `errors` and lexing goes on; with `stopAtError` it stops at the first. A `popMode` with no saved mode throws `LexerModeError`. |
| `CalcLexer.Tokens` | `types`, `starts`, `ends`, `lines`, `columns`, ending with EOF (see [Positions](#positions)); `hidden`, `errors`, `errorAt`, `stopped`, `src`; `length()`, `token(i)`, `text(i)`, `hiddenText(i)`, `hiddenBefore(i)`. |
| `CalcLexer.Token`, `CalcLexer.HiddenToken` | `type`, `start`, `end`, `line`, `column`; and `channel`, `next`. |
| `CalcLexer.LexError` | `line`, `column`, `msg`; `toString()` is ANTLR's `line L:C msg`. |
| `CalcLexer.LexerModeError` | An unchecked exception: `errors`, `line`, `column`, `msg`. |
| `EOF`, `T__0`, `ID`, ..., `DEFAULT_CHANNEL`, `HIDDEN_CHANNEL`, a constant per channel, `DEFAULT_MODE` and a constant per other `mode` | Token types, channels and lexer modes, numbered as ANTLR numbers them (`DEFAULT_MODE` is 0). A name Java or the class already uses gets a trailing underscore (`String_`). |
| `LITERAL_NAMES`, `SYMBOLIC_NAMES`, `tokenName(t)` | Token names. |

<!-- api-check: -Dlanguage=Java -visitor -package calc differential/convert/grammars/Calc.g4 => CalcLexer.java -->
```java
public final class CalcLexer {
public static final int EOF = -1;
public static final int ID = 15;
public static final int DEFAULT_CHANNEL = 0;
public static final int HIDDEN_CHANNEL = 1;
public static final int DEFAULT_MODE = 0;
public static final List<String> LITERAL_NAMES
public static final List<String> SYMBOLIC_NAMES
public static String tokenName(int t) {
public static class Token {
public final int type;
public final int start;
public final int end;
public final int line;
public final int column;
public static final class HiddenToken extends Token {
public final int channel;
public final int next;
public static final class LexError {
public final int line;
public final int column;
public final String msg;
public static final class LexerModeError extends RuntimeException {
public final transient List<LexError> errors;
public static final class Tokens {
public final String src;
public final int[] types;
public final int[] starts;
public final int[] ends;
public final int[] lines;
public final int[] columns;
public final List<HiddenToken> hidden;
public final List<LexError> errors;
public final int[] errorAt;
public final boolean stopped;
public int length() {
public Token token(int i) {
public String text(int i) {
public String hiddenText(int i) {
public List<HiddenToken> hiddenBefore(int i) {
public static Tokens lex(String src) {
public static Tokens lex(String src, int line, int column, int mode, boolean stopAtError) {
```

### Positions

A token's `start` and `end` (and a hidden token's, and `Tokens.starts` and
`ends`) are the span `[start, end)` of its text in `src`, as `String` indexes:
UTF-16 chars, so `src.substring(start, end)` is the text. Lines count from 1,
and columns count code points from 0, as ANTLR counts them: a character
beyond the BMP (an emoji) is two chars of a span and one column. The same
holds for the line and column of a `LexError`, a `ParseError` and a
`Terminal`. `ParseError`'s `token`, `start` and `read` are token indexes.

### Parser (`CalcParser`)

| Item | What it is |
|---|---|
| `CalcParser.parseProg(tokens)`, `parseProg(src)` | Parses as rule `prog` and returns its node; throws `ParseError`, the first syntax error ANTLR reports. One pair per rule. |
| `CalcParser.parseProgWithRecovery(tokens)`, `(src)` | Recovers as ANTLR's default error strategy does: a `Recovered<ProgNode>`, with `root` and `errors`. |
| `CalcParser.mergeErrors(recovered)` | The lexer's errors and a recovering parse's, in the order ANTLR reports them. |
| `CalcParser.ParseError` | An unchecked exception: `line`, `column`, `msg`, `token`, `start`, `read`, `kind()` (`NO_VIABLE_ALT`, `INPUT_MISMATCH`, `FAILED_PREDICATE` or 0). |
| `RULE_prog`, `RULE_NAMES`, `ALT_Assign`, `ALT_NAMES`, `LABEL_stat_target`, ... | Rule, labeled-alternative and label numbers. |

### Tree

A nested class per rule (`ProgNode`) and labeled alternative (`AssignNode
extends StatNode`), all extending `Node`, with ANTLR's Java getters:
`stat()` is the list and `stat(i)` the i-th (or `null`), `ID()` a `Terminal`
or `null`, and a label is a method (`target()`, `args()`). A getter named like
a method of `Node` or `Object` gets a trailing underscore (`start_()`).

| `Node` | `Terminal` |
|---|---|
| `rule()`, `ruleName()`, `alt()`, `start()`, `stop()` (token indexes), `children()`, `childCount()`, `getChild(i)`, `parent()`, `getText()`, `toStringTree()`, `tree`, `index` | `type()`, `getText()`, `line()`, `column()`, `index`, `isError`, `toStringTree()` |

### Listener and visitor

- **Listener** (by default): `CalcParser.CalcListener`, with
  `enterEveryRule`, `exitEveryRule`, `visitTerminal`, `visitErrorNode` and
  `enterX`/`exitX`; `CalcParser.walk(listener, tree)`.
- **Visitor** (with `-visitor`): `CalcParser.CalcVisitor<R>`, with `visit`,
  `visitChildren`, `visitTerminal`, `visitErrorNode`, the protected
  `defaultResult`, `aggregateResult` and `shouldVisitNextChild`, and `visitX`.

<!-- api-check: -Dlanguage=Java -visitor -package calc differential/convert/grammars/Calc.g4 => CalcParser.java -->
```java
public final class CalcParser {
public static final int RULE_prog = 0;
public static final List<String> RULE_NAMES
public static final int NO_VIABLE_ALT = 1;
public static final int INPUT_MISMATCH = 2;
public static final int FAILED_PREDICATE = 3;
public static final class ParseError extends RuntimeException {
public final int line;
public final int column;
public final String msg;
public final int token;
public final int start;
public final int read;
public int kind() {
public static final class Tree {
public final CalcLexer.Tokens tokens;
public Node node(int i) {
public static final class Terminal {
public final Tree tree;
public final int index;
public final boolean isError;
public int type() {
public String getText() {
public int line() {
public int column() {
public String toStringTree() {
public static class Node {
public final Tree tree;
public final int index;
public final int rule() {
public final String ruleName() {
public final int alt() {
public final int start() {
public final int stop() {
public final List<Object> children() {
public final int childCount() {
public final Object getChild(int i) {
public final Node parent() {
public final String getText() {
public final String toStringTree() {
public static final int ALT_Assign = 1;
public static final List<List<String>> ALT_NAMES
public static final int LABEL_stat_target = 1;
public static final class ProgNode extends Node {
public List<StatNode> stat() {
public StatNode stat(int i) {
public Terminal EOF() {
public static class StatNode extends Node {
public static final class AssignNode extends StatNode {
public Terminal ID() {
public ExprNode expr() {
public Terminal target() {
public ExprNode value() {
public static final class PrintNode extends StatNode {
public List<ExprNode> expr() {
public ExprNode expr(int i) {
public List<ExprNode> args() {
public static class CalcVisitor<R> {
public R visit(Terminal t) {
public R visitChildren(Node node) {
public R visitTerminal(Terminal node) {
public R visitErrorNode(Terminal node) {
protected R defaultResult() {
protected R aggregateResult(R aggregate, R nextResult) {
protected boolean shouldVisitNextChild(Node node, R currentResult) {
public R visit(Node n) {
public R visitProg(ProgNode node) {
public R visitAssign(AssignNode node) {
public static class CalcListener {
public void enterEveryRule(Node node) {}
public void exitEveryRule(Node node) {}
public void visitTerminal(Terminal node) {}
public void visitErrorNode(Terminal node) {}
public void enterProg(ProgNode node) {}
public void exitProg(ProgNode node) {}
public void enterAssign(AssignNode node) {}
public static void walk(CalcListener listener, Node tree) {
public static final class Recovered<T extends Node> {
public final T root;
public final List<ParseError> errors;
public static List<ParseError> mergeErrors(Recovered<?> recovered) {
public static ProgNode parseProg(CalcLexer.Tokens tokens) {
public static ProgNode parseProg(String src) {
public static Recovered<ProgNode> parseProgWithRecovery(CalcLexer.Tokens tokens) {
public static Recovered<ProgNode> parseProgWithRecovery(String src) {
```

## Antlr flavor

Files: `CalcGalopLexer.java` and `CalcGalopParser.java`, compiled with the
classes ANTLR's Java target generates (generate them as before), on ANTLR's
Java runtime, 4.13.

| Item | What it is |
|---|---|
| `new CalcGalopLexer(CharStream)` | A subclass of the runtime's `Lexer` that stands in for ANTLR's `CalcLexer`. |
| `new CalcGalopParser(TokenStream)` | A subclass of the runtime's `Parser`. ANTLR's rule methods are final, so it extends `Parser`, not `CalcParser`: a program declares it as `CalcGalopParser`. Its rule methods (`prog()`, ...) return `CalcParser`'s contexts, and listeners, visitors and error listeners see what they see with ANTLR's parser, error recovery and `BailErrorStrategy` included. |
| `p.parseProg()` | Parses as `prog()` does, but throws `CalcGalopParser.SyntaxError` at the first syntax error ANTLR reports, instead of reporting it and recovering; the parser's error listeners hear nothing during the parse and are back after it. The lexer's errors go to the lexer's error listeners as the parse reads the tokens, up to that error. Without a syntax error it returns `prog()`'s context. One method per rule (Go's `p.ParseProg()`). |
| `CalcGalopParser.SyntaxError` | An unchecked exception: `token` (the offending `Token`), `line`, `column`, `msg`, as the error listeners would get them; `getMessage()` is ANTLR's `line L:C msg`, and `getCause()` the `RecognitionException` ANTLR reports the error with, or `null` (extraneous and missing tokens). |

Positions are the runtime's: a `CharStream`'s indexes and a token's column
count code points. Rules `x` and `parseX` in one grammar would get methods of
the same name, so the antlr flavor rejects them.

For a grammar with code in its parser rules, the parser class is ANTLR's
parser, unchanged but for the `parse<Rule>` methods and `SyntaxError` (see
[Grammar code](#grammar-code)). What differs from ANTLR's parser is in
[DESIGN.md](../DESIGN.md#the-java-antlr-flavor). A rule method reads the token
stream to EOF before it parses, then leaves it holding what ANTLR's parse
read, and an exception the token source throws comes where ANTLR's parse would
meet it; the token source is still asked for every token (see
[DESIGN.md](../DESIGN.md#where-the-antlr-flavors-leave-the-token-stream)). An
interpreter set with `setInterpreter`, such as one whose `consume` counts a
lone `\r` as a line break, counts the lines as in ANTLR's lexer. A
difference matters to a program with an error strategy of its own: a rule
method recovers as ANTLR's `DefaultErrorStrategy` does whatever
`getErrorHandler()` is, and calls none of its methods, a subclass of
`DefaultErrorStrategy` that overrides them included; under a
`BailErrorStrategy` (or a subclass) it calls only the method that throws, its
`recover` (after a failed prediction or predicate, which it reports itself,
not through `reportError`) or its `recoverInline` (after a failed match). A
grammar with code in its parser rules gets ANTLR's parser, which calls the
strategy as ANTLR's does.

<!-- api-check: -Dlanguage=Java -Dflavor=antlr -package calc differential/convert/grammars/Calc.g4 => CalcGalopLexer.java -->
```java
public class CalcGalopLexer extends Lexer {
public CalcGalopLexer(CharStream input) {
public Token nextToken() {
```

<!-- api-check: -Dlanguage=Java -Dflavor=antlr -package calc differential/convert/grammars/Calc.g4 => CalcGalopParser.java -->
```java
public class CalcGalopParser extends Parser {
public CalcGalopParser(TokenStream input) {
public final CalcParser.ProgContext prog() throws RecognitionException {
public final CalcParser.ProgContext parseProg() {
public final CalcParser.StatContext stat() throws RecognitionException {
public final CalcParser.StatContext parseStat() {
public static final class SyntaxError extends RuntimeException {
public final transient Token token;
public final int line;
public final int column;
public final String msg;
```

## Grammar code

Code in the grammar is Java, run as ANTLR's Java target runs it (see the
README's [Code in parser rules](../../README.md#code-in-parser-rules) and
[DESIGN.md](../DESIGN.md#code-in-parser-rules)).

- **Lexer code** (actions, predicates, `@lexer::header`, `@lexer::members`,
  `superClass`) runs in both flavors' lexers; the lexer extends the
  `superClass` (see [DESIGN.md](../DESIGN.md#a-lexers-superclass)).
- **Parser code** runs in the native flavor: `CalcParser` then also holds the
  `@members`, ANTLR's constants and context classes (`CodeParser` for
  [`Code.g4`](../../differential/java/Code.g4)). `new
  CodeParser(tokens).parseProg(args)` runs the code and returns the tree's
  root (`parser.result` is ANTLR's context); the static `parseProg(tokens,
  args)` does the same with a new parser. The parser's `superClass`,
  `contextSuperClass` and `TokenLabelType` are rejected. In the antlr flavor,
  ANTLR's parser runs the code: `CodeGalopParser` extends `CodeParser`, and
  its `parseProg(level)` takes the rule's arguments.

<!-- api-check: -Dlanguage=Java -package code differential/java/Code.g4 => CodeParser.java -->
```java
public class CodeParser {
public ParserRuleContext result;
public CodeParser(CodeLexer.Tokens tokens) {
public CodeParser(String src) {
public ProgNode parseProg(int level) {
public Recovered<ProgNode> parseProgWithRecovery(int level) {
public static ProgNode parseProg(CodeLexer.Tokens _tokens, int level) {
public static Recovered<ProgNode> parseProgWithRecovery(CodeLexer.Tokens _tokens, int level) {
```

<!-- api-check: -Dlanguage=Java -Dflavor=antlr -package code differential/java/Code.g4 => CodeGalopParser.java -->
```java
public class CodeGalopParser extends CodeParser {
public CodeGalopParser(TokenStream input) {
public final CodeParser.ProgContext parseProg(int level) {
public static final class SyntaxError extends RuntimeException {
```

## Options

| Option | Effect |
|---|---|
| `-package name` | The package of the generated classes (none by default). A `package` in the grammar's `@header` declares it too, as in ANTLR: a combined grammar's unscoped `@header` is the lexer's and the parser's. |
| `-Dflavor=native\|antlr` | The flavor (`native` by default); error 508 for another. |
| `-listener` / `-no-listener`, `-visitor` / `-no-visitor` | The native flavor's listener (on by default) and visitor (off). |
| `-DlexerDepth=n` | The lexer DFA's rule-call depth (12 by default). |

## Toolchain

The generated code is meant to compile and run on Java 11 and later; the
antlr flavor also needs ANTLR's Java runtime, 4.13. CI does not check Java 11
yet: the tests compile and run on JDK 17.

## Not part of the API

Members starting with `_`, package-private members (a `ParseError`'s `node`,
`kids` and `lexed`), and the arrays `Tree` holds (`rule`, `kidList`,
`tokenLabels`, ...) are internal.
