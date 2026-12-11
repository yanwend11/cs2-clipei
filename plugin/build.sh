#!/usr/bin/env bash
# Build do plugin POV: DLL Windows x64 (PE32+) a partir de Linux.
# Toolchain: zig c++ (clang + headers/libs mingw-w64 embutidos no zig),
# mesmo caminho validado na PoC (plugin/poc/README.md).
# A DLL gerada vai para app/plugin/, onde o app a embute via go:embed.
set -euo pipefail
cd "$(dirname "$0")"

ZIG="${ZIG:-$HOME/workspace/tools/zig-x86_64-linux-0.17.1/zig}"
OUT="../app/plugin/cs2clipei_pov.dll"
mkdir -p "$(dirname "$OUT")"

"$ZIG" c++ \
    -target x86_64-windows-gnu \
    -std=c++17 \
    -O2 \
    -Wall -Wextra \
    -shared \
    -o "$OUT" \
    src/cs2clipei_pov.cpp

echo "OK: $OUT"
file "$OUT"
sha256sum "$OUT"
