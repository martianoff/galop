package galopdiff;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.function.Function;
import org.antlr.v4.runtime.ANTLRInputStream;
import org.antlr.v4.runtime.CharStream;
import org.antlr.v4.runtime.CharStreams;
import org.antlr.v4.runtime.IntStream;
import org.antlr.v4.runtime.misc.Interval;

/**
 * Streams has character streams that change what the lexer matches but not
 * the tokens' texts, as programs write them to lex case insensitively:
 * ANTLR's lexer matches what a stream's LA returns and takes token texts from
 * its getText. TokensTest and ActionsTest lex through each, with ANTLR's lexer
 * and galop's.
 */
final class Streams {
  private Streams() {}

  /** changed is code point c upper- or lower-cased, EOF left as it is. */
  private static int changed(int c, boolean upper) {
    if (c <= 0) {
      return c;
    }
    return upper ? Character.toUpperCase(c) : Character.toLowerCase(c);
  }

  /**
   * CaseChanging is ANTLR's documented way to lex case insensitively
   * (doc/resources/CaseChangingCharStream.java in ANTLR's repository): it
   * wraps a stream and changes what its LA returns.
   */
  private static class CaseChanging implements CharStream {
    final CharStream stream;
    final boolean upper;

    CaseChanging(CharStream stream, boolean upper) {
      this.stream = stream;
      this.upper = upper;
    }

    @Override
    public String getText(Interval interval) {
      return stream.getText(interval);
    }

    @Override
    public void consume() {
      stream.consume();
    }

    @Override
    public int LA(int i) {
      return changed(stream.LA(i), upper);
    }

    @Override
    public int mark() {
      return stream.mark();
    }

    @Override
    public void release(int marker) {
      stream.release(marker);
    }

    @Override
    public int index() {
      return stream.index();
    }

    @Override
    public void seek(int index) {
      stream.seek(index);
    }

    @Override
    public int size() {
      return stream.size();
    }

    @Override
    public String getSourceName() {
      return stream.getSourceName();
    }
  }

  /**
   * InTurn gives LA(1) only once the characters before it are consumed, as
   * ANTLR's lexer reads them: one LA(1) and one consume each. A predicate may
   * look further ahead.
   */
  private static final class InTurn extends CaseChanging {
    private int consumed = 0;

    InTurn(CharStream stream) {
      super(stream, true);
    }

    @Override
    public int LA(int i) {
      return i == 1 && index() > consumed ? IntStream.EOF : super.LA(i);
    }

    @Override
    public void consume() {
      super.consume();
      consumed = Math.max(consumed, index());
    }
  }

  /** OwnText is CaseChanging with a getText of its own. */
  private static final class OwnText extends CaseChanging {
    OwnText(CharStream stream) {
      super(stream, true);
    }

    @Override
    public String getText(Interval interval) {
      return "<" + super.getText(interval) + ">";
    }
  }

  /** UpperLA is the runtime's older stream, which a program can extend, with its LA overridden. */
  @SuppressWarnings("deprecation")
  private static final class UpperLA extends ANTLRInputStream {
    UpperLA(String text) {
      super(text);
    }

    @Override
    public int LA(int i) {
      return changed(super.LA(i), true);
    }
  }

  /** UpperData changes the older stream's data, which its LA reads, and gives the original text. */
  @SuppressWarnings("deprecation")
  private static final class UpperData extends ANTLRInputStream {
    private final String text;

    UpperData(String text) {
      super(text);
      this.text = text;
      for (int i = 0; i < data.length; i++) {
        data[i] = Character.toUpperCase(data[i]);
      }
    }

    @Override
    public String getText(Interval interval) {
      return interval.a >= text.length() ? "" : text.substring(interval.a, Math.min(interval.b + 1, text.length()));
    }
  }

  /** STREAMS makes each stream from a text, by name. */
  static final Map<String, Function<String, CharStream>> STREAMS = new LinkedHashMap<>();

  private static final List<String> WRAPPERS = Arrays.asList("wrapper, upper case", "wrapper, lower case");
  private static final List<String> OTHERS;

  static {
    STREAMS.put(WRAPPERS.get(0), text -> new CaseChanging(CharStreams.fromString(text), true));
    STREAMS.put(WRAPPERS.get(1), text -> new CaseChanging(CharStreams.fromString(text), false));
    STREAMS.put("wrapper with its own getText", text -> new OwnText(CharStreams.fromString(text)));
    STREAMS.put("wrapper with its own consume", text -> new InTurn(CharStreams.fromString(text)));
    STREAMS.put("subclass overriding LA", UpperLA::new);
    STREAMS.put("subclass changing data", UpperData::new);
    OTHERS = new ArrayList<>(STREAMS.keySet());
    OTHERS.removeAll(WRAPPERS);
  }

  /**
   * namesFor are the names of the streams to lex the i-th of n inputs
   * through: every one of a small set, else the wrappers and one of the
   * others in turn.
   */
  static List<String> namesFor(int i, int n) {
    if (n < 200) {
      return new ArrayList<>(STREAMS.keySet());
    }
    List<String> names = new ArrayList<>(WRAPPERS);
    names.add(OTHERS.get(i % OTHERS.size()));
    return names;
  }
}
