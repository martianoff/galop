# Third-party notice

`Graphql.g4`, `GraphqlCommon.g4`, `GraphqlOperation.g4` and `GraphqlSDL.g4`
and the documents under `docs/` are copies of files of
[graphql-java/graphql-java](https://github.com/graphql-java/graphql-java), at
`master` `be9c6b5a`: `src/main/antlr/*.g4`, and
`src/test/resources/large-schema-1.graphqls`,
`large-schema-4-query.graphql`, `many-fragments-query.graphql` and
`starWarsSchemaAnnotated.graphqls`. They are kept verbatim. They are test
data: galop's own code does not include them.

`NumericLiteralTooLongException.java` is galop's, not a copy: a stand-in for
graphql-java's class of that name, which the lexer's `@members` code throws.

MIT License:

```
The MIT License (MIT)

Copyright (c) 2015 Andreas Marek and Contributors

Permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated documentation files 
(the "Software"), to deal in the Software without restriction, including without limitation the rights to use, copy, modify, merge, 
publish, distribute, sublicense, and/or sell copies of the Software, and to permit persons to whom the Software is furnished to do 
so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES 
OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE 
LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN 
CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
```
