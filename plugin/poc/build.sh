#!/usr/bin/env bash
# Build da PoC: DLL Windows x64 (PE32+) a partir de Linux, sem sudo.
# Toolchain: zig c++ (clang + headers/libs mingw-w64 embutidos no zig).
set -euo pipefail
cd "$(dirname "$0")"

ZIG="${ZIG:-$HOME/workspace/tools/zig-x86_64-linux-0.17.1/zig}"

"$ZIG" c++ \
    -target x86_64-windows-gnu \
    -std=c++17 \
    -O2 \
    -Wall -Wextra \
    -shared \
    -o cs2clipei_pov.dll \
    hello_plugin.cpp

echo "OK: $(pwd)/cs2clipei_pov.dll"
file cs2clipei_pov.dll
sha256sum cs2clipei_pov.dll
