# Rust target API

`-Dlanguage=Rust`. One flavor, `native`: ANTLR has no Rust runtime for an
`antlr` flavor to run on. What the code means is ANTLR's, as
[DESIGN.md](../DESIGN.md#the-rust-target) describes, and the differences are
listed in [one place](../DESIGN.md#where-the-rust-target-differs-from-antlr);
this page lists the names and signatures 1.0 promises. See
[the index](README.md) for the conventions and
[STABILITY.md](../STABILITY.md) for what "promised" means. The README's
[Rust](../../README.md#rust) section shows the API in programs CI builds and
runs.

The examples are what galop generates for
[`Calc.g4`](../../differential/convert/grammars/Calc.g4) with `-visitor`.
Replace `calc`, `Calc`, `prog`, `stat`, `Assign`, ... with the grammar's
names.

## Modules

`calc_lexer.rs` and, for a combined grammar or a parser grammar with
`tokenVocab`, `calc_parser.rs`, which reads the lexer as
`super::calc_lexer`: a crate declares them side by side (`pub mod
calc_lexer; pub mod calc_parser;`, or privately in a binary) or includes them
from `build.rs`'s output. `-package` does not apply. They need only `std`,
build with Rust 1.70 and later (edition 2021), pass `cargo clippy` with no
warning and are left unchanged by `rustfmt` (but for a rule's code, pasted as
written). Any number of threads may lex and parse at once; there is no
`unsafe` code.

## Lexer (`calc_lexer`)

| Item | What it is |
|---|---|
| `lex(src)` | Lexes `src`. Token recognition errors are recorded in `errors` and lexing goes on. |
| `lex_with(src, LexOptions::default().line(l).column(c).mode(m).stop_at_error(true))` | Lexes text cut from a larger input, from a lexer mode (`mode::DEFAULT_MODE` unless `mode` says otherwise), or stopping at the first error. |
| `Tokens<'src>` | `src`, `tokens` (the default channel's, ending with EOF), `hidden`, `errors`, `stopped`; `text(i)`, `hidden_text(i)`, `hidden_before(i)`. |
| `Token` | `kind`, `start` and `end` (**byte** offsets into `src`), `line` (from 1), `column` (code points, from 0); `span()`, `text(src)`. |
| `HiddenToken` | `token`, `channel`, `next`. |
| `LexError`, `LexErrorKind` | `kind` (`TokenRecognition`, `PopModeWithNoSavedMode`, `InputTooLarge`; non-exhaustive), `line`, `column`, `message`, `token_index` (the token after it, where ANTLR reports it). `Display` is ANTLR's `line L:C message`. |
| `token::EOF`, `token::ID`, ..., `channel::DEFAULT_CHANNEL`, ..., `mode::DEFAULT_MODE`, ... | Token types, channels and modes (a constant per mode, the default mode's included), numbered as ANTLR numbers them. |
| `LITERAL_NAMES`, `SYMBOLIC_NAMES`, `token_name(kind)` | Token names. |

### Positions

A `Token`'s `start` and `end` are **byte** offsets into `src`, which is
UTF-8: `span()` is `start..end`, and `&src[tok.span()]` is the token's text
(`text(src)`). They are not ANTLR's `startIndex` and `stopIndex`, which count
code points (`stopIndex` is the last one, not the one after it); the Python
and TypeScript targets count code points too, the Java target UTF-16 chars.
`line` counts from 1 and `column` counts code points from 0, as ANTLR's
`line` and `charPositionInLine` do, and so do the errors' `line` and
`column`. For input
that is all ASCII the two counts agree. Grammar code reads ANTLR's tokens
(`CommonToken`), whose `start` and `stop` are ANTLR's code-point indexes.

<!-- api-check: -Dlanguage=Rust -visitor differential/convert/grammars/Calc.g4 => calc_lexer.rs -->
```rust
pub mod token {
pub const EOF: i32 = -1;
pub const ID: i32 = 15;
pub mod channel {
pub const DEFAULT_CHANNEL: i32 = 0;
pub const HIDDEN_CHANNEL: i32 = 1;
pub mod mode {
pub const DEFAULT_MODE: usize = 0;
pub static LITERAL_NAMES: [&str; 18] = [
pub static SYMBOLIC_NAMES: [&str; 18] = [
pub fn token_name(kind: i32) -> &'static str {
pub struct Token {
pub kind: i32,
pub start: u32,
pub end: u32,
pub line: u32,
pub column: u32,
pub fn span(&self) -> Range<usize> {
pub fn text<'a>(&self, src: &'a str) -> &'a str {
pub struct HiddenToken {
pub token: Token,
pub channel: i32,
pub next: usize,
pub enum LexErrorKind {
TokenRecognition,
PopModeWithNoSavedMode,
InputTooLarge,
pub struct LexError {
pub kind: LexErrorKind,
pub line: u32,
pub column: u32,
pub message: String,
pub token_index: usize,
pub struct LexOptions {
pub line: u32,
pub column: u32,
pub mode: usize,
pub stop_at_error: bool,
pub fn line(mut self, line: u32) -> Self {
pub fn column(mut self, column: u32) -> Self {
pub fn mode(mut self, mode: usize) -> Self {
pub fn stop_at_error(mut self, stop: bool) -> Self {
pub struct Tokens<'src> {
pub src: &'src str,
pub tokens: Vec<Token>,
pub hidden: Vec<HiddenToken>,
pub errors: Vec<LexError>,
pub stopped: bool,
pub fn text(&self, i: usize) -> &'src str {
pub fn hidden_text(&self, i: usize) -> &'src str {
pub fn hidden_before(&self, i: usize) -> &[HiddenToken] {
pub fn lex(src: &str) -> Tokens<'_> {
pub fn lex_with(src: &str, opts: LexOptions) -> Tokens<'_> {
```

## Parser (`calc_parser`)

| Item | What it is |
|---|---|
| `parse_prog(src)`, `parse_prog_tokens(tokens)` | Parses as rule `prog`: `Ok(tree)`, or `Err` with the first syntax error ANTLR reports. One pair per rule. |
| `parse_prog_with_recovery(src)`, `parse_prog_with_recovery_tokens(tokens)` | Recovers as ANTLR's default error strategy does: the tree ANTLR's recovery builds, with its error nodes, and `tree.syntax_errors()`, every syntax error ANTLR reports, in order. |
| `ParseError`, `ParseErrorKind` | `kind` (`NoViableAlt`, `InputMismatch`, `FailedPredicate`, `ExtraneousInput`, `MissingToken`, `NoEof`, `Internal`; non-exhaustive), `line`, `column`, `message`, `token_index`, `start_index`. `Display` is ANTLR's `line L:C message`. |
| `Tree<'src, R>` | Owns the tokens and the nodes: `root()` (of the rule's node type), `tokens()`, `into_tokens()`, `syntax_errors()`, `merged_errors()`, `node_count()`, `node(i)`, `to_string_tree()`. |
| `tree.merged_errors()`, `AnyError<'t>` | The lexer's errors (`tokens().errors`) and `syntax_errors()` in the order ANTLR's lexer and parser report them: each an `AnyError::Lex(&LexError)` or `AnyError::Syntax(&ParseError)` (non-exhaustive), with `line()`, `column()`, `message()` and ANTLR's `Display`. ANTLR's token stream lexes as the parser reads, so a lexer error comes before the first syntax error reported once the parser had read the token after it (`token_index`), and one past where the parse stopped reading is not reported. |
| `rule::prog`, ..., `RULE_NAMES` | Rule indexes and names. |

### Tree

Nodes are `Copy` handles that borrow the tree. `Node<'t>` has ANTLR's
context's tree methods under Rust names; each rule and labeled alternative
has a node type (`ProgNode<'t>`, `AssignNode<'t>`), a newtype of `Node` that
derefs to it, with `cast(node)`, `node()` and ANTLR's getters in snake case:
`stat_all()` is ANTLR's list `stat()` (an iterator), `stat(i)` the i-th, a
token getter keeps ANTLR's name (`ID()`, `Option<Terminal>`), and a label is a
method (`target()`, `args()`). A labeled rule's node has `typed()`, its
alternative as an enum (`Stat::Assign(AssignNode)`). Names that clash with
Rust keywords or the node's own methods get a trailing underscore. See
[DESIGN.md](../DESIGN.md#the-rust-parser).

<!-- api-check: -Dlanguage=Rust -visitor differential/convert/grammars/Calc.g4 => calc_parser.rs -->
```rust
pub mod token {
pub mod rule {
pub const prog: usize = 0;
pub static RULE_NAMES: [&str; 6] = ["prog", "stat", "expr", "term", "factor", "primary"];
pub enum ParseErrorKind {
NoViableAlt,
InputMismatch,
FailedPredicate,
ExtraneousInput,
MissingToken,
NoEof,
Internal,
pub struct ParseError {
pub kind: ParseErrorKind,
pub line: u32,
pub column: u32,
pub message: String,
pub token_index: Option<usize>,
pub start_index: Option<usize>,
pub enum AnyError<'t> {
Lex(&'t LexError),
Syntax(&'t ParseError),
pub fn line(self) -> u32 {
pub fn column(self) -> u32 {
pub fn message(self) -> &'t str {
pub struct Tree<'src, R> {
pub fn tokens(&self) -> &Tokens<'src> {
pub fn into_tokens(self) -> Tokens<'src> {
pub fn syntax_errors(&self) -> &[ParseError] {
pub fn merged_errors(&self) -> Vec<AnyError<'_>> {
pub fn node_count(&self) -> usize {
pub fn node(&self, i: usize) -> Option<Node<'_>> {
pub fn to_string_tree(&self) -> String {
pub fn root(&self) -> R::At<'_> {
pub trait Root {
pub struct Node<'t> {
pub fn index(self) -> usize {
pub fn rule(self) -> usize {
pub fn rule_name(self) -> &'static str {
pub fn alt(self) -> usize {
pub fn start(self) -> Terminal<'t> {
pub fn stop(self) -> Option<Terminal<'t>> {
pub fn parent(self) -> Option<Node<'t>> {
pub fn child_count(self) -> usize {
pub fn child(self, i: usize) -> Option<Child<'t>> {
pub fn children(self) -> Children<'t> {
pub fn text(self) -> String {
pub fn to_string_tree(self) -> String {
pub fn tokens(self) -> &'t Tokens<'t> {
pub struct Terminal<'t> {
pub fn index(self) -> usize {
pub fn token(self) -> Token {
pub fn is_error(self) -> bool {
pub fn is_missing(self) -> bool {
pub fn kind(self) -> i32 {
pub fn text(self) -> &'t str {
pub fn line(self) -> u32 {
pub fn column(self) -> u32 {
pub fn hidden_before(self) -> &'t [HiddenToken] {
pub fn to_string_tree(self) -> String {
pub enum Child<'t> {
pub fn node(self) -> Option<Node<'t>> {
pub fn terminal(self) -> Option<Terminal<'t>> {
pub struct Children<'t> {
pub struct ProgNode<'t>(Node<'t>);
pub fn cast(node: Node<'t>) -> Option<Self> {
pub fn node(self) -> Node<'t> {
pub fn stat_all(self) -> impl DoubleEndedIterator<Item = StatNode<'t>> + 't {
pub fn stat(self, i: usize) -> Option<StatNode<'t>> {
pub fn EOF(self) -> Option<Terminal<'t>> {
pub struct StatNode<'t>(Node<'t>);
pub fn typed(self) -> Stat<'t> {
pub struct AssignNode<'t>(Node<'t>);
pub fn ID(self) -> Option<Terminal<'t>> {
pub fn expr(self) -> Option<ExprNode<'t>> {
pub fn target(self) -> Option<Terminal<'t>> {
pub fn value(self) -> Option<ExprNode<'t>> {
pub struct PrintNode<'t>(Node<'t>);
pub fn expr_all(self) -> impl DoubleEndedIterator<Item = ExprNode<'t>> + 't {
pub fn expr(self, i: usize) -> Option<ExprNode<'t>> {
pub fn args(self) -> impl DoubleEndedIterator<Item = ExprNode<'t>> + 't {
pub enum Stat<'t> {
Assign(AssignNode<'t>),
Stat(StatNode<'t>),
pub fn parse_prog(src: &str) -> Result<Tree<'_, ProgNode<'static>>, ParseError> {
pub fn parse_prog_tokens(tokens: Tokens<'_>) -> Result<Tree<'_, ProgNode<'static>>, ParseError> {
pub fn parse_prog_with_recovery(src: &str) -> Tree<'_, ProgNode<'static>> {
pub fn parse_prog_with_recovery_tokens(tokens: Tokens<'_>) -> Tree<'_, ProgNode<'static>> {
pub trait CalcListener<'t> {
fn enter_every_rule(&mut self, _node: Node<'t>) {}
fn exit_every_rule(&mut self, _node: Node<'t>) {}
fn visit_terminal(&mut self, _terminal: Terminal<'t>) {}
fn visit_error_node(&mut self, _node: Terminal<'t>) {}
fn enter_prog(&mut self, _node: ProgNode<'t>) {}
fn exit_prog(&mut self, _node: ProgNode<'t>) {}
fn enter_assign(&mut self, _node: AssignNode<'t>) {}
pub fn walk<'t, L: CalcListener<'t> + ?Sized>(listener: &mut L, node: impl Into<Node<'t>>) {
pub trait CalcVisitor<'t> {
fn default_result(&mut self) -> Self::Output;
fn aggregate_result(&mut self, _aggregate: Self::Output, next: Self::Output) -> Self::Output {
fn should_visit_next_child(&mut self, _node: Node<'t>, _current: &Self::Output) -> bool {
fn visit_children(&mut self, node: Node<'t>) -> Self::Output {
fn visit_terminal(&mut self, _terminal: Terminal<'t>) -> Self::Output {
fn visit_error_node(&mut self, _node: Terminal<'t>) -> Self::Output {
fn visit(&mut self, node: Node<'t>) -> Self::Output {
fn visit_prog(&mut self, node: ProgNode<'t>) -> Self::Output {
fn visit_assign(&mut self, node: AssignNode<'t>) -> Self::Output {
```

## Listener and visitor

- **Listener** (by default): the trait `CalcListener<'t>`, whose methods all
  default to doing nothing: `enter_every_rule`, `exit_every_rule`,
  `visit_terminal`, `visit_error_node` and `enter_x`/`exit_x` per rule and
  labeled alternative; `walk(&mut listener, node)` walks as ANTLR's
  `ParseTreeWalker` does.
- **Visitor** (with `-visitor`): the trait `CalcVisitor<'t>`, with an
  associated `Output` type, the required `default_result`, and
  `aggregate_result`, `should_visit_next_child`, `visit_children`,
  `visit_terminal`, `visit_error_node`, `visit` and `visit_x`, as ANTLR's
  `ParseTreeVisitor`.

## Grammar code

Code in the grammar is Rust. `$x` references mean what they mean in ANTLR,
and ANTLR's lexer and parser members are methods in Rust's style
(`self.lt(1)`, `self.la(1)`, `self.context()`); see DESIGN's
[lexer code](../DESIGN.md#lexer-code-in-the-rust-target) and
[parser code](../DESIGN.md#parser-code-in-the-rust-target).

- **Lexer code.** A lexer with actions or predicates runs them in a `Lexer`
  type, with its `@lexer::structmembers` as fields, and extends its
  `superClass` by holding it as a field it derefs to.
- **Parser code.** A grammar with code in its parser rules gets a
  `Parser<'src>`, with its `@parser::structmembers` as fields after the
  first, which a program reads after the parse: `Parser::new(tokens)`, then
  `parser.parse_prog(args)` (`Result<Parsed, ParseError>`) or
  `parser.parse_prog_with_recovery(args)`. `Parsed` holds the `tree` and the
  entry rule's context, `ctx`, whose attributes hold its return values. For
  [`RsAttrs.g4`](../../differential/rust/RsAttrs.g4):

<!-- api-check: -Dlanguage=Rust differential/rust/RsAttrs.g4 => rsattrs_parser.rs -->
```rust
pub struct Parsed<'src, R> {
pub tree: Tree<'src, R>,
pub ctx: Option<Ctx>,
pub struct Parser<'src> {
pub trace: Vec<String>,
pub fn new(tokens: Tokens<'src>) -> Self {
pub fn parse_prog(
pub fn parse_prog_with_recovery(&mut self, depth: i32) -> Parsed<'src, ProgNode<'static>> {
```

## Options

| Option | Effect |
|---|---|
| `-listener` / `-no-listener`, `-visitor` / `-no-visitor` | The listener (on by default) and visitor (off). |
| `-DlexerDepth=n` | The lexer DFA's rule-call depth (12 by default). |
| `-package` | Ignored: a crate places its modules. |

## Not part of the API

Private items, items whose names start with `galop` (a code grammar's
`Parser` keeps its parse state in a field of that name), and the layout of
`Tree` are internal.
