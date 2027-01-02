// Rules no input ends: a, t, u and l (see "Rules that never end" in docs/DESIGN.md).
// ANTLR's tool accepts them. At the end of the input its parser calls a, and l, again
// and again until its stack overflows; galop's reports the rule and stops. An error in t
// or u ends the rule, so a parse that meets only those ends by itself.
grammar Endless;

s : a EOF | 'k' t EOF | 'm' l EOF ;
a : b a ;
b : X ;
t : t X | u ;
u : Y t ;
l : b l | l Y ;
X : 'x' ;
Y : 'y' ;
WS : ' ' -> skip ;
