// A lexer grammar with the caseInsensitive option (ANTLR 4.10+) on the grammar
// and overridden on rules: literals, sets, ranges, negated sets and blocks,
// fragments with their own setting, and letters outside ASCII, among them the
// ones whose case mappings are not a simple pair (a titlecase letter, the
// Kelvin sign, dotless i, final sigma, sharp s). Non-ASCII characters are
// written as escapes, so every tool reads the grammar alike.
lexer grammar CaseInsensitive;

options {
    caseInsensitive = true;
}

SELECT    : 'select';
FROM      : 'FROM';
// Sigma and final sigma: each matches itself and capital sigma.
SIGMA     : '\u03C3\u03C2';
// Sharp s has no simple uppercase: it matches only itself.
STRASSE   : 'stra\u00DFe';
// Titlecase dz matches its lowercase and uppercase forms, not itself.
DZ        : '\u01C5';
// The Kelvin sign matches itself and k, not K.
KELVIN    : '\u212A\u212A';
// Dotless i matches itself and I; dotted capital I itself and i.
DOTLESS   : '\u0131\u0130';
CYRILLIC  : '\u043F\u0440\u0438\u0432\u0435\u0442';
HEX       : '0x' [0-9a-f]+;
// A range's bounds are case-mapped, not the characters between them.
LATIN     : [\u00E0-\u00FE]+ '.';
BOUNDS    : 'x'..'\u00E0' '/';
// Bounds of mixed case, or ranges of different lengths, stay as written.
MIXED     : [A-z] '!' | '0'..'z' '?';
NOT       : '#' ~'a';
NOTSET    : '%' ~[a-c0\u00E9];
NOTBLOCK  : '&' ~('q' | 'x'..'z');
BLOCK     : '+' ('m' | 'n'..'o' | [\u0451]);
// The rule's own option overrides the grammar's.
CASED options { caseInsensitive = false; } : '@' [a-z]+ ~[a-z];
fragment UPPER options { caseInsensitive = false; } : 'Q';
fragment ANY : 'w';
FRAG      : '$' UPPER ANY;
ID        : [a-z_] [a-z_0-9]*;
WS        : [ \t\r\n]+ -> skip;
