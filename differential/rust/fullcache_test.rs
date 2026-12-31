// Parses thousands of distinct FullCache.g4 programs (see the grammar) with
// galop's Rust parser, built in as the crate grammar, each a block
// full-context prediction reads to its end, and checks that the memory the
// thread keeps does not grow with them: the full-context cache keeps a state
// per set of configurations, which the blocks share, not per token sequence
// read. Then it parses the programs of the grammar's shape, a large working
// set, again and again, and checks that the cache settles: a pass over programs
// it has seen allocates little, since prediction only follows cached edges.

use std::alloc::{GlobalAlloc, Layout, System};
use std::sync::atomic::{AtomicIsize, Ordering};

// Counting is the test's allocator: the system's, counting the bytes live.
struct Counting;

static LIVE: AtomicIsize = AtomicIsize::new(0);
// ALLOCATED is the bytes allocated so far, freed or not.
static ALLOCATED: AtomicIsize = AtomicIsize::new(0);

unsafe impl GlobalAlloc for Counting {
    unsafe fn alloc(&self, layout: Layout) -> *mut u8 {
        let p = unsafe { System.alloc(layout) };
        if !p.is_null() {
            LIVE.fetch_add(layout.size() as isize, Ordering::Relaxed);
            ALLOCATED.fetch_add(layout.size() as isize, Ordering::Relaxed);
        }
        p
    }

    unsafe fn dealloc(&self, p: *mut u8, layout: Layout) {
        unsafe { System.dealloc(p, layout) };
        LIVE.fetch_sub(layout.size() as isize, Ordering::Relaxed);
    }
}

#[global_allocator]
static ALLOCATOR: Counting = Counting;

// WARM programs fill the caches; MORE programs after them may grow the
// memory kept by at most LIMIT bytes.
const WARM: u32 = 500;
const MORE: u32 = 3000;
const LIMIT: isize = 4 << 20;

// program is the i-th program: a type whose fields, one per binary digit of
// i, take arguments where the digit is 1, so no two programs have the same
// tokens. The ')' after it is left unread, so the parse runs in LL mode (see
// the grammar).
fn program(i: u32) -> String {
    let mut s = String::from("type t {");
    let mut n = i;
    while n > 0 {
        s.push_str(" f : g");
        if n & 1 != 0 {
            s.push_str(" (a : 1)");
        }
        n >>= 1;
    }
    s.push_str(" } )");
    s
}

fn parse(i: u32) {
    let text = program(i);
    assert!(grammar::parse_start(&text).is_ok(), "{text}");
}

// GROUPS call stacks times BOXES depths of boxes are the shapes' working set:
// over 2^19 configurations, the bound galop 1.0.1's cache had.
const GROUPS: usize = 100;
const BOXES: usize = 60;

// shape is a shape with BOXES boxes, one in the other, in i groups.
fn shape(i: usize) -> String {
    let (open, close) = (" < A 1".repeat(BOXES), " >".repeat(BOXES));
    let (enter, leave) = ("[ ".repeat(i), " ]".repeat(i));
    format!("{enter}shape s{open}{close}{leave} shape e )")
}

// The counts are the process's, so one test runs both checks in turn.
#[test]
fn cache_is_bounded_and_settles() {
    distinct_inputs_keep_no_more_memory();
    shapes_settle();
}

// shapes_settle parses the shapes four times: a call stack's automaton is
// built the second time it is predicted, and the fourth pass finds every state
// it needs.
fn shapes_settle() {
    let mut passes = Vec::new();
    for _ in 0..4 {
        let before = ALLOCATED.load(Ordering::Relaxed);
        for i in 1..=GROUPS {
            let text = shape(i);
            assert!(grammar::parse_start(&text).is_ok(), "{text}");
        }
        passes.push(ALLOCATED.load(Ordering::Relaxed) - before);
    }
    println!("four passes over the shapes allocated {passes:?} bytes");
    assert!(
        passes[3] < passes[1] / 20,
        "a fourth pass over the shapes allocated {} bytes, the second {}",
        passes[3],
        passes[1]
    );
}

fn distinct_inputs_keep_no_more_memory() {
    for i in 1..=WARM {
        parse(i);
    }
    let before = LIVE.load(Ordering::Relaxed);
    for i in WARM + 1..=WARM + MORE {
        parse(i);
    }
    let grown = LIVE.load(Ordering::Relaxed) - before;
    println!(
        "{MORE} more programs grew the memory kept by {} KB",
        grown >> 10
    );
    assert!(
        grown <= LIMIT,
        "the memory kept grew by {} KB, want at most {} KB",
        grown >> 10,
        LIMIT >> 10
    );
}
