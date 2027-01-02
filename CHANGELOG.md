# Changelog

Changes that affect galop's users, newest first. Each release on GitHub also
lists every merged pull request.

## Unreleased

- **Less memory:** Java parsers of both flavors keep much less for later parses.
  While they predict, they make many more contexts than the prediction states they
  store need, and kept them all. They now keep only what the states need, and in
  plain number arrays. Parsing 554 Dart files with the grammar of a SonarQube
  plugin left 5.8 GB in the process before, and 0.7 GB now, where ANTLR's parser
  leaves 1.4 GB. They are also faster: the first pass over those files takes about
  half the time. Trees and errors are the same.
- **Bounded memory:** what a Java parser keeps for later parses now has a limit: a
  quarter of the largest heap the JVM may have, for each parser class on its own.
  It starts over when it reaches it, so a program that parses more and more
  different input runs out of memory for it much less often. If all it needs fits, as
  the Dart files above do from a heap of 4 GB, nothing changes; if not, parsing
  the same input again can take as long as the first time. The limit does not count
  for what is being parsed: a very large input with a syntax error can go past it,
  and with a grammar that has code (actions or semantic predicates), any input can.
  If many threads parse at once, this adds up, and a small heap can still run out of
  memory: with 16 threads on those Dart files and a grammar with code it was about
  300 MB more than the limit, and with a heap of 512 MB 68 of 1,922 parses failed
  (1,985 of 2,307 without the limit), with 1 GB none.
- **Less memory, faster:** TypeScript parsers of both flavors keep much less for
  later parses too. After a set of Snowflake queries, a process held 1.4 GB before,
  and 43 MB now; on three other grammars it is 6 to 16 times less. The Dart files
  above ended Node.js with "heap out of memory" even at a limit of 4 GB, and now
  take 0.85 GB. Parsing such an input for the first time takes a quarter to half as
  long as before, and later parses are no slower. Trees and errors are the same.
- **Bounded memory:** what a TypeScript parser keeps for later parses has a limit
  as well, for each parser module on its own: a quarter of the largest heap
  Node.js may have, and at most 2 GB. An older Node.js (before 20.16, or 22 before
  22.3) does not tell the parser how much that is; there and elsewhere, as in a
  browser, it is 256 MB. What was said of Java's limit holds here too: it does not
  count for what is being parsed, and if what a program needs does not fit,
  parsing the same input again can take as long as the first time.
- **Fixed:** in the antlr flavor of Python, TypeScript and Java, a program that
  calls a rule method again on the same parser after a syntax error, as in a loop
  over a statement rule, gets ANTLR's errors and trees. The second call could
  report an error that ANTLR does not, as ANTLR still recovers from the first one
  until a token matches, and where it failed at the same token again it did not
  skip it as ANTLR does. Under `BailErrorStrategy`, a second failed prediction
  was reported too, which ANTLR does not do. In Java, the expected tokens in such
  a message can still differ after a call without errors (see
  [DESIGN.md](docs/DESIGN.md#the-java-antlr-flavor)). In Go, only a program that
  gives the parser another error strategy between the calls was affected.
  Parsers of grammars with code in their parser rules are ANTLR's own in Python,
  TypeScript and Java, and were right. Every release up to 1.0.4 is
  affected.
- **Changed:** in native TypeScript modules, a token, channel or mode named
  `RangeError` or `globalThis` has a constant with an underscore now
  (`RangeError_`), as `Error` has, because the modules use those names themselves.
  Code that uses such a constant has to be adapted.
- **Changed:** the lexers of some grammars, in every target, have smaller tables:
  characters that no state of the lexer tells apart share a column now. Most
  lexers are as before; Cypher's table is about a quarter smaller, and that of
  Gremlin's grammar, which lists some 200 Unicode ranges in one rule, three
  quarters. The tokens are the same.
- **Changed:** the TypeScript modules of a large grammar are smaller and load
  faster, as their number tables are strings now, which the modules decode. In
  the native flavor, Gremlin's lexer and parser load in 37 ms instead of 70, with
  the change above, and PostgreSQL's in 87 instead of 110. Parsing is as fast as
  before. Code that reads the modules' tables, whose names start with an
  underscore, may find them in another form.
- **Changed:** parsers in Python, TypeScript, Java and Rust no longer test tokens
  ahead where every outcome is the same. For a large grammar the code is smaller:
  PostgreSQL's parser, its predicates removed, is 1.1 to 1.2 MB smaller in the
  first three, of 6 to 7.5 MB. Go's parsers left these tests out already. Trees and
  errors are the same.
- **Fixed:** the Rust target accepts a grammar whose rules or labeled alternatives
  differ by underscores or case alone, as ANTLR does and as PostgreSQL's grammar
  needs (`target_list` and `target_list_`). Rust's style gives them one name, which
  was an error. The one in snake case keeps its names, and the names of each other
  end with an underscore more: `TargetListNode_`, `target_list_()`,
  `parse_target_list_tokens_`. Other grammars' names stay as they were.
- **Fixed:** the Rust parser of a grammar with code and a rule named in camel case
  compiles without a warning on a field it does not export, and the code for very
  long rule names is laid out as rustfmt does it.

## 1.0.4

- **Fixed:** what a parser makes of an input no longer depends on what the process
  parsed before, in Python, TypeScript, Java and Rust, in both flavors where there
  are two. From an entry rule that does not end with EOF, after other parses in
  the same process (in Rust, the same thread), **valid input could get a wrong
  tree without any error**, or fail with `galop: no syntax error found where the
  parse failed`, and input ANTLR reports an error on could be accepted. Now each
  parse gives what it gives in a fresh process. A parse that starts at a rule
  ending with EOF was not affected in any of our tests. Affected are Python since
  0.8.0, TypeScript since 0.14.0, Java since 0.17.0 and Rust since 0.19.0, the
  first releases with these parsers, up to 1.0.3. Go was not. From an entry rule
  without EOF in a large grammar, input can take longer the first times it is
  parsed: sets of Snowflake, Spark SQL and PL/SQL inputs took up to 17% longer in
  Python and up to 16% in TypeScript in a new process, and the first pass over the
  PL/SQL set took about 20% longer in Java and 17% in Rust.
- **Fixed:** in a Python, TypeScript or Java parser of a grammar with semantic
  predicates, prediction could evaluate them in another order than ANTLR does,
  depending on the input before, and in a Rust parser the order could depend on
  what the thread parsed before. It shows only where a predicate has side effects
  or throws (in Rust, panics). Affected are releases up to 1.0.3.
- **Fixed:** a `ParseError` of a native Python parser that a program keeps no
  longer keeps the whole parse in memory.
- **Fixed:** a parse that starts at a rule that only calls itself now ends where
  ANTLR's does. **galop rejects some input it accepted before.** ANTLR lets the
  end of the input follow only a rule that nothing calls, so it reports `no
  viable alternative at input '<EOF>'` at the end of `x` for an entry rule like
  `li : X li | ;` or `bi : bi Y bi | X ;`, where no other token can follow a
  nested call either. galop let the input end there. To parse such input, in
  ANTLR too, start at a rule that ends with EOF: `whole : bi EOF ;`. An
  expression rule with an alternative like `'(' e ')'` still takes it. In some
  grammars with such a rule, valid input also got another tree than ANTLR's,
  when the parse started at any rule without EOF. All targets and both flavors
  were affected, in every release up to 1.0.3.
- **Fixed:** Go parsers of both flavors could report a syntax error at the end
  of valid input when a rule that ends with `EOF` is called by a rule that reads
  another `EOF` after it, as in `file : items EOF ; items : (plain | closed)*
  EOF ;`. It took alternatives that start with the same tokens, any number of
  them, so that only what follows tells them apart (`plain : A N* ; closed : A
  N* B ;`). Affected is every release up to 1.0.3.
- **Fixed:** the native Go parser of a grammar whose only code is semantic
  predicates without `$` attributes did not compile if one used ANTLR's parser,
  as in `{p.GetTokenStream().LA(1) != ExprParserID}?`, called a method of the
  parser type (`{p.ok()}?`) or named a token by ANTLR's constant. It now has
  ANTLR's parser type, `ExprParser`, as a grammar with other code does. If you
  made such a grammar compile with methods on galop's internal parser type
  (`exprGalopParser`), put them on `ExprParser` instead. The antlr flavor and the
  other targets were not affected.
- **Fixed:** the native Go and Python parsers of a parser grammar with tokens of
  its own, in `tokens { CALL }` or only used in its rules, that the lexer grammar
  its `tokenVocab` option names does not have, used their constants without
  declaring them: Go's did not compile, Python's failed with a `NameError` in a
  grammar without code. The parser's file declares them now, with ANTLR's numbers.
  The antlr flavors and the other targets were not affected.
- **Fixed:** the order in which Go parsers of both flavors evaluate predicates no
  longer depends on what the process parsed before. It did where prediction
  weighs several conjunctions of predicates together, as in `(p1 p2 A | p3 p4 A)
  B | A B` with predicates in `p1` to `p4`. Only predicates with side effects can
  show it; the trees and errors were not affected. ANTLR's Go runtime has no
  fixed order here: it takes the predicates from a Go map.
- **Fixed:** the antlr flavor's lexers of every target that has one (Go, Python,
  TypeScript, Java) call a character stream's `consume` for each character, as
  ANTLR's do. They read a stream that is not the runtime's own through `seek` and
  `LA` alone, so one that overrides `consume`, to stop lexing when a caller
  cancels, for example, was never asked. They still read the whole stream before
  the first token. ANTLR's own streams are read as before.
- **Fixed:** the Rust target rejected a grammar with a labeled alternative named
  like a rule but for case and underscores, as in `line_condition : ... #
  lineCondition`, which ANTLR accepts: both became `LineConditionNode`. The names
  of such an alternative end with an underscore now: `LineConditionNode_`,
  `LineCondition::LineCondition_` and `visit_line_condition_`.
- **Fixed:** a parse that recovers from syntax errors now ends in a grammar with a
  rule no input can end, such as `a : b a ; b : X ;`. It could call the rule forever,
  in every target and flavor, until memory ran out. ANTLR accepts such a rule, and
  its parser overflows its stack there. galop's reports the errors up to that point
  and one that names the rule, `parse stopped: rule a can never end, it calls itself
  again without reading a token`, and returns the tree built so far. In Rust that
  error has a kind of its own, `ParseErrorKind::EndlessRule`. No other grammar's
  code changes. With code in the parser rules, the antlr flavor of Python, TypeScript
  and Java is ANTLR's own parser, and still overflows.

## 1.0.3

- **Fixed:** the antlr flavor of every target that has one (Go, Python,
  TypeScript, Java) gave contexts and errors wrong ANTLR state numbers
  (`invokingState`, the parser's `state`, `offendingState`) in some grammars
  with empty alternatives: a second one among the alternatives of a
  left-recursive rule that do not start with the rule (`e : A | | e '+' e`),
  or `()` after a token, a set, a rule call, an action or a predicate at the
  end of an alternative. Trees and error messages were right, but not what
  reads ANTLR's ATN at those states, such as `getExpectedTokens()`; in the
  Python parser error recovery does, and could end in `AttributeError: ...
  has no attribute 'followState'` on input with a syntax error. Affected are
  0.16.0 to 1.0.2. Native parsers were not.
- **Fixed:** a parse that starts at a rule that does not end with EOF could go
  wrong on valid input: build another tree than ANTLR's, fail with `galop: no
  syntax error found where the parse failed`, or, in Go, report a syntax error
  ANTLR does not. It took a rule's alternatives to be told apart only by what
  follows the rule where other rules call it, which nothing does for the rule
  a parse starts at. An example is an operator that repeats, or is one of
  several in parentheses, in a grammar like `op : op B B op+ | A`: on `a b`,
  ANTLR ends `op` after the `a`. A plain binary operator was not affected.
  Affected were the parsers of all targets: Python, TypeScript, Java and Rust,
  in both flavors where there are two, and in Go the native flavor and the
  `Parse<Rule>` methods of the antlr flavor, not its rule methods. A parse whose
  entry rule ends with EOF was right, and gives the same result as before.
- **Fixed:** a parse that starts at a rule that does not end with EOF could
  accept input ANTLR reports a syntax error on. Where one token tells a rule's
  alternatives apart, ANTLR's parser picks by that token and reports any other,
  but galop's took an alternative that can match nothing and ended the parse
  there: `r : A? | B` accepted `c`. The same happened where no token tells the
  alternatives apart, as both can match nothing: ANTLR's prediction still reads
  one, and reports it if neither goes on with it. Affected were the Python,
  TypeScript, Java and Rust parsers, in both flavors where there are two. The
  parsers of all targets, Go's as well, also accepted no input at all from a
  rule that only calls itself and has an alternative that can match nothing:
  `s : '(' s ')' | X?`. A parse whose entry rule ends with EOF was right, and
  gives the same result as before.
- **Fixed:** in a grammar with left-recursive rules, a Go parser could report
  another first error than ANTLR's, and from a rule that does not end with EOF
  it could fail on valid input or build another tree: with
  `e : e A | e C C | B?`, a parse of `e` on `b a a c` reported an error where
  ANTLR ends `e` after the first `a`. Both flavors were affected, the other
  targets were not.
- **Faster:** generating a parser no longer takes minutes and gigabytes for
  some large grammars. A T-SQL grammar (609 parser rules), whose generation
  ran past 55 GB of memory, takes under a minute and about 1.5 GB; a MySQL
  one 8 s instead of 174 s, and a Cypher grammar with rule arguments 2 s
  instead of 117 s for the Java native parser. Three steps took time
  that grew with the square of the grammar's size or worse: numbering the
  token sets the TypeScript, Python and Java parsers refer to, placing the
  calls written with arguments in the Java and TypeScript parsers, and
  looking for predicates ahead of a decision. And the static analysis of one
  decision is now bounded, by a count of its steps: a decision past the
  bound is left to runtime prediction where more lookahead would have
  settled it, with the same trees and errors. No grammar galop is tested
  with reaches the bound but two written for it, and the parsers of the
  others are unchanged.
- **Fixed:** in a grammar with code in its parser rules, both flavors of the
  Go parser report a lexer error where ANTLR does when a predicate or an
  action reads tokens (`LT`, `LA`, `GetTextFromInterval`,
  `GetHiddenTokensToRight`) further ahead than the parse: before the syntax
  errors reported later. The native flavor's `ParseError.Read`, which
  `<Grammar>MergeErrors` orders by, counts those tokens; the antlr flavor's
  token stream reports the errors as the code reads past them. The
  Python, TypeScript, Java and Rust parsers did already.
- **Fixed:** the Go parsers of a grammar with both semantic predicates and
  actions in its parser rules, in both flavors, could choose an alternative
  whose predicate fails, or report `failed predicate` where ANTLR reports
  `no viable alternative`: at the end of a rule that one path leaves past an
  action and another without one, prediction followed both, where ANTLR's
  follows the first. The other targets were not affected.
- **Faster:** the native Go parser of a grammar with code in its parser rules,
  for callers that take the native tree (`Parse<Rule>(ts)`,
  `Parse<Rule>WithRecovery(ts)`) of inputs that reach none of the code. It
  parses without the code first, and builds ANTLR's contexts for the code
  only where the parse meets some. On PostgreSQL's grammar, which has one
  action and one predicate, statements that reach neither parse in about a
  fifth of the time. Nothing changes for inputs that reach code, within 1%
  there, for the rule methods that return contexts (`p.<Rule>()`), or for an
  entry rule that does not end with EOF. Input with a syntax error takes 6 to
  13% longer there, and the generated parser is 4% larger. The time of a parse
  can depend on the inputs parsed before it: where most of them reach code,
  the first parse is mostly skipped.
- **Fixed:** Go parsers of some grammars, built with Go 1.21 to 1.24.7, 1.25.0
  or 1.25.1, could reject valid input or never return from the parse functions
  that stop at the first error (`Parse<Rule>`), in both flavors. Those Go
  releases can compile `goto` code whose loops are entered at more than one
  point wrongly (golang/go#75569), and galop wrote some static lookahead that
  way, since 0.1.0. It no longer does, so a parser generated again is right with
  every Go release. Until then, build with Go 1.24.8, 1.25.2 or newer. Few
  grammars have such lookahead, and the parsers of the others are unchanged.
- **Fixed:** in both flavors of the Java parser, the message of a syntax error
  could name the wrong expected tokens. It took a token deleted before a `+`
  loop over several alternatives, as in `(ID ID? | B)+`, and another error in the
  loop's first iteration: a `mismatched input` message then listed what an
  earlier loop expected. The trees and the other messages were right.
- **Fixed:** in every target and both flavors, some input with a syntax error in
  or after a left-recursive rule gave another error or tree than ANTLR's. Where
  several alternatives of a block end in the same token, prediction carried
  their contexts on apart from the end of the block, where ANTLR's merges them,
  and could settle on an alternative where ANTLR reports `no viable
  alternative`. The trees of valid input do not change.
- **Fixed:** Go parsers, in both flavors, could reject valid input in grammars
  with left-recursive rules, and in rare ones build a wrong tree for it. Most
  likely to be affected is a rule with an operator written as two alternatives,
  one with a further part and one without: with
  `e : e 'like' e | e 'like' e 'escape' e | ID`, the input
  `x like x escape x like x escape x` was a syntax error. Written as one
  alternative, `e 'like' e ('escape' e)?`, the operator worked. In general it
  took an ambiguous rule that calls itself inside an alternative, before its end.
  ANTLR's Go parser reports an error on such input too, where its
  Java, Python and JavaScript parsers do not; galop's Go parsers now build their
  tree, as they did up to 0.16.0. Affected are 0.17.0 to 1.0.2: generate the
  parser again.

## 1.0.2

- **Faster:** a parser rule whose alternatives are all single tokens, such as
  a list of the keywords usable as names, is matched as one set, as in
  ANTLR's parsers, where galop decided between its alternatives. Prediction
  carried one configuration per token of such a rule. On a MySQL grammar with
  1,700 such keywords it now keeps a tenth of them, and a first parse takes a
  quarter of the time; on Hibernate's `HqlParser.g4` a quarter and half. A
  Python process that parses 3,973 distinct Spark SQL queries grows by 147 MB
  instead of 1,027 MB.
  Parsers of such grammars are also generated faster. Parse results are
  unchanged.
- **Fixed:** the antlr flavor's Python lexer matches what the input stream's
  `LA` returns for every stream, as ANTLR's does. An `InputStream` whose
  `data` was changed, by a subclass or by assignment, was lexed from its
  `strdata`, and an `LA` assigned to a stream object was not called, so a
  stream that upper-cases its input that way, to lex case insensitively, gave
  token recognition errors or other tokens. Streams of a class that defines
  its own `LA`, such as ANTLR's documented `CaseChangingStream`, already
  worked, as every such stream does in Go, Java and TypeScript.
- **Fixed:** the Java, Python, TypeScript and Rust parsers no longer empty
  their full-context prediction cache on every pass over inputs that need more
  than 2^19 configurations, and compute it all again. 1.0.1 bounded that cache,
  and Hibernate's `HqlParser.g4` needs twice the bound: its Java native parser
  took 1.5 s for a warm pass over 1,141 queries, where 1.0.0's took 26 ms. One
  query with a few nested subqueries was enough on a large MySQL grammar. The
  cache now keeps a configuration in 12 to 24 bytes instead of several objects, holds
  2^21 of them, and when full goes on answering from what it has instead of
  starting over at once. Parse results are unchanged.
- **Fixed:** the antlr flavor's Go parser reads its token stream when a
  rule's method is called, as ANTLR's does; `New<Grammar>GalopParser` used to
  read it to EOF. A lexer error listener attached after making the parser now
  hears every error: with a lexer grammar with a `superClass`, ANTLR's own
  lexer or a token source of the program's own, the errors went to the
  listeners attached before, by default stderr. The rest set after making the
  parser counts too, the lexer's position and `SetTokenStream` included, which
  the parser ignored. A second call of a rule's method goes on from where the
  first left the stream, as in ANTLR; it used to parse from the start again,
  which a call after a `Parse<Rule>` that failed still does. The Java, Python
  and TypeScript parsers already read nothing before a rule's method.

## 1.0.1

- **Fixed:** the antlr flavor's Java, Python and TypeScript lexers honour a
  lexer interpreter put in place of their own (`setInterpreter` in Java,
  `_interp` in Python and TypeScript), as ANTLR's do: they still match with
  galop's DFA, and count each token's characters through the interpreter's
  `consume`, so one that counts a lone `\r` as a line break gives ANTLR's
  lines and columns. Before, such an interpreter was not called, and in a
  Java lexer with code it threw a `NullPointerException` at the first token.
  A lexer that keeps its own interpreter is unchanged.
- **Fixed:** the TypeScript native lexer's token offsets (`Tokens.starts`,
  `ends`, `Token.start` and `end`, and the hidden tokens') count code points,
  as [docs/api/typescript.md](docs/api/typescript.md#positions) says and as
  ANTLR's JavaScript runtime counts a token's start and stop. They counted
  UTF-16 units, so after a character outside the Basic Multilingual Plane
  (an emoji) they were past ANTLR's, though the columns were right. For such
  input `src.slice(starts[i], ends[i])` no longer gives a token's text:
  `text(i)` and `hiddenText(i)` do. Text without such characters is
  unchanged.
- **Documentation:** the antlr flavor's parsers do not call an error strategy
  of the program's own. In Java, Python and TypeScript a rule method
  recovers as ANTLR's `DefaultErrorStrategy` does whatever strategy the
  parser has, a subclass of `DefaultErrorStrategy` that overrides its
  methods included; under `BailErrorStrategy` the Java and TypeScript
  parsers call only the strategy's `recover` or `recoverInline`, the call
  that throws, and the Python parser none of its methods. The Go parser uses
  no strategy at all, `BailErrorStrategy` included; ANTLR's Go parser does
  not stop under `BailErrorStrategy` either (its generated rules clear the
  cancellation), but it reports a failed prediction where galop's reports
  the default strategy's mismatch. A grammar with code in its parser rules gets ANTLR's
  parser in Java, Python and TypeScript, which calls the strategy as ANTLR's
  does. Each [API page](docs/api/README.md) and DESIGN.md's differences say
  so, and each target's API test pins it against ANTLR's parser.
- **Fixed:** the antlr flavor's Go lexer of a combined grammar listed, in
  its `SymbolicNames`, the tokens only the parser defines (a `tokens {}`
  name, a token nothing defines, a fragment rule a parser rule uses), and
  its `LiteralNames` and `SymbolicNames` went on past their last name with
  empty ones. They are now ANTLR's Go lexer's lists: the lexer's own token
  types only, each list ending at its last name, as the Java, Python and
  TypeScript lexers already had them.
- **Performance:** the Java antlr flavor's parser is faster with a parse
  listener: rebuilding ANTLR's contexts for a valid parse, on the runtime's
  own token streams, no longer walks the off-channel tokens at every
  `consume`, `LT(1)` and `LT(-1)`. A thread whose parses outgrow the kept
  node buffers allocates them at their size instead of doubling them again
  on every parse (both Java flavors). The Java perf gate times graphql-java's
  grammar and documents, with and without a parse listener.
- **Documentation:** the [Bazel guide](docs/api/bazel.md) uses rules_gala 0.7.1
  and galop 1.0.0, which rules_gala 0.7.1 knows the checksums of; galop's own
  build moves to rules_gala 0.7.1.
- **Fixed:** a parser rule that uses a fragment rule is no longer error 501.
  As in ANTLR 4.13.1, a fragment defines no token, so the parser's use
  defines one: warning 125 ("implicit definition of token F in parser") at
  its first use, and a token type numbered after the lexer's that no lexer
  rule makes, which the parser expects and never matches. Grammars ANTLR
  accepts this way, such as PMD's Swift grammar, now generate. The antlr
  flavor's Java, Python and TypeScript lexers of a combined grammar leave
  such a token out of their constants and names, as ANTLR's do.
- **Fixed:** in both Java flavors, the parser class of a grammar without code
  in its parser rules left out the grammar's `@header` (or
  `@parser::header`), which the lexer class kept: a `package` declared
  there, with no `-package` option, put the lexer in that package and the
  parser in the default one, so javac rejected the classes (graphql-java's
  grammars declare their package so). The parser class now has the
  `@header` after its package line, as ANTLR's Java parser has it. Where
  each target and flavor puts each named action, and where that differs
  from ANTLR, is in
  [Named actions in parsers](docs/DESIGN.md#named-actions-in-parsers).
- **Fixed:** in the Python antlr flavor, a parse that `BailErrorStrategy`
  cancels left the token stream's `index` where the parse began. It is now
  where ANTLR's parse leaves it: at the token that failed, or for a failed
  prediction at the decision's first token. The Java and TypeScript antlr
  flavors already did this.
- **Fixed:** in the Python, TypeScript, Java and Rust parsers, both flavors,
  the full-context prediction cache grew without bound: its automata got a
  new state for every token sequence a prediction read, and only their start
  states were bounded. A decision settled at the end of a long block kept
  growing them with every new block; with graphql-java's `Graphql.g4` the
  Java antlr flavor kept 942 MB, and graphql-java's test suite ran out of a
  1 GB heap where ANTLR's parser fits. Their states are now interned by their
  configurations, as the Go target's are, and the cache is bounded by states
  and configurations too, starting over when full: the same parses keep 65
  states, the heap they leave is ANTLR's, and the two schemas that built
  most of them parse 15 to 25% faster (see
  [Full-context cache](docs/DESIGN.md#full-context-cache)).
- **Fixed:** in the Java, TypeScript, Python and Go antlr flavors, a parse
  that stops before EOF (an entry rule without EOF, such as graphql-java's
  `document`, on input that goes on after it) left the token stream holding
  every token through EOF, where ANTLR's holds the tokens through the last
  one its parse read; and an exception the token source threw (a limit on
  the number of tokens, say) came before the parse. The stream now holds
  what ANTLR's holds, reading it on gives the rest and the lexer's errors
  after them, and the exception comes where ANTLR's parse would meet it. A
  parse that reaches EOF costs nothing more; one that stops before it runs
  the recovering walk once to find how far ANTLR's parse reads. The token
  source is still asked for every token
  ([DESIGN.md](docs/DESIGN.md#where-the-antlr-flavors-leave-the-token-stream)).

## 1.0.0

- **Documentation:** the [stability policy](docs/STABILITY.md) is no longer a
  draft: it is what galop promises from 1.0.0. Its open questions are settled,
  and it records how: which differences between targets were made the same and
  which stay each target's idiom, every target's toolchain floor, and how
  rules_gala's `galop_parser` is versioned.
- **Fixed:** in both Python flavors, a token named like a class or
  constant of the generated modules replaced it, or was replaced by it: a
  token `Node`, `Tree`, `Terminal` or `ParseError` broke the native parser,
  whose module imports the lexer's constants and then declares those
  classes; a token `Exception` broke the native lexer; and in the antlr
  flavor's parser, whose own copies of those classes are private (`_Node`),
  a token `Node` became `_Node` too, and a literal `'Node'` read `'_Node'`
  in error messages. Token, channel and mode constants named like a name
  the modules declare or import for every grammar, like a built-in they use
  (`Exception`, `RuntimeError`, ...) or, in the antlr flavor's parser, like
  its parser class or syntax error now get a trailing underscore (`Node_`),
  as the Java and TypeScript targets' do; their names in `SYMBOLIC_NAMES`
  and in messages are the grammar's. A token named like a name the modules
  declare for the grammar (`ProgNode`, `RULE_prog`, `CalcListener`, ...),
  and two constants that escaping gives one name (`Node` and `Node_`), are
  now a generation error that names both (see
  [Name clashes](docs/api/python.md#name-clashes)).
- **Documentation:** Bazel generates Rust with rules_gala 0.7.0's
  `galop_parser`: `language = "Rust"` writes the lexer and parser modules,
  and `token_vocab` puts a parser grammar's `tokenVocab` lexer grammar on the
  same command line, so the target writes both. The README's Rust section
  uses it in place of a hand-written rule, and
  [docs/api/bazel.md](docs/api/bazel.md) lists the two attributes, with the
  crate root that declares the modules. galop's own build uses rules_gala
  0.7.0.
- **Documentation:** every known difference between what `galop -check`
  reports and what the ANTLR 4.13.1 tool reports is listed in one place,
  [Known differences from ANTLR's diagnostics](docs/DESIGN.md#known-differences-from-antlrs-diagnostics),
  with ANTLR's output and galop's, as known differences for 1.0: positions
  (69 in a left-recursive rule, 130), problems galop reports under another
  code (503, 504, 505 and 507 where ANTLR reports 144, 149-151, 156, 174,
  175, 177 or 183), syntax galop reads that ANTLR rejects, ANTLR checks
  galop does not run (60, 122-124, 128, 133, 159, 161, 163, 164, 172 and
  warnings 131, 146, 158, 178-180, 184, 185), and what a lexer error stops
  (125 and 119). `TestKnownDifferencesFromANTLR` checks each against both
  outputs, so a change that removes a difference shows.
- **Added:** toolchain floors for the Go, TypeScript and Java targets,
  checked in CI as Rust 1.70 is: the code generated for `Calc.g4` and the
  target's API test build and run with Go 1.21 (both flavors; the `antlr`
  flavor with ANTLR's Go runtime v4.13.0, as v4.13.1 requires Go 1.22),
  with TypeScript 5.0 under `--strict` on Node.js 22, and with Java 11
  (`--release 11`, both flavors). See
  [toolchain floors](docs/api/README.md#toolchain-floors).
- **Added:** the Rust target's `Tree::merged_errors()` lists the lexer's
  errors among the syntax errors in the order ANTLR's lexer and parser
  report them (ANTLR's token stream lexes as the parser reads), each an
  `AnyError::Lex` or `AnyError::Syntax` with `line()`, `column()`,
  `message()` and ANTLR's `Display`, as `merge_errors` does in Python and
  TypeScript and `mergeErrors` in Java. The Rust API reference documents
  that a token's `start` and `end` are byte offsets, where ANTLR and the
  other targets count code points, and that `LexOptions` starts in
  `mode::DEFAULT_MODE`.
- **Added:** the Python `antlr` flavor's parser has a first-error entry
  per rule, as the Go `antlr` flavor's `Parse<Rule>()`:
  `parser.parse_prog()` returns `prog()`'s context, or raises
  `CalcGalopSyntaxError` (`token`, `msg`, `line`, `column`), the first error
  ANTLR reports, and builds no context. The module declares its API in
  `__all__` (the parser class and that error); the names it defines for its
  own use are now private (`_Node`, `_Tree`, `_ParseError`, ...), and its
  unused `lex` stub and module-level `parse_<rule>` functions are gone. In
  that flavor, rules `x` and `parse_x` are now an error (their methods
  clash), and rules `x` and `x_with_recovery` no longer are. The native
  lexer declares `DEFAULT_MODE = 0` beside the other modes' constants (a
  token named `DEFAULT_MODE` is now `DEFAULT_MODE_`), and
  [docs/api/python.md](docs/api/python.md) says that positions count code
  points (see [API](docs/api/python.md)).
- **Changed:** the Go native flavor's internals are unexported:
  `<Grammar>GalopParse`, `<Grammar>GalopParser`, `<Grammar>GalopParsers`, the
  tables (`<Grammar>GalopStateRule`, ...) and the rest of its `<Grammar>Galop...`
  names are now `<grammar>Galop...` (`calcGalopParse`). They were never API
  ([docs/api/go.md](docs/api/go.md#not-part-of-the-api)); the `<Grammar>Galop`
  prefix is left to the antlr flavor, whose `<Grammar>GalopParser` is its public
  parser type. A Go native token whose name starts with `Mode` gets a trailing
  underscore (`CalcModeX_`), as one starting with `Channel` does, so that it
  cannot clash with a mode constant.
- **Added:** the Go native flavor's API matches the other targets': a string
  entry point per rule next to the tokens one (`ParseProgString(src)`,
  `ParseProgStringWithRecovery(src)`); `CalcMergeErrors(ts, root, errs)`,
  the lexer's errors among a recovering parse's in the order ANTLR reports
  them; and lexer modes, `CalcLexWith(src, line, column, mode, stopAtError)`
  starting in any mode with a constant per mode, `CalcDefaultMode` for the
  default one and `CalcMode<NAME>` for the others. Generated doc comments
  cover every exported declaration.
- **Added:** the Java `antlr` flavor's parser has a `parse<Rule>()` method
  per rule, as the Go `antlr` flavor's `Parse<Rule>()`: it throws
  `<base>GalopParser.SyntaxError`, ANTLR's first syntax error, instead of
  reporting it and recovering, and tells the parser's error listeners
  nothing. A grammar with code in its parser rules gets it too, taking the
  rule's arguments. Rules `x` and `parseX` in one grammar are now rejected
  in that flavor, as their methods would clash.
- **Added:** the Java native lexer declares `DEFAULT_MODE` (0) next to its
  other mode constants, for `lex(src, line, column, mode, stopAtError)`. A
  token or channel named `DEFAULT_MODE` gets a trailing underscore.
- **Docs:** the Java API reference says which positions are `String`
  (UTF-16) indexes and which count code points, and that Java 11, the
  floor, is not yet checked in CI.

- **Added:** an API reference, [docs/api](docs/api/README.md): the command
  line (options, grammar options, languages and flavors, output, exit
  codes), rules_gala's Bazel rules, and the generated API of each target and
  flavor (entry points, token, tree and error types, getters, listener and
  visitor, options, and how grammar code plugs in). `//targets:targets_test`
  fails when a documented flag, grammar option, flavor or generated
  declaration is renamed or removed, and a test per target
  (`differential/{convert,python,typescript,java,rust}`) calls the
  documented API on `Calc.g4`. A draft [stability policy](docs/STABILITY.md)
  for 1.0, pending approval, says what will be stable, how deprecation
  works, the toolchain floors and how differences from ANTLR are handled.
- **Added:** the TypeScript `antlr` flavor's parser has a `parse<Rule>()`
  method per rule, as Go's `antlr` flavor has `Parse<Rule>()`: it throws the
  first syntax error ANTLR reports as a `<Grammar>GalopSyntaxError`, with
  ANTLR's offending token and message, and reports nothing to the parser's
  error listeners. Rules `x` and `parseX` are now an error in that flavor.
  The TypeScript native lexer module exports `DEFAULT_MODE` beside its other
  mode constants. docs/api/typescript.md says how positions count (code
  points) and which TypeScript, Node.js and `antlr4` versions galop is
  tested with.
- **Added:** for a grammar with code in its parser rules, the TypeScript
  `antlr` flavor's parser, ANTLR's own, has the `parse<Rule>()` methods
  too, taking the rule's arguments (`parseProg(level)`), as Java's has:
  the lexer's errors first, then the first syntax error ANTLR reports,
  thrown as a `<Grammar>GalopSyntaxError`, with the parser's error
  listeners silent and restored after. Rules `x` and `parseX` are an error
  in that flavor for such a grammar too.
- **Fixed:** the README said the Java native parser rejects code in parser
  rules and the TypeScript `antlr` flavor's lexer does not run lexer code;
  both do.
- **Fixed:** a Rust parser module declared privately, as in a binary
  (`mod calc_parser;`), failed Clippy on lints Clippy skips on a library's
  exported API: a labeled rule's enum (`Stat::Stat`) met
  `enum_variant_names`, an alternative labeled `CALL` met
  `upper_case_acronyms`, and getters named `from_...`, `to_..._mut` or
  `into_..._attrs` met `wrong_self_convention`. Each allows its lint on
  itself, and CI now lints every generated module declared privately in a
  binary too (see [design](docs/DESIGN.md#the-rust-parser)).
- **Added:** the README documents the Rust target as it does the others:
  getting started with the CLI, Cargo (the generated modules need no
  dependency and Rust 1.70) and Bazel, and the API (tokens, the tree, the
  first error, recovery, listener and visitor, code in grammars), in
  snippets CI builds and runs (`differential/readme`). The design lists
  every difference between the Rust target and ANTLR in one place (see
  [design](docs/DESIGN.md#where-the-rust-target-differs-from-antlr)).
- **Added:** a comparison of galop's Rust parsers with antlr4rust's, the
  community's Rust target (0.3.0-beta, on ANTLR 4.8), both release builds,
  antlr4rust's SLL first: galop's is 7.9× faster warm and 14× in a fresh
  process on SigNoz's expressions, 28× and 19× on the GALA corpus, 5.7× and
  5.3× recovering from syntax errors, allocating 9 to 32 times fewer bytes,
  with the same trees on every input both parse (`bazel run
  //differential/rust:vs_antlr4rust`; see the README and
  [design](docs/DESIGN.md#against-antlr4rust)).
- **Faster:** the Rust parser's prediction. Its SLL pass reads each
  bracketed group as one symbol where the grammar has bracket families, as
  the Go native parser's first pass does, so a fresh thread builds about a
  third of the DFA states on the GALA corpus; its hash tables hash with
  FxHash instead of SipHash, contexts are found without allocating, and the
  conflict checks build no sets. A parse works in buffers its thread keeps
  and copies its tree out at its size, which halves the bytes a parse
  allocates. Trees and errors are unchanged
  (see [design](docs/DESIGN.md#the-rust-parser)). On the Rust performance
  gate, against ANTLR's Go parser: the GALA corpus in a fresh process 21×
  faster (was 3.5×) and 29× warm (was 26×), SigNoz's expressions 20× fresh
  and 13× warm (were 12× and 8.9×), and recovering from their syntax errors
  6.6× and 6.2× (were 4.4× and 4.2×).
- **Fixed:** `-check` and generation report ANTLR's error 186 for a `*` or
  `+` loop whose body can start with EOF, and its warning 154 for a `?`
  block with an alternative that can match the empty string.
- **Fixed:** errors 153 and 148 for loops that can match the empty string
  come with the other errors ANTLR reports with them, as ANTLR reports
  them: a lexer's loops with the parser's errors, and with errors found
  building the lexer's network (176); the parser's loops with error 119.
  An invalid escape sequence in a literal (156) is reported alone, at each
  escape, as in ANTLR, rather than give way to the loops' errors.
- **Fixed:** a left-recursive rule with `throws`, or with a block that has
  options or an action, is ANTLR's error 169 (with warning 83 for each block
  option), rather than galop's error 500.

- **Fixed:** a Rust parser of a grammar with a rule or label named `new`
  failed Clippy (`new_ret_no_self`): its getter is now `new_()`, as a
  keyword's is. A getter named like a std trait's method (`not()`, `next()`)
  allows `should_implement_trait` on itself rather than on its node's whole
  `impl` (see [design](docs/DESIGN.md#the-rust-parser)).
- **Fixed:** `-check` and generation report ANTLR's errors for conflicting
  names: labels named like a rule, a token or an attribute of their rule
  (69, 70, 72-74), labels redefined with another type (75), and rule
  arguments, return values and locals named like a rule, a token or each
  other (76, 136-143), with ANTLR's messages and positions (see
  [design](docs/DESIGN.md#code-in-parser-rules)).
- **Fixed:** a `*` or `+` loop whose body can match the empty string is
  ANTLR's error 153 (148 in a left-recursive rule, the loop of its rewrite
  included). galop accepted such a parser rule, and crashed on such a lexer
  rule.
- **Fixed:** a rule that starts with a call of itself but has no binary or
  suffix alternative as ANTLR reads it (`e : e | ID`, `e : e<p=1> '+' e |
  ID`) is error 169, as in ANTLR, rather than error 119 or 500.
- **Fixed:** comments in attribute declarations (`returns [int x // ...]`)
  are left out, as ANTLR leaves them out.

## 0.19.0

- **Added:** the Rust parser runs the code in parser rules: embedded
  actions, semantic predicates (in prediction too, as ANTLR's does),
  arguments, return values, locals, `@init`, `@after`, and the parser's
  `@header` and `@members`. The module of such a grammar has a `Parser`
  with its `@parser::structmembers` as fields and the members of ANTLR's
  parser in Rust's style (`lt(i)`, `la(i)`, `current_token()`, `context()`,
  `state()`, `notify_error_listeners(msg, token)`, ...); each rule's
  attributes and labels are the fields of a struct (`ExprAttrs`) the
  `Parser` keeps per context, which `$x` reads and assigns, and which
  `parser.expr_attrs(ctx)` reaches after the parse. Each rule's
  `parse_<rule>` and `parse_<rule>_with_recovery` take its arguments. The
  superClass, contextSuperClass and TokenLabelType options of a parser with
  code, and attributes without a type, are error 505. It is checked
  against ANTLR's Go parser on the attributes and predicates grammars the
  other targets are checked on, with their code written in Rust
  (`differential/rust/RsAttrs.g4`, `RsPreds.g4`), and parsers without code
  are generated as before (see
  [design](docs/DESIGN.md#parser-code-in-the-rust-target)).
- **Added:** the Rust lexer runs the code in lexer rules: embedded actions
  and semantic predicates, the lexer's named actions and a lexer grammar's
  `superClass`. The module of a grammar with lexer code has a `Lexer` type
  the code runs in, as `self`, with the members of ANTLR's lexer in Rust's
  style (`text()`, `set_text(s)`, `set_type(t)`, `set_channel(c)`,
  `skip()`, `more()`, `push_mode(m)`, `pop_mode()`, `line()`, `column()`,
  `char_index()`, the token's start, and `input()` with `la(i)`, `index()`,
  `size()` and `text(start, stop)`). Its `@lexer::structmembers` are the
  `Lexer`'s fields, made with `Default`; the `@lexer::header` follows the
  module's imports and the `@lexer::members` end the module; a superclass
  is a field `base` the `Lexer` derefs to. `lex(src)` lexes with a new
  `Lexer`; `Lexer::new().lex(src)` keeps what the fields hold. Texts the
  actions set are the tokens' texts (`Tokens::texts`, `hidden_texts`).
  A combined grammar's unscoped `@header` and `@members`, which the Rust
  target used to leave out, now reach its lexer, as in ANTLR and the Go and
  Java native lexers. It is checked against ANTLR's
  Go lexer on the actions grammar the other targets are checked on, with
  its code written in Rust (`differential/rust/RsActions.g4`), and lexers
  without code are generated as before (see
  [design](docs/DESIGN.md#lexer-code-in-the-rust-target)).
- **Added:** the Rust parser recovers from syntax errors as ANTLR's default
  error strategy does. Each rule's `parse_<rule>_with_recovery(src)` and
  `parse_<rule>_with_recovery_tokens(tokens)` return the tree ANTLR 4.13's
  parser builds while it recovers (single-token deletion and insertion,
  sync at blocks and loops, skipping to the recovery set), with the
  tokens recovery skipped or made up as error nodes (`Terminal::is_error`,
  `is_missing`), and `Tree::syntax_errors()` lists every error ANTLR's Go
  runtime reports, with its messages and positions. The listener and the
  visitor get `visit_error_node`, with a default, and a labeled rule's enum
  gets a variant for a node recovery left before it chose an alternative.
  It is checked against ANTLR's Go parsers on every differential grammar
  and the GALA corpus, and the Rust performance gate times it on mutants of
  SigNoz's expressions (`parse-signoz-errors`) (see
  [design](docs/DESIGN.md#the-rust-parser)).
- **Changed:** a failed parse in Rust finds its first error about twice as
  fast: the alternative ANTLR's prediction falls back on in a fresh
  process, which the error replay built again at each fallback, is cached
  by the path that reached it.
- **Fixed:** the native TypeScript and Python parsers of a grammar with
  predicates no longer grow without bound in full-context prediction: the
  set of call stacks whose prediction collects a predicate holds at most
  4,096, as the other prediction caches do, and is emptied when full (as
  the Java parser's is).
- **Fixed:** the native TypeScript and Python parsers evaluated the
  semantic predicates of a conjunction that prediction evaluates in
  ascending order, and those of a disjunction in the order of the
  configurations, where ANTLR's runtimes take the order of their hash sets;
  with predicates that have side effects, ANTLR's parser and galop's
  evaluated different predicates. They now take the order of
  ANTLR's JavaScript runtime (the `antlr4` package, 4.13.2) and Python
  runtime, from ANTLR's numbers of the predicates and its hash codes. The
  JavaScript runtime's order of a disjunction that holds a conjunction
  changes from one run to the next, and galop keeps the configurations'
  order there; the Python parser takes ANTLR's order in that case too, as
  it would be in the same interpreter. ANTLR's Go runtime evaluates them in
  the order of a Go map, which changes on every run, so the Go target is
  unchanged (see the design's "Semantic predicates"). Grammars without
  predicates generate the same parsers as before.
- **Added:** the Rust target's parser: a combined grammar, or a parser
  grammar with the `tokenVocab` option, also gets `<grammar>_parser.rs`,
  which needs only Rust's standard library and has no `unsafe` code. Its
  `parse_<rule>(src)` and `parse_<rule>_tokens(tokens)` return the tree
  ANTLR 4.13's parser builds, a flat tree of `Copy` handles with a node
  type per rule and labeled alternative that has the getters ANTLR's
  context has (`stat_all()`, `stat(i)`, `ID()`, labels) and an enum of a
  labeled rule's alternatives, or the first syntax error ANTLR's Go
  runtime reports, with its message and position (`ParseError`, whose
  `kind` is `#[non_exhaustive]`). With `-listener` and `-visitor` it has a
  listener trait with `walk`, and a visitor trait with `default_result`
  and `aggregate_result`. Any number of threads may parse at once, each
  with its own prediction caches. It is checked against ANTLR's Go
  parsers on the grammars the Java parsers are checked on and on the GALA
  corpus, and the Rust performance gate times it against ANTLR's Go parser
  (SLL first). Code in parser rules is error 505 until a later stage; the
  parser's `@members` and `@header` are left out, as by the Java and Go
  native parsers (see [design](docs/DESIGN.md#the-rust-parser)).
- **Added:** a Rust target, first stage: `-Dlanguage=Rust` writes
  `<grammar>_lexer.rs`, a native lexer module that needs only Rust's
  standard library, whose `lex(src)` gives the tokens and token recognition
  errors ANTLR 4.13's lexer gives, with byte spans into the `&str`. It builds
  with Rust 1.70 and later, passes `cargo clippy` with no warning, is left
  unchanged by `rustfmt`, and has no `unsafe` code; any number of threads may
  lex at once. It is checked against ANTLR's Go runtime on the corpus and
  test grammars and the GALA corpus, and has a performance gate
  (`//differential/rust:perfgate`). Error recovery and code in grammars
  follow; code in the lexer is error 505, naming each rule and named
  action (see [design](docs/DESIGN.md#the-rust-target)). `-package` does
  not apply to Rust, and the usage text says so.
- **Added:** the Java target's native parser runs code in parser rules:
  embedded actions, semantic predicates, rule arguments, return values,
  locals, `@init`, `@after`, `@header` and `@members`, as ANTLR's Java
  parser runs them, in ANTLR's order, each action once, with predicates
  evaluated where ANTLR's prediction evaluates them. The code is ANTLR's
  Java translation of it, in the parser class, with ANTLR's context
  classes (`ExprContext`) and the members of ANTLR's `Parser` and
  `CommonTokenStream` the code calls; `new XParser(tokens).parseS(args)`
  runs it. The superClass, contextSuperClass and TokenLabelType options,
  context classes named like a runtime class, and tokens the native class
  renames are error 505. A local variable one action declares is in scope
  in the code after it, and the code names the rule's arguments bare, as
  in ANTLR's rule method; such a local named inside a lambda or a class
  body, or declared with `var`, is error 505 (see the design). Predicates
  of a conjunction are evaluated in the order of ANTLR's Java runtime. A
  test checks the trace, the contexts and every error against ANTLR's Java
  parser. Grammars without parser code generate the same parser as before.
- **Fixed:** a string in an action or predicate (`{...}`) now runs past
  the end of its line, as in ANTLR: a Java text block (`"""..."""`) or a
  multi-line string holding a brace no longer ends the action early or
  makes it "unterminated".
- **Added:** the Java target's native lexer runs lexer code: embedded
  actions and predicates in lexer rules, `@lexer::header` and
  `@lexer::members`, as ANTLR's Java lexer runs them, and extends a lexer
  grammar's `superClass`, which adds members for the code. The lexer is a
  class with the members of ANTLR's Java `Lexer` that make sense without
  ANTLR's runtime (`getText()`, `setType(t)`, `_channel`, `pushMode(m)`,
  `_input.LA(i)`, ...); `lex(src)` lexes with a new one, and a lexer's own
  `tokenize(src)` keeps what its members record. Texts the actions set are
  the tokens' texts (`texts`, `hiddenTexts`). A test checks the lexer's tokens and what
  its actions see against ANTLR's Java lexer, with and without a
  superclass, and grammars-v4's PL/SQL lexer, which the Java performance
  gate now times in the native flavor too. Grammars without lexer code
  generate the same lexer as before.
- **Changed:** the Java target's `antlr` flavor no longer warns (509) about a
  grammar with code in its parser rules. Its parser class for such a
  grammar is ANTLR's parser, unchanged, which runs the code as ANTLR does,
  as in the Python and TypeScript `antlr` flavors: it is the flavor's
  design, not output left out. Such a parser runs at ANTLR's speed; only
  the lexer is galop's. A test checks it, behind galop's lexer, on a grammar
  with code of every kind in its parser and lexer rules.
- **Faster:** the Java target's `antlr` flavor parser. Where it builds ANTLR's
  contexts without the parser's methods, it now builds them as the parse
  finishes each node rather than after it; the parse's buffers are reused by
  the next parse on the same thread; the token stream is read once, without
  swapping the lexer's error listeners where it has none; and with the default
  error strategy an input the first pass fails is parsed recovering at once,
  without an LL pass first. On the Java performance gate it is now faster than
  ANTLR at its fastest (SLL, then LL) on SigNoz's expressions and the GALA
  corpus, warm and in a fresh JVM; recovering from syntax errors it is still
  slower (see the README).
- **Fixed:** a left-recursive rule with an argument list (`e[int d] : e '+'
  e | INT`, even `e[]`) is now ANTLR's error 169, "rule e is left recursive
  but doesn't conform to a pattern ANTLR can handle", at the rule's name, as
  ANTLR 4.13.1 reports it: ANTLR's rewrite does not take such a rule. galop
  used to pass the grammar and then reject it in the Go target as "not
  supported yet", or generate a Python or TypeScript module that raised an
  error when loaded. Errors 169 and 147 (a left-recursive rule with no other
  alternative) now also come with the problems ANTLR reports next to them:
  the lexer's are kept, and the parser's that ANTLR only looks for after
  its rewrite, such as missing rule arguments or unknown attribute
  references, are left out, as ANTLR leaves them out.
- **Fixed:** in the TypeScript target's native flavor, a local variable that
  one action of a parser rule declares (`{ let x = 1; } A { tr(x); }`) is
  now in scope in the code after it, as in ANTLR's rule method: later
  actions, a predicate checked in the rule, its fail option, a call's
  arguments and `@after`, and `@init`'s in all of the rule's code; the code
  may name the rule's arguments bare (`n` for `$n`). galop used to run each
  action in a method of its own, where such a name was the `@header`'s or
  the module's (`x=5` where ANTLR prints `x=1`), or did not compile. Such a
  local named inside a function or a class, declared with `var` or a
  destructuring pattern, a `const` assigned, or a local galop cannot tell
  from another binding of its name is error 505 (the module throws when
  imported, with warning 509), never a silent difference (see the design).
  Grammars without code in parser rules generate the same module as
  before.

## 0.18.0

- **Smaller:** the Go `antlr` flavor's parser of a grammar with code. Such a
  grammar is parsed by the recovering walk, which decides with the ATN
  tables, yet the parser still had a function for every decision; it no
  longer does. sq's SQLite parser goes from 1.5 MB to 0.81 MB (ANTLR's is
  0.76 MB), grammars-v4's PostgreSQL parser from 5.3 MB to 3.8 MB (ANTLR's
  is 4.5 MB).
- **Smaller:** the Go parsers of grammars whose decisions see long token
  lists, such as keywords that can also be names. A lookahead case with
  more than 8 tokens now tests a bitset, shared by every decision with the
  same set, instead of listing the tokens. sq's SQLite parser goes from
  4.8 MB to 1.7 MB (native) and from 5.9 MB to 1.5 MB (`antlr` flavor), and
  its native binary grows 1.21 MB instead of 1.85 MB; grammars-v4's
  PostgreSQL parser from 12.5 MB to 9.2 MB and from 9.6 MB to 5.3 MB.
- **Smaller:** the Go parsers of grammars with many adaptive decisions. A
  decision's lookahead switch no longer writes a case whose code is what the
  switch does with any other token, and cases with the same code are one
  case: where every lookahead after a first token leaves the decision to
  runtime prediction, the switches that read the second and third tokens
  are now that one call. grammars-v4's PostgreSQL parser goes from 38.1 MB
  to 9.6 MB in the `antlr` flavor and from 34.4 MB to 12.5 MB in the native
  one; sq's SQLite parser from 8.8 MB to 5.9 MB and from 7.0 MB to 4.8 MB,
  and its native binary grows 1.85 MB instead of 2.51 MB. Trees, errors and
  recovery are unchanged.
- **Smaller:** the Go parsers' tables. A table whose values are mostly
  zero (`false`, `0`, `""`), such as which ATN states are a wildcard's,
  lists only the others, by index. The tables are the same slices, so the
  binary does not change; testdata's SQLite parser goes from 1.70 MB to
  1.57 MB, grammars-v4's PostgreSQL native parser from 34.4 MB to 33.5 MB.

## 0.17.0

- **Faster:** the Java lexers keep their DFA's edges in an `int[]` again, not
  a `short[]` when every edge fits one. The scan read shorts more slowly than
  ints on HotSpot, and that cost more than the halved table saved. The native
  lexer of `gala.g4` was about 5% slower warm with shorts, and the `antlr`
  flavor's PL/SQL lexer about 3%. Measured locally against ANTLR's lexers;
  tokens are unchanged.
- **Faster:** the first parse in a process, while galop's Go parsers fill
  their prediction caches, on grammars whose prediction makes many contexts.
  The predictor found a singleton context through a hash table of every
  singleton, which on such a grammar grows to megabytes and misses the
  processor's cache on most lookups; it now finds one in a short list kept
  with its parent context, which closure has just made. A merge with a
  singleton no longer interns a one-entry array copy of it first, and the
  merge cache is looked up once instead of twice. On the performance gate's
  chain input the first pass takes about 29% less time (1,150 ms to 820 ms);
  warm passes and the predictions are unchanged.
- **Faster:** the Java lexers where the static DFA is large. A DFA edge now
  says whether its target accepts, so a step reads one table; the runtime
  DFA's edges live in one flat `int[]` by state and input class rather than
  an array per state object; and the `antlr` flavor reads an ANTLR
  `CodePointCharStream`'s text in one call, counting lines from it per
  token, rather than each code point through `LA` with tables of where the
  lines are. On grammars-v4's `PlSqlLexer.g4`, the `antlr` flavor's warm
  time goes from about 0.82 of ANTLR's to about 0.70, measured locally (see
  [design](docs/DESIGN.md#lexer-lexgen), "The Java lexer's tables"). Tokens,
  lines and errors are unchanged.
- **Faster:** generating a parser allocates 13% less: the ATN builder kept
  its tables by state (each state's kind, transitions, labels, ANTLR state
  number and so on) in immutable arrays, and every new state copied the tail
  of each of them; they are mutable arrays now, frozen once the network is
  built. Generating `gala.g4`'s Go parser allocated 455 MB, up from 447 MB
  as the ATN gained ANTLR's state numbers (#168) and the outer alternative of
  each state (#174); it now allocates 398 MB. The generated code is unchanged,
  byte for byte.
- **Faster:** generating the Go parser of a large grammar with code. The
  native flavor worked out where the code reads the parse (the rule calls
  with arguments and the implicit labels) again for every context type,
  each time over every ATN state: PostgreSQL's grammar (719 parser rules,
  its code in Go, a parser superclass) took 22 minutes to generate on a
  loaded machine, and now takes under a minute, the same output byte for
  byte. The generation-time gate times that grammar now, as a guard
  (`differential/perf/grammars`).
- **Faster:** in the Go target, full-context prediction in grammars with
  semantic predicates. A start state whose closure takes a predicate was
  never cached; the cache now keys it by the values of the predicates it
  took, which a lookup evaluates outside the cache's lock. On PostgreSQL's
  grammar (grammars-v4), whose every expression ends in a predicate, the
  antlr flavor's warm parse of the grammar's 213 examples, galop's lexer and
  parser, drops from 1.81 s to 1.13 s, against 2.82 s for ANTLR's
  SLL-then-LL route (0.40 of its time, down from 0.64). The parser alone, on
  ANTLR's lexer, drops from 2.02 s to 1.27 s (0.45, down from 0.72).
- **Added:** the Go performance gate times galop's antlr flavor on
  grammars-v4's PostgreSQL grammar, on 27 of its example scripts, against
  ANTLR's SLL-then-LL route, and holds it to no slower (`postgres`).
- **Fixed:** a rule call that ends an alternative after another call now
  returns where ANTLR's does, to the state after it, in all four targets
  (Go, Python, TypeScript, Java) and both flavors. galop pointed every call
  that ends an alternative at the block's end, where ANTLR's ATN factory
  points only those its `TailEpsilonRemover` reaches without passing a call.
  Where two alternatives meet in such calls, full-context prediction then
  took the lower one where ANTLR's reads on, so galop could report a
  different syntax error, recover differently, or build a different tree
  for an ambiguous input: PHP's `list($a) = $d $e;` is no viable
  alternative at `list` with ANTLR, and was only an extraneous `$e` with
  galop. `differential/tails` checks it. The Go performance gate's
  prediction counters rose with the return states ANTLR has (the antlr
  flavor's SLL states on the corpus, large and generated inputs, its
  full-context states on the generated input, and the chain input's
  contexts), and their baselines were raised to match, a
  documented correctness exception. So did the Python gate's first-pass
  call counters of grule and gala (both flavors) and gala-large, as the
  first pass walks those states while it fills the prediction caches, and
  grule's native first-pass ratio over ANTLR's SLL (0.185 to 0.265); their
  baselines were raised too, also a correctness exception. Warm-pass
  counters are unchanged, and no tolerance or ratio bar changed.
- **Fixed:** the Go antlr flavor's rule methods panicked (index out of
  range) on input whose first token fails a left-recursive rule's first
  element when the rule's loop then goes on, as `- ) - a` does for
  `e : e '-' e | u ;` with `u : '-' ID | '-' '(' ID ')' | ID ;`. The
  recovery ended the rule's context so far at the token before the first;
  it now ends it at no token, as ANTLR's does. `differential/tails`
  checks it.
- **Fixed:** in the Go target, code in parser rules that names `localctx`
  saw it as a `ParserRuleContext`, not with the rule's context interface
  (`IExprContext`) that ANTLR's generated rule function gives it, so code that
  passed it where that type is wanted did not compile, in both flavors. It
  now has ANTLR's type in actions, `@init`, `@after` and a call's arguments
  (the caller's there). `differential/attrs` covers each.
- **Fixed:** the Python `antlr` flavor under `BailErrorStrategy` never
  reported the lexer's errors after the token the parse stopped at when the
  token stream was filled afterwards: galop had lexed the whole input before
  the parse, so `fill()` read nothing more. ANTLR's stream has read only to
  that token, and its lexer reports the later errors as `fill()` reads on;
  galop's now does the same. The Python differential tests fill the stream
  after each bail and compare the lexer's errors and the stream's size.
- **Fixed:** literal names in the Go, Python and TypeScript targets now hold
  what ANTLR's generated code holds, in the lexers' and parsers' lists and in
  error messages. `'\\'` was named `'\\'` where ANTLR names it `'\'`, and
  `'é'` or `'\u00e9'` kept as written where ANTLR writes `'\u00E9'` (a code
  point past the BMP is `'\U0001F600'` in Go and Python).
  `differential/literals` checks the Go names against ANTLR's; the Python and
  TypeScript tests check theirs on the same grammar.
- **Fixed:** in the Go target's native flavor, a grammar with code and a rule
  named `root` or `errors` did not compile, because the rule's method hid
  the parser's `Root` or `Errors` tree accessor from galop's entry points.
  For `root`, `ParseRootWithRecovery` also ran the rule a second time where
  it meant to read the tree. The native parser's `ExprRecognizer` asked for a
  `GetNumberOfSyntaxErrors` that ANTLR's `antlr.Parser` does not have. In the
  antlr flavor, a rule named `getNumberOfSyntaxErrors` or
  `getExpectedTokensWithinCurrentRule` declared its method twice. Each now
  compiles and parses as in ANTLR. So does a rule whose method has the name
  of the type the parser embeds (`exprParser` in the antlr flavor,
  `exprBaseParser` in a native code grammar), which galop's parser then
  embeds under an alias (`ExprBaseParser_`); a superclass still embeds
  `*ExprBaseParser`. `differential/rulenames` checks both flavors against
  ANTLR's Go target.
- **Fixed:** the Go antlr flavor's lexer compiles with a superclass that
  declares its own `Interpreter` field, as PHP's `PHPLexerBase` does for
  ANTLR's constructor to set. As ANTLR's constructor does, the lexer's now
  sets that field, to the ANTLR simulator its own simulator embeds (the line,
  column and `Consume`), and runs its matches in `BaseLexer`'s.
- **Added:** a parser's superclass in the Go target's native flavor: the
  `superClass` option of a parser or combined grammar, which the flavor
  rejected, makes the parser type embed the superclass, as ANTLR's Go target
  does. The superclass embeds galop's base parser (`*ExprBaseParser`) where
  ANTLR's embeds `*antlr.BaseParser`, and the grammar's code calls its
  methods, which read ANTLR's API on galop's types. A superclass written for
  ANTLR ports by changing that embedded type and dropping its constructor
  (see [design](docs/DESIGN.md#code-in-parser-rules), "A parser's
  superclass"). With a superclass, a grammar whose only code is predicates
  that read no attribute is a code grammar, since they may call it.
  `differential/parserbase` checks a superclass shaped like the PostgreSQL
  grammar's against ANTLR's Go target.
- **Faster:** the Go antlr flavor on grammars whose guesses often fail. Its
  first pass now predicts wherever more than one alternative is left, as
  ANTLR's SLL pass does, and takes an SLL conflict's lowest alternative.
  Before, it guessed there and replayed the parse when a guess was wrong,
  and each replay built ANTLR's contexts again. On openCypher's `Cypher.g4`,
  whose property lookups and projection items it guessed wrong, a drop-in
  parse of the performance gate's 500 queries took about 3.5 times ANTLR's
  warm time and now takes 0.42 times (72 against 171 ms), 0.10 times in a
  fresh process (239 against 2,317 ms). On the GALA corpus
  (`//differential/cmd/bench`, side by side on one machine) the antlr
  flavor's warm pass is 17% faster (304 to 251 ms; 4.14 M to 3.75 M
  allocations) and its first pass in a fresh process 8% slower (317 to
  341 ms; on 32 goroutines 84 to 114 ms): it builds the prediction's DFA
  states a guess did without. ANTLR's own fresh process takes 2,459 ms on
  the same files. Trees and errors are unchanged, and the native flavor
  still guesses. The Go performance gate gains a `cypher` input, openCypher
  queries parsed by the antlr flavor against ANTLR's parser, and times the
  antlr flavor on the corpus warm and in a fresh process
  (`corpus/…/antlrflavor-vs-antlr`).

- **Fixed:** the Go antlr flavor's parser passed itself to the error
  listeners as the recognizer, where ANTLR's passes its `*antlr.BaseParser`,
  so a listener that asks for a `*antlr.BaseParser` found none. It now
  passes its `BaseParser`, with ANTLR's state, context and current token, so
  that what the listener asks of it is ANTLR's own answer. The lexer's twin
  was fixed in 0.16.0.

- **Fixed:** lexers whose static DFA stops at its state cap are no longer
  many times slower than ANTLR's. The ATN simulator that finishes a token
  past the static DFA's edge now fills a DFA as it goes, as ANTLR's lexer
  does, and goes on from the static DFA's state rather than from the token's
  start, in every target and both flavors. On grammars-v4's
  `PlSqlLexer.g4` (2,000 case-insensitive keywords), galop's Go lexer took
  1,614 ms on the performance gates' PL/SQL input against ANTLR's 13.8 ms;
  it now takes a fraction of ANTLR's time, with default settings, in Go,
  Python, TypeScript and Java. The antlr flavors of Java and TypeScript also
  count lines from per-stream tables instead of reading each token's code
  points again. `PlSqlLexer.g4` joins the corpus, and every performance gate
  holds galop's lexers for it to be no slower than ANTLR's
  (`plsql/w1/*/*-vs-antlr*`, a fixed bar of 1).

- **Faster:** the native TypeScript parser of a grammar with code takes an
  SLL pass first where that is exact, as a grammar without code does: with
  only predicates for code, the walk runs in SLL mode first and again in LL
  mode where that fails (only predicates run twice, as ANTLR's prediction
  may run them); with code but no predicate, which then cannot change what
  the parse predicts, the code-free rule functions parse in SLL mode first,
  and where they parse the input, the walk runs once with the code, taking
  the same answers. The trees, the errors and the code's effects are LL
  mode's, each action run once, in order. Quint's grammar with its code
  parses Quint's 220 specifications in 0.27 s instead of 0.82 s, against
  2.0 s for ANTLR's SLL-then-LL route; the TypeScript performance gate
  measures it (`quint-code`), with a fixed bar of at most ANTLR's time, and
  `differential/typescript/TsPreds.g4` and Quint's grammar check both routes
  against ANTLR (see [design](docs/DESIGN.md#code-in-parser-rules)).
- **Faster:** the native TypeScript, Python and Java parsers run their SLL
  first pass in grammars with left recursion too, as the Go native flavor
  does, and parse again in LL mode only where that pass fails. Before, a
  left-recursive grammar parsed in LL mode from the start, with full-context
  prediction at every SLL conflict. The trees and errors are ANTLR's LL ones
  (see [design](docs/DESIGN.md#why-the-first-pass-is-exact)). On Quint's
  grammar the TypeScript parser went from several times slower than ANTLR's
  SLL-then-LL route to faster than it; the TypeScript performance gate now
  measures Quint's specifications, with a fixed bar of at most ANTLR's time.
- **Fixed:** the TypeScript `antlr` flavor stored a list label's element of a
  rule named like a reserved word under the unescaped name: for
  `ts+=type`, ANTLR's context has the element in `_type_`, where galop set
  `_type` and left `_type_` null. `differential/typescript/Reserved.g4`
  covers it, and Quint's grammar, whose `typeArgs` found it.
- **Added:** lexer code and a lexer's superclass in the Java target's
  `antlr` flavor: embedded actions, semantic predicates, `@lexer::header`,
  `@lexer::members` and a lexer grammar's `superClass` option, which it
  rejected with error 505, are generated as ANTLR 4.13.1's Java target
  generates them, with ANTLR's `action` and `sempred` methods and imports.
  The token loop is the runtime's `Lexer.nextToken`, so a superclass that
  overrides `nextToken`, `emit` or `skip` works as with ANTLR's lexer; each
  match runs on galop's DFA in the lexer's interpreter. Code that names
  ANTLR's lexer class (`MyLexer.MODE`) compiles through a nested class of
  that name. `//differential/java`'s `ActionsTest.java` checks the tokens,
  errors and what the actions and an overriding superclass see against
  ANTLR's Java runtime. The native flavor still rejects lexer code.
- **Added:** the Java target's `antlr` flavor parser: `-Dlanguage=Java
  -Dflavor=antlr` also writes `<base>GalopParser.java`, a subclass of ANTLR's
  Java runtime's `Parser` whose rule methods parse with galop and return the
  contexts of the parser ANTLR generates (`CalcParser.ExprContext`), built
  with the parser's own methods: parse listeners, listeners and visitors
  walking the tree, error listeners and `BailErrorStrategy` see what they see
  with ANTLR's parser, error recovery included. It declares what ANTLR's
  parser declares, so a program swaps `new CalcParser(tokens)` for `new
  CalcGalopParser(tokens)`; ANTLR's rule methods are final, so it extends
  the runtime's `Parser`, not `CalcParser`. A grammar whose parser rules have
  code gets ANTLR's parser, unchanged. `//differential/java`'s
  `<grammar>_parser_antlr_test` checks it against ANTLR's parser on every
  test grammar, one of them behind a lexer with code and a superclass, and
  the Java performance gate times it (`antlrflavor-*`).
- **Fixed:** the antlr flavor's Java lexer of a grammar with a token named
  like a class its code calls (`Math`, `Arrays`, `List`) did not compile:
  the flavor's code now writes those classes with their packages.
- **Added:** the Java target's `antlr` flavor lexer: `-Dlanguage=Java
  -Dflavor=antlr` writes `<base>GalopLexer.java`, a subclass of ANTLR's Java
  runtime's `Lexer` that runs the native Java lexer's DFA and stands in for
  the lexer ANTLR generates, in front of ANTLR's parser. It declares ANTLR's
  constants, names and vocabulary, and gives ANTLR's tokens (start and stop
  indexes included) and token recognition errors; `//differential/java`'s
  lexer tests check it beside the native lexer.
- **Fixed:** the native Java classes' literal names now hold what ANTLR's
  Java target's hold: a literal's `\n`, `\r`, `\t`, `\b` and `\f` escapes
  kept, and a code point outside printable ASCII as a `\u` escape (`'\u00E9'`).
  Before, they held the characters themselves, so an error's "expecting" set
  showed a newline where ANTLR shows `'\n'`. `differential/java/Literals.g4`
  covers it.
- **Added:** code in parser rules in the Go target's native flavor, the
  default: embedded actions together with semantic predicates (with
  `<fail=...>`), rule arguments, return values and locals, `@init` and
  `@after`, every `$` reference, `@header`, `@members` and
  `@structmembers`, run as ANTLR 4.13's Go target runs them, once and in
  ANTLR's order, through error recovery too. The code is ANTLR's Go
  translation of it, in a `<Grammar>Parser` type with ANTLR's constants and
  the methods code calls (`GetTokenStream().LT/LA`, `GetCurrentToken`,
  `GetParserRuleContext`, `GetState`, `NotifyErrorListeners`, `Precpred`,
  `GetInvokingContext`, ...), on contexts shaped like ANTLR's, with its
  getters (`GetE`, `AllID`, `Expr(i)`, ...). `NewExprParser(ts).Expr(args)`
  returns the rule's context, and `Errors()` and `Root()` the syntax errors
  and the native tree; `ParseExpr(ts, args)` and
  `ParseExprWithRecovery(ts, args)` return the native tree. A combined
  grammar's native lexer with code gets ANTLR's lexer constants
  (`ExprLexerSTRING`). `differential/attrs`, `differential/preds` and
  `differential/lexcode` check it against ANTLR's Go target: what the code
  sees, the contexts' tree, the native tree, and every error, on valid
  programs and thousands of mutants; the performance gate's new `attrs`
  input times it against ANTLR's generated parser. The superClass,
  contextSuperClass and TokenLabelType options and arguments of
  left-recursive rules are rejected (see
  [design](docs/DESIGN.md#code-in-parser-rules)). A grammar whose only code
  is predicates that read no attribute gets the parser it got before.
- **Changed:** in the Go native flavor, a grammar with actions but no
  attributes, whose actions ran in the rule functions alone (not in error
  recovery, with `p` galop's internal parser), is now a code grammar as
  above: its actions run once, in ANTLR's order, and see ANTLR's API.
  Where they cannot see the parser, `ParseX` and `ParseXWithRecovery` still
  parse with the rule functions (see Fixed below).
- **Fixed:** in the Go target, a grammar's embedded actions ran in passes
  the parse then threw away, so they ran more often than ANTLR runs them:
  the rule functions ran them inline, and a parse that needed a second pass
  (an SLL pass that failed, the search's replays, the LL pass) ran the
  actions of the failed passes too. Every release from 0.1.0 to 0.16.0 did:
  with `gala.g4` and one action per top-level declaration, 16 of the GALA
  corpus's 723 files ran it 87 times too often. Now a grammar whose actions
  cannot see the parser (no predicates, attributes, `@init` or `@after`, no
  `p`, `localctx` or `return` in its actions, and no parser type named in
  them or in the `@members`) keeps the rule functions'
  speed in the native flavor: each pass logs the actions it passes, and the
  successful pass's actions run after the parse, once each, in ANTLR's order
  (see [design](docs/DESIGN.md#code-in-parser-rules), "Deferred actions").
  Any other grammar with code runs it in the walk, as above.
  `differential/deferred` holds the actions run to ANTLR's on every GALA
  corpus file and Milvus expression, and the performance gate's new
  `gala-actions` and `plan-actions` inputs time it.
- **Added:** code in parser rules in the native TypeScript parser: embedded
  actions, semantic predicates (with `<fail=...>`), rule arguments, return
  values and locals, `@init` and `@after`, every `$` reference, `@header`
  and `@members`, run as ANTLR 4.13's TypeScript target runs them on its
  `antlr4` runtime. The code is ANTLR's TypeScript translation of it, in a
  `<Grammar>Parser` class with ANTLR's constants and the members code calls
  (`this._input`, `this._ctx`, `this.state`, `getCurrentToken`,
  `notifyErrorListeners`, `precpred`, `getInvokingContext`, ...), on ANTLR's
  context classes; predicates are evaluated where ANTLR's JavaScript runtime
  evaluates them. `differential/typescript/Code.g4` checks it against
  ANTLR's TypeScript target: what the actions see, the contexts, and every
  error, on valid programs and 3,000 mutants. The superClass,
  contextSuperClass and TokenLabelType options, arguments of left-recursive
  rules and attributes named like a context member (`depth`) are rejected
  (see [design](docs/DESIGN.md#code-in-parser-rules)). The `antlr` flavor
  leaves a grammar with code to ANTLR's own parser, which runs it.
- **New:** a lexer grammar's `superClass` option (or `-DsuperClass=`), in
  the Go, Python and TypeScript lexers of every flavor, where lexer code
  runs (as in ANTLR, a combined grammar's `superClass` is its parser's; see
  above for the Java target). The lexer extends the class as ANTLR
  4.13.1's does: in Go it embeds it, in Python and TypeScript it extends
  it, imported from the module of its name.
  In the `antlr` flavors the token loop is the runtime's, so a superclass
  that overrides `NextToken`/`nextToken` or `Emit`/`emit` works as with
  ANTLR's lexer: the lexer only replaces the simulator, which matches on
  galop's DFA. In the native flavors the superclass adds members for the
  grammar's code. Differential tests check the tokens, errors and what the
  actions and an overriding superclass see against ANTLR's Go, Python and
  JavaScript runtimes. What differs (a `type(T)` command is not a `SetType`
  call; Go errors are not held back for galop's parser; the TypeScript
  import has the `.js` extension) is listed in the
  [design](docs/DESIGN.md#a-lexers-superclass).
- **New:** embedded actions `{...}` and semantic predicates `{...}?` in
  lexer rules, and the lexer's named actions (`@lexer::header`,
  `@lexer::members`, `@members` in a lexer grammar, Go's
  `@lexer::structmembers`), in the Go, Python and TypeScript lexers of every
  flavor (see above for the Java target). They are generated as ANTLR
  4.13.1 generates them, with ANTLR's `action` and `sempred` methods and
  numbering: predicates are evaluated where ANTLR's lexer evaluates them,
  with the input, line and column there, and actions run on the accepted
  token, in order with its commands, those met before its end with the input
  where they were met. The native lexers run the code on a lexer type with
  the members of ANTLR's lexer that make sense without its runtime (`text`,
  `type`, `line`, `column`, the channel and mode methods, the input's `LA`,
  ...), and their token arrays carry the texts actions set. The static DFA
  holds the predicates' decisions, so a lexer with predicates still matches
  without a runtime simulator, and a lexer without code is generated exactly
  as before. Differential tests check the tokens, errors and what the
  actions see against ANTLR's Go, Python and JavaScript runtimes. What
  differs from ANTLR (where an action met before the end runs on a token
  ANTLR's cached DFA serves, predicates at the end of the input, error 128
  and warning 158) is listed in the
  [design](docs/DESIGN.md#actions-and-predicates-in-lexer-rules).
- **Added:** code in parser rules in the native Python parser: embedded
  actions, semantic predicates (with `<fail=...>`), rule arguments, return
  values and locals, `@init` and `@after`, every `$` reference, `@header`
  and `@members`, run as ANTLR 4.13's Python3 target runs them. The code is
  ANTLR's Python translation of it, in a `<Grammar>Parser` class with
  ANTLR's constants, the members code calls (`self._input`, `self._ctx`,
  `self.state`, `getCurrentToken`, `notifyErrorListeners`, `precpred`,
  `getInvokingContext`, ...) and ANTLR's context classes; the actions of a
  rule invocation share local variables, as in ANTLR's rule method, and
  predicates are evaluated where ANTLR's Python runtime evaluates them.
  `differential/python/Code.g4` checks it against ANTLR's Python3 target:
  what the actions see, the contexts, and every error, on valid programs
  and 3,000 mutants. The superClass, contextSuperClass and TokenLabelType
  options and arguments of left-recursive rules are rejected (see
  [design](docs/DESIGN.md#code-in-parser-rules)).
- **Performance:** the Java target's recovering parse is faster: where the
  SLL first pass fails, recovery runs in place of the LL pass; expected-token
  sets are bit sets; and the fallback a failed prediction takes is cached
  across parses. On the gate's recovering workload (`parse-signoz-errors`)
  it now runs in ANTLR's time or less, warm.
- **Fixed:** `-check` printed "ok" for grammars whose generation then
  failed or came out incomplete. It now reports, for every target and
  flavor, everything generation rejects, with generation's message and
  position (error 505): a lexer whose start state needs rule calls deeper
  than `lexerDepth` was the case it missed. Each target's generation now
  starts with the check `-check` runs, so the two cannot drift apart. What
  generation writes but leaves incomplete is a new warning, 509, both after
  generating and under `-check`: the native Python or TypeScript parser
  module of a grammar with code it rejects, which only raises an error when
  loaded. Under `-Werror` it stops the grammar, as other
  warnings do. A new test runs `-check` and generation over the corpus and
  the differential grammars for every target and flavor and compares what
  they report.
- **Performance:** a Go parser of a grammar with semantic predicates starts
  with a pass in SLL mode, as one without predicates does, when its entry
  rule ends with EOF and the grammar runs no code but predicates; LL mode
  parses only the input that pass fails on. The pass is exact: it takes
  ANTLR's LL tree, which ANTLR's own SLL-then-LL route does not promise.
  The antlr flavor parses Synnax's Arc programs in 7.7 ms instead of 21 ms,
  against 8.7 ms for ANTLR's SLL-then-LL route and 175 ms for its default
  LL mode. The performance gate has a new input, `flow`: programs in a
  dataflow language whose predicates decide calls and names, which galop
  must parse no slower than ANTLR's SLL-then-LL route (see
  [design](docs/DESIGN.md#semantic-predicates)).
- **Fixed:** in the Go target, a `<fail='...'>` message keeps its escapes as
  text, as ANTLR's Go target writes it (`too\tsmall`, not a tab); a rule
  that only a call's arguments name (`n[$l.text]`) gets its implicit label,
  where the antlr flavor's walk left it nil; and an action or predicate at
  the end of a binary alternative of a left-recursive rule keeps the loop
  entry edge that ANTLR's `canDropLoopEntryEdgeInLeftRecursiveRule` keeps.
  `differential/preds` and `differential/attrs` cover them, with
  full-context predicates that read the next token.
- **Performance:** the TypeScript `antlr` flavor makes ANTLR's contexts as
  it parses, with a context maker per rule, where it used to build a native
  tree and then walk it, in its LL pass too; its lexer keeps input classes
  in the narrowest typed array that holds them and counts lines on the code
  points it already holds. On SigNoz's short filter expressions it is now
  about as fast as ANTLR's SLL parse (0.9×, from 0.6×); it is 1.1× to 1.4×
  faster on SigNoz's queries and CEL, 3.2× on the GALA corpus and 17× on
  Quint's specifications (see the [README](README.md) for the numbers).
- **Added:** the TypeScript target's `antlr` flavor (`-Dlanguage=TypeScript
  -Dflavor=antlr`), for programs written against the lexer, parser, contexts,
  listener and visitor ANTLR's TypeScript target generates on the `antlr4`
  runtime. `<grammar>GalopLexer.ts` stands in for ANTLR's lexer, and
  `<grammar>GalopParser.ts` re-exports ANTLR's parser module and
  default-exports a subclass of its parser that parses with galop and builds
  ANTLR's contexts: parse listeners, visitors and error listeners see what
  they see with ANTLR's parser, error recovery and `BailErrorStrategy`
  included (see [design](docs/DESIGN.md#the-typescript-antlr-flavor) for
  what differs).
- **Fixed:** the TypeScript parser named a token whose literal holds a
  backslash escape (`'\t'`, `'\n'`) with the escape read: its error messages
  held a real tab or newline where ANTLR's show `'\t'` as the grammar writes
  it.
- **Added:** error recovery in the Java target's native parser:
  `parse<Rule>WithRecovery(tokens)` returns `Recovered<XNode>`, the tree
  ANTLR 4.13's Java parser builds while its default error strategy recovers
  (error tokens have `isError` and reach `visitErrorNode`), and every syntax
  error it reports; `mergeErrors` puts the lexer's errors among them as
  ANTLR reports them. It follows the Java runtime where it differs from the
  JavaScript one: the expected tokens of a mismatched token after a sync that
  noted its state, the name of a made-up token, and when a lexer error is
  reported after "no viable alternative" (see
  [design](docs/DESIGN.md#the-java-target)). It is checked against ANTLR's
  Java runtime on every input with an error, and the Java performance gate
  has a recovering workload (`parse-signoz-errors`).
- **Added:** the Java target's native parser: for a combined grammar, or a
  parser grammar with `tokenVocab`, `-Dlanguage=Java` also writes
  `<Grammar>Parser.java`, a class with no dependency whose
  `parse<Rule>(tokens)` builds the tree ANTLR 4.13's Java parser builds and
  throws `ParseError` with ANTLR's first syntax error. The tree has ANTLR's
  getters, a class per rule and labeled alternative, a listener and, with
  `-visitor`, a visitor. Any number of threads may parse at once. It is
  checked against ANTLR's Java runtime on the test grammars and the GALA
  corpus, and the Java performance gate measures it. The `antlr` flavor
  follows (see [design](docs/DESIGN.md#the-java-target)).
- **Added:** semantic predicates in parser rules (`{...}?`, with
  `<fail='msg'>` or `<fail={code}>`) in the Go target. Prediction evaluates
  them where ANTLR 4.13's does: at the decision, at the position where it
  starts, in SLL and full-context prediction, collecting none past an
  action, and one that reads `$` attributes only in the decision's own rule
  invocation; a predicate the parse fails reports ANTLR's `rule r failed
  predicate: {...}?` or the fail option's message. The antlr flavor runs
  ANTLR's translation of the code and calls ANTLR's own `Sempred` in
  prediction; `differential/preds` checks it against ANTLR's Go target on
  a grammar whose predicates read members, the next tokens, attributes and
  state that actions change. The native flavor runs a predicate's text as
  Go, rejects actions in a grammar with predicates (its error recovery runs
  no action), and is checked on a grammar of side-effect-free predicates.
  A grammar with predicates gets no converter (`nativePackage`), which
  would pick alternatives without them. Synnax's Arc grammar, whose
  predicates read the token stream, now generates; its parser matches
  ANTLR's on the project's test inputs and mutants of them (see
  [design](docs/DESIGN.md#semantic-predicates)).
- **Added:** a Java target, first stage: `-Dlanguage=Java` writes
  `<Grammar>Lexer.java`, a native lexer class with no dependency whose
  `lex(src)` gives the tokens and token recognition errors ANTLR 4.13's Java
  lexer gives, as arrays. It is checked against ANTLR's Java runtime on the
  corpus and test grammars and the GALA corpus, and has a performance gate
  (`//differential/java:perfgate`). The native parser, error recovery and
  the `antlr` flavor follow; until then a grammar without lexer rules, or
  with embedded actions or semantic predicates, is an error for the Java
  target (see [design](docs/DESIGN.md#the-java-target)).
- **Faster:** the Go antlr flavor on input with a syntax error. A rule
  method that ends with EOF (`p.Prog()`) no longer replays ANTLR's parse up
  to the first error before its recovering parse, which finds every error
  itself. In both Go flavors, a failed first pass with no SLL conflict no
  longer runs again in LL mode, where it would fail at the same token, and
  the replay's scratch is pooled across parses rather than allocated by
  each parse (the antlr flavor's parsers are single-use); and
  the expected-token set an error listener can ask for is built only when
  it asks. On 1,628 prefixes of numscript's scripts with a syntax error
  (cut every 37 characters, about 83 bytes each), a drop-in parse went from 0.54 times
  ANTLR's speed (81 µs against 44 µs, 49 KB and 480 allocations against
  19 KB and 281) to about ANTLR's (45 µs, 19 KB and 276 allocations).
  Errors and trees are unchanged on all 139,676 scripts and prefixes. The Go
  performance gate now times and counts the antlr flavor's recovering
  method on its `recovery` input, against ANTLR's generated method.

  (`//differential/java:perfgate`). A grammar with embedded actions or
  semantic predicates is an error for the Java target (see
  [design](docs/DESIGN.md#the-java-target)).
- **Added:** Unicode property escapes in lexer sets, `\p{...}` and
  `\P{...}`, for every target and flavor: general categories (`\p{Lu}`,
  `\p{Letter}`), scripts and blocks (`\p{Greek}`, `\p{Script=Latin}`,
  `\p{InBasic_Latin}`), binary properties (`\p{Emoji}`, `\p{White_Space}`,
  `\p{ID_Start}`), other enumerated properties as `name=value`, and ANTLR's
  own sets (`\p{Extended_Pictographic}`, `\p{EmojiPresentation=EmojiDefault}`).
  The sets and the names they go by are ANTLR 4.13.1's (Unicode 15.0),
  generated with ANTLR's code from ICU4J 72.1 and checked against ANTLR's own
  table. An unknown name is ANTLR's error 156, a property at either end of a
  range its error 182 (see [design](docs/DESIGN.md#unicode-property-escapes)).
  Grammars this blocked include openqasm's, Malloy's and the Cypher and SQL
  grammars of bkn-foundry.
- **Added:** code in parser rules as ANTLR 4.13 generates it: rule arguments
  (`r[int x]`, called as `r[$x + 1]`), return values, locals, the `@init` and
  `@after` rule actions, and attribute references in actions (`$x`,
  `$v = e;`, `$ctx`, `$text`, `$start`, `$stop`, `$ID.text`, `$ID.int`,
  `$e.v`, `$label`, `$list`, `$r::x`). galop reads them, prints them with
  `-format`, and reports ANTLR's errors for references that resolve to
  nothing (57, 63-67, 135) and for calls with missing or unexpected
  arguments (79, 80). The Go target's antlr flavor runs the code as ANTLR's
  generated parser does, once and in ANTLR's order, on valid input and
  through error recovery: its rule methods take the rule's arguments, and
  the code sees ANTLR's contexts and the `@members`. Such a grammar is
  parsed by the recovering walk alone, in LL mode, about 15% slower than
  ANTLR on a grammar whose actions format strings (see
  [design](docs/DESIGN.md#code-in-parser-rules)); `differential/attrs` checks
  it against ANTLR's Go target. Embedded actions in that flavor used to run
  in the first pass and again in an LL rerun, and not at all in error
  recovery; they now run once. The native Go flavor, Python and TypeScript
  reject the new constructs with a message naming the rules (the Python
  antlr flavor uses ANTLR's own parser for them), and the Go target still
  rejects predicates and arguments of a left-recursive rule.

## 0.16.0

- **Fixed:** the antlr flavor (Go and Python) gave galop's own ATN state
  numbers where ANTLR gives its own: a `RecognitionException`'s offending
  state, the parser's state while an error listener runs and a context's
  invoking state. What ANTLR's runtime reads of its ATN at them was then
  wrong: in Python, `e.getExpectedTokens()` and the parser's
  `getExpectedTokens()` (`<INVALID>` instead of `'}'` in latex2sympy2's
  error messages), or an exception from the runtime. They are now the numbers
  ANTLR's generated parser sets, which galop works out as it builds its
  network, the way ANTLR 4.13.1's tool numbers its ATN (see
  [design](docs/DESIGN.md#antlrs-state-numbers)); the parse costs one
  dictionary store per rule call in Python, nothing in Go. A failed
  precedence predicate in the Go antlr flavor is now a
  `FailedPredicateException`, as in ANTLR. In Python, a recovering parse
  also changes ANTLR's cached next-token sets as ANTLR's sync at a loop back
  does, which later errors' expected tokens show, and an exception under
  `BailErrorStrategy` has the context of the rule that failed (with its
  parents), not the caller's. The differential tests compare
  the parser's state, every exception's offending state and expected tokens
  and every context's invoking state with ANTLR's, and check each of galop's
  states against ANTLR's ATN.
- **Improved:** galop allocates far less memory while it generates a
  parser: the lookahead analysis reuses its working memory from one closure
  to the next, merges and interns contexts without building strings, and
  the guess automata remember their stack operations. The Java grammar of
  #132 now allocates 38 GB instead of 89 GB (Kotlin 26 GB instead of 89,
  grammars-v4's Java 20 30 instead of 59, MySQL 225 instead of 765,
  COBOL 85 584 instead of 1,412); the peak memory is about the same, and
  generation is as fast or faster (#132's grammar in 14 s instead of 22 on
  a busy machine, MySQL in 66 s instead of 129). With
  less garbage to collect, the collector keeps up under a memory cap on a
  busy machine: five copies generating #132's grammar at once, each under
  a 4 GB cap, ran out of memory 13 times in 15 before and once in 15 now.
  The generated code is unchanged, byte for byte. The performance gate
  counts what generating `gala.g4` allocates (447 MB, 1,091 MB before).

- **Fixed:** in the Go parsers, a list label on a token (`ids+=ID`) got a nil
  element when the match failed: on `(a,` against `s : '(' ids+=ID (','
  ids+=ID)* ')' ;`, the antlr flavor's `GetIds()` held `a` and nil, where
  ANTLR's holds only `a`, and code that reads every element panicked.
  ANTLR's generated code checks for an error between the match and the
  append, so a failed match, or any token match while an error is pending,
  appends nothing; a set's list label still appends what RecoverInline
  returns, nil included, as in ANTLR. The native flavor's tree follows the
  same rule. The differential tests now compare every label field, through
  its getter, between ANTLR's contexts and the antlr flavor's. The Python
  antlr flavor was right.
- **Fixed:** a combined grammar with the `tokenVocab` option and no lexer of
  its own (`grammar P; options { tokenVocab = L; }` with no lexer rules and
  no literals, as FHIR's `FSH.g4` and formancehq/numscript's
  `Numscript.g4` are) numbered its tokens itself, in order of use, where
  ANTLR gives it `L`'s types. In TypeScript and native Python the parser
  then disagreed with the lexer on every token type, and the Go antlr
  flavor's token checks did not compile. It now takes `L`'s vocabulary in
  every target and flavor, as a parser grammar does. A combined grammar
  with the option whose own lexer defines tokens is error 500 for now:
  ANTLR numbers that lexer's tokens apart from the vocabulary's, so one
  type stands for two tokens (see
  [design](docs/DESIGN.md#token-vocabularies)).
- **Fixed:** the Go antlr flavor's lexer passed itself to the error
  listeners as the recognizer, where ANTLR's passes its `*antlr.BaseLexer`,
  so a listener that asks for a `*antlr.BaseLexer` (neilotoole/sq's) found
  none. It now passes its `BaseLexer`, whose `GetText` gives ANTLR's answer
  in the listener: its simulator now holds an ATN with no token rules, which
  `GetATN` returns, so that the lexer can set where the failed match started.
- **Fixed:** the Go antlr flavor's lexer went on after a token recognition
  error from where it had stopped, whatever the error listeners did; ANTLR's
  goes on from where they leave the input, line and column, so a listener
  that moves the input back to lex the failed-on character again (as sq's
  does) had no effect. Lexing alone now follows the move. Under galop's
  antlr-flavor parsers (Go and Python), which read every token before they
  parse, a listener still cannot change the tokens: a documented difference
  (see [design](docs/DESIGN.md#the-go-lexer-antlr-flavor)).
- **Faster:** TypeScript parsing of input with syntax errors
  (`parse<Rule>WithRecovery`, and `parse<Rule>` on input with an error) no
  longer builds every decision's prediction DFA again for each such parse,
  and the `ParseError`s `parse<Rule>WithRecovery` returns no longer capture a
  stack trace. On FHIR sushi's FSH test inputs with errors, a parse with
  recovery went from about 2.7 times slower than ANTLR's SLL parse to about
  1.5 times faster; the errors and trees are unchanged. The TypeScript
  performance gate gains a workload with syntax errors (`signoz-errors`).

## 0.15.0

- **Fixed:** the Go parsers' error-recovery code no longer names a variable
  `isSE`, which spell checkers such as codespell flag in projects that
  commit galop's output. The behaviour is unchanged.
- **Added:** the `caseInsensitive` option (ANTLR 4.10+), on lexer and
  combined grammars (`options { caseInsensitive = true; }`) and on lexer
  rules, overriding the grammar's (`ID options { caseInsensitive = false; }
  : [a-z]+ ;`), in every target and flavor. It means what it means in ANTLR,
  quirks included: only a range's bounds are case-mapped, with Unicode's
  simple case mappings, so `'select'` matches `SELECT` and `[a-z]` both
  cases, a titlecase letter matches its two other forms but not itself, and
  `~'a'` matches neither `a` nor `A`; token text keeps the input's case. The
  sets are expanded when the lexer is generated, so lexing is as fast as
  without the option. Rule options are read (galop reported them as
  unsupported): ANTLR's warnings 84 (a value other than `true` or `false`),
  187 (a rule's option with the grammar's value) and 83 (any other rule
  option) are reported as ANTLR reports them. The option was error 500; it
  kept 22 of the first 86 grammar directories of grammars-v4 from
  generating. Which letters have a case pair follows Unicode 15.0 (as ANTLR
  on Java 21); see [design](docs/DESIGN.md#the-caseinsensitive-option).
  grammars-v4's SQLite grammar joins the corpus, and its lexer and a new test
  grammar are checked against ANTLR's in Go, Python and TypeScript.
- **Fixed:** galop's Go parsers (the native flavor's `ParseX` and the antlr
  flavor's `ParseX`) rejected input that ANTLR parses when an
  entry rule without EOF ends in an optional block or a loop that ANTLR
  decides by one token, and a token follows that the subrule does not take:
  with `s : 'x' ID* ;`, `x ,` reported "no viable alternative at input ','"
  where ANTLR stops before `,` and returns `(s x)`. ANTLR's parse leaves such
  a subrule on any token its alternatives do not take; galop's lookahead
  follows the rule to EOF and found no alternative. They now take the exit
  there, as they already did where ANTLR's adaptive prediction falls back
  on one. The antlr flavor's rule method (`p.S()`), TypeScript and Python
  were right. A new
  test grammar, `Stops.g4`, and a new check of every test grammar's mutants
  and sentence pairs against ANTLR (`TestVerdictsMatchANTLR`) cover it for
  both Go flavors, and Python and TypeScript parse `Stops.g4` too.
- **Fixed:** `-check` printed "ok" for grammars that generation then
  rejected with error 505: lexer actions and predicates, semantic
  predicates in the Go target, rules whose generated names clash, a bad
  `lexerDepth` or `nativePackage` option. `-check` now asks the target
  that `-Dlanguage` (Go by default) selects what it would reject before
  analysis, and reports it as generation does: the same error 505, message
  and position. It also reports an unknown target (31) or flavor (508), as
  generation does. A target's new `Check` method lists these problems, and
  `Generate` reports the same messages.
- **Fixed:** generating a lexer whose DFA no rule-call depth brings within
  the 2,000-state budget no longer runs without end. galop then built the
  whole DFA at the least depth its start states allow, and some lexers have
  none of useful size: earthly's, whose shell arguments nest strings and
  substitutions that can each be read two ways, doubled its states with each
  character and ran out of memory. That DFA now stops at 4,000 states, and
  tokens that go past it are matched on the ATN, as tokens nested past the
  depth are, so the lexer still gives ANTLR's tokens. earthly's lexer
  generates in about 1 s. The halving of the depth also skips depths that
  build the same states: EngineeringPaper.xyz's LaTeX lexer, which calls
  fragments three deep and has 2,264 states, built them four times (about
  3 minutes per target); it now generates in about 9 s, with the same output.
  The generated code is unchanged for every corpus and guard grammar, in Go,
  Python and TypeScript. A guard grammar of earthly's shape (`Shell.g4`)
  generates in under 1 s per target.
- **Fixed:** the `antlr` flavor's lexers, Go and Python, match the input as
  the stream's `LA` gives it, as ANTLR's lexer does. They read the text of
  the runtime's own input streams directly, so a stream that overrides `LA`
  (ANTLR's documented `CaseChangingStream`, for case-insensitive grammars
  such as cloudevents' CESQL) was ignored: keywords in another case lexed as
  other tokens or as errors, with no warning. Such a stream is now read
  through `LA` once, when the lexer gets it; ANTLR's own streams still take
  the fast path, so their generated lexers lex as fast as before.
- **Changed:** the Go native parser recovers from errors faster and with
  less garbage, back past 0.3.3. GALA's compiler, whose parser galop
  generates, measured 0.14.0 at 14% slower than 0.3.3 on a file with an
  error and 4% slower on a clean one. Three causes, three fixes:
  `ParseWithRecovery` made a new parser for each call, which allocated its
  recovery scratch again (now it takes a pooled parser and keeps that scratch,
  as `Parse` does: 2.5 MB and 720 allocations become about 1 MB and 140, and
  with the smaller caches of 0.13.0 the garbage collector no longer runs
  60% more often); the full-context cache found a start state by looking the
  call stack up in its context pool frame by frame (now by a hash of the
  decision, precedence and stack, checked against the stored stack); and the
  lexer wrote each token's result as a composite literal, which Go builds
  aside and copies (now field by field, about 15% off lexing). On GALA's
  benchmark files, against 0.3.3: a file with an error parses 11% faster
  and a clean one 7% faster, with 63% and 22% fewer bytes allocated. Trees
  and errors are unchanged. The perf gate
  measures a new input, `recovery`, so that this stays.
- **Added:** the TypeScript and native Python trees have a typed API for
  porting code written against ANTLR's contexts, as the Go native flavor
  has: a class per rule and labeled alternative (`AssignNode`, extending
  `StatNode`), returned by the entry functions, `children`, `parent` and the
  getters; ANTLR's getters (`expr()` and `expr(i)` in TypeScript, as in
  antlr4ng; `expr(i=None)` in Python) and labels (`_op`; `op`); `ALT_`,
  `ALT_NAMES` and `LABEL_` constants; a visitor with `-visitor`
  (`CalcVisitor`); and by default a listener (`CalcListener`) with
  `walk(listener, tree)`. It adds nothing to a parse. Names of the API that
  meet (rule `mul` and labeled alternative `Mul`) are a generation error.
- **Changed:** galop is built with GALA 0.110.0 (was 0.109.0). GALA's
  `MkString` and collections' `String()` were quadratic in their output,
  and galop joins its generated tables with them. From grammars-v4, Gherkin
  (a lexer table of 12.6 million entries) generates in about 22 s and
  COBOL 85 in about 3.3 minutes, where both ran past 30 minutes, Kotlin in
  about 11 s instead of about 53 s and Java 20 in about 12 s instead of
  19 s. All four finish under a 2 GB memory cap. The generated code does
  not depend on the GALA version.
- **Fixed:** a lexer rule that is a literal followed by one action or
  predicate (`OPEN : '(' {opened++;} ;`) makes the literal its token's name,
  as in ANTLR: a parser grammar with that lexer's `tokenVocab` may use `'('`,
  where `-check` reported error 126, and a combined grammar's parser rules
  use the rule's token instead of an implicit one. A literal with element
  options (`'('<x>`) no longer names its token, as in ANTLR. The rules follow
  ANTLR's patterns exactly (see DESIGN.md, "Literal rules").
- **Fixed:** the Python antlr flavor's lexer no longer calls
  `checkVersion("4.13.1")`, which printed "ANTLR runtime and generated code
  versions disagree" on every lexer made on a runtime other than 4.13.x. It
  holds no serialized ATN, the reason ANTLR's code checks; it runs on
  `antlr4-python3-runtime` 4.7.2 and later, now documented and tested on
  4.7.2 in CI. The parser's docstring no longer claims ANTLR 4.13.1 generated
  the parser it subclasses.
- **Changed:** the lookahead analysis shares the subtree below tokens that
  lead to the same configurations once the states that only go on by one
  epsilon transition are set aside. Grammars whose words may be any of
  hundreds of keywords, as COBOL's, built that subtree once per keyword: the
  slowest decisions of grammars-v4's COBOL 85 grammar take about 10 s instead
  of 90 s, and a guard grammar of that shape (`Keywords.g4`) generates in
  1 s instead of 22 s. The generated code is unchanged.

## 0.14.0

- **Fixed:** a `more` token that runs into the end of the input (an
  unterminated string) leaves its text on ANTLR's EOF token; the native
  lexers (Go, Python, TypeScript) and the Python antlr flavor's token adapter
  gave `<EOF>` instead, so trees and error messages differed from ANTLR's.
  The differential tests no longer mask the EOF token's text.
- **Fixed:** rules whose entry points get the same name (`x` and
  `xWithRecovery` in Go's native flavor and TypeScript, `x` and `parseX` in
  Go's antlr flavor, `x` and `x_with_recovery` in Python) are a generation
  error. Go output failed to compile, and Python's second function silently
  replaced the first.
- **Added:** a TypeScript target, `-Dlanguage=TypeScript`, in the native
  flavor: `<base>_lexer.ts` and `<base>_parser.ts`, ES modules with no
  dependency, whose `lex(src)` and `parse<Rule>(tokens)` give the tokens and
  tree ANTLR's TypeScript target gives on its `antlr4` runtime, ANTLR's first
  syntax error (`ParseError`), and with `parse<Rule>WithRecovery` its
  error-recovered tree and every error it reports. Checked against ANTLR on
  SigNoz's filter grammar (`FilterQuery.g4`, now in the corpus), the corpus
  and test grammars and the GALA corpus; 1.5× to 3.3× faster than ANTLR at its
  fastest (SLL, then LL where SLL fails) on SigNoz's filter queries and CEL,
  6.6× on the GALA corpus, and 55× to 110× faster on SigNoz's queries than
  ANTLR's default LL mode. Grammars with actions or predicates, and an
  `antlr` flavor that builds ANTLR's contexts, are not supported yet. One
  known difference: galop keeps a parser's `~` set whose excluded types
  start with a run from type 1, which ANTLR's JavaScript runtime gets wrong
  (see DESIGN).
- **Changed:** under a memory cap it can detect, a Linux cgroup's memory
  limit or a Windows job object's process or job memory limit, galop sets
  Go's soft memory limit to 85% of the cap, so the garbage collector works
  harder near the cap instead of the process running out of memory. From
  grammars-v4, Java 20 now generates under a 2 GB cap (peak 1.7 GB), where it
  died with `fatal error: out of memory` before. The limit never makes galop
  fail, and with no cap there is none. `GOMEMLIMIT` overrides it
  (`GOMEMLIMIT=off` for no limit). The generated code is unchanged.
- **Changed:** galop is built with GALA 0.109.0 (was 0.106.0). GALA's mutable
  `HashSet` and `HashMap` no longer allocate on every insert and keep their
  capacity across `Clear`, and its immutable `Array.Slice` copies only the
  range it returns. From grammars-v4, Kotlin generates in about 80 s instead
  of about 9.5 minutes, in the same memory (about 1.5 GB). The generated code
  does not depend on the GALA version.
- **Changed:** galop generates in far less memory from large grammars. What a
  rule leads to once it is left with an empty call stack (its global FOLLOW)
  is now worked out once per decision instead of again on every walk past the
  rule's end; the closure of a state holds only its own rule; contexts of one
  entry are kept as two ints; DFA states and token classes are looked up by
  hash rather than by string key; and decisions are analyzed as many at a time
  as Go runs in parallel, not all at once. From grammars-v4, Java 20 peaks at
  2.1 GB instead of 5.5 GB, and Icon (8 s), Ruby (23 s) and SystemVerilog
  (21 s) now generate within 2 GB, where they ran out of it; Kotlin finishes
  in about six minutes in 2.1 GB. The generated code is unchanged, byte for
  byte.
- **Fixed:** galop reads element options on terminals, rule references,
  wildcards, actions and predicates, as ANTLR does: `'a'<x>`, `ID<assoc=right>`,
  `e<p=2>`, `.<x>`, `{...}?<fail='msg'>`, with dotted names (`<a.b>`), values
  and an empty `<>`. Before, `s : 'a'<x> EOF ;` was a syntax error
  (`expected ';', found '<'`), and so was grammars-v4's `lolcode.g4`. The
  options change neither the language nor the generated code; the formatter
  prints them back, and galop gives ANTLR's warnings about them: 157 for
  `assoc` on an element, which ANTLR ignores there, and 83 for an option with
  a value the element does not take. Element options on a left-recursive
  rule's call of itself at the start or end of an alternative, where they
  change how ANTLR's rewrite reads the alternative, are reported as not
  supported yet.
- **Fixed:** galop reads a block with an empty prefix, `(: a | b)`, as ANTLR
  does: the same as `(a | b)`. It used to be a syntax error. Block options and
  actions before the `:` (`(options {...} : ...)`, `(@init {...} : ...)`) are
  now reported as not supported yet, instead of as a syntax error.
- **Changed:** galop generates much faster, in far less memory, from grammars
  whose static lookahead meets rules under very many call stacks: ambiguous
  expression rules, rules that follow each other freely, long chains of
  precedence levels. The closure of a configuration is now worked out once
  per ATN state, up to the end of its rule invocation, and the call stack is
  attached when it is used, instead of once per state and stack; deciding at
  the depth limit stops at the first token that settles it; rules rewritten
  for left recursion plan their precedence levels concurrently. From
  grammars-v4, Java 20 generates in 28 s, Icon in 8 s and HyperTalk in about
  a minute, where each ran out of memory (past 20 GB); BLISS takes 7 s instead
  of 86 s and Erlang 6 s instead of 128 s. The generated code is unchanged,
  byte for byte.

## 0.13.0

- **Fixed:** galop's prediction caches no longer start over on grammars whose
  prediction makes many temporary contexts. Building a cached state, the Go
  parsers kept every context they made, though the state holds only a few
  percent of them; on a JLS-style grammar the SLL DFA cache filled its bound
  every one or two thousand tokens and started over, and later predictions
  rebuilt their states. The caches now keep only their states' contexts. On
  Java 20 from grammars-v4 (expression rules written without left recursion),
  38 files of OpenJDK's J2DBench parse in 23.6 s instead of 157 s in one warm
  process, with no restart instead of 122, and the same trees. The bounds on
  the caches' memory are unchanged (martianoff/galop#132).
- **Changed:** galop's Python parsers start faster. Runtime prediction's
  closure now reads, for each state, what it reaches within its rule from a
  table the generator computes, as the Go parsers already did, instead of
  walking the ATN state by state. A fresh process parses Grule's rules about
  twice as fast as before (1.4 s instead of 3.2 s, where ANTLR takes 2.1 s in
  SLL mode and 5.0 s by default), Milvus's filter expressions 1.7 times and
  the GALA corpus 1.8 times as fast with the native flavor; the `antlr`
  flavor gains 1.5 to 1.8 times. Trees, syntax errors
  and error recovery are unchanged.

## 0.12.0

- **Changed:** the native parsers are faster on large inputs. When a large
  file needs the first pass's search (or, in Python, its LL retry), the
  search now replays only the top-level item that failed, and keeps the
  items before it as they were, rather than parsing the whole file again: on
  a 1 MB GALA file made from the corpus, the Go parser is about 4 times
  faster than before warm and 11 times in a fresh process, and it no
  longer falls back to full-context prediction there; in Python, a 400 KB
  one parses 2.5 times faster. It applies to an entry rule that ends with EOF and
  repeats one rule (`prefix item* EOF`), under the conditions of the first
  pass. Trees and syntax errors are unchanged (see
  [design](docs/DESIGN.md#why-a-retry-of-one-item-is-exact)). The `antlr`
  flavors keep ANTLR's behavior. The Go parser's `Stats` count the new
  work: `ItemReplays` and `ItemsKept`.

## 0.11.0

- **Fixed:** two threads parsing with one generated Python module could give
  two prediction contexts the same id, so a later prediction could read the
  wrong context: interning a context read the next id and appended the
  context in separate steps. Adding a context now takes a lock; finding one,
  and a warm parse, take none. Reported by OmegaConf's evaluation of galop.
- **Changed:** the native lexers no longer fail without a location where a
  token's `popMode` finds no saved mode (ANTLR's runtime raises "Empty
  Stack"). Python's `lex` raises `LexerModeError`, an `Exception` whose
  `errors` hold the token recognition errors before it and then the located
  mode error; Go's ends lexing there with that error last in `Errors`, an EOF
  where the token starts and `Stopped` set, where it panicked. The `antlr`
  flavors keep ANTLR's behavior. From OmegaConf's evaluation
  ([omry/omegaconf#1466](https://github.com/omry/omegaconf/issues/1466)).
- **Added:** native lexers that stop at the first token recognition error,
  for callers that need only that one: `lex(src, stop_at_error=True)` in
  Python and `<Prefix>LexStopAtError(src, line, column)` in Go. A long run of
  invalid characters no longer costs a recorded error per character. Also
  from OmegaConf's evaluation.

## 0.10.2

- **Fixed:** the Go parsers' full-context prediction cache could keep
  hundreds of MB for good after one deeply nested input: it keyed start
  states by the whole call stack's bytes, and stopped growing instead of
  starting over (#118). It now keys them by the stack's interned context,
  leaves predictions under stacks deeper than 64 frames uncached, and starts
  over, as the SLL DFA cache does, once it holds 32,768 states, 2^20 contexts
  or 2^21 configurations. The reporter's input, nested 8,000 deep, kept 350 MB
  and now keeps nothing. `<Prefix>FullStats` and `<Prefix>FullReset` report
  and empty it.
- **Fixed:** the Go parsers' fallback cache (answers ANTLR's prediction falls
  back on, by token types) never forgot an answer, counted parses racing to
  store one shape more than once, and kept its first 4,096 shapes for good
  (#120). It now counts what it stores, and starts over once it holds 4,096
  answers or 4 MB. `<Prefix>FallbackStats` and `<Prefix>FallbackReset` report
  and empty it.
- **Fixed:** a Python parser, of either flavor, for a grammar with a literal
  holding double quotes (`KEY : '"Comment"' ;`) was not valid Python: the
  literal's quotes are now escaped, as ANTLR's Python target writes them.
- **Fixed:** the Go `antlr` flavor parser held each of the lexer's token
  recognition errors back as a closure, about 200 bytes per invalid character
  (4 MiB of them kept over 800 MB) (#119). It now keeps one small run of
  errors between two tokens and lexes the run again to report it, with the
  same reports in the same order.
- **Fixed:** in the Go `antlr` flavor, an error listener calling the parser's
  `IsExpectedToken` or `GetExpectedTokensWithinCurrentRule`, or the lexer's
  `GetText`, panicked or got a wrong answer (#121): they read ANTLR's state
  machine at galop's state numbers, or ANTLR's simulator, which galop does
  not run. They now answer as ANTLR's do. The lexer's error listeners get the
  galop lexer as the recognizer, not its `*antlr.BaseLexer`.

## 0.10.1

- **Faster:** lexer generation. A lexer rule whose alternatives each match
  one set (`'a'..'z' | 'A'..'Z' | '_'`, or a Unicode category of hundreds of
  ranges) compiles to one set match, as ANTLR's ATN optimizer merges them:
  goflow's contact-query grammar, which calls such fragments, generated in
  70 s and now in 3 s. Without `-DlexerDepth`, the static lexer DFA's
  rule-call depth is halved until it has at most 2,000 states: moto's
  JSONPath lexer, whose recursive fragment is called from several rules,
  took over 5 minutes and now takes 2 s. Tokens are unchanged; only tokens
  nested past the depth run on the lexer's ATN simulator.
- **Added:** `bazel run -c opt //differential/python:bench`, timings of the
  Python lexers and parsers of both flavors against ANTLR's Python runtime.

## 0.10.0

- **Fixed:** the Python antlr-flavor parser, without parse listeners, left
  the stop token of a left-recursive rule's inner contexts unset (ANTLR sets
  it when it pushes the next context). Its differential test now also parses
  without listeners.
- **Faster:** the Python antlr-flavor parser builds contexts directly (without
  calling the parser's methods per node) also for a parser class that
  overrides only `triggerEnterRuleEvent` or `triggerExitRuleEvent`, which
  ANTLR calls only with parse listeners. omegaconf's parser is such a class:
  its uncached parses run 1.7 to 2.1 times faster than with ANTLR's parser.
- **Added:** the Python target's antlr flavor writes a parser,
  `<grammar>GalopParser.py`: a subclass of ANTLR's generated Python parser
  whose rule methods parse with galop's native parser and return ANTLR's
  contexts, built with the parser's own methods, so that parse listeners,
  visitors and error listeners see what ANTLR's parser gives them, in error
  recovery and with `BailErrorStrategy` too. Checked against ANTLR's Python
  parser, event by event, on every grammar of the Python differential tests.
  Warm, 8 to 17 times faster than ANTLR's on the test grammars with left
  recursion and runtime prediction, 1.6 times on CEL's.
- **Added:** the native Python parser's recovering parse records what ANTLR's
  contexts hold besides the tree: the exception of each rule an error ended
  (`Tree.exceptions`), where ANTLR reads the token after each lexer error
  (`Tree.lexer_points`), and a made-up or current token a set match's label
  keeps; `ParseError` has the exception's `kind` and, for "no viable
  alternative", its `start` token.
- **Added:** the `tokenVocab` option: a parser grammar takes its tokens from
  the lexer grammar it names, given on the same command line, or from a
  `.tokens` file in the `-lib` directory, the `-o` directory or next to the
  grammar, with ANTLR's error 114 when there is none. The Go flavors and the
  native Python flavor generate parsers for such grammars, reading the
  generated lexer's tokens. Checked against ANTLR's Go and Python parsers on
  omegaconf's grammar.
- **Added:** the native Python lexer's `lex` takes the lexer mode to start in
  (`lex(src, mode=VALUE_MODE)`), as ANTLR's `Lexer.mode` sets it.
- **Added:** lexer modes: `mode NAME;` sections and the `mode(X)`,
  `pushMode(X)` and `popMode` commands, in the Go and Python lexers of both
  flavors, with ANTLR's checks (errors 120, 145, 162, 170, 176). Checked
  against ANTLR's Go and Python lexers on a test grammar with five modes, and
  on omegaconf's interpolation lexer.
- **Fixed:** a lexer rule that is exactly a literal with two commands that
  both take an argument (`-> type(X), pushMode(M)`) no longer claims the
  literal, as in ANTLR: the literal's token and the token numbering now
  follow ANTLR for such rules.
- **Faster:** the native Python parser runs an SLL first pass where the Go
  target's repair plan allows it (no left recursion, actions or predicates;
  an entry rule that ends with EOF): an SLL conflict takes the smallest
  alternative left, and only a failed first pass runs again in LL mode. The
  tree is still ANTLR's LL tree. `gala.g4` on GALA sources the process has
  not seen parses 3 times faster. Full-context prediction is cached per
  decision, precedence and call stack once a prediction repeats: repeated
  input parses up to several times faster on the left-recursive corpus
  grammars, with first passes as fast as before.
- **Added:** error recovery in the native Python parser.
  `parse_<rule>_with_recovery(tokens)` returns the tree ANTLR's Python parser
  builds while it recovers from syntax errors (error tokens and the tokens it
  makes up, such as `<missing ')'>`, included) and every syntax error it
  reports, in order, as `ParseError`s with the offending token, the node
  being parsed, the expected tokens and how far the parse had read.
  `merge_errors` places the lexer's errors among them where ANTLR reports
  them. `ParseError` also gets `token` from `parse_<rule>`.

## 0.9.0

- **Fixed:** the Go `antlr` flavor reported every token recognition error
  before parsing, because its parser reads all the tokens first. ANTLR's
  token stream lexes as its parser reads, so it reports a lexer error when
  the parse first reads past it, among the syntax errors, and none past
  where the parse stops. With galop's lexer under a `CommonTokenStream`, the
  parser now holds those errors back and reports them when ANTLR does.
- **Added:** the native Python parser's `ParseError` is ANTLR's first syntax
  error: the line, column and message ANTLR's Python parser reports first for
  the same tokens (`mismatched input`, `extraneous input`, `missing`, `no
  viable alternative at input`, a failed precedence predicate). After a
  failed parse it replays ANTLR's generated parser over the tokens, so a
  valid parse costs nothing more. One documented difference: ANTLR's Python
  runtime carries a change from a failed parse's loop-back sync into later
  parses, which galop does not (see the
  [design](docs/DESIGN.md#the-python-parser)).

## 0.8.0

- **Added:** the native Python parser: `-Dflavor=native` writes
  `<grammar>_parser.py` next to the lexer, whose `parse_<rule>(tokens)` builds
  ANTLR's tree with no runtime. Decisions galop settles ahead of time read
  their lookahead; the others, and left-recursive rules' precedence, are
  predicted as ANTLR's Python runtime predicts them (LL mode, an SLL DFA
  cached across parses). It is several times faster than ANTLR's Python
  parser on the corpus grammars. Syntax errors raise `ParseError`, not yet
  with ANTLR's message. A grammar with actions or predicates gets a parser
  module that raises `NotImplementedError`, saying why, when imported.
- **Added:** the Python target's `native` flavor lexer (`-Dflavor=native`):
  `<grammar>_lexer.py`, a module with no dependency whose `lex(src)` returns
  ANTLR's tokens as arrays, with off-channel tokens and token recognition
  errors as ANTLR's Python runtime words them, in about a sixth of ANTLR's
  time on the GALA corpus. It is the first step of the native Python parser.
- **Added:** `EOF` in lexer rules (`('\n' | EOF)`), which matches the end of
  the input without consuming it, as in ANTLR's lexer, in the Go and Python
  lexers. galop reported it as error 56.

## 0.7.0

- **Added:** a Python target, `-Dlanguage=Python3`, which writes lexers so
  far: `<grammar>GalopLexer.py` subclasses the ANTLR Python runtime's `Lexer`
  (4.13.1) and stands in for ANTLR's generated lexer in front of ANTLR's
  parser, with the same tokens, errors and class attributes. On the GALA
  corpus it lexes in about a third of ANTLR's time. `//differential/python`
  checks it against ANTLR's Python lexer on the corpus grammars.
- **Added:** ANTLR's error 94, a named action (`@members`) defined twice in one
  scope, and warning 108, a `tokens {}` name that is already a token, with
  ANTLR's positions and counts, in grammars that import others too. ANTLR's
  quirks are kept: a combined grammar's repeated action is reported twice
  (ANTLR checks it in its lexer and in its parser), and an action without a
  scope takes the scope of the last action that has one.
- **Added:** ANTLR's error 54, a second `options`, `import` or `tokens`
  section. As in ANTLR, only a grammar's first `import` statement is loaded,
  and an imported grammar contributes only its first `tokens {}` and
  `options {}` sections; galop merged them all.
- **Fixed:** token types are numbered as ANTLR numbers them when lexer rules
  have `type(...)` or `more` commands: such a rule gets a type of its own only
  if it is exactly one literal, after the other rules, and a lexer grammar's
  `tokens {}` names come first. galop numbered every rule in file order, so the
  Go target's `antlr` flavor could hand ANTLR's parser the wrong token types.
  A parser rule that uses the name of a rule that defines no token gets
  ANTLR's warning 125.
- **Fixed:** literal names are ANTLR's: `'\''` is named `'''` in the generated
  `LiteralNames` and in error messages, as in ANTLR's generated code.
- **Fixed:** a `tokens {}` name of an implicit literal token (`T__0`) is that
  token; the generated Go code declared its constant twice.

## 0.6.0

- **Added:** grammar imports, `import A, B = C;`, as ANTLR 4.13.1 resolves and
  merges them: an imported grammar is looked for in the working directory, next
  to the importing grammar and in `-lib`; the root grammar's rules win; ANTLR's
  import errors and warning (11, 109, 110, 111, 113) are reported with its
  wording and positions. Where galop's diagnostics differ is in
  [DESIGN.md](docs/DESIGN.md#grammar-imports).
- **Added:** nikunjy/rules' `JsonQuery.g4`, which imports `SemverGrammar.g4`, to
  the corpus, checked against ANTLR by `//differential/convert`.
- **Fixed:** a name listed twice in `tokens {}` (or by a grammar and one it
  imports) is one token, as in ANTLR. The generated Go code declared its
  constant twice and did not compile.
- **Fixed:** in the native flavor, `GetText` on a tree converted from ANTLR's
  error-recovered parse could include a token that is in no node. ANTLR's
  recovery can consume an error token into a left-recursive rule's context
  and then discard that context. Such trees now set `Dropped`, and `GetText`
  builds their text from the nodes' tokens.

## 0.5.2

- **Changed (license):** the code galop generates is yours to use under any terms:
  `LICENSE` now ends with an exception that frees the generated lexers, parsers,
  listeners, visitors and converters (the runtime code from galop's templates
  included) from the Apache License's conditions. galop itself stays under the
  Apache License, Version 2.0.
- **Fixed:** the corpus grammars copied from other projects now come with the
  copyright and license notices their licenses require
  (`testdata/grammars/NOTICE.md`).

## 0.5.1

- **Changed:** in the native flavor, `GetText` returns a slice of the source, with no
  copy, when a node's tokens are contiguous in it (no skipped or hidden text
  between them, valid UTF-8, no tokens made up by error recovery); otherwise it
  builds the text as before. On gofileseq's file-sequence grammar, whose
  whitespace is a token, that is 3 to 5 fewer allocations per parsed path.
- **Added:** gofileseq's `fileseq.g4` to the corpus, checked against ANTLR by
  `//differential/convert`; the convert tests compare every node's `GetText`
  with ANTLR's.
- **Fixed:** generated Go files are formatted as gofmt formats them: the Go target
  runs them through `go/format`, so `gofmt -l` and editors no longer flag them
  (a few templates left fields and constants unaligned).

## 0.5.0

- **Changed:** directly left-recursive rules are generated by default, in both
  flavors, with error recovery and the converter: they are no longer
  experimental. `-Xleft-recursion`, which turned them on in 0.4.0, is still
  accepted and has no effect. A grammar with such a rule no longer gets error 500
  from code generation.
- **Changed:** the native flavor's lexer and `Parse` functions collect token lists
  and build trees in arrays they keep between calls, and return copies of exactly
  their size. Trees were sized for about four nodes per token and token lists for
  a token per four bytes, so a short input allocated several times what it kept:
  on Milvus's filter expressions a parse now allocates 840 bytes instead of 1,772,
  and on 32 goroutines, where the garbage collector had set the pace, throughput
  went from about 1.6M to 2.7M expressions/s on one 32-thread machine. Token
  lists from the lexer now have no spare capacity.

## 0.4.0

- **Added (experimental):** directly left-recursive rules
  (`e : e '*' e | e '+' e | INT`) are rewritten into a precedence loop as
  ANTLR 4.13.1 rewrites them: the same classification of alternatives (binary,
  prefix, suffix, other), precedences, loop order, precedence arguments and
  labels. `-report` shows the rewritten rule. With the experimental
  `-Xleft-recursion` option, both flavors generate such rules, with ANTLR's
  precedence predicates in prediction, error recovery and the converter; the
  corpus now holds four grammars that use them (Milvus's filter expressions,
  CEL, SigNoz's having expressions, Grule), checked against ANTLR. Without the
  option, code generation still rejects them (error 500). A left-recursive rule
  with no other alternative is ANTLR's error 147.
- **Added:** `<assoc=left>` and `<assoc=right>` at the start of an alternative;
  another `assoc` value is ANTLR's warning 84.

- **Changed (breaking):** the antlr flavor is a drop-in for ANTLR's parser. Its
  rule methods have ANTLR's signatures (`p.Prog()` returns `IProgContext`): on
  input with syntax errors they report every error ANTLR reports to the
  parser's error listeners and return the context ANTLR's default error
  strategy builds, its error nodes, made-up tokens, label fields and
  exceptions included. The galop parser embeds ANTLR's generated parser for its
  error listeners and the rest of ANTLR's parser API, and passes it to the
  contexts it makes, as ANTLR's code does. The former methods, which return
  the first error and no tree, are now `Parse<Rule>()` (`p.ParseProg()`).
  galop's ATN state numbers differ from ANTLR's, so `GetState()` and invoking
  states are galop's; `GetExpectedTokens()` is answered by galop.

- **Added:** each error of the native flavor's `Parse<Rule>WithRecovery` carries
  `Expected`, the token types ANTLR's `GetExpectedTokens()` gives an error
  listener at that error, so code that builds "expecting one of ..." messages
  from ANTLR's listener can move to the native flavor.
- **Changed:** the native flavor's `Parse` functions reuse parsers from a pool,
  keeping their buffers between parses (on Milvus's filter expressions, 10
  allocations per parse instead of 16). Where the first-error replay finds only
  the alternatives ANTLR's prediction falls back on, the answer is cached by
  entry rule and token types (at most 4,096 inputs of at most 1,024 tokens).
- **Fixed:** code generation and `-report` no longer run without end on a
  directly left-recursive rule with more than one left-recursive alternative
  (`e : e '*' e | e '+' e | INT`); they report error 500 at the rule, as for
  other constructs galop does not support yet.
- **Fixed:** a lexer mode (`mode M;`) is reported as not supported yet (error
  500), not as a syntax error.

## 0.3.3

- **Fixed:** for input that is not valid UTF-8, the native flavor's token text is now
  ANTLR's: `Token.Text`, `Tokens.Text`, `SourceText` and token recognition error
  messages give U+FFFD for each byte that is not part of a valid encoding (a
  multibyte sequence cut short included), as ANTLR's input stream reads it. Token
  spans and `Tokens.Src` are unchanged: they stay on the input's bytes. On such
  input `Text` now differs from `Src[Start:End]`, which still gives the raw bytes.
- **Added:** `Tokens.Texts` and `Tokens.HiddenTexts`, each token's ANTLR text for
  input that is not valid UTF-8 (nil otherwise), which the lexer and the converter
  fill; `Tokens.HiddenText(i)`, a comment's text, the counterpart of `Tokens.Text`;
  and `Tokens.ReadTexts()`, which fills the texts for token lists built elsewhere.
  `Tokens.Text` and `HiddenText` read them with no check: prefer them to
  `Token.Text`, which checks the text on each call.

## 0.3.2

- **Fixed:** parsing a rule that does not end with EOF (an expression parsed on its
  own) gives ANTLR's LL-mode tree. Such a parse now runs in LL mode from its first
  pass: an SLL pass could succeed with the lowest alternative of a conflict that
  ends the rule early, where ANTLR's full-context prediction prefers the one that
  reads further (`a {} b` as an expression is the composite literal `a {}`, not
  `a`). And where ANTLR's prediction finds no viable alternative but falls back on
  one that had already left the decision's rule, the parse takes it too and can
  stop early without an error (`a {}; b` is `a`), instead of reporting "no viable
  alternative"; `Parse<Rule>WithRecovery` then returns that tree and no errors.
  Parses of rules that end with EOF give the same results as before.

## 0.3.1

- **Added:** `<Grammar>ParseError.Read` and `<Grammar>Tree.Read`, how far ANTLR's
  parse had read when it reported an error and over the whole parse, and the native
  lexer's `Tokens.ErrorAt`, the token after each token recognition error. Together
  they place token recognition errors among syntax errors in the order ANTLR's lazy
  lexer reports them, and drop those ANTLR never reports.

## 0.3.0

- **Added:** error recovery in the native flavor. `Parse<Rule>WithRecovery` and
  `<Grammar>ParseWithRecovery(tokens, rule)` recover from syntax errors as ANTLR's
  default error strategy does: they return every syntax error ANTLR reports, in
  order (`<Grammar>ParseError`, with the offending token and the node of the rule
  being parsed), and ANTLR's error-recovered tree, as the converter converts it.
  Without a syntax error they return `Parse<Rule>`'s tree.
- **Fixed:** the first-error replay decides a `*` or `+` loop whose body is a block
  of alternatives with one token where ANTLR's generated code does, rather than
  predicting it. No first error changed on the corpora.

## 0.2.5 and earlier

- **Added:** `<Grammar>ToNativeContexts`, the antlr flavor's converter that also
  returns the ANTLR context of each native node, by node index.
- **Changed:** in the native flavor, the getter of a non-list label that matches
  more than once in a node (`a=ID ',' a=ID`, or a label inside a loop) returns its
  last match, as ANTLR's does; it returned the first. The tree still records every
  match.
- **Added:** the antlr flavor's converter to the native tree
  (`-DnativePackage=<native package>` writes `<grammar>_galop_native.go`), for
  ANTLR's trees, error-recovered ones included.
- **Added:** native error tokens and conjured tokens, `Kind()`, `Typed()`, a
  generated listener with `Walk` (by default) and a visitor (`-visitor`).
- **Fixed:** a native `Parse<Rule>` entry function is no longer renamed when its
  rule shares a name with a handle method (`ParseRef` stays `ParseRef`).
