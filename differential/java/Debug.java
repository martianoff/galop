package galopdiff;

/** Debug shows what the harness compares in its reports. */
final class Debug {
  private Debug() {}

  /** quote is s as a quoted string, with control characters escaped. */
  static String quote(String s) {
    if (s == null) {
      return "null";
    }
    StringBuilder b = new StringBuilder("\"");
    for (int i = 0; i < s.length(); i++) {
      char c = s.charAt(i);
      switch (c) {
        case '"':
          b.append("\\\"");
          break;
        case '\\':
          b.append("\\\\");
          break;
        case '\n':
          b.append("\\n");
          break;
        case '\r':
          b.append("\\r");
          break;
        case '\t':
          b.append("\\t");
          break;
        default:
          if (c < 0x20 || (c >= 0xd800 && c <= 0xdfff)) {
            b.append(String.format("\\u%04x", (int) c));
          } else {
            b.append(c);
          }
      }
    }
    return b.append('"').toString();
  }

  /** cut is s's first n characters. */
  static String cut(String s, int n) {
    return s.length() <= n ? s : s.substring(0, n);
  }

  /** diff shows where two multi-line texts first differ, with a line of context. */
  static String diff(String want, String got) {
    String[] w = want.split("\n", -1);
    String[] g = got.split("\n", -1);
    int i = 0;
    while (i < w.length && i < g.length && w[i].equals(g[i])) {
      i++;
    }
    int from = Math.max(0, i - 1);
    StringBuilder b = new StringBuilder();
    b.append("  first difference at line ").append(i + 1).append('\n');
    for (int k = from; k < Math.min(w.length, i + 3); k++) {
      b.append("  ANTLR ").append(cut(w[k], 300)).append('\n');
    }
    for (int k = from; k < Math.min(g.length, i + 3); k++) {
      b.append("  galop ").append(cut(g[k], 300)).append('\n');
    }
    return b.toString();
  }
}
