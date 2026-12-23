# Guard grammars

The grammars the performance gate times galop generating, besides the corpus
(see [docs/FUZZ_AND_PERF.md](../../../docs/FUZZ_AND_PERF.md#generation-time)).
Each reproduces a generation time galop once regressed on. Most were written for
galop; the files below are verbatim copies of other projects' files. Update them
only by copying again from upstream, and record the new source here (the repository
stores `.g4` files with LF line endings, see `.gitattributes`). Their license
notices are in [NOTICE.md](NOTICE.md).

| File | Source | Revision | License |
|------|--------|----------|---------|
| `PostgreSQLLexer.g4`, `PostgreSQLParser.g4` | [ValkDB/postgresparser](https://github.com/ValkDB/postgresparser) `grammar/` (the PostgreSQL grammar of [antlr/grammars-v4](https://github.com/antlr/grammars-v4), its code in Go) | `main` at `25192d5d` | MIT (the files); the repository is Apache-2.0 |
