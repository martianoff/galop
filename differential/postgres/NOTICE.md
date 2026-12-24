# Third-party notice

The files under `upstream/` are copies of files of
[antlr/grammars-v4](https://github.com/antlr/grammars-v4), at `master`
`39054008`, from `sql/postgresql/`, with their paths there:
`PostgreSQLLexer.g4`, `PostgreSQLParser.g4`, `COPYRIGHT`,
`Go/postgresql_lexer_base.go`, `Go/postgresql_parser_base.go`,
`Go/string_stack.go`, `Go/transformGrammar.py`, and 27 of the 213 scripts of
`examples/` (every eighth in name order, from the first). They are kept
verbatim. They are test data: galop's own code does not include them.

`//differential/postgres/parser:go_grammars` runs `transformGrammar.py`,
unchanged, on the two grammars at build time, as grammars-v4 does for its Go
target: it rewrites the code in them (`this.` to `p.`) and nothing else.

## The grammars and the Go files

MIT License, as each file states at its top (which it keeps).
`PostgreSQLLexer.g4` is based on Tunnel Vision Laboratories' PostgreSQL lexer
and keeps its notice:

```
[The "MIT license"]
Copyright (C) 2014 Sam Harwell, Tunnel Vision Laboratories, LLC

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

1. The above copyright notice and this permission notice shall be included in
   all copies or substantial portions of the Software.
2. THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
   IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
   FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL
   THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
   LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
   FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER
   DEALINGS IN THE SOFTWARE.
3. Except as contained in this notice, the name of Tunnel Vision
   Laboratories, LLC. shall not be used in advertising or otherwise to
   promote the sale, use or other dealings in this Software without prior
   written authorization from Tunnel Vision Laboratories, LLC.
```

`PostgreSQLParser.g4`: the MIT License, "Copyright (c) 2021-2023, Oleksii
Kovalov". The three Go files carry the MIT License with no copyright line.
The MIT License's text:

```
Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:
The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.
THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
```

## The examples

The scripts are derived from PostgreSQL's regression tests
(`src/test/regress/sql`), under the PostgreSQL License, whose text is
[`upstream/COPYRIGHT`](upstream/COPYRIGHT), copied with them: "Portions
Copyright (c) 1996-2020, PostgreSQL Global Development Group" and "Portions
Copyright (c) 1994, The Regents of the University of California".
