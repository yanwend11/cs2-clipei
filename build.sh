#!/usr/bin/env bash
# Build oficial do cs2-clipei para Windows.
#
# NUNCA compile com `go build` puro: sem as build tags do Wails
# ("desktop production") o executável abre mostrando
# "Wails applications will not build without the correct build tags"
# e não funciona (foi o que quebrou a v0.1.7). Este script é o único
# caminho de build e verifica o resultado antes de entregar.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
APP="$ROOT/app"
DIST="$ROOT/dist"
GO="${GO:-go}"
VERSION="$(sed -n 's/.*"productVersion": *"\([^"]*\)".*/\1/p' "$APP/wails.json" | head -1)"
if [ -z "$VERSION" ]; then echo "ERRO: productVersion não encontrada em app/wails.json" >&2; exit 1; fi
OUT="$DIST/cs2-clipei-v$VERSION.exe"
ZIP="$DIST/cs2-clipei-v$VERSION-windows.zip"
MIN_SIZE=16500000

if [ ! -f "$APP/plugin/cs2clipei_pov.dll" ]; then
  echo "ERRO: app/plugin/cs2clipei_pov.dll ausente — gere com plugin/build.sh (requer zig) antes do build do app." >&2
  exit 1
fi

echo "==> Ícone (recurso Windows)"
if [ ! -f "$APP/build/windows/icon.ico" ]; then
  echo "ERRO: app/build/windows/icon.ico ausente — o executável sairia sem ícone." >&2
  exit 1
fi
(cd "$APP/tools/genicon" && "$GO" run . "$VERSION" "$APP/build/windows/icon.ico" "$APP/rsrc_windows_amd64.syso")

echo "==> Frontend"
(cd "$APP/frontend" && npm run build)

echo "==> Go (Windows, tags do Wails)"
mkdir -p "$DIST"
(cd "$APP" && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 "$GO" build \
  -tags "desktop production" \
  -ldflags "-s -w -H windowsgui" \
  -o "$OUT" .)

echo "==> Verificação anti-regressão"
size=$(stat -c%s "$OUT" 2>/dev/null || stat -f%z "$OUT")
echo "Tamanho: $size bytes"
if [ "$size" -lt "$MIN_SIZE" ]; then
  echo "ERRO: executável pequeno demais ($size < $MIN_SIZE) — build sem tags do Wails?" >&2
  exit 1
fi
if grep -a -q "will not build without the correct build tags" "$OUT"; then
  echo "ERRO: binário contém o stub de erro do Wails — faltaram as tags desktop/production." >&2
  exit 1
fi
if ! grep -a -q "frontend/dist/assets" "$OUT"; then
  echo "ERRO: frontend não embutido no binário." >&2
  exit 1
fi
if ! grep -a -q "\.rsrc" "$OUT"; then
  echo "ERRO: executável sem seção de recursos (.rsrc) — ícone não embutido." >&2
  exit 1
fi
echo "OK: $OUT ($size bytes, tags corretas, frontend e ícone embutidos)"
# Zip versionado da entrega: exe + LEIA-ME (pedido do Yan: versão no nome).
python3 - "$ZIP" "$OUT" "$DIST/LEIA-ME.md" <<'PYEOF'
import sys, zipfile, os
zip_path, exe, readme = sys.argv[1], sys.argv[2], sys.argv[3]
with zipfile.ZipFile(zip_path, "w", zipfile.ZIP_DEFLATED) as z:
    z.write(exe, os.path.basename(exe))
    if os.path.exists(readme):
        z.write(readme, "LEIA-ME.md")
print("OK:", zip_path)
PYEOF
