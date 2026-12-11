# cs2-clipei — MVP detalhado

Base: análise estática do CS Chrono Beta 1.22.1 (`analysis/REPORT.md`).
Princípio: reconstruir o comportamento com bibliotecas abertas e código
próprio, sem copiar código/assets do original.

## 1. Objetivo do MVP

Um jogador importa uma demo `.dem` do CS2, escolhe um jogador, gera clips
das kills dele e recebe um MP4 pronto — sem conta, sem nuvem, tudo local
no Windows.

Frase de sucesso: "arrastei a demo, cliquei em gerar, saiu o vídeo das
minhas kills em 1080p60".

## 2. Escopo

### Dentro do MVP
- Importar `.dem` local (arrastar ou selecionar arquivo).
- Parse da demo: mapa, tick rate, jogadores (nome, SteamID, time),
  rounds, kills/mortes do jogador escolhido.
- Geração automática de sequências por kill e multi-kill, com janela
  configurável e merge de janelas sobrepostas.
- Render via HLAE + `mirv_streams` em reprodução de demo (sem plugin
  próprio), fila com progresso, cancelamento e logs.
- Encode FFmpeg 1080p60 H.264/AAC, clips separados ou vídeo único
  concatenado, pasta de saída configurável.
- Setup guiado: detectar CS2, HLAE e FFmpeg; baixar HLAE/FFmpeg oficiais
  sob demanda com hash fixado, se o usuário aprovar.
- Downloads de demo: Valve (share code) e FACEIT (API oficial com chave
  do usuário), entrando na mesma biblioteca das demos locais.

### Fora do MVP (depois, um por vez)
- Skin/agent/skybox changer (reescrita de demo), ReShade e cinematic.
- Conta, assinatura e telemetria (o MVP é local e sem conta).
- Plugin próprio dentro do CS2 (só se faltar sincronização no render).

## 3. Fluxo do usuário

1. **Biblioteca**: lista de demos importadas (mapa, data, placar, duração).
   Importar dispara o parse com progresso (jogadores → rounds → eventos).
2. **Demo**: escolhe o jogador-alvo; vê rounds e kills numa timeline.
3. **Sequências**: lista gerada automaticamente; pode ligar/desligar cada
   clip, ajustar janela (segundos antes/depois) e ver duração total
   estimada e espaço em disco estimado.
4. **Fila**: clica em renderizar; job entra na fila com progresso por
   etapa (preparar → gravar no CS2 → encodar), cancelar e abrir logs.
5. **Saída**: MP4(s) na pasta escolhida, nome previsível
   (`mapa_jogador_data.mp4` ou `..._clip-01.mp4`).

## 4. Arquitetura

```text
app/  UI Wails (Go + React + WebView2 do Windows)
  └─ bindings tipados
core/ Go (mesmo processo da UI; também utilizável por CLI nos spikes)
  ├─ demo:      demoinfocs-golang v6 → DemoSummary JSON
  ├─ sequences: regras puras e testáveis → []Sequence JSON
  ├─ render:    plano JSON + script de comandos HLAE/mirv, lança
  │             HLAE+CS2 em modo demo, acompanha progresso
  └─ encode:    FFmpeg por sequência + concat opcional
```

- Core sem dependência de UI: toda regra de negócio testável por CLI.
- UI só apresenta e dispara comandos; nenhum parse/render no renderer.
- Contratos JSON versionados para plano de render e persistência
  (`schemaVersion: 1`).

### Decisões recomendadas (comparação de linguagens/stack)
O gargalo do app é a renderização no CS2 + FFmpeg, não a linguagem do
core; o parse leva segundos. A escolha, portanto, pesa ecossistema de
parser, velocidade de desenvolvimento e tamanho do instalador:

- **Electron + React + core Go** (stack do original): UI mais madura,
  mas instalador de ~116 MB ou mais e dois runtimes para manter.
- **Tauri + Rust + React**: instalador de ~1–3 MB e parsers Rust existem
  (`awpy`, com datasets de kills/rounds; `source2-demo`, que também
  reescreve demos e ajudaria nos cosméticos futuros), mas o ecossistema
  é mais jovem que o `demoinfocs-golang` e o desenvolvimento em Rust é
  mais lento para este escopo.
- **Wails + Go + React** (recomendado): um único backend Go com o
  `demoinfocs-golang` (o parser mais maduro e mantido, usado pelo
  original), UI React no WebView2 que já vem no Windows 11 e instalador
  de poucos MB. Risco: Wails é menos maduro que Electron/Tauri; validar
  no spike de shell (diálogos de arquivo, arrastar-e-soltar, processos
  longos) e cair para Electron se ele falhar.
- **rust-anything**: ele analisa código existente para portar a Rust
  peça a peça; como ainda não há código do cs2-clipei, não há o que
  comparar com ele agora (um esqueleto vazio não gera sinal). Ele entra
  depois, se um módulo Go precisar virar Rust — por exemplo a
  reescrita de demo dos cosméticos.
- **Windows apenas** no MVP: CS2/HLAE são o alvo; core Go continua
  portável para testes.
- **HLAE/FFmpeg baixados sob demanda** das fontes oficiais, com versão e
  SHA-256 fixados, em vez de embutidos: instalador pequeno e licenças
  claras. O usuário aprova o download no setup.

## 5. Contratos de dados (rascunho)

```jsonc
// DemoSummary
{
  "schemaVersion": 1,
  "demoPath": "C:/.../match.dem",
  "map": "de_mirage",
  "tickRate": 64,
  "durationTicks": 210000,
  "players": [{ "steamId": "...", "name": "...", "team": "CT",
                "kills": 21, "deaths": 14 }],
  "rounds": [{ "number": 1, "startTick": 0, "endTick": 8200,
               "winner": "CT" }],
  "kills": [{ "tick": 12345, "attackerSteamId": "...",
              "victimSteamId": "...", "weapon": "ak47",
              "headshot": true, "round": 7 }]
}

// Sequence
{
  "id": "seq-001",
  "type": "multi-kill",          // kill | multi-kill | full-round
  "playerSteamId": "...",
  "startTick": 12000, "endTick": 14200,
  "events": [12345, 13100],      // ticks das kills incluídas
  "enabled": true
}

// RenderPlan (o que o core executa e loga)
{
  "schemaVersion": 1,
  "jobId": "...",
  "demoPath": "...", "sequences": ["seq-001"],
  "output": { "dir": "...", "mode": "single",   // single | separate
              "width": 1920, "height": 1080, "fps": 60,
              "videoCodec": "h264", "audioCodec": "aac" },
  "tools": { "cs2": "...", "hlae": "...", "ffmpeg": "..." }
}
```

## 6. Regras de sequência (padrões nossos, ajustáveis)

- **Kill**: janela de −5 s a +3 s em torno do tick da kill.
- **Multi-kill**: kills do mesmo jogador com até 8 s entre si viram uma
  sequência só, da primeira −5 s à última +3 s.
- **Merge**: janelas que se sobrepõem ou ficam a menos de 2 s uma da
  outra são fundidas.
- **Full-round** (opcional no MVP): round inteiro do jogador, do
  freeze-end ao fim do round.
- Limites: nenhuma sequência começa antes do tick 0 nem cruza o fim da
  demo; sequências são ordenadas por tick e sem duplicatas.

Estes números são ponto de partida nosso — os parâmetros exatos do
original não foram recuperados na análise — e devem ser ajustados com
uso real.

## 7. Render sem plugin próprio

- Core gera o script de comandos por sequência (`playdemo`,
  `demo_gototick`, `spec_player`, `mirv_streams record start/end`) e
  lança o CS2 via HLAE com flags de demo (`-insecure` apenas para
  reprodução de demo, com aviso claro na UI).
- Gravação quadro a quadro com `mirv_streams` (vídeo + áudio), arquivos
  temporários por sequência em pasta do job, removidos após o encode.
- Progresso: core acompanha arquivos gerados/processo e emite eventos
  para a UI; cancelamento mata o processo do CS2/HLAE do job.
- Risco conhecido: sincronização fina (gototick exato, prontidão de
  materiais) pode exigir o plugin próprio depois; o spike de render
  (etapa 2 abaixo) valida isso antes da UI.

## 8. Etapas e critérios de aceite

1. **Spike de parse** — core Go lê uma demo real sua e emite o
   DemoSummary. Aceite: mapa, jogadores, rounds e kills batem com o que
   o CS2 mostra; teste automatizado com demo de fixture.
2. **Spike de render** — sequência fixa gravada via HLAE manual/script.
   Aceite: MP4 1080p60 com a kill certa, áudio presente, tempo e disco
   medidos e registrados.
3. **Sequências** — regras da seção 6 com testes unitários (merge,
   multi-kill, limites). Aceite: mesma demo + mesmo jogador gera sempre
   as mesmas sequências.
4. **Fila + encode** — job completo demo → MP4 pela CLI do core.
   Aceite: progresso, cancelamento e logs funcionam; saída única e
   separada conferidas.
5. **UI** — biblioteca → demo → sequências → fila. Aceite: fluxo da
   seção 3 sem tocar em terminal; setup detecta CS2/HLAE/FFmpeg e
   explica o que falta.
6. **Downloads** — Valve (share code) e FACEIT (chave do usuário).
   Aceite: demo baixada aparece na biblioteca e segue o mesmo fluxo.
7. **Empacotamento** — instalador Windows assinado (ou, sem certificado
   no início, release no GitHub com hashes publicados). Aceite:
   instalação limpa numa máquina/VM sem ferramentas de dev.

## 9. Riscos e cuidados

- **Anti-cheat/ToS**: HLAE/hook só em reprodução de demo, nunca em
  partida; aviso explícito na UI e no README.
- **Versões**: CS2 e HLAE mudam; checar compatibilidade antes de
  renderizar e falhar com mensagem clara, não com vídeo quebrado.
- **Licenças**: demoinfocs (MIT), HLAE e FFmpeg com licenças próprias —
  baixar das fontes oficiais, creditar no app, não embutir assets do
  CS Chrono.
- **Disco**: frames temporários são grandes; estimar antes, limpar
  depois, nunca apagar nada fora da pasta do job.
- **Privacidade**: tudo local; nenhum dado sai da máquina no MVP.
