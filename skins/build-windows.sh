#!/usr/bin/env bash
# Cross-compile do sidecar p/ Windows x64 a partir de Linux:
# cargo-zigbuild (rustc target x86_64-pc-windows-gnu + zig cc como linker,
# headers/libs mingw-w64 embutidos no zig — mesmo zig do plugin/build.sh).
# Linker zig "puro" não basta: winapi/windows-sys pedem dlltool e import
# libs que o cargo-zigbuild gera/ajusta. Pré-requisitos:
#   rustup target add x86_64-pc-windows-gnu
#   cargo install cargo-zigbuild --locked
#   zig no PATH ou $ZIG apontando p/ o binário
set -euo pipefail
cd "$(dirname "$0")"

ZIG="${ZIG:-$HOME/workspace/tools/zig-x86_64-linux-0.17.1/zig}"
export RUSTUP_HOME="${RUSTUP_HOME:-$HOME/workspace/tools/rustup}"
export CARGO_HOME="${CARGO_HOME:-$HOME/workspace/tools/cargo}"
export PATH="$CARGO_HOME/bin:$(dirname "$ZIG"):$PATH"
# /tmp desta VM é pequeno (512M): builds grandes estouram com bus error no ld
export TMPDIR="${TMPDIR:-$PWD/.tmp}"
mkdir -p "$TMPDIR"

cargo zigbuild --release --target x86_64-pc-windows-gnu

OUT="target/x86_64-pc-windows-gnu/release/cs2clipei-skins.exe"
echo "OK: $OUT"
file "$OUT"
ls -lh "$OUT"
sha256sum "$OUT"
