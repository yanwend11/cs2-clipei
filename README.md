# cs2-clipei

App local para gerar clips a partir de demos do Counter-Strike 2:
importar a demo, escolher o jogador, gerar os clips das kills e receber
o MP4 — sem conta, tudo na máquina do usuário. Windows, interface em
português (pt-BR).

## Estado atual

Primeira versão utilizável — v0.1.0 (ver [docs/MVP.md](docs/MVP.md) e
as notas de cada versão no [CHANGELOG.md](CHANGELOG.md)). Já funciona:

- **Biblioteca** — importar um `.dem` (Source 2) com parse real via
  [demoinfocs-golang](https://github.com/markus-wa/demoinfocs-golang):
  mapa, placar, rounds, jogadores e kills. Escolha do jogador, seleção
  de rounds específicos e filtros de mínimo de kills por round/clipe.
- **Clips automáticos** — sequências de kill (janela padrão −5s/+3s),
  multi-kill agrupado (kills até 8s de distância) e merge de janelas
  próximas; regras ajustáveis e testadas em `core/sequences`.
- **Render em sessão única** — todos os clips selecionados são gravados
  numa única abertura do CS2 via HLAE + `mirv_streams` (seek entre os
  clips sem fechar o jogo), com progresso por clip, cancelamento do
  lote, logs por job e opção de vídeo único concatenado ao final.
- **HUD do clipe** — presets POV (igual ao que o jogador via, sem os
  elementos de espectador), Limpa (só killfeed e mira) e Sem HUD, além
  de toggles de x-ray e killfeed.
- **Vídeo/qualidade** — resolução de 720p a 4K ou personalizada
  (largura × altura livres), modo de exibição do CS2 durante a gravação
  (tela cheia, janela ou janela sem bordas), FPS de gravação
  (30/60/120/240), níveis de qualidade e encoder por CPU (x264) ou GPU
  (NVENC/AMF/Quick Sync).
- **Setup guiado** — detecta o CS2 via Steam e baixa, só com o clique
  do usuário, HLAE e FFmpeg das fontes oficiais com SHA-256 conferido,
  instalados numa pasta própria do app, sem administrador.
- **Downloads de demo (Valve/FACEIT)** — ainda **em breve**; por
  enquanto, baixe a demo e importe o arquivo `.dem` na Biblioteca.

## Estrutura

- `core/` — núcleo em Go: parse de demo (`core/cmd/parse`) e geração
  de sequências (`core/cmd/sequences`, `core/sequences`), com testes.
- `app/` — aplicativo desktop [Wails](https://wails.io) (Go + React,
  WebView2 no Windows) que usa o `core`.
- `docs/MVP.md` — escopo e decisões do MVP.

## Desenvolvimento

Requer Go e Node.js. Para o núcleo:

```sh
cd core
go run ./cmd/parse caminho/para/demo.dem > demo-summary.json
go run ./cmd/sequences -summary demo-summary.json -player <nome|steamId>
go test ./...
```

Para o app (build para Windows):

```sh
cd app
go test ./...
wails build -platform windows/amd64
```

O executável gerado **não tem assinatura de código**, então o Windows
SmartScreen pode mostrar "O Windows protegeu o computador" na primeira
execução (Mais informações → Executar assim mesmo).

## Aviso importante

Uso apenas em **reprodução de demos**. O render abre o CS2 via HLAE em
modo `-insecure` somente para reproduzir a demo e gravar os clips.
Nunca entre em partida com o jogo aberto assim — HLAE é ferramenta de
criação de vídeo e pode causar banimento se usado em servidor
protegido por VAC.
