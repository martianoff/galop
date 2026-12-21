/*
 * UnicodeGen writes atn/unicode_data.gala: the code point sets of the Unicode
 * property escapes (\p{...} and \P{...}) that ANTLR 4.13.1 accepts in lexer
 * sets, under every name ANTLR accepts for them.
 *
 * The sets and names are computed as ANTLR's UnicodeDataTemplateController
 * computes them (antlr/antlr4, tag 4.13.1,
 * tool/src/org/antlr/v4/unicode/UnicodeDataTemplateController.java), from the
 * ICU4J release ANTLR 4.13.1 builds with (72.1, Unicode 15.0). The methods
 * below marked "From ANTLR" are that file's code, kept as written so a diff
 * against it stays small; the rest is galop's. ANTLR's code is under the
 * BSD 3-clause license and ICU's data under the Unicode license: both notices
 * are in NOTICE.md next to this file.
 *
 * Before writing, the generator checks every name against ANTLR 4.13.1's own
 * table (org.antlr.v4.unicode.UnicodeData, in the tool jar) and fails on any
 * difference, so the table galop ships is ANTLR's.
 *
 * Usage:
 *   bazel run //atn/unicodegen      write atn/unicode_data.gala in place
 *   UnicodeGen <out.gala>           write the table
 *   UnicodeGen --check <in.gala>    fail if <in.gala> is not what would be written
 */
package galop.unicodegen;

import com.ibm.icu.lang.UCharacter;
import com.ibm.icu.lang.UProperty;
import com.ibm.icu.text.UnicodeSet;
import com.ibm.icu.util.RangeValueIterator;
import com.ibm.icu.util.VersionInfo;
import org.antlr.v4.runtime.misc.Interval;
import org.antlr.v4.runtime.misc.IntervalSet;
import org.antlr.v4.unicode.UnicodeData;

import java.lang.reflect.Field;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.Paths;
import java.util.*;

public final class UnicodeGen {
	private UnicodeGen() {}

	public static void main(String[] args) throws Exception {
		boolean check = args.length == 2 && args[0].equals("--check");
		String workspace = System.getenv("BUILD_WORKSPACE_DIRECTORY");
		if (args.length == 0 && workspace != null) {
			// bazel run //atn/unicodegen: write the table in place.
			args = new String[] {Paths.get(workspace, "atn", "unicode_data.gala").toString()};
		}
		if (!check && args.length != 1) {
			System.err.println("usage: UnicodeGen <out.gala> | UnicodeGen --check <in.gala>");
			System.exit(2);
		}
		if (!VersionInfo.ICU_VERSION.toString().startsWith("72.1")) {
			throw new IllegalStateException("ICU4J 72.1 expected, found " + VersionInfo.ICU_VERSION);
		}
		Map<String, IntervalSet> names = resolvedNames();
		checkAgainstAntlr(names);
		String text = render(names);
		Path path = Paths.get(args[args.length - 1]);
		if (check) {
			String have = new String(Files.readAllBytes(path), StandardCharsets.UTF_8).replace("\r\n", "\n");
			if (!have.equals(text)) {
				System.err.println(path + " is out of date: regenerate it with //atn/unicodegen (see its BUILD file)");
				System.exit(1);
			}
			System.out.println(path + " is up to date (" + names.size() + " names)");
		} else {
			Files.write(path, text.getBytes(StandardCharsets.UTF_8));
			System.out.println("wrote " + path + " (" + names.size() + " names)");
		}
	}

	// resolvedNames maps every name UnicodeData.getPropertyCodePoints resolves
	// to a non-empty set (ANTLR rejects an empty one), normalized as it
	// normalizes them, to that set: a property's own key first, then an alias
	// to a key. A key holding '-' is never looked up (the lookup turns '-'
	// into '_'), so it is left out.
	static Map<String, IntervalSet> resolvedNames() {
		Map<String, Object> properties = getProperties();
		@SuppressWarnings("unchecked")
		Map<String, List<Integer>> ranges = (Map<String, List<Integer>>) properties.get("rawPropertyCodePointRanges");
		@SuppressWarnings("unchecked")
		List<String> rawAliases = (List<String>) properties.get("rawPropertyAliases");
		Map<String, IntervalSet> sets = new HashMap<>();
		for (Map.Entry<String, List<Integer>> e : ranges.entrySet()) {
			IntervalSet s = new IntervalSet();
			List<Integer> raw = e.getValue();
			for (int i = 0; i < raw.size(); i += 2) {
				s.add(raw.get(i), raw.get(i + 1));
			}
			sets.put(e.getKey(), s);
		}
		Map<String, String> aliases = new HashMap<>();
		for (int i = 0; i < rawAliases.size(); i += 2) {
			aliases.put(rawAliases.get(i), rawAliases.get(i + 1));
		}
		Map<String, IntervalSet> out = new TreeMap<>();
		Set<String> keys = new TreeSet<>(sets.keySet());
		keys.addAll(aliases.keySet());
		for (String name : keys) {
			if (name.indexOf('-') >= 0) continue;
			IntervalSet s = sets.get(name);
			if (s == null) {
				String target = aliases.get(name);
				s = target == null ? null : sets.get(target);
			}
			if (s != null && !s.isNil()) out.put(name, s);
		}
		return out;
	}

	// checkAgainstAntlr fails unless ANTLR 4.13.1's UnicodeData resolves every
	// name it knows, and every name of ours, to the same set as ours.
	@SuppressWarnings("unchecked")
	static void checkAgainstAntlr(Map<String, IntervalSet> names) throws Exception {
		Field rangesField = UnicodeData.class.getDeclaredField("propertyCodePointRanges");
		Field aliasesField = UnicodeData.class.getDeclaredField("propertyAliases");
		rangesField.setAccessible(true);
		aliasesField.setAccessible(true);
		Set<String> all = new TreeSet<>(names.keySet());
		all.addAll(((Map<String, IntervalSet>) rangesField.get(null)).keySet());
		all.addAll(((Map<String, String>) aliasesField.get(null)).keySet());
		int differences = 0;
		for (String name : all) {
			IntervalSet theirs = UnicodeData.getPropertyCodePoints(name);
			if (theirs != null && theirs.isNil()) theirs = null;
			IntervalSet ours = names.get(name.toLowerCase(Locale.US).replace('-', '_'));
			if (!Objects.equals(theirs, ours)) {
				if (differences++ < 20) {
					System.err.println("differs from ANTLR 4.13.1: \\p{" + name + "}: ANTLR " + theirs + ", galop " + ours);
				}
			}
		}
		if (differences > 0) {
			throw new IllegalStateException(differences + " names differ from ANTLR 4.13.1's UnicodeData");
		}
	}

	// The table's encoding (decoded by atn/unicode.gala): each set is a line of
	// numbers, the first interval's start then each bound's distance from the
	// one before it (an interval's end from its start, the next start from
	// that end); each number is written in base 32, most significant digit
	// first, every digit but the last from CONT and the last from LAST. The
	// names are lines of `name set-number`, sorted.
	static final String LAST = "0123456789abcdefghijklmnopqrstuv";
	static final String CONT = "ABCDEFGHIJKLMNOPQRSTUVWXYZ!#$%&*";

	static String render(Map<String, IntervalSet> names) {
		Map<IntervalSet, Integer> numbers = new LinkedHashMap<>();
		StringBuilder nameLines = new StringBuilder();
		for (Map.Entry<String, IntervalSet> e : names.entrySet()) {
			Integer n = numbers.get(e.getValue());
			if (n == null) {
				n = numbers.size();
				numbers.put(e.getValue(), n);
			}
			nameLines.append(e.getKey()).append(' ').append(n).append('\n');
		}
		StringBuilder setLines = new StringBuilder();
		for (IntervalSet s : numbers.keySet()) {
			int prev = 0;
			for (Interval iv : s.getIntervals()) {
				encode(setLines, iv.a - prev);
				encode(setLines, iv.b - iv.a);
				prev = iv.b;
			}
			setLines.append('\n');
		}
		StringBuilder b = new StringBuilder();
		b.append("// Code generated by //atn/unicodegen from ICU4J 72.1 (Unicode 15.0), as ANTLR 4.13.1's\n");
		b.append("// UnicodeData is. DO NOT EDIT. The Unicode license notice is in atn/unicodegen/NOTICE.md.\n\n");
		b.append("package atn\n\n");
		b.append("// unicodePropertyNames lists every name a \\p{...} escape accepts, normalized\n");
		b.append("// (lower case, '-' as '_'), with the number of its set in unicodePropertySets.\n");
		b.append("val unicodePropertyNames = `").append(nameLines).append("`\n\n");
		b.append("// unicodePropertySets holds the property sets, one a line (see unicode.gala).\n");
		b.append("val unicodePropertySets = `").append(setLines).append("`\n");
		return b.toString();
	}

	static void encode(StringBuilder b, int v) {
		if (v < 0) throw new IllegalArgumentException("negative delta " + v);
		int digits = 1;
		while ((v >>> (5 * digits)) != 0) digits++;
		for (int d = digits - 1; d > 0; d--) b.append(CONT.charAt((v >>> (5 * d)) & 31));
		b.append(LAST.charAt(v & 31));
	}

	// ---- From ANTLR (UnicodeDataTemplateController.java, 4.13.1) ----

	private static void addIntervalForCategory(
			Map<String, IntervalSet> categoryMap,
			String categoryName,
			int start,
			int finish) {
		IntervalSet intervalSet = categoryMap.get(categoryName);
		if (intervalSet == null) {
			intervalSet = new IntervalSet();
			categoryMap.put(categoryName, intervalSet);
		}
		intervalSet.add(start, finish);
	}

	private static void addPropertyAliases(
			Map<String, String> propertyAliases,
			String propertyName,
			int property) {
		int nameChoice = UProperty.NameChoice.LONG;
		while (true) {
			String alias;
			try {
				alias = UCharacter.getPropertyName(property, nameChoice);
			} catch (IllegalArgumentException e) {
				// No more aliases.
				break;
			}
			assert alias != null;
			addPropertyAlias(propertyAliases, alias, propertyName);
			nameChoice++;
		}
	}

	private static void addPropertyAlias(
			Map<String, String> propertyAliases,
			String alias,
			String propertyName) {
		propertyAliases.put(alias, propertyName);
	}

	public static Map<String, Object> getProperties() {
		Map<String, IntervalSet> propertyCodePointRanges = new LinkedHashMap<>();
		addUnicodeCategoryCodesToCodePointRanges(propertyCodePointRanges);
		addUnicodeBinaryPropertyCodesToCodePointRanges(propertyCodePointRanges);
		addUnicodeIntPropertyCodesToCodePointRanges(propertyCodePointRanges);
		addTR35ExtendedPictographicPropertyCodesToCodePointRanges(propertyCodePointRanges);
		addEmojiPresentationPropertyCodesToCodePointRanges(propertyCodePointRanges);

		Map<String, String> propertyAliases = new LinkedHashMap<>();
		addUnicodeCategoryCodesToNames(propertyAliases);
		addUnicodeBinaryPropertyCodesToNames(propertyAliases);
		addUnicodeScriptCodesToNames(propertyAliases);
		addUnicodeBlocksToNames(propertyAliases);
		addUnicodeIntPropertyCodesToNames(propertyAliases);
		propertyAliases.put("EP", "Extended_Pictographic");

		Map<String, List<Integer>> rawPropertyCodePointRanges = new LinkedHashMap<>();
		for (Map.Entry<String, IntervalSet> entry : propertyCodePointRanges.entrySet()) {
			rawPropertyCodePointRanges.put(entry.getKey().toLowerCase(Locale.US), convertToRawArray(entry.getValue()));
		}
		List<String> rawPropertyAliases = new ArrayList<>(propertyAliases.size() * 2);
		for (Map.Entry<String, String> entry : propertyAliases.entrySet()) {
			rawPropertyAliases.add(entry.getKey().toLowerCase(Locale.US));
			rawPropertyAliases.add(entry.getValue().toLowerCase(Locale.US));
		}

		Map<String, Object> properties = new LinkedHashMap<>();
		properties.put("rawPropertyCodePointRanges", rawPropertyCodePointRanges);
		properties.put("rawPropertyAliases", rawPropertyAliases);
		return properties;
	}

	private static List<Integer> convertToRawArray(IntervalSet intervalSet) {
		List<Interval> intervals = intervalSet.getIntervals();
		int intervalSetSize = intervals.size();
		List<Integer> rawArray = new ArrayList<>(intervalSetSize * 2);
		for (Interval interval : intervals) {
			rawArray.add(interval.a);
			rawArray.add(interval.b);
		}
		return rawArray;
	}

	private static String getShortPropertyName(int property) {
		String propertyName = UCharacter.getPropertyName(property, UProperty.NameChoice.SHORT);
		// For some reason, a few properties only have long names.
		if (propertyName == null) {
			propertyName = UCharacter.getPropertyName(property, UProperty.NameChoice.LONG);
		}
		return propertyName;
	}

	private static void addUnicodeCategoryCodesToCodePointRanges(Map<String, IntervalSet> propertyCodePointRanges) {
		RangeValueIterator iter = UCharacter.getTypeIterator();
		RangeValueIterator.Element element = new RangeValueIterator.Element();
		while (iter.next(element)) {
			String categoryName = UCharacter.getPropertyValueName(
					UProperty.GENERAL_CATEGORY_MASK,
					1 << element.value,
					UProperty.NameChoice.SHORT);
			addIntervalForCategory(propertyCodePointRanges, categoryName, element.start, element.limit - 1);
			// Add short category so Ll, Lu, Lo, etc. all show up under L
			String shortCategoryName = categoryName.substring(0, 1);
			addIntervalForCategory(propertyCodePointRanges, shortCategoryName, element.start, element.limit - 1);
		}
	}

	private static void addUnicodeCategoryCodesToNames(Map<String, String> propertyAliases) {
		RangeValueIterator iter = UCharacter.getTypeIterator();
		RangeValueIterator.Element element = new RangeValueIterator.Element();
		while (iter.next(element)) {
			int generalCategoryMask = 1 << element.value;
			String categoryName = UCharacter.getPropertyValueName(
					UProperty.GENERAL_CATEGORY_MASK,
					generalCategoryMask,
					UProperty.NameChoice.SHORT);
			int nameChoice = UProperty.NameChoice.LONG;
			while (true) {
				String alias;
				try {
					alias = UCharacter.getPropertyValueName(
							UProperty.GENERAL_CATEGORY_MASK,
							generalCategoryMask,
							nameChoice);
				} catch (IllegalArgumentException e) {
					// No more aliases.
					break;
				}
				assert alias != null;
				addPropertyAlias(propertyAliases, alias, categoryName);
				nameChoice++;
			}
		}
		// Add short categories
		addPropertyAlias(propertyAliases, "Control", "C");
		addPropertyAlias(propertyAliases, "Letter", "L");
		addPropertyAlias(propertyAliases, "Number", "N");
		addPropertyAlias(propertyAliases, "Mark", "M");
		addPropertyAlias(propertyAliases, "Punctuation", "P");
		addPropertyAlias(propertyAliases, "Symbol", "S");
		addPropertyAlias(propertyAliases, "Space", "Z");
	}

	private static void addUnicodeBinaryPropertyCodesToCodePointRanges(Map<String, IntervalSet> propertyCodePointRanges) {
		for (int property = UProperty.BINARY_START;
		     property < UProperty.BINARY_LIMIT;
		     property++) {
			String propertyName = getShortPropertyName(property);
			IntervalSet intervalSet = new IntervalSet();
			UnicodeSet unicodeSet = new UnicodeSet();
			unicodeSet.applyIntPropertyValue(property, 1);
			for (UnicodeSet.EntryRange range : unicodeSet.ranges()) {
				intervalSet.add(range.codepoint, range.codepointEnd);
			}
			propertyCodePointRanges.put(propertyName, intervalSet);
		}
	}

	private static void addUnicodeBinaryPropertyCodesToNames(Map<String, String> propertyAliases) {
		for (int property = UProperty.BINARY_START;
		     property < UProperty.BINARY_LIMIT;
		     property++) {
			String propertyName = getShortPropertyName(property);
			addPropertyAliases(propertyAliases, propertyName, property);
		}
	}

	private static void addIntPropertyRanges(int property, String namePrefix, Map<String, IntervalSet> propertyCodePointRanges) {
		for (int propertyValue = UCharacter.getIntPropertyMinValue(property);
		     propertyValue <= UCharacter.getIntPropertyMaxValue(property);
		     propertyValue++) {
			UnicodeSet set = new UnicodeSet();
			set.applyIntPropertyValue(property, propertyValue);
			String propertyName = namePrefix + UCharacter.getPropertyValueName(property, propertyValue, UProperty.NameChoice.SHORT);
			IntervalSet intervalSet = propertyCodePointRanges.get(propertyName);
			if (intervalSet == null) {
				intervalSet = new IntervalSet();
				propertyCodePointRanges.put(propertyName, intervalSet);
			}
			addUnicodeSetToIntervalSet(set, intervalSet);
		}
	}

	private static void addUnicodeSetToIntervalSet(UnicodeSet unicodeSet, IntervalSet intervalSet) {
		for (UnicodeSet.EntryRange range : unicodeSet.ranges()) {
			intervalSet.add(range.codepoint, range.codepointEnd);
		}
	}

	private static void addUnicodeIntPropertyCodesToCodePointRanges(Map<String, IntervalSet> propertyCodePointRanges) {
		for (int property = UProperty.INT_START;
		     property < UProperty.INT_LIMIT;
		     property++) {
			String propertyName = getShortPropertyName(property);
			addIntPropertyRanges(property, propertyName + "=", propertyCodePointRanges);
		}
	}

	private static void addTR35ExtendedPictographicPropertyCodesToCodePointRanges(Map<String, IntervalSet> propertyCodePointRanges) {
		IntervalSet set = new IntervalSet();
		// Generated using scripts/parse-extended-pictographic/parse.py
		set.add(0x1F774, 0x1F77F);
		set.add(0x2700, 0x2701);
		set.add(0x2703, 0x2704);
		set.add(0x270E);
		set.add(0x2710, 0x2711);
		set.add(0x2765, 0x2767);
		set.add(0x1F030, 0x1F093);
		set.add(0x1F094, 0x1F09F);
		set.add(0x1F10D, 0x1F10F);
		set.add(0x1F12F);
		set.add(0x1F16C, 0x1F16F);
		set.add(0x1F1AD, 0x1F1E5);
		set.add(0x1F260, 0x1F265);
		set.add(0x1F203, 0x1F20F);
		set.add(0x1F23C, 0x1F23F);
		set.add(0x1F249, 0x1F24F);
		set.add(0x1F252, 0x1F25F);
		set.add(0x1F266, 0x1F2FF);
		set.add(0x1F7D5, 0x1F7FF);
		set.add(0x1F000, 0x1F003);
		set.add(0x1F005, 0x1F02B);
		set.add(0x1F02C, 0x1F02F);
		set.add(0x1F322, 0x1F323);
		set.add(0x1F394, 0x1F395);
		set.add(0x1F398);
		set.add(0x1F39C, 0x1F39D);
		set.add(0x1F3F1, 0x1F3F2);
		set.add(0x1F3F6);
		set.add(0x1F4FE);
		set.add(0x1F53E, 0x1F548);
		set.add(0x1F54F);
		set.add(0x1F568, 0x1F56E);
		set.add(0x1F571, 0x1F572);
		set.add(0x1F57B, 0x1F586);
		set.add(0x1F588, 0x1F589);
		set.add(0x1F58E, 0x1F58F);
		set.add(0x1F591, 0x1F594);
		set.add(0x1F597, 0x1F5A3);
		set.add(0x1F5A6, 0x1F5A7);
		set.add(0x1F5A9, 0x1F5B0);
		set.add(0x1F5B3, 0x1F5BB);
		set.add(0x1F5BD, 0x1F5C1);
		set.add(0x1F5C5, 0x1F5D0);
		set.add(0x1F5D4, 0x1F5DB);
		set.add(0x1F5DF, 0x1F5E0);
		set.add(0x1F5E2);
		set.add(0x1F5E4, 0x1F5E7);
		set.add(0x1F5E9, 0x1F5EE);
		set.add(0x1F5F0, 0x1F5F2);
		set.add(0x1F5F4, 0x1F5F9);
		set.add(0x2605);
		set.add(0x2607, 0x260D);
		set.add(0x260F, 0x2610);
		set.add(0x2612);
		set.add(0x2616, 0x2617);
		set.add(0x2619, 0x261C);
		set.add(0x261E, 0x261F);
		set.add(0x2621);
		set.add(0x2624, 0x2625);
		set.add(0x2627, 0x2629);
		set.add(0x262B, 0x262D);
		set.add(0x2630, 0x2637);
		set.add(0x263B, 0x2647);
		set.add(0x2654, 0x265F);
		set.add(0x2661, 0x2662);
		set.add(0x2664);
		set.add(0x2667);
		set.add(0x2669, 0x267A);
		set.add(0x267C, 0x267E);
		set.add(0x2680, 0x2691);
		set.add(0x2695);
		set.add(0x2698);
		set.add(0x269A);
		set.add(0x269D, 0x269F);
		set.add(0x26A2, 0x26A9);
		set.add(0x26AC, 0x26AF);
		set.add(0x26B2, 0x26BC);
		set.add(0x26BF, 0x26C3);
		set.add(0x26C6, 0x26C7);
		set.add(0x26C9, 0x26CD);
		set.add(0x26D0);
		set.add(0x26D2);
		set.add(0x26D5, 0x26E8);
		set.add(0x26EB, 0x26EF);
		set.add(0x26F6);
		set.add(0x26FB, 0x26FC);
		set.add(0x26FE, 0x26FF);
		set.add(0x2388);
		set.add(0x1FA00, 0x1FFFD);
		set.add(0x1F0A0, 0x1F0AE);
		set.add(0x1F0B1, 0x1F0BF);
		set.add(0x1F0C1, 0x1F0CF);
		set.add(0x1F0D1, 0x1F0F5);
		set.add(0x1F0AF, 0x1F0B0);
		set.add(0x1F0C0);
		set.add(0x1F0D0);
		set.add(0x1F0F6, 0x1F0FF);
		set.add(0x1F80C, 0x1F80F);
		set.add(0x1F848, 0x1F84F);
		set.add(0x1F85A, 0x1F85F);
		set.add(0x1F888, 0x1F88F);
		set.add(0x1F8AE, 0x1F8FF);
		set.add(0x1F900, 0x1F90B);
		set.add(0x1F91F);
		set.add(0x1F928, 0x1F92F);
		set.add(0x1F931, 0x1F932);
		set.add(0x1F94C);
		set.add(0x1F95F, 0x1F96B);
		set.add(0x1F992, 0x1F997);
		set.add(0x1F9D0, 0x1F9E6);
		set.add(0x1F90C, 0x1F90F);
		set.add(0x1F93F);
		set.add(0x1F94D, 0x1F94F);
		set.add(0x1F96C, 0x1F97F);
		set.add(0x1F998, 0x1F9BF);
		set.add(0x1F9C1, 0x1F9CF);
		set.add(0x1F9E7, 0x1F9FF);
		set.add(0x1F6C6, 0x1F6CA);
		set.add(0x1F6D3, 0x1F6D4);
		set.add(0x1F6E6, 0x1F6E8);
		set.add(0x1F6EA);
		set.add(0x1F6F1, 0x1F6F2);
		set.add(0x1F6F7, 0x1F6F8);
		set.add(0x1F6D5, 0x1F6DF);
		set.add(0x1F6ED, 0x1F6EF);
		set.add(0x1F6F9, 0x1F6FF);
		propertyCodePointRanges.put("Extended_Pictographic", set);

		UnicodeSet emojiRKUnicodeSet = new UnicodeSet("[\\p{GCB=Regional_Indicator}\\*#0-9\\u00a9\\u00ae\\u2122\\u3030\\u303d]");
		IntervalSet emojiRKIntervalSet = new IntervalSet();
		addUnicodeSetToIntervalSet(emojiRKUnicodeSet, emojiRKIntervalSet);
		propertyCodePointRanges.put("EmojiRK", emojiRKIntervalSet);

		UnicodeSet emojiNRKUnicodeSet = new UnicodeSet("[\\p{Emoji=Yes}]");
		emojiNRKUnicodeSet.removeAll(emojiRKUnicodeSet);
		IntervalSet emojiNRKIntervalSet = new IntervalSet();
		addUnicodeSetToIntervalSet(emojiNRKUnicodeSet, emojiNRKIntervalSet);
		propertyCodePointRanges.put("EmojiNRK", emojiNRKIntervalSet);
	}

	private static void addEmojiPresentationPropertyCodesToCodePointRanges(Map<String, IntervalSet> propertyCodePointRanges) {
		UnicodeSet emojiDefaultUnicodeSet = new UnicodeSet("[[\\p{Emoji=Yes}]&[\\p{Emoji_Presentation=Yes}]]");
		IntervalSet emojiDefaultIntervalSet = new IntervalSet();
		addUnicodeSetToIntervalSet(emojiDefaultUnicodeSet, emojiDefaultIntervalSet);
		propertyCodePointRanges.put("EmojiPresentation=EmojiDefault", emojiDefaultIntervalSet);

		UnicodeSet textDefaultUnicodeSet = new UnicodeSet("[[\\p{Emoji=Yes}]&[\\p{Emoji_Presentation=No}]]");
		IntervalSet textDefaultIntervalSet = new IntervalSet();
		addUnicodeSetToIntervalSet(textDefaultUnicodeSet, textDefaultIntervalSet);
		propertyCodePointRanges.put("EmojiPresentation=TextDefault", textDefaultIntervalSet);

		UnicodeSet textUnicodeSet = new UnicodeSet("[\\p{Emoji=No}]");
		IntervalSet textIntervalSet = new IntervalSet();
		addUnicodeSetToIntervalSet(textUnicodeSet, textIntervalSet);
		propertyCodePointRanges.put("EmojiPresentation=Text", textIntervalSet);
	}

	private static void addIntPropertyAliases(int property, String namePrefix, Map<String, String> propertyAliases) {
		String propertyName = getShortPropertyName(property);
		for (int propertyValue = UCharacter.getIntPropertyMinValue(property);
		     propertyValue <= UCharacter.getIntPropertyMaxValue(property);
		     propertyValue++) {
			String aliasTarget = propertyName + "=" + UCharacter.getPropertyValueName(property, propertyValue, UProperty.NameChoice.SHORT);
			int nameChoice = UProperty.NameChoice.SHORT;
			String alias;
			while (true) {
				try {
					alias = namePrefix + UCharacter.getPropertyValueName(property, propertyValue, nameChoice);
				} catch (IllegalArgumentException e) {
					// No more aliases.
					break;
				}
				assert alias != null;
				addPropertyAlias(propertyAliases, alias, aliasTarget);
				nameChoice++;
			}
		}
	}

	private static void addUnicodeScriptCodesToNames(Map<String, String> propertyAliases) {
		addIntPropertyAliases(UProperty.SCRIPT, "", propertyAliases);
	}

	private static void addUnicodeBlocksToNames(Map<String, String> propertyAliases) {
		addIntPropertyAliases(UProperty.BLOCK, "In", propertyAliases);
	}

	private static void addUnicodeIntPropertyCodesToNames(Map<String, String> propertyAliases) {
		for (int property = UProperty.INT_START;
		     property < UProperty.INT_LIMIT;
		     property++) {
			int nameChoice = UProperty.NameChoice.SHORT + 1;
			while (true) {
				String propertyNameAlias;
				try {
					propertyNameAlias = UCharacter.getPropertyName(property, nameChoice);
				} catch (IllegalArgumentException e) {
					// No more aliases.
					break;
				}
				addIntPropertyAliases(property, propertyNameAlias + "=", propertyAliases);
				nameChoice++;
			}
		}
	}
}
