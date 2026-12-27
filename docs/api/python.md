# Python target API

`-Dlanguage=Python3`. Two flavors, picked with `-Dflavor`: `antlr` (the
default) and `native`. What the code means is ANTLR's, as
[DESIGN.md](../DESIGN.md#the-python-lexer) describes; this page lists the
names and signatures 1.0 promises. See [the index](README.md) for the
conventions and [STABILITY.md](../STABILITY.md) for what "promised" means.

The examples are what galop generates for
[`Calc.g4`](../../differential/convert/grammars/Calc.g4). Replace `Calc`,
`prog`, `stat`, `Assign`, ... with the grammar's names.

## Native flavor

Files: `calc_lexer.py` and, for a combined grammar or a parser grammar with
`tokenVocab`, `calc_parser.py`, which imports the lexer module. No dependency;
Python 3.10 or later. Any number of threads may lex and parse with one module
at once.

### Lexer (`calc_lexer.py`)

| Item | What it is |
|---|---|
| `lex(src, line=1, column=0, mode=0, stop_at_error=False)` | Lexes `src`, counting from `line` and `column` (for text cut from a larger input), from lexer mode `mode`. Token recognition errors are recorded in `errors` and lexing goes on; with `stop_at_error` it stops at the first. A `popMode` with no saved mode raises `LexerModeError`. |
| `Tokens` | The result: parallel lists `types`, `starts`, `ends`, `lines`, `columns` (positions in code points, lines from 1, columns from 0) ending with EOF; `hidden`, `errors`, `error_at`, `stopped`, `src`; `len(tokens)`, `token(i)`, `text(i)`, `hidden_text(i)`, `hidden_before(i)`. |
| `Token`, `HiddenToken` | Named tuples: `type start end line column`, and `channel next`. |
| `LexError` | `line`, `column`, `msg`; `str()` is ANTLR's `line L:C msg`. |
| `LexerModeError` | `errors` (those before it, then itself), `line`, `column`, `msg`. |
| `EOF`, `T__0`, `ID`, ... | The token types, numbered as ANTLR numbers them. |
| `DEFAULT_CHANNEL`, `HIDDEN_CHANNEL`, a constant per `channels {}` name and per `mode` (`TAG = 1`; the default mode is 0) | Channels and modes. |
| `LITERAL_NAMES`, `SYMBOLIC_NAMES`, `token_name(t)` | Token names. |

<!-- api-check: -Dlanguage=Python3 -Dflavor=native -visitor differential/convert/grammars/Calc.g4 => calc_lexer.py -->
```python
EOF = -1
ID = 15
DEFAULT_CHANNEL = 0
HIDDEN_CHANNEL = 1
LITERAL_NAMES = [
SYMBOLIC_NAMES = [
def token_name(t):
Token = namedtuple("Token", "type start end line column")
HiddenToken = namedtuple("HiddenToken", "type start end line column channel next")
class LexError:
class LexerModeError(Exception):
class Tokens:
def __len__(self):
def token(self, i):
def text(self, i):
def hidden_text(self, i):
def hidden_before(self, i):
def lex(src, line=1, column=0, mode=0, stop_at_error=False):
```

### Parser (`calc_parser.py`)

| Item | What it is |
|---|---|
| `parse_prog(tokens)` | Parses `tokens` (a `Tokens`, or a string to lex first) as rule `prog` and returns its node; raises `ParseError`, the first syntax error ANTLR reports. One function per rule. |
| `parse_prog_with_recovery(tokens)` | Recovers as ANTLR's default error strategy does: returns `(node, errors)`, the root of the tree ANTLR's recovery builds and every syntax error ANTLR reports, in order. |
| `merge_errors(tokens, root, errors)` | The lexer's errors and a recovering parse's, in the order ANTLR reports them. |
| `ParseError` | `line`, `column`, `msg`, `token`, `kind` (`NO_VIABLE_ALT`, `INPUT_MISMATCH`, `FAILED_PREDICATE` or 0); from a recovering parse also `node`, `kids`, `read`, `expected`, `start`, `lexed`. |
| `RULE_prog`, ..., `RULE_NAMES`, `ALT_Assign`, ..., `ALT_NAMES`, `LABEL_stat_target`, ... | Rule, labeled-alternative and label numbers. |

### Tree

A class per rule (`ProgNode`) and labeled alternative (`AssignNode`, a
subclass of `StatNode`), all subclasses of `Node`, with ANTLR's Python3
getters: `stat(i=None)` gives the list or the i-th, `ID()` a `Terminal` or
`None`, and a label is a property (`target`, `args`). A getter named like a
Python keyword or one of `Node`'s members gets a trailing underscore. See
[DESIGN.md](../DESIGN.md#the-typed-api-of-the-typescript-and-native-python-trees).

| `Node` | `Terminal` |
|---|---|
| `rule`, `rule_name`, `alt`, `start`, `stop` (token indexes), `children`, `child_count`, `get_child(i)`, `parent`, `get_text()`, `to_string_tree()`, `tree`, `index` | `type`, `text`, `get_text()`, `line`, `column`, `index`, `is_error`, `to_string_tree()` |

### Listener and visitor

- **Listener** (by default): `CalcListener`, with `enterEveryRule`,
  `exitEveryRule`, `visitTerminal`, `visitErrorNode` and `enterX`/`exitX` per
  rule and labeled alternative; `walk(listener, tree)` walks as ANTLR's
  `ParseTreeWalker` does.
- **Visitor** (with `-visitor`): `CalcVisitor`, with `visit`, `visitChildren`,
  `visitTerminal`, `visitErrorNode`, `defaultResult`, `aggregateResult`,
  `shouldVisitNextChild` and `visitX` per rule and labeled alternative, as
  ANTLR's `ParseTreeVisitor`.

<!-- api-check: -Dlanguage=Python3 -Dflavor=native -visitor differential/convert/grammars/Calc.g4 => calc_parser.py -->
```python
RULE_prog = 0
RULE_NAMES = [
class ParseError(Exception):
def __init__(self, line, column, msg, token=-1, node=-1, kids=0, read=-1, expected=(), start=-1, lexed=0):
def kind(self):
NO_VIABLE_ALT = 1
INPUT_MISMATCH = 2
FAILED_PREDICATE = 3
class Terminal:
def type(self):
def get_text(self):
def text(self):
def line(self):
def column(self):
def to_string_tree(self):
class Node:
def rule(self):
def rule_name(self):
def alt(self):
def start(self):
def stop(self):
def children(self):
def child_count(self):
def get_child(self, i):
def parent(self):
def get_text(self):
def to_string_tree(self):
ALT_NAMES = (
ALT_Assign = 1
LABEL_stat_target = 1
class ProgNode(Node):
def stat(self, i=None):
def EOF(self):
class StatNode(Node):
class AssignNode(StatNode):
def ID(self):
def expr(self):
def target(self):
def value(self):
class PrintNode(StatNode):
def expr(self, i=None):
def args(self):
class CalcVisitor:
def visit(self, tree):
def visitChildren(self, node):
def visitTerminal(self, node):
def visitErrorNode(self, node):
def defaultResult(self):
def aggregateResult(self, aggregate, nextResult):
def shouldVisitNextChild(self, node, currentResult):
def visitProg(self, node):
def visitAssign(self, node):
class CalcListener:
def enterEveryRule(self, node):
def exitEveryRule(self, node):
def visitTerminal(self, node):
def visitErrorNode(self, node):
def enterProg(self, node):
def exitProg(self, node):
def enterAssign(self, node):
def walk(listener, tree):
def merge_errors(tokens, root, errors):
def parse_prog(tokens):
def parse_prog_with_recovery(tokens):
def parse_stat(tokens):
```

## Antlr flavor

Files: `CalcGalopLexer.py` and `CalcGalopParser.py`, next to the
`CalcParser.py` ANTLR's Python3 target generates (generate it as before, with
ANTLR's tool of the runtime's version). They run on `antlr4-python3-runtime`
4.7.2 or later.

| Item | What it is |
|---|---|
| `CalcGalopLexer(input)` | A subclass of `antlr4.Lexer` that stands in for ANTLR's `CalcLexer`: the same tokens, the same errors to the error listeners. |
| `CalcGalopParser(input)` | A subclass of ANTLR's `CalcParser`: its rule methods (`prog()`, ...) return ANTLR's contexts, and parse listeners, visitors and error listeners see what they see with `CalcParser`, error recovery and `BailErrorStrategy` included. |

For a grammar with code in its parser rules, `CalcGalopParser` is ANTLR's
parser, which runs the code itself. What differs from ANTLR's parser is in
[DESIGN.md](../DESIGN.md#the-python-parser-antlr-flavor).

<!-- api-check: -Dlanguage=Python3 -Dflavor=antlr differential/convert/grammars/Calc.g4 => CalcGalopLexer.py -->
```python
class CalcGalopLexer(Lexer):
def __init__(self, input=None, output=sys.stdout):
def nextToken(self):
```

<!-- api-check: -Dlanguage=Python3 -Dflavor=antlr differential/convert/grammars/Calc.g4 => CalcGalopParser.py -->
```python
class CalcGalopParser(_ANTLRParser):
def prog(self):
def stat(self):
```

## Grammar code

Code in the grammar is Python, run as ANTLR's Python3 target runs it (see the
README's [Code in parser rules](../../README.md#code-in-parser-rules) and
[DESIGN.md](../DESIGN.md#code-in-parser-rules)).

- **Lexer code** (actions, predicates, `@lexer::header`, `@lexer::members`,
  `superClass`) runs in both flavors' lexers; the native lexer gives it the
  members of ANTLR's lexer (see
  [DESIGN.md](../DESIGN.md#actions-and-predicates-in-lexer-rules)).
- **Parser code** runs in the native flavor: such a grammar also gets
  `<Grammar>Parser` (`CodeParser` for
  [`Code.g4`](../../differential/python/Code.g4)), with the `@members` and
  ANTLR's context classes. `CodeParser(tokens).parse_prog(*args)` runs the
  code and returns the tree's root (`parser.result` is ANTLR's context); the
  module's `parse_prog(tokens, *args)` does the same with a new parser. The
  parser's `superClass`, `contextSuperClass` and `TokenLabelType` are
  rejected. In the antlr flavor, ANTLR's parser runs the code.

<!-- api-check: -Dlanguage=Python3 -Dflavor=native differential/python/Code.g4 => code_parser.py -->
```python
class CodeParser(_CodeParser):
def parse_prog(self, *args, **kw):
def parse_prog_with_recovery(self, *args, **kw):
def parse_prog(tokens, *args, **kw):
def parse_prog_with_recovery(tokens, *args, **kw):
```

## Options

| Option | Effect |
|---|---|
| `-Dflavor=antlr\|native` | The flavor (`antlr` by default); error 508 for another. |
| `-listener` / `-no-listener`, `-visitor` / `-no-visitor` | The native flavor's listener (on by default) and visitor (off). The antlr flavor uses ANTLR's. |
| `-DlexerDepth=n` | The lexer DFA's rule-call depth (12 by default). |
| `-package` | Ignored. |

## Not part of the API

Names starting with `_`, the lists `Tree` holds (`rule`, `kids`,
`token_labels`, ...), and, in the antlr flavor's `CalcGalopParser.py`, every
name but `CalcGalopParser` (the module also defines `lex`, `ParseError`,
`Tree`, `Node` and `parse_<rule>` functions for its own use) are internal.
