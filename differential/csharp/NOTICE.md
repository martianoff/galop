# Third-party notice

The files under `upstream/` are copies of files of
[antlr/grammars-v4](https://github.com/antlr/grammars-v4), at `master`
`31681b24`, from `csharp/v8-spec/`, with their paths there:
`CSharpLexer.g4`, `CSharpParser.g4`, `Go/CSharpLexerBase.go`,
`Go/CSharpParserBase.go`, `Go/transformGrammar.py`, and the 26 `.cs` files of
`examples/`. They are kept verbatim. They are test data: galop's own code does
not include them.

`//differential/csharp/parser:go_grammars` runs `transformGrammar.py`, unchanged,
on the two grammars at build time, as grammars-v4 does for its Go target: it
rewrites the code in them (`this.` to `p.` or `l.`, `_localctx` to
`localctx`) and nothing else.

## License

grammars-v4 has no license for the whole repository; each grammar states its
own. `csharp/v8-spec/readme.md` states the license of this grammar as MIT, and
names no copyright holder. The MIT License:

```
Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## The grammar's source

The readme says the grammar is derived from the ECMA-334 specification (C#
8th edition, draft) with a tool of
[dotnet/csharpstandard](https://github.com/dotnet/csharpstandard), the
working space of ECMA-TC49-TG2, the C# standard committee. That repository's
text, the specification's grammar included, is licensed under the Creative
Commons Attribution 4.0 International license
(<https://creativecommons.org/licenses/by/4.0/>), and its tools under the MIT
License, "Copyright (c) 2020 ECMA-TC49-TG2". grammars-v4 patched the derived
grammar with its own script, and galop uses it unchanged.
