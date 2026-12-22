# Corpus grammars

Verbatim copies of upstream grammars. `galop check --roundtrip` must pass on every file
here (CI runs it). Do not edit these files to make a check pass; update them only by
copying again from upstream, and record the new source below.

Each file's license and copyright notice, as its license requires, is in
[NOTICE.md](NOTICE.md). A grammar added here gets its notice there too.

| File | Source | Revision | License |
|------|--------|----------|---------|
| `gala.g4` | [martianoff/gala](https://github.com/martianoff/gala) `internal/parser/grammar/gala.g4` | `master` at `911cc059` (GALA 0.92.1) | Apache-2.0 |
| `CEL.g4` | [cel-expr/cel-go](https://github.com/cel-expr/cel-go) `parser/gen/CEL.g4` | `master` at `0ef120e6` | Apache-2.0 |
| `HavingExpression.g4` | [SigNoz/signoz](https://github.com/SigNoz/signoz) `grammar/HavingExpression.g4` | `main` at `f7220ae7` | MIT |
| `FilterQuery.g4` | [SigNoz/signoz](https://github.com/SigNoz/signoz) `grammar/FilterQuery.g4` | `main` at `0bc53d55` | MIT |
| `Plan.g4` | [milvus-io/milvus](https://github.com/milvus-io/milvus) `internal/parser/planparserv2/Plan.g4` | `master` at `301f3bf5` | Apache-2.0 |
| `grulev3.g4` | [hyperjumptech/grule-rule-engine](https://github.com/hyperjumptech/grule-rule-engine) `antlr/grulev3.g4` | `master` at `f23b4a27` | Apache-2.0 |
| `fileseq.g4` | [justinfx/gofileseq](https://github.com/justinfx/gofileseq) `grammar/fileseq.g4` | `master` at `2014c3fe` | MIT |
| `JsonQuery.g4`, `SemverGrammar.g4` | [nikunjy/rules](https://github.com/nikunjy/rules) `parser/JsonQuery.g4`, `parser/SemverGrammar.g4` | `master` at `fa9c2951` | MIT |
| `OmegaConfGrammarLexer.g4`, `OmegaConfGrammarParser.g4` | [omry/omegaconf](https://github.com/omry/omegaconf) `omegaconf/grammar/OmegaConfGrammarLexer.g4`, `omegaconf/grammar/OmegaConfGrammarParser.g4` | `master` at `3ea73190` | BSD-3-Clause |
| `lolcode.g4` | [antlr/grammars-v4](https://github.com/antlr/grammars-v4) `esolang/lolcode/lolcode.g4` | `master` at `11fff9da` | BSD-3-Clause |
| `SQLiteLexer.g4`, `SQLiteParser.g4` | [antlr/grammars-v4](https://github.com/antlr/grammars-v4) `sql/sqlite/SQLiteLexer.g4`, `sql/sqlite/SQLiteParser.g4` | `master` at `11fff9da` | MIT |
| `PlSqlLexer.g4` | [antlr/grammars-v4](https://github.com/antlr/grammars-v4) `sql/plsql/PlSqlLexer.g4` | `master` at `ba9068e7` | Apache-2.0 |
| `Cypher.g4` | [openCypher](https://opencypher.org) M19 release artifact, `https://s3.amazonaws.com/artifacts.opencypher.org/M19/Cypher.g4` | M19 | Apache-2.0 |

`.gitattributes` stores every grammar with LF line endings; `grulev3.g4` has CRLF
upstream.

`CEL.g4`, `HavingExpression.g4`, `Plan.g4` and `grulev3.g4` have left-recursive rules.
`//differential/convert` builds both flavors of each and checks
them against ANTLR on generated sentences and mutants. It also checks `fileseq.g4`,
whose whitespace is a token rather than skipped: its nodes' tokens are
contiguous in the source, the case where `GetText` returns a slice of it.

`JsonQuery.g4` imports `SemverGrammar.g4` (`import SemverGrammar;`): the check
reads both, and `//differential/convert` checks the merged grammar against ANTLR.

`OmegaConfGrammarParser.g4` is a parser grammar that takes its tokens from the
lexer grammar `OmegaConfGrammarLexer.g4` (`options {tokenVocab = OmegaConfGrammarLexer;}`),
whose interpolation lexer has five modes. The check reads both together, as ANTLR does.

`lolcode.g4` writes an element option, `'ITZ' < value>`, which ANTLR reads as
an option on the literal `'ITZ'` (not a reference to `value`): the check reads
it as ANTLR does, and the formatter prints it back.

`SQLiteLexer.g4` sets the `caseInsensitive` option, so its keywords match in
any case; `SQLiteParser.g4` takes its tokens from it (`tokenVocab`).
`//differential/caseinsensitive` checks galop's Go lexers of it against
ANTLR's on SQL statements written in mixed case (`sqlite_inputs.txt`) and
mutants of them, and `//differential/python` and `//differential/typescript`
check the Python and TypeScript lexers on the same inputs.

`PlSqlLexer.g4` is a large lexer grammar: about 2,500 rules, 2,000 of them
keywords, `caseInsensitive`, and a `superClass` whose two predicates its
rules call. Its static DFA stops at galop's state limit, so most of its
tokens are matched on the ATN, through the lexer's runtime DFA.
`//differential/plsql` checks galop's Go lexers of it against ANTLR's on
PL/SQL-like scripts (`differential/plsql/input`) and mutants of them, and
the perf gates of all four targets time its lexers against ANTLR's on those
scripts. The Go and Python builds rewrite the predicates' `this.` for their
language, as grammars-v4's builds do; the file itself is as upstream has it.

`Cypher.g4` is the openCypher query language. Its whitespace is a token (`SP`)
the rules name, and many of its decisions need lookahead past a whole
expression (a projection item's optional `AS` alias, a property lookup), which
galop's first pass settles at runtime. `//differential/convert` checks it
against ANTLR, and the performance gate parses its sentences with the Go
antlr flavor (`cypher` in `//differential/cmd/perfgate`).
