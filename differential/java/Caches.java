package galopdiff;

import java.lang.reflect.Field;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.List;
import java.util.Map;

/**
 * Caches is what the prediction caches of one of galop's Java parsers hold: the
 * states of the SLL DFAs and of the full-context automata, and the contexts kept
 * for each. It reads the parser's private fields, by name.
 */
final class Caches {
  final int sllStates;
  final int sllContexts;
  final int fullStates;
  final int fullContexts;
  final int fullResets;

  /** resets is how often all of them started over. */
  final int resets;

  /** held are the contexts the states' configurations reach, EMPTY included. */
  final int sllHeld;

  final int fullHeld;

  private Caches(Class<?> parser) throws ReflectiveOperationException {
    List<Integer> sll = new ArrayList<>();
    int states = 0;
    int width = (Integer) get(parser, null, "_WIDTH");
    Object caches = get(parser, null, "_caches");
    for (Object dfa : (Object[]) get(caches.getClass(), caches, "dfas")) {
      List<Object> all = new ArrayList<>(((Map<?, ?>) get(dfa.getClass(), dfa, "starts")).values());
      all.addAll(Arrays.asList((Object[]) get(dfa.getClass(), dfa, "states")));
      for (Object state : all) {
        if (state != null) {
          states++;
          // State, alternative, context and more of each configuration.
          int[] items = (int[]) get(state.getClass(), state, "items");
          for (int i = 2; i < items.length; i += width) {
            sll.add(items[i]);
          }
        }
      }
    }
    List<Integer> full = new ArrayList<>();
    Collection<?> automata = ((Map<?, ?>) get(caches.getClass(), caches, "fullStates")).keySet();
    for (Object key : automata) {
      // The decision, then state, alternative and context of each configuration.
      int[] a = (int[]) get(key.getClass(), key, "a");
      for (int i = 3; i < a.length; i += 3) {
        full.add(a[i]);
      }
    }
    Object sllPool = get(caches.getClass(), caches, "sllPool");
    Object fullPool = get(caches.getClass(), caches, "fullPool");
    sllStates = states;
    sllContexts = (Integer) get(sllPool.getClass(), sllPool, "kept");
    sllHeld = held(sllPool, sllContexts, sll);
    fullStates = automata.size();
    fullContexts = (Integer) get(fullPool.getClass(), fullPool, "kept");
    fullHeld = held(fullPool, fullContexts, full);
    fullResets = (Integer) get(parser, null, "_fullResets");
    resets = (Integer) get(parser, null, "_resets");
  }

  static Caches of(Class<?> parser) {
    try {
      return new Caches(parser);
    } catch (ReflectiveOperationException e) {
      throw new IllegalStateException(e);
    }
  }

  /** held counts the contexts of pool that contexts ids reach, and EMPTY. A parent's id is below its child's. */
  private static int held(Object pool, int kept, List<Integer> ids) throws ReflectiveOperationException {
    int[] start = (int[]) get(pool.getClass(), pool, "start");
    int[] data = (int[]) get(pool.getClass(), pool, "data");
    boolean[] reached = new boolean[kept];
    reached[0] = true;
    for (int id : ids) {
      reached[id] = true;
    }
    int n = 0;
    for (int id = kept - 1; id >= 0; id--) {
      if (reached[id]) {
        n++;
        // Its pairs of a return state and a parent.
        for (int i = start[id] + 1; i < start[id + 1]; i += 2) {
          if (data[i] >= 0) {
            reached[data[i]] = true;
          }
        }
      }
    }
    return n;
  }

  private static Object get(Class<?> c, Object o, String name) throws ReflectiveOperationException {
    Field f = c.getDeclaredField(name);
    f.setAccessible(true);
    return f.get(o);
  }
}
