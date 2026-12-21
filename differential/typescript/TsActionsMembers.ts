/**
 * TsActionsMembers is the superclass of the native TsActions lexer of the
 * superclass test. A native lexer's superclass has no ANTLR lexer to build
 * on: it adds members the grammar's code may use, here a count of the
 * lexers made.
 */
export default class TsActionsMembers {
  static made = 0;

  constructor() {
    TsActionsMembers.made++;
  }
}
