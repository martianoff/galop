# Command line

```
galop [options] grammar.g4...
```

galop is used like ANTLR's `antlr4` tool: the same options, the same output
layout, the same diagnostics. Options and grammar files come in any order; a
file named twice is processed once; `-D` options apply in command-line order,
after the grammar's own `options {}`. Grammar files are processed
independently: an error in one does not stop the others, and output comes in
command-line order. With no arguments galop prints the help.

`//targets:targets_test` (`TestCLIReference`) checks this page against
galop: the options below are exactly those `galop -help` lists, each is
accepted, and the grammar options, languages and flavors are galop's.

## Options

The first column is the option as `galop -help` lists it; `___` is its value.

<!-- api-check: flags -->
| Option | Meaning | Default |
|---|---|---|
| `-o ___` | Output directory. Files go to it plus the grammar's relative directory (`-o gen sub/T.g4` writes to `gen/sub/`), as in ANTLR. | next to the grammar |
| `-lib ___` | Where imported grammars and `.tokens` files are looked for, after the working directory and the grammar's directory. | none |
| `-atn` | Also write each rule's ATN as a Graphviz file, `T.rule.dot` (a combined grammar's lexer rules: `TLexer.RULE.dot`). | off |
| `-message-format ___` | Diagnostic layout: `antlr`, `gnu` or `vs2005`, byte for byte as ANTLR lays them out. | `antlr` |
| `-listener` | Generate the parse-tree listener. | on |
| `-no-listener` | Do not generate the listener. | |
| `-visitor` | Generate the parse-tree visitor. | off |
| `-no-visitor` | Do not generate the visitor. | |
| `-package ___` | Package or namespace of the generated code (Go: the package, `parser` by default; Java: the package, none by default). Python, TypeScript and Rust ignore it. | per target |
| `-depend` | Print the files generation would write, as `output : grammar` lines, and write nothing. | off |
| `-D<option>=value` | Set a grammar-level option (below), overriding the grammar's `options {}`. | |
| `-Werror` | Treat warnings as errors: after the first warning, ANTLR's error 10, and that grammar is not generated. | off |
| `-Xexact-output-dir` | All output goes straight into the `-o` directory, whatever the grammar's directory. | off |
| `-check` | Parse, check and compile each grammar, and report everything generation for the chosen target and flavor would reject (error 505) or leave out (warning 509); write nothing. | off |
| `-roundtrip` | With `-check` (which it implies), also check that formatting keeps each grammar (error 502). | off |
| `-format` | Print each grammar in canonical form. Comments are not printed. | off |
| `-report` | Print the decisions static lookahead cannot settle. | off |
| `-Xno-brackets` | Predict over tokens only, never reading a bracketed group as one symbol. | off |
| `-version` | Print `galop <version>`. | |
| `-help` | Print the help. | |

`-check`, `-format`, `-report` and `-depend` choose what a run does; two of
them together are error 506. `-help` and `-version` win over the others and
need no grammar. An option galop does not know is ANTLR's error 2; an option
missing its value, an unknown message format or a run with no grammar is
error 506.

### Deprecated options

Accepted and ignored, so that existing command lines keep working:

<!-- api-check: deprecated-flags -->
| Option | Since | What to do |
|---|---|---|
| `-Xleft-recursion` | 0.5.0: left-recursive rules are always generated | Drop it. |

## Grammar options

Set in the grammar's `options {}` or with `-D`. Options ANTLR 4 has mean what
they mean in ANTLR; the last three are galop's. Any other name is ANTLR's
warning 83 and is ignored. `-Dname` without `=value`, or with an empty name or
value, is ANTLR's error 9.

<!-- api-check: grammar-options -->
| Option | Meaning |
|---|---|
| `superClass` | The class the lexer or parser extends (see each target's page for where it applies). |
| `contextSuperClass` | ANTLR's context superclass. The native parsers of a grammar with parser code reject it (error 505): the class it names extends ANTLR's runtime. |
| `TokenLabelType` | ANTLR's token label type; rejected where `contextSuperClass` is. |
| `tokenVocab` | The lexer grammar a parser grammar takes its tokens from: give both grammars on one command line, or put its `.tokens` file in `-lib`, `-o` or next to the parser grammar. |
| `language` | The target (below); `Go` by default. An unknown one is ANTLR's error 31. |
| `accessLevel` | Accepted, as ANTLR accepts it; no target reads it. |
| `exportMacro` | Accepted, as ANTLR accepts it; no target reads it. |
| `caseInsensitive` | Literals, sets and ranges match letters in either case (ANTLR 4.10 and later); on a lexer or combined grammar, and on a lexer rule. Read from the grammar only, as ANTLR reads it. |
| `flavor` | The target's output style (below); error 508 for one the target does not have. |
| `lexerDepth` | The lexer DFA's rule-call depth, a positive number, 12 by default; a lexer that needs more is error 505. |
| `nativePackage` | Go `antlr` flavor only: the import path of the native package to write a converter to (see [Go](go.md#antlr-flavor)). |

## Languages and flavors

<!-- api-check: languages -->
| `language` | `flavor` (default first) | Reference |
|---|---|---|
| `Go` | `native`, `antlr` | [go.md](go.md) |
| `Python3` | `antlr`, `native` | [python.md](python.md) |
| `TypeScript` | `native`, `antlr` | [typescript.md](typescript.md) |
| `Java` | `native`, `antlr` | [java.md](java.md) |
| `Rust` | `native` | [rust.md](rust.md) |

## Output

What a run prints, and where generated files go, is ANTLR's:

- Diagnostics go to standard error, one per line, in the `-message-format`
  layout; the column is 0-based and the `antlr` layout shows the file name
  only, as in ANTLR. Their numbers and messages are ANTLR 4.13.1's where the
  problem is one ANTLR reports, and 500 and up for galop's own (the table is
  in [DESIGN.md](../DESIGN.md#command-line-cmdgalop)).
- `-format`, `-report`, `-depend`, `-version` and `-help` print to standard
  output.
- Generated files are named per target (see each target's page).

## Exit codes

| Code | When |
|---|---|
| 0 | No error was reported (warnings may have been), or `-help` / `-version`. |
| 1 | At least one error was reported, for any grammar or the command line; under `-Werror`, any warning. |

## Environment

| Variable | Effect |
|---|---|
| `GOMEMLIMIT` | Overrides galop's soft memory limit (`1500MiB`, or `off`). Without it, galop sets the limit to 85% of a Linux cgroup's or Windows job object's memory cap, when it sees one (see [DESIGN.md](../DESIGN.md#memory-limit)). |
