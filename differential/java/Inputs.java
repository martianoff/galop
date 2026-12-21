package galopdiff;

import com.google.devtools.build.runfiles.Runfiles;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Paths;
import java.util.ArrayList;
import java.util.List;
import java.util.Random;

/**
 * Inputs reads the inputs of the Java harness: files given by their runfiles
 * locations, galop-sample's sentences, files of escaped lines, corpus
 * manifests and JSON arrays of strings; and makes mutants of them.
 */
final class Inputs {
  private Inputs() {}

  private static Runfiles runfiles;

  /** path is the file at runfiles location rloc. */
  static String path(String rloc) {
    try {
      if (runfiles == null) {
        runfiles = Runfiles.preload().unmapped();
      }
    } catch (IOException e) {
      throw new UncheckedIOException(e);
    }
    return runfiles.rlocation(rloc);
  }

  static byte[] bytes(String rloc) {
    try {
      return Files.readAllBytes(Paths.get(path(rloc)));
    } catch (IOException e) {
      throw new UncheckedIOException(e);
    }
  }

  /** text is the UTF-8 file at runfiles location rloc. */
  static String text(String rloc) {
    return new String(bytes(rloc), StandardCharsets.UTF_8);
  }

  /**
   * samples are the sentences of a galop-sample file: each is its length in
   * bytes on a line, then its text and a newline.
   */
  static List<String> samples(String rloc) {
    byte[] data = bytes(rloc);
    List<String> out = new ArrayList<>();
    int i = 0;
    while (i < data.length) {
      int j = i;
      while (data[j] != '\n') {
        j++;
      }
      int n = Integer.parseInt(new String(data, i, j - i, StandardCharsets.US_ASCII).trim());
      out.add(new String(data, j + 1, n, StandardCharsets.UTF_8));
      i = j + 1 + n + 1;
    }
    return out;
  }

  /**
   * lines are the inputs of a file of escaped lines, one a line, read as
   * Python's unicode_escape codec reads them: \n, \r, \t, \xHH, \\uHHHH and
   * \UHHHHHHHH.
   */
  static List<String> lines(String rloc) {
    List<String> out = new ArrayList<>();
    for (String line : text(rloc).split("\n", -1)) {
      out.add(unescape(line));
    }
    if (!out.isEmpty() && out.get(out.size() - 1).isEmpty()) {
      out.remove(out.size() - 1);
    }
    return out;
  }

  static String unescape(String line) {
    StringBuilder b = new StringBuilder();
    for (int i = 0; i < line.length(); i++) {
      char c = line.charAt(i);
      if (c != '\\' || i + 1 >= line.length()) {
        b.append(c);
        continue;
      }
      char e = line.charAt(++i);
      int digits = e == 'x' ? 2 : e == 'u' ? 4 : e == 'U' ? 8 : 0;
      if (digits > 0 && isHex(line, i + 1, digits)) {
        b.appendCodePoint(Integer.parseInt(line.substring(i + 1, i + 1 + digits), 16));
        i += digits;
        continue;
      }
      switch (e) {
        case 'n':
          b.append('\n');
          break;
        case 'r':
          b.append('\r');
          break;
        case 't':
          b.append('\t');
          break;
        default:
          b.append(e);
      }
    }
    return b.toString();
  }

  private static boolean isHex(String s, int from, int n) {
    if (from + n > s.length()) {
      return false;
    }
    for (int i = from; i < from + n; i++) {
      if (Character.digit(s.charAt(i), 16) < 0) {
        return false;
      }
    }
    return true;
  }

  /**
   * manifest is the files a corpus manifest lists (see
   * //differential:corpus.bzl), as name, text pairs.
   */
  static List<String[]> manifest(String rloc) {
    List<String[]> out = new ArrayList<>();
    for (String line : text(rloc).split("\n")) {
      if (line.trim().isEmpty()) {
        continue;
      }
      String[] parts = line.split("\t");
      out.add(new String[] {parts[0], text(parts[parts.length - 1])});
    }
    return out;
  }

  /** json is the strings of a JSON array of strings. */
  static List<String> json(String rloc) {
    String s = text(rloc);
    List<String> out = new ArrayList<>();
    int i = s.indexOf('[') + 1;
    while (true) {
      while (i < s.length() && s.charAt(i) != '"' && s.charAt(i) != ']') {
        i++;
      }
      if (i >= s.length() || s.charAt(i) == ']') {
        return out;
      }
      StringBuilder b = new StringBuilder();
      for (i++; s.charAt(i) != '"'; i++) {
        char c = s.charAt(i);
        if (c != '\\') {
          b.append(c);
          continue;
        }
        char e = s.charAt(++i);
        switch (e) {
          case 'n':
            b.append('\n');
            break;
          case 'r':
            b.append('\r');
            break;
          case 't':
            b.append('\t');
            break;
          case 'b':
            b.append('\b');
            break;
          case 'f':
            b.append('\f');
            break;
          case 'u':
            b.append((char) Integer.parseInt(s.substring(i + 1, i + 5), 16));
            i += 4;
            break;
          default:
            b.append(e);
        }
      }
      out.add(b.toString());
      i++;
    }
  }

  /**
   * join is count inputs of about bytes each, made of exprs in order, each in
   * parentheses, joined by " OR " (SigNoz's filter expressions).
   */
  static List<String> join(List<String> exprs, int bytes, int count) {
    List<String> out = new ArrayList<>();
    int k = 0;
    while (out.size() < count) {
      List<String> parts = new ArrayList<>();
      int n = 0;
      while (n < bytes) {
        String e = "(" + exprs.get(k++ % exprs.size()) + ")";
        parts.add(e);
        n += e.length() + 4;
      }
      out.add(String.join(" OR ", parts));
    }
    return out;
  }

  /** NOISE are the code points mutants inserts. */
  private static final int[] NOISE =
      "$#@`~\\\"'\n\r\t \u0000é€→😀{}[]()/*-+=<>!?.,;:|&^%09azAZ_".codePoints().toArray();

  /**
   * mutants are each input with three code points inserted, and cut short,
   * with a fixed seed.
   */
  static List<String> mutants(List<String> inputs) {
    Random rnd = new Random(1);
    List<String> out = new ArrayList<>();
    for (String s : inputs) {
      List<Integer> cs = new ArrayList<>();
      s.codePoints().forEach(cs::add);
      int[] ps = s.codePoints().toArray();
      for (int k = 0; k < 3; k++) {
        cs.add(rnd.nextInt(cs.size() + 1), NOISE[rnd.nextInt(NOISE.length)]);
      }
      StringBuilder b = new StringBuilder();
      cs.forEach(b::appendCodePoint);
      out.add(b.toString());
      if (ps.length > 1) {
        out.add(new String(ps, 0, 1 + rnd.nextInt(ps.length - 1)));
      }
    }
    return out;
  }
}
