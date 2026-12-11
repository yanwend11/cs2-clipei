# cs2-clipei

App local para gerar clips a partir de demos do Counter-Strike 2:
importar a demo, escolher o jogador, gerar os clips das kills e receber
o MP4 — sem conta, tudo na máquina do usuário.

## Estado atual

MVP em construção (ver [docs/MVP.md](docs/MVP.md)). Já funciona:

- `core/cmd/parse` — lê um `.dem` (Source 2) com
  [demoinfocs-golang](https://github.com/markus-wa/demoinfocs-golang) e
  emite um resumo JSON: mapa, tick rate, jogadores, rounds e kills.
- `core/cmd/sequences` — a partir do resumo e de um jogador, gera as
  sequências de clip (kill −5s/+3s, multi-kill agrupado, merge de
  janelas próximas), com regras testadas em `core/sequences`.

Próximas etapas: render via HLAE + `mirv_streams`, fila e encode com
FFmpeg, downloads de demo (Valve/FACEIT) e a UI (Wails + React).

## Uso (core)

```sh
cd core
go run ./cmd/parse caminho/para/demo.dem > demo-summary.json
go run ./cmd/sequences -summary demo-summary.json -player <nome|steamId>
go test ./...
```

## Aviso

Uso apenas em reprodução de demos. Ferramentas de renderização como o
HLAE não devem ser usadas em partidas.
