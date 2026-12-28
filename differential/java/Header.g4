// A test grammar whose @header holds the package of its classes, with no
// -package option, as graphql-java's grammars have it: ANTLR's Java target
// puts a combined grammar's @header in its lexer, parser, listener and
// visitor, so all of them are in that package.
grammar Header;

@header { package galopheader; }

s : ID+ EOF ;
ID : [a-z]+ ;
WS : [ ]+ -> skip ;
