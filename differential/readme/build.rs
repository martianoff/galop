// build.rs
use std::process::Command;

fn main() {
    let out = std::env::var("OUT_DIR").unwrap();
    println!("cargo:rerun-if-changed=Calc.g4");
    let status = Command::new("galop")
        .args([
            "-Dlanguage=Rust",
            "-visitor",
            "-Xexact-output-dir",
            "-o",
            &out,
            "Calc.g4",
        ])
        .status()
        .expect("galop runs");
    assert!(status.success(), "galop failed");
}
