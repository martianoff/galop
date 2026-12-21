// A lexer grammar of Unicode property escapes, \p{...} and \P{...}, in sets:
// general categories (short, long and one-letter group names), scripts and
// blocks, binary properties, ANTLR's own emoji sets, names in other cases and
// with '-' for '_', negated sets, and a caseInsensitive rule, which leaves a
// property's set as it is. Several sets reach beyond the BMP.
lexer grammar UnicodeProps;

WS        : [\p{white-space}]+ -> skip;
// Decimal digits of any script, then digits or other numbers (N).
NUMBER    : [\p{Nd}]+ ([.,] [\p{Number}]+)?;
GREEK     : [\p{Greek}]+;
CYRILLIC  : [\p{Script=Cyrillic}]+;
HAN       : [\p{sc=Hani}]+;
// Blocks, one of them astral (mathematical letters and digits).
BLOCK     : [\p{InBox_Drawing}\p{InMathematical_Alphanumeric_Symbols}]+;
ID        : [\p{ID_Start}_] [\p{ID_Continue}]*;
EMOJI     : [\p{EmojiPresentation=EmojiDefault}\p{EP}]+;
EMOJI_TXT : [\p{EmojiPresentation=TextDefault}];
UPPERISH options { caseInsensitive = true; } : '@' [q\p{Lu}]+;
NOT_L     : '~' [\P{L}];
NOT_SET   : '^' ~[\p{L}\p{N}\p{Z}];
PUNCT     : [\p{Punctuation}\p{Dash}];
SYM       : [\p{S}];
FORMAT    : [\p{Cf}\p{Co}\p{Cn}];
