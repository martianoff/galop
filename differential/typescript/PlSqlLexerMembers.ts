/** _PAIRS maps a q'...' string's opening bracket to its closing one. */
const _PAIRS = new Map<number, number>([
  [0x5b, 0x5d],
  [0x7b, 0x7d],
  [0x3c, 0x3e],
  [0x28, 0x29],
]);

/**
 * PlSqlLexerMembers is PlSqlLexer.g4's superclass for galop's native
 * TypeScript lexer, which extends it and gives the grammar's code the
 * members of ANTLR's lexer: the two predicates the grammar's rules call, on
 * the lexer's _input and _tokenStartCharIndex.
 */
export default class PlSqlLexerMembers {
  declare _input: { index: number; LA(offset: number): number };
  declare _tokenStartCharIndex: number;

  /**
   * IsNewlineAtPos is whether the code point pos places from the input's
   * position (LA's offset) is a newline or out of the input.
   */
  IsNewlineAtPos(pos: number): boolean {
    const c = this._input.LA(pos);
    return c === -1 || c === 0x0a;
  }

  /**
   * IsQQuoteDelimiter is whether a q'...' string's closing delimiter, the
   * code point before the input's position, matches its opening one, the
   * third of the token: a bracket its pair, any other code point itself.
   */
  IsQQuoteDelimiter(): boolean {
    const opening = this._input.LA(this._tokenStartCharIndex + 2 - this._input.index);
    return this._input.LA(-2) === (_PAIRS.get(opening) ?? opening);
  }
}
