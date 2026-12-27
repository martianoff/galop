// Rules and labels named like the methods Clippy's lints expect a certain
// shape of (see "The Rust parser" in docs/DESIGN.md): new (new_ret_no_self),
// std's trait methods (should_implement_trait) and the conversion prefixes
// as_, into_, to_, is_ and from_ (wrong_self_convention). Each occurs once
// and more than once in a node, and trait methods name labels of a token, a
// rule and lists of both (a label cannot share a rule's name: ANTLR's error
// 69); the generated crate must pass Clippy with no warning.
grammar RsNames;

prog : one many EOF ;

one : new | not | neg | default | add | sub | mul | div | rem | hash | cmp | from_str
    | as_mut | as_ref | borrow | borrow_mut | deref_mut | into_iter | bitand | bitor | bitxor
    | shr | drop | as_x | into_x | to_x | is_x | from_x | labels ;

many : '[' (new | not | add | from_str | into_iter | as_x | from_x)* ']' ;

labels : next=ID shl=one from_iter+=ID index_mut+=one ;

new : 'a' ;
not : 'b' ;
neg : 'c' ;
default : 'd' ;
add : 'f' ;
sub : 'g' ;
mul : 'h' ;
div : 'i' ;
rem : 'j' ;
hash : 'k' ;
cmp : 'l' ;
from_str : 'm' ;
as_mut : 'o' ;
as_ref : 'p' ;
borrow : 'q' ;
borrow_mut : 'r' ;
deref_mut : 's' ;
into_iter : 'u' ;
bitand : 'v' ;
bitor : 'w' ;
bitxor : 'x' ;
shr : 'z' ;
drop : 'A' ;
as_x : 'B' ;
into_x : 'C' ;
to_x : 'D' ;
is_x : 'E' ;
from_x : 'F' ;

New : 'NEW' ;
ID : [0-9]+ ;
WS : [ ]+ -> skip ;
