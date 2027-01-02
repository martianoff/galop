// Rules and labels named like the methods Clippy's lints expect a certain
// shape of (see "The Rust parser" in docs/DESIGN.md): new (new_ret_no_self),
// std's trait methods (should_implement_trait) and the conversion prefixes
// as_, into_, to_, to_..._mut, is_ and from_ (wrong_self_convention), on a
// node's getters and, with a return value, on the Parser's attribute
// getters (from_x_attrs). Each occurs once and more than once in a node, and
// trait methods name labels of a token, a rule and lists of both (a label
// cannot share a rule's name: ANTLR's error 69); call's alternatives are
// labeled in upper case (upper_case_acronyms), and one of line_cond's is named like
// the rule but for the underscore. Rules lines, lines_ and liNes differ by what
// Rust's names leave out, and so do type and type_, where type is a keyword. The
// generated crate must pass Clippy with no warning, as a library and as a binary.
grammar RsNames;

prog : one many EOF ;

one : new | not | neg | default | add | sub | mul | div | rem | hash | cmp | from_str
    | as_mut | as_ref | borrow | borrow_mut | deref_mut | into_iter | bitand | bitor | bitxor
    | shr | drop | as_x | into_x | to_x | to_x_mut | is_x | from_x | labels | call | line_cond
    | lines_ liNes lines* | type type_ ;

many : '[' (new | not | add | from_str | into_iter | as_x | from_x | to_x_mut)* ']' ;

labels : next=ID shl=one from_iter+=ID index_mut+=one ;

call : '(' ID ')' # CALL
     | '(' ')'    # NONE
     ;

line_cond : 'H' ID # lineCond
          | 'H'    # lineOnceCond
          ;

lines : 'L' ID ;
lines_ returns [n: i32] : 'L' { $n = 1; } ;
liNes : 'L' # oneLine | 'L' ID # twoLines ;
type returns [n: i32] : 'T' { $n = 1; } ;
type_ returns [n: i32] : 'T' { $n = 2; } ;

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
into_x returns [v: i32] : 'C' { $v = 2; } ;
to_x : 'D' ;
is_x : 'E' ;
from_x returns [v: i32] : 'F' { $v = 1; } ;
to_x_mut : 'G' ;

New : 'NEW' ;
ID : [0-9]+ ;
WS : [ ]+ -> skip ;
