# PoC — DLL Windows x64 compilada neste ambiente Linux

Prova de viabilidade para o futuro plugin POV do cs2-clipei.
**Resultado: viável.** DLL PE32+ x86-64 compilada e verificada
estaticamente (não foi carregada no CS2 — não há Windows/Wine aqui).
Nada foi publicado e `dist/` não foi alterado.

## Toolchains encontrados / instalados

Inventário inicial (2026-12-11): nenhum cross-compiler Windows instalado
— sem `x86_64-w64-mingw32-g++`, `clang`, `zig`, `rustc`/`cargo`.
Só havia gcc/g++ 13.3 nativo (Linux) e Go 1.27.5.

Instalado **sem sudo**, de fonte oficial, em `~/workspace/tools/`:

- Zig **0.17.1** (clang 22.1.8 embutido; `zig c++` traz headers e
  import libs mingw-w64 + libc++)
- URL: `https://ziglang.org/download/0.17.1/zig-x86_64-linux-0.17.1.tar.xz`
  (54.711.036 bytes)
- SHA-256 conferido contra o índice oficial
  `https://ziglang.org/download/index.json`:
  `3581863e3cbcfd0fce0efc682ce7e9e93da96668a977791d356a26d2a7e9b17a` ✅
- Extração: `tar --no-same-owner -xJf zig-x86_64-linux-0.17.1.tar.xz`
  (sem `--no-same-owner` o tar reclama de ownership neste ambiente,
  mas extrai; ~407 MB em disco)

## Fonte e build

`hello_plugin.cpp`: `DllMain` mínimo + exports `extern "C"` no formato
de plugin Source 2 — `CreateInterface(const char*, int*)` devolvendo
objeto de interface abstrata para `"CS2CLIPEI_POV_001"` — e
`cs2clipei_pov_version()` retornando `"cs2clipei-pov-poc 0.0.1"`.
Sem dependência de SDK.

Comando exato (também em `build.sh`):

```sh
~/workspace/tools/zig-x86_64-linux-0.17.1/zig c++ \
    -target x86_64-windows-gnu \
    -std=c++17 -O2 -Wall -Wextra \
    -shared \
    -o cs2clipei_pov.dll \
    hello_plugin.cpp
```

- 1º build: 2m31s (compila libc++/runtime mingw para `~/.cache/zig`).
- Rebuild com cache: **0,35s** e **byte a byte idêntico** (build
  reprodutível; o campo Time/Date do PE é hash, não timestamp).
- Saídas: `cs2clipei_pov.dll`, `cs2clipei_pov.pdb` (2,3 MB, debug) e
  `hello_plugin.lib` (import lib gerada pelo linker).

## Verificação

```
$ file cs2clipei_pov.dll
cs2clipei_pov.dll: PE32+ executable (DLL) (GUI) x86-64, for MS Windows, 7 sections
$ ls -l cs2clipei_pov.dll        # 392.704 bytes
$ sha256sum cs2clipei_pov.dll
9ece23cec137aaae6613a8b73ba212cc5a4a2032ef2434d205ca84182103442e
```

Exports (`objdump -p`, exatamente 2, sem decoração de nome):

```
[Ordinal/Name Pointer] Table
	[   0] CreateInterface
	[   1] cs2clipei_pov_version
```

Imports: só DLLs de sistema — `KERNEL32.dll` e `api-ms-win-crt-*.dll`
(UCRT, presente no Windows 10/11). Nenhuma dependência de
`libstdc++`/`libc++`/`libgcc` (libc++ vai estática dentro da DLL —
é o que explica os 392 KB para um "hello"). Variante testada em
`/tmp` com `-s -fno-exceptions -fno-rtti`: 72.192 bytes, mesmos
exports (cada combinação nova de flags recompila o runtime ~2 min).

`readelf` não se aplica (PE não é ELF); a verificação foi com
`file` + `objdump -p/-h` (formato `pei-x86-64`, Magic `020b` PE32+,
`HIGH_ENTROPY_VA | DYNAMIC_BASE | NX_COMPAT`).

## Limitação principal: mingw (Itanium) × MSVC ABI

`-target x86_64-windows-gnu` gera código com **ABI C++ Itanium**
(clang + mingw-w64 + libc++), enquanto o CS2/Source 2 no Windows é
compilado com **MSVC (ABI Microsoft)**. Isso importa assim:

- **Não importa** para a fronteira C: `DllMain`, `CreateInterface` e
  `cs2clipei_pov_version` são `extern "C"`, nomes limpos, convenção
  de chamada x64 única. Carregar a DLL e chamar esses exports é o
  caminho normal.
- **Provavelmente funciona, sem garantia**, para interfaces virtuais
  simples (herança única, métodos virtuais puros, tipos simples):
  vptr no offset 0 e ordem dos slots coincidem nas duas ABIs. É o
  desenho clássico das interfaces Source.
- **Quebra / risco real**: RTTI e exceções cruzando a fronteira,
  herança múltipla/virtual (thunks/vbtables diferem), tipos STL ou
  do SDK por valor (layout de `CUtlVector` etc.), bitfields/packing,
  e **linkar símbolos C++ exportados** por DLLs do jogo (ex.:
  `tier0.dll`, que o `server.dll` do CS Chrono importa) — a
  decoração de nomes MSVC é incompatível com o mangling Itanium.
  Headers de SDK Source 2 também podem usar pragmas/intrínsecos MSVC
  que o clang-gnu não aceita. Não por acaso, o ecossistema
  (Metamod:Source, CounterStrikeSharp, Source2Mod) compila o build
  Windows com MSVC/VS2022 e reserva clang/gcc para o `.so` Linux;
  o Source2Mod ainda exige runtime MSVC estático casado com o SDK.

Probe empírica do caminho MSVC neste ambiente:

```
$ zig c++ -target x86_64-windows-msvc ... hello_plugin.cpp
error: unable to provide libc for target "x86_64-windows...-msvc"
info: zig can provide libc for related target x86_64-windows-gnu
```

O zig não embute CRT/SDK da Microsoft. Para ABI MSVC a partir do
Linux seria preciso `clang-cl` + `lld-link` + sysroot MSVC/SDK via
`xwin`/`msvc-wine` (download da Microsoft, exige aceitar a licença
dela, centenas de MB, não redistribuível — não feito aqui sem
autorização), ou então **CI Windows** (ex.: GitHub Actions
`windows-latest` + MSVC) ou **VS Build Tools no PC do Yan** —
essas duas são as rotas limpas para o plugin de produção.

## Recomendação

- **PoC / smoke test de loader e interface**: este caminho zig/mingw
  basta e já está pronto e rápido (0,35s com cache).
- **Plugin POV real contra headers/SDK Source 2**: planejar build
  MSVC (CI Windows é o mais simples), mantendo a fronteira em
  `extern "C"` + interfaces virtuais simples de qualquer forma.
  Se o plugin final só usar exports C, vtable simples, pattern
  scanning/hooks próprios (sem linkar C++ do jogo), o mingw pode
  até sustentar a produção — mas só teste dentro do CS2 no PC do
  Yan valida isso; aqui só houve verificação estática.
- DLL não assinada (como o exe atual): SmartScreen/antivírus podem
  reclamar; carregamento no CS2 segue exigindo o fluxo `-insecure`
  já usado com HLAE.
