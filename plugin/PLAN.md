# Plugin POV do cs2-clipei — investigação e plano

Data: 2026-12-11. Decisão do Yan: "Quero o plugin próprio para POV perfeito".
Escopo desta etapa: investigação + plano + prova de compilação. Nada em `dist/`,
nada publicado. Uso restrito a reprodução de demo com `-insecure` via HLAE;
nunca partida ao vivo/servidor VAC.

## 1. Como o CS Chrono faz (evidência estática, sem copiar código)

Correção ao relatório anterior: são componentes separados dentro do CS2.

| Componente | Como entra |
|---|---|
| AfxHookSource2.dll (fork customizado do HLAE) | Injetado via HLAE customLoader (`-hookDllPath`), sempre |
| `pov_plugin.dll` ("Demo like POV") | Injetado via HLAE customLoader (2º `-hookDllPath`), opcional, **baixado sob demanda** (não vem no instalador) |
| ReShade `dxgi.dll` | Injetado via customLoader (3º `-hookDllPath`), opcional |
| `server.dll` (controle/WebSocket) | Instalado em `game/csgo/cschrono/` + `Game csgo/cschrono` no `gameinfo.gi` (com backup); shim que carrega o `server.dll` original |

- O POV é controlado pelo AfxHook forkado: comando `mirv_pov_plugin <0|1> [immediate]|status`,
  API `PovPlugin_GetApi` v5, máscaras implemented/ready por capacidade
  (core/HUD/radar reportadas separadamente). O core só liga e consulta readiness.
- Superfície de features (~40, ligáveis uma a uma): cvars, hud, radar, buyzone,
  round_damage, framestage, teamhealth, teamid, hud_target_highlight, voice
  (roteamento por time), damage_direction, hit/kill sound, deathcam/deathpanel,
  mvp_music, radio (texto e áudio), killreward, scoreboard, buymenu, etc.
  Ou seja: recria o estado de HUD/feedback de jogador local, muito além de
  esconder painel de espectador. Layouts Panorama citados: `hudlegend.xml`,
  `hudhealthammocenter.xml`.
- Camada de cvars que acompanha: `cl_showloadout`, `cl_radar_always_centered 1`,
  `cl_radar_square_when_spectating`, `cl_drawhud_force_radar`, `cl_radar_scale 0.4`,
  `mp_display_kill_assists`, `spec_show_xray`, `cl_drawhud`,
  `cl_draw_only_deathnotices`. (Parte já replicada no preset POV da v0.1.7.)
- **Desconhecido:** implementação interna do `pov_plugin.dll` (binário ausente do
  pacote). A granularidade sugere hooks/patches in-process por subsistema que
  fazem a HUD tratar o jogador observado como local. Não dá para confirmar sem o
  binário — e não vamos baixar/executar o módulo deles.

## 2. O que a documentação oficial permite

- **Não há API/ABI oficial do HLAE para plugin nativo de terceiro.** Há dois
  mecanismos de carregamento de DLL arbitrária: customLoader com múltiplos
  `-hookDllPath` (AfxHook primeiro, depois a nossa) e `mirv_loadlibrary`.
  É exatamente o caminho do CS Chrono para o pov_plugin.
- `mirv_script` (JS/boa): hooks de eventos/entidades (leitura), comandos próprios,
  spec lock. **Sem API de Panorama e sem primitiva de estado de observação** —
  POV completo só com script é improvável; serve para POV parcial.
- `mirv_panorama panelStyle panelId|panelClassName opacity=0`: só opacidade, só
  painéis de `hud.xml`, reaplicar a cada demo. Esconde, não cria HUD do jogador.
- Metamod:Source 2 / CounterStrikeSharp / hl2sdk-s2sdk: stack de **servidor**,
  exige editar `gameinfo.gi`, não alcança HUD Panorama do cliente. Descartado.
- Fork MIT do advancedfx é alternativa de longo prazo (reaproveita hooks que o
  HLAE já mantém por update), ao custo de rebase.

## 3. Prova de compilação (feita)

`plugin/poc/`: DLL Windows x64 compilada neste Linux com Zig 0.17.1 oficial
(SHA-256 conferido), `zig c++ -target x86_64-windows-gnu -shared`.
PE32+ DLL x86-64, 392.704 bytes, exports exatos `CreateInterface` e
`cs2clipei_pov_version`, imports só KERNEL32 + UCRT. Rebuild reproduzível.
Não foi carregada no CS2 (sem Windows aqui) — prova estática.

Limitação ABI: fronteira `extern "C"` é segura; interfaces virtuais simples
provavelmente funcionam; RTTI/exceções/STL do SDK e símbolos C++ do jogo
(tier0, decoração MSVC) são risco real com mingw. Plugin real contra SDK
Source 2 deve planejar build MSVC (CI Windows é a rota limpa) ou manter a
superfície em exports C + hooks/pattern scanning próprios.

## 4. Riscos e limites honestos

- **Quebra a cada atualização do CS2**: assinaturas/endereços/painéis mudam;
  manutenção recorrente é o custo real (o HLAE paga o mesmo). Fail-closed por
  versão: se a assinatura não casar, plugin se desliga e o app volta ao preset
  POV sem plugin, com aviso no log — nunca gravar errado em silêncio.
- **`-insecure` obrigatório**: só reprodução de demo. Manter avisos na UI;
  nunca conectar em servidor VAC com HLAE/plugin (risco de ban).
- **Assinatura/SmartScreen**: DLL não assinada junto de exe não assinado;
  antivírus pode implicar com injeção de DLL. Documentar no LEIA-ME.
- **Conflito de hooks** com o AfxHookSource2: superfície mínima, só o
  necessário para HUD/observação.
- POV "perfeito" estilo CS Chrono são ~40 subsistemas; o nosso alvo inicial é
  o núcleo visual (HUD vida/munição/loadout/radar + sumir espectador), não
  voz/rádio/buymenu. Escopo cresce só com demanda.

## 5. Plano de implementação (etapas com aceite)

1. **Carregar a PoC no CS2 do Yan** — ✅ VALIDADA em 2026-12-11 (v0.1.9):
   DLL carregou sem crash, log da Fila mostrou "Plugin POV: DLL carregou
   no CS2 ✔" e o clip saiu com áudio.
2. **Comando responde** — implementada na v0.2.0 (plugin 0.2.0): registro
   via ICvar (`VEngineCvar007` do tier0, `RegisterConCommand` com
   `ConCommandCreation_t` e callback de função C simples — layouts dos
   headers públicos do hl2sdk branch cs2; sem MSVC). Fail-closed:
   valida vtable no tier0 + `FindConCommand("echo")` antes de registrar.
   App consulta `cs2clipei_pov status` no tick 48 e confere a resposta
   no console.log. Aceite: "Plugin POV: comando cs2clipei_pov respondeu
   no console ✔" no job.log (aguardando teste do Yan).
3. **HUD troca (núcleo)** — investigar no cliente, com pattern scanning
   fail-closed, o estado que faz a HUD tratar o observado como local
   (observer target/modo + painéis Panorama de espectador). Começar pelo
   menor conjunto que some com os cartões/barras de espectador e mostra
   vida/colete/munição do jogador. Aceite: clip gravado com HUD de jogador,
   comparado lado a lado com o preset atual.
4. **Integração no batch** — app liga o plugin antes do primeiro record,
   desliga no fim, consulta readiness e registra no job.log; reaplicação por
   clip se necessário. Aceite: batch de N clips em sessão única com POV.
5. **Fallback sem plugin** — se a DLL não carregar/assinatura não casar,
   render segue com o preset POV atual e aviso claro. Aceite: simular falha
   e ver o render concluir sem plugin.
6. **Distribuição** — DLL empacotada junto do app (download/instalação pelo
   setup, hash conferido), release notes e LEIA-ME com avisos. Aceite:
   instalação limpa renderiza com POV sem passo manual.

Dependência externa provável na etapa 3: headers/assinaturas do cliente CS2
não são SDK público limpo; pode exigir build MSVC (CI Windows) se a fronteira
C não bastar. A etapa 2 mostrou que a fronteira C simples basta para o
registro de comando; decidir de novo na etapa 3 conforme o que a troca de
HUD exigir.
