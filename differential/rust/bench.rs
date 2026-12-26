// bench times one of galop's Rust lexers, built in as the crate lexer, for
// the Rust performance gate (perfgate/main.go), which runs it; built with
// the feature "parse", it times a parser instead, built in as the crate
// grammar (see rust_parsers in defs.bzl): its parse_start, which lexes and
// parses.
//
// Usage: bench <inputs> serves the gate: it reads the inputs (each its length
// in bytes, a newline, the input and a newline), then answers commands on
// stdin, a line each: "warm" lexes every input for a second, then sizes a
// sample to last at least 50 ms, and prints "ok"; "sample" times a sample and
// prints the milliseconds of one pass over the inputs; "alloc" prints the
// bytes one pass allocates. bench --cold <inputs> prints the milliseconds of
// the first pass in a fresh process.
//
// The allocator counts the bytes it hands out: the gate's exact counter, as
// the bytes a pass allocates do not depend on the machine.

use std::alloc::{GlobalAlloc, Layout, System};
use std::env;
use std::fs;
use std::hint::black_box;
use std::io::{self, BufRead, Write};
use std::sync::atomic::{AtomicU64, Ordering};
use std::time::{Duration, Instant};

struct Counting;

static ALLOCATED: AtomicU64 = AtomicU64::new(0);

// SAFETY: every method forwards to the system allocator with the caller's
// arguments, so it keeps the system allocator's guarantees.
unsafe impl GlobalAlloc for Counting {
    unsafe fn alloc(&self, layout: Layout) -> *mut u8 {
        ALLOCATED.fetch_add(layout.size() as u64, Ordering::Relaxed);
        System.alloc(layout)
    }

    unsafe fn dealloc(&self, ptr: *mut u8, layout: Layout) {
        System.dealloc(ptr, layout)
    }

    unsafe fn realloc(&self, ptr: *mut u8, layout: Layout, new_size: usize) -> *mut u8 {
        ALLOCATED.fetch_add(new_size as u64, Ordering::Relaxed);
        System.realloc(ptr, layout, new_size)
    }
}

#[global_allocator]
static GLOBAL: Counting = Counting;

const SAMPLE: Duration = Duration::from_millis(50);

fn main() {
    let args: Vec<String> = env::args().collect();
    match args.as_slice() {
        [_, cold, path] if cold == "--cold" => {
            let texts = read(path);
            let t0 = Instant::now();
            black_box(pass(&texts));
            println!("{}", ms(t0.elapsed()));
        }
        [_, path] => serve(&read(path)),
        _ => panic!("usage: bench [--cold] <inputs>"),
    }
}

// serve answers the gate's commands until stdin ends.
fn serve(texts: &[String]) {
    let mut reps = 1;
    let mut out = io::stdout().lock();
    for line in io::stdin().lock().lines() {
        match line.expect("a command").as_str() {
            "warm" => {
                let until = Instant::now() + Duration::from_secs(1);
                let mut passes = 0;
                while Instant::now() < until || passes < 3 {
                    black_box(pass(texts));
                    passes += 1;
                }
                let t0 = Instant::now();
                black_box(pass(texts));
                let one = t0.elapsed().as_secs_f64().max(1e-9);
                reps = (SAMPLE.as_secs_f64() / one).ceil().max(1.0) as u32;
                writeln!(out, "ok").unwrap();
            }
            "sample" => {
                let t0 = Instant::now();
                for _ in 0..reps {
                    black_box(pass(texts));
                }
                writeln!(out, "{}", ms(t0.elapsed()) / f64::from(reps)).unwrap();
            }
            "alloc" => {
                let before = ALLOCATED.load(Ordering::Relaxed);
                black_box(pass(texts));
                writeln!(out, "{}", ALLOCATED.load(Ordering::Relaxed) - before).unwrap();
            }
            other => panic!("unknown command {other:?}"),
        }
        out.flush().unwrap();
    }
}

// pass lexes every input and gives the number of tokens, to keep the work
// live.
#[cfg(not(feature = "parse"))]
fn pass(texts: &[String]) -> usize {
    texts.iter().map(|t| lexer::lex(t).tokens.len()).sum()
}

// pass parses every input and gives the number of nodes, to keep the work
// live.
#[cfg(feature = "parse")]
fn pass(texts: &[String]) -> usize {
    texts
        .iter()
        .map(|t| grammar::parse_start(t).map_or(0, |tree| tree.node_count()))
        .sum()
}

fn ms(d: Duration) -> f64 {
    d.as_secs_f64() * 1e3
}

// read reads the inputs file.
fn read(path: &str) -> Vec<String> {
    let data = fs::read(path).expect("read the inputs");
    let mut texts = Vec::new();
    let mut at = 0;
    while at < data.len() {
        let nl = at + data[at..].iter().position(|&b| b == b'\n').unwrap();
        let n: usize = std::str::from_utf8(&data[at..nl]).unwrap().parse().unwrap();
        texts.push(String::from_utf8(data[nl + 1..nl + 1 + n].to_vec()).unwrap());
        at = nl + 1 + n + 1;
    }
    texts
}
