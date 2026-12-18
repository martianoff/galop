// A test grammar whose tokens are named like the globals galop's TypeScript
// modules use (lexgen.TsGlobals): each constant gets a trailing underscore,
// so that the modules still load.
grammar Globals;

prog : item* EOF ;
item : Error | Map | Set | Math | Array | Int32Array | Uint8Array | Iterable | Infinity | ReadonlyMap | ReadonlySet | '(' item* ')' ;

Error : 'error' ;
Map : 'map' ;
Set : 'set' ;
Math : 'math' ;
Array : 'array' ;
Int32Array : 'int32' ;
Uint8Array : 'uint8' ;
Iterable : 'iter' ;
Infinity : 'inf' ;
ReadonlyMap : 'rmap' ;
ReadonlySet : 'rset' ;
WS : [ \t\n]+ -> skip ;
