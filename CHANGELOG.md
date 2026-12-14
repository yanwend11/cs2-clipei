# Changelog

Todas as mudanças relevantes do cs2-clipei são documentadas aqui,
versão a versão: o que foi **adicionado** e o que foi **corrigido**.
O formato segue o [Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/)
e o versionamento é o [SemVer](https://semver.org/lang/pt-BR/).

## [0.46.0] - 2026-12-14

### Adicionado

- **Selos do kill feed**: o parse da demo agora guarda as flags de
  cada kill — varado (penetrou objeto), no scope, através da
  smoke, atacante cego e assist de flash, além do headshot que já
  existia. "No ar" entra como inferido do estado do atacante no
  tick da kill (não há flag oficial no evento) e aparece marcado
  com asterisco. Demos importadas antes desta versão mostram só
  headshot até serem reimportadas.

### Alterado

- **Momentos de kill redesenhado** (preview aprovado): kill feed
  compacto estilo CS2 — tempo, atacante + assist colados, ícone
  da arma, selos discretos e vítima logo depois, em faixa inteira
  com borda vermelha na kill do jogador selecionado. Só aparecem
  os rounds selecionados (sem round selecionado, a tela orienta a
  selecionar). O filtro "só do jogador" vale igual para a lista e
  para o radar, e assistência do jogador aparece com selo claro
  "assist seu", sem parecer kill de outro. Nome longo trunca com
  reticências numa linha só — a vítima nunca quebra para baixo.
  O radar fica alinhado à lista, perto e com os topos na mesma
  linha; em janela estreita o mapa vai para cima (largura
  limitada) e a lista para baixo, sem sumir.
- **Tema verde esmeralda no app inteiro** (preview aprovado):
  navegação em abas no topo, acento esmeralda nos tokens de cor,
  sem o laranja antigo vazando — inclusive intro, thumbnail,
  overlay de teclas e barra de progresso dos vídeos gerados.
  Azul/amarelo ficam só como cores CT/T do jogo (placar, radar e
  kill feed). Contraste do texto principal acima do AA.

## [0.45.1] - 2026-12-13

### Corrigido

- **Spam de "Troca de skin falhou" no multi-jogador**: o loadout
  inteiro era tentado em cada jogador, inclusive armas que ele
  não usa nos clipes selecionados e luva de outro modelo — cada
  uma virava uma linha de falha no log. Agora o loadout é cruzado
  com as armas que cada jogador usa nos clipes dele: só as
  relevantes são tentadas, e arma ausente/luva de outro modelo
  viram um resumo único por jogador ("Loadout: N aplicadas, M
  ignoradas"). Falha de verdade numa troca relevante continua
  erro claro por item. Na aba Skins, um lembrete: só entra a arma
  que aparece no clipe.

## [0.45.0] - 2026-12-13

### Adicionado

- **Seleção multi-jogador na Biblioteca**: trocar de jogador não
  apaga mais os clips/rounds marcados dos outros — cada jogador
  guarda a própria seleção, com selo "N clips" na lista e faixa
  de seleção com o total e a duração. "Renderizar selecionados"
  grava os clips de **todos os jogadores numa sessão só** do CS2,
  câmera travada no dono de cada clip (janelas sobrepostas
  incluídas, voltando no tempo da demo entre segmentos), arquivo
  e metadado com o nick certo, skins e input overlay aplicados
  por jogador. O vídeo único sai na ordem da seleção.
- **Sequência do compilado com nick**: na aba Compilação, o
  filmstrip e a lista de ordem mostram de quem é cada clip
  (nick · round · duração), para montar a sequência antes de
  gerar — arrastando ou com as setas em "Minha ordem", ou com a
  prévia em "Pela música", sem destruir a ordem manual.

## [0.44.1] - 2026-12-13

### Corrigido

- **Verificação de segurança da Cloudflare no download automático
  da FACEIT**: a janela do navegador dedicado podia cair na tela
  "Confirme que é humano" e o app não reconhecia a página,
  desistindo sem clicar. Agora a verificação é detectada, o
  fluxo pausa com a instrução na tela ("Confirme que é humano na
  janela do navegador — eu continuo sozinho depois") e espera a
  sala carregar de verdade antes da contagem e do clique, com
  prazo generoso e cancelável. Nada é contornado: quem confirma é
  você, na janela. A liberação fica salva no perfil dedicado do
  app, então nas próximas vezes tende a não pedir de novo. Se a
  verificação não for concluída, o fluxo manual ("Prefiro clicar
  eu mesmo") continua disponível. O navegador dedicado também
  passou a abrir sem flags extras de automação — só perfil
  isolado e porta local temporária.

## [0.44.0] - 2026-12-13

### Adicionado

- **Download automático da demo da FACEIT** (aba Downloads): ao
  clicar em "Baixar demo", o app abre o Microsoft Edge ou o Google
  Chrome instalado com um **perfil dedicado e isolado** (pasta
  própria do app — seu navegador pessoal não é tocado), entra na
  sala da partida, clica em **"Watch demo"** após uma contagem
  regressiva cancelável, baixa o arquivo compactado para uma pasta
  controlada pelo app mostrando o progresso em MB, descompacta,
  valida e importa para a Biblioteca sozinho. Sem extensão de
  navegador. Na primeira vez você faz login na janela que abre — a
  sessão fica salva só nesse perfil, sua senha nunca passa pelo
  app e, se aparecer CAPTCHA/2FA, você resolve na janela e o app
  continua (nada é contornado). A porta de depuração é local e
  temporária e o navegador fecha ao terminar. Se algo falhar
  (botão mudou, navegador ausente), o fluxo manual anterior
  continua disponível no botão "Prefiro clicar eu mesmo" e a URL
  assinada colada também. Aviso honesto: os Termos da FACEIT
  proíbem scripts automatizados na letra, embora ferramentas que
  clicam pelo usuário sejam toleradas na prática há anos — o uso
  é por conta do usuário; a Downloads API oficial aprovada segue
  sendo o caminho 100% suportado.

## [0.43.0] - 2026-12-13

### Melhorado

- **Download de demo da FACEIT com um único clique manual**
  (aba Downloads): ao clicar em "Baixar demo", a sala da partida
  abre no navegador e a tela mostra os 3 passos — sala aberta,
  seu clique em "Watch demo" e a importação automática — com
  botão para reabrir a sala sem perder a espera. O app agora
  monitora a pasta escolhida **e** a Downloads padrão do sistema,
  acompanha o arquivo parcial do navegador
  (.crdownload/.part) mostrando quantos MB já chegaram e, ao
  terminar, descompacta, valida e importa para a Biblioteca
  sozinho, como antes. Se nada aparecer em 15 min, a mensagem
  aponta as causas prováveis (login, CAPTCHA esperando, navegador
  perguntando onde salvar).
- **Por que o clique em "Watch demo" não é automatizado:** os
  Termos da FACEIT proíbem scripts automatizados interagindo com
  o site; automatizar o clique (navegador embutido, CDP ou
  extensão) colocaria a conta do usuário em risco e ainda
  esbarraria em CAPTCHA. O download em 1 clique de verdade vem
  com a Downloads API oficial aprovada — texto de aplicação em
  `docs/FACEIT-DOWNLOADS-API.md`.

## [0.42.0] - 2026-12-12

### Adicionado

- **Três novos estilos de intro da compilação** (aba Compilação →
  Intro, ao lado de Clássica/Minimalista/Impacto, escolhidos dos
  previews): **Neon** — título em contorno luminoso com glow
  acendendo como letreiro (flicker curto) sobre o gameplay
  desfocado e escurecido, brilho pulsando nas batidas da música;
  **Cinematográfico** — barras de letterbox que fecham, seguram
  com título espaçado e grão de filme, e abrem revelando o clip;
  **Tipografia** — o clip roda dentro das letras em duotone
  laranja sobre fundo quase preto e, no fim, as letras crescem
  enquanto o fundo some e o vídeo toma a tela. Os três duram os
  mesmos ~3,4 s sobre o primeiro clip, sem tela preta e sem
  deslocar a sincronia com a música; o título preserva a caixa
  digitada. O tratamento do gameplay (desfoque/grão/duotone) é
  uma camada FFmpeg só dos primeiros segundos, com fade nas
  pontas. Provado com frames compostos sobre gameplay real e
  sintético FFmpeg por estilo; o visual final é a confirmação no
  seu PC.

## [0.41.2] - 2026-12-12

### Corrigido

- **Lista "+ Adicionar arma" branca e ilegível** (Configurações →
  Skins): o seletor nativo abria a lista do Windows, branca no
  tema escuro, com as armas quase invisíveis. Agora é um dropdown
  próprio do app — fundo escuro, texto claro, destaque laranja,
  busca para filtrar as armas, teclado (setas, Enter, Esc) e
  fecha ao clicar fora. A auditoria achou outros 4 seletores
  nativos com o mesmo problema (round nos Momentos de kill,
  visibilidade do YouTube e os dois filtros de mínimo de kills)
  e todos viraram o mesmo dropdown; não sobrou nenhum seletor
  nativo no app. Nenhuma funcionalidade removida. Provado em QA
  headless em 900/1280/1600 px: painel escuro legível, busca
  filtrando, Esc e clique fora fechando, setas + Enter
  adicionando a arma, sem rolagem horizontal.

## [0.41.1] - 2026-12-12

### Corrigido

- **Barra de wear trocando de skin ao arrastar** (Configurações →
  Skins): cada tick do slider movia o slot editado para o fim da
  lista de skins e, sem seleção fixada, a tela pulava para outra
  skin — parecia que a skin mudava insanamente durante o arraste.
  Editar um slot agora preserva a posição dele, e o wear tem
  estado local durante o arraste: número e condição atualizam na
  hora, a imagem fica estável e o valor só sobe para as
  configurações ao soltar a barra (ou após 300 ms parado). Sem
  requisição por tick. Provado em QA headless simulando o arraste
  com duas skins: 20 ticks, título e imagem estáveis, valor final
  correto.

## [0.41.0] - 2026-12-12

### Adicionado

- **Stickers e charm nas armas** (Configurações → Skins): cada
  arma ganha 5 slots visuais de sticker (com wear) e 1 slot de
  charm (com pattern), com busca e imagem do catálogo público
  (ByMykel/CSGO-API, baixado em runtime com cache). Vale junto
  com a troca de skin ou sozinho, sem trocar o finish: tudo é
  aplicado na mesma cópia temporária da demo, e a original nunca
  é tocada. Charm troca mantendo a posição que já está na demo;
  adicionar charm novo usa posição padrão conhecida só em
  Glock-18, AK-47, AWP, M4A4, M4A1-S e USP-S (colhida de
  exemplos reais) — nas outras armas, se a arma não tem charm na
  demo, ele é pulado e o log avisa (os stickers seguem). Sem
  rotação/offset de sticker e sem agentes nesta versão. Provado
  na leitura da demo reescrita (trocar/adicionar sticker, trocar
  charm mantendo a posição, adicionar charm, isolamento dos
  outros jogadores); o visual dentro do CS2 ainda é a
  confirmação no PC do usuário.
- **Aba Skins redesenhada — direção C "Foco na arma"**: lista de
  slots à esquerda (arma/faca/luva, com ponto de troca escolhida)
  e a skin grande à direita, wear em slider com as faixas
  Factory New → Battle-Scarred, seed com Sortear, busca/grade do
  catálogo e limpar slot — sem perder nenhuma função.

## [0.40.0] - 2026-12-12

### Corrigido

- **Biblioteca gerando "-editado.mp4" com a música da Compilação**
  (reportado pelo Yan): a música escolhida na aba Compilação mora
  no mesmo campo que ligava a antiga edição automática por clip,
  então todo render da Biblioteca criava um segundo MP4 com a
  música, sem ele pedir. A música não liga mais edição por clip:
  render da Biblioteca gera só o clip, e música só entra quando
  ele gera a compilação na aba Compilação. Regressão testada.
- **Troca de skins falhando com "nenhum campo trocado"** (AK-47 |
  Fire Serpent e luvas na demo de Cache): campo igual à baseline
  da classe não vem nos updates da instância, e o sidecar só
  substituía campos presentes. Agora ele faz pré-scan do item
  (existência + paints antigos para a baseline) e força os campos
  do finish na cópia da demo, como já fazia na troca de faca.
  Provado na demo de referência: AK paint 801 → 180 (160 campos,
  verificado no parse da cópia) e luva do modelo certo trocando
  (228 campos). Se o modelo de luva escolhido não é o usado na
  demo, o erro agora diz qual luva o jogador usa naquela partida
  — a troca de luva continua sendo só finish do mesmo modelo,
  sem prometer troca de modelo.

## [0.39.0] - 2026-12-12

### Corrigido

- **POV do inimigo refeito do jeito certo** (correção do Yan à
  v0.38.0): nada de segunda passagem — o CS2 abre **uma vez só**
  e o plano da sessão já inclui, logo depois de cada clip, os
  segmentos de POV das vítimas com os ticks certos, trocando a
  câmera para quem morreu na sequência e voltando no tempo da
  demo entre segmentos. Cada segmento tem a própria cfg
  encadeada (`mirv_cmd clear` + `exec` do próximo momento),
  para nenhum comando agendado antigo redisparar nos ticks
  revisitados. E em multi-kill agora entra o POV de **todas as
  vítimas, na ordem das kills** — não só a última. Na demo de
  referência: 26 clips, 32 replays de vítima (7 clips
  multi-kill), 58 segmentos numa sessão; o clip de suicídio
  segue sem replay, com o motivo no log. Replay que falhar
  nunca perde o clip principal. O botão continua desligado por
  padrão em Configurações → Vídeo e HUD.

## [0.38.0] - 2026-12-12

### Adicionado

- **POV do inimigo após a kill** (Configurações → Vídeo e HUD,
  desligado por padrão), ideia do Yan: com o botão ligado, cada
  clip ganha no fim um replay curto do ponto de vista de quem
  morreu — 2,5 s antes da morte + 1 s depois, câmera na vítima,
  mesma HUD do clip — emendado com transição whip de 0,3 s, sem
  tela preta. Em multi-kill o replay é da última vítima (a que
  fecha a jogada). Suicídio/world e vítima sem entityId na demo
  ficam sem replay, com o motivo no log. Como o replay acontece
  nos mesmos ticks do clip (só muda a câmera), ele é gravado
  numa **segunda passagem automática do CS2** na mesma
  renderização — o jogo abre uma vez a mais (~30–60 s) e grava
  ~3,5 s por clip; ninguém precisa clicar nada. Se essa
  passagem falhar, os clips principais ficam intactos, sem o
  replay.

## [0.37.1] - 2026-12-12

### Corrigido

- **Input overlay atrasado**: as teclas acendiam 0–40 ms depois do
  input (1–2 frames a 60 fps, até ~10 frames a 240 fps) e estados
  de 1 frame podiam sumir do vídeo. A causa não era a leitura da
  demo — conferido na demo de referência, o clique do mouse cai no
  tick exato do tiro — e sim a composição: a lista de imagens do
  overlay não declarava o fps, o FFmpeg assumia 25 fps e
  quantizava os tempos dos estados numa grade de 40 ms. Agora cada
  estado entra no fps do clip e a tecla troca no frame certo
  (provado com QA de frames: flash de 1 frame aparece no frame
  exato). O ajuste **Atraso** das configurações também passou a
  valer em ms de verdade (antes era truncado para tick inteiro e
  passos de 10 ms quase não mudavam nada); positivo adianta as
  teclas, negativo atrasa. **Quem tinha compensado o atraso nesse
  ajuste deve voltar para 0 ms.**

## [0.37.0] - 2026-12-12

### Adicionado

- **Preset YouTube (1440p)** em Configurações → Vídeo e HUD, a
  pedido do Yan (qualidade ruim no YouTube mesmo depois de
  processado): saída 2560×1440 com upscale lanczos, 60 fps e
  qualidade Alta. O YouTube re-encoda tudo e classifica pela
  altura — em 1080p costuma entregar avc1 de bitrate baixo; em
  1440p, VP9 com bitrate bem maior. O upscale não inventa
  detalhe da fonte 1280×960; quem melhora é o re-encode.
  Arquivo e tempo de render sobem (~+27% de tamanho medidos
  num clip real de 15 s a CRF 18: 26 MB em 1080p → 33 MB em
  1440p, ambos com barras).

### Corrigido

- **Tags de cor BT.709** em todos os encodes (gravação,
  compilação, overlay): o MP4 saía sem tags e podia ser
  interpretado como BT.601, lavando a imagem. Keyframe a cada
  2 s e profile High (x264/NVENC), como o YouTube recomenda
  para upload.
- **Compilação escala com lanczos** (era bicubic, o padrão do
  FFmpeg), igual à gravação, e a saída é sempre yuv420p: com
  transição blur o grafo promovia para yuv444p e o vídeo saía
  em High 4:4:4, de compatibilidade pior.

## [0.36.0] - 2026-12-12

### Adicionado

- **Senha de abertura**, a pedido do Yan: ao abrir, o programa
  pede uma senha antes de mostrar biblioteca e configurações —
  senha fixa definida por ele para passar aos amigos que vão
  testar o beta. A senha em si **não está no código nem neste
  repositório**: só o hash PBKDF2-HMAC-SHA256 com salt,
  comparado em tempo constante, e sem dica na tela. Em
  Configurações → **Senha** dá para bloquear na hora; trocar a
  senha é lançar uma versão nova. É uma **trava local simples**
  contra acesso casual, não segurança forte: quem tem o
  executável consegue contornar (e o hash pode ser atacado
  offline). Settings existentes não mudam.

## [0.35.0] - 2026-12-12

### Publicação

- **Primeira release pública (beta)**: licença MIT, guia de
  instalação para novos usuários e download pela página de
  Releases do GitHub.

### Removido

- **ReShade (experimental)** (Configurações → Efeitos visuais),
  a pedido do Yan: saiu o card com o toggle e o seletor de
  preset `.ini`, o download pinado/hash-verificado do ReShade
  oficial + addon `ReShade_advancedfx` no setup, a injeção como
  DLL adicional na sessão de gravação e a linha do ReShade na
  lista de ferramentas do Setup. A pasta `tools/reshade` já
  baixada em instalações anteriores não é mais usada (pode ser
  apagada à mão, sem efeito).
- **Plugin POV próprio** (Configurações → Vídeo e HUD →
  Avançado e experimental), a pedido do Yan: saiu o toggle, a
  DLL própria embutida no executável (que desde a v0.2.3 só
  carregava e logava, em modo seguro, sem mudar a HUD) e a
  injeção como segundo `-hookDllPath`. O **POV real
  (mirv_pov)** — o que de fato troca a HUD — continua intacto,
  com o mesmo download pinado e o mesmo comportamento.
- **Settings antigos não quebram**: `povPlugin`, `reshade` e
  `reshadePresetPath` num `settings.json` de versão anterior
  são ignorados ao carregar e somem na próxima gravação; todo
  o resto das configurações é preservado (coberto por teste).
  Nenhuma outra funcionalidade foi removida e nenhum padrão
  mudou.

## [0.34.0] - 2026-12-12

### Alterado

- **Aba Compilação reconstruída visual** (preview aprovado pelo
  Yan): título e duração total em destaque com filmstrip dos clips
  selecionados, preset de edição/intro/transição em miniaturas
  clicáveis, flash na kill com prévia do brilho, ducking e cartão
  de mapa/round em toggles, música com **forma de onda real** da
  análise (peaks), BPM grande e marcador do drop, ordem dos clips
  com motivo de cada posição e barra de ação com resumo das
  escolhas. Zero parágrafo explicativo — título + "?" com tooltip.
  Nenhuma funcionalidade removida e nenhum padrão alterado; o
  formato continua só 16:9.

## [0.33.0] - 2026-12-12

### Adicionado

- **Ordem dos clips pela música** (Compilação → Ordem dos clips →
  **Pela música**): o app reorganiza a sequência de acordo com a
  energia da faixa — melhor jogada no drop, clips fortes nas
  seções de energia alta, respiro nas partes calmas, abertura com
  gancho e fechamento forte. A prévia mostra a nova ordem com o
  motivo de cada posição antes de gerar, e a **ordem manual nunca
  é destruída** (voltar para "Minha ordem" restaura o que você
  montou). A análise da música agora também devolve a forma de
  onda (energia normalizada), base da reorganização e da futura
  tela visual da Compilação.
- **Flash na kill com intensidade** (Desligado / Suave / Padrão /
  Forte): brilho com envelope suave de ~220 ms centrado no tiro,
  com saturação acompanhando — perceptível e bonito, no lugar do
  corte seco de brilho de ~70 ms.

### Removido

- **Speed ramp antes da kill**: testado e rejeitado pelo Yan. A
  opção saiu da tela e qualquer configuração antiga com ele ligado
  é forçada a desligado — os clips tocam sempre a 1x.

## [0.32.0] - 2026-12-12

### Alterado

- **Visual novo — calmo e espaçoso, com destaques táteis**
  (direção aprovada pelo Yan a partir de previews inspirados nas
  bibliotecas Arc/uiarc + Transitions.dev, com pitadas de
  Kobra/Bencho): navegação principal e sub-abas de
  Configurações em pílula com o item ativo em laranja, superfícies
  macias com cantos maiores, mais respiro, títulos maiores e
  transições contidas (respeitando `prefers-reduced-motion`).
  Os destaques ganham energia: placar da partida bem maior,
  botão principal chunky com sombra dura e resposta ao clique, e
  seleção de rounds tátil. CSS próprio — sem Tailwind, sem
  componente de terceiros e sem migrar a stack; identidade
  preto/laranja mantida. **Só a camada visual**: nenhuma
  funcionalidade removida, nenhum padrão alterado e nenhuma
  migração de configurações — voltar ao executável da versão
  anterior lê as mesmas configurações.

## [0.31.0] - 2026-12-12

### Adicionado

- **Cores de céu** (Configurações → Efeitos visuais → Clima e
  cor → Céu), desligado por padrão: presets **Pôr do sol**,
  **Amanhecer**, **Noite**, **Tempestade**, **Roxo** e **Sem
  nuvens**, via `mirv_sky color`/`mirv_sky clouds color`/
  `mirv_sky clouds draw` do HLAE oficial (sintaxe conferida no
  fonte do AfxHookSource2). Vale nos dois modos (HLAE oficial e
  mirv_pov), reaplicado na preparação e no início de cada clip,
  sem custo de render. Skybox customizado (`mirv_sky material`)
  continua fora.
- **ReShade (experimental)** (Configurações → Efeitos visuais),
  desligado por padrão: aplica o **preset .ini do usuário** na
  gravação. O setup baixa o ReShade 6.8.0 oficial (build full
  add-on support, do reshade.me) e o addon **ReShade_advancedfx
  1.4.1** do advancedfx (conecta o ReShade à gravação do HLAE),
  com versão e SHA-256 pinados e conferidos, numa pasta
  separada (`tools/reshade`) — nada embutido/redistribuído e
  nenhum arquivo na pasta do CS2. A DLL entra como
  `-hookDllPath` adicional só na sessão de gravação de demo
  (`-insecure`); os shaders são procurados na pasta do preset
  (ou em `reshade-shaders` ao lado dele). Se algo falhar
  (preset ausente, download/hash, config), o render segue
  **sem** ReShade e o log avisa; o `ReShade.log` da sessão vai
  para o `job.log` como evidência. Experimental de verdade:
  pode quebrar em updates do CS2/HLAE/ReShade — desligar volta
  ao caminho padrão idêntico.

## [0.30.0] - 2026-12-12

### Adicionado

- **Miniatura automática da compilação**: ao terminar de gerar o
  fragmovie, o app salva um PNG 1280×720 ao lado do MP4
  (`<video>-miniatura.png`), no padrão da miniatura do README —
  frame da **melhor kill** (multi-kill, headshot e arma pesam na
  escolha pelo metadado dos clips; sem metadado, frame
  representativo do clip mais longo), tipografia grande com
  barra laranja (destaque tipo ACE/4K/AWP HEADSHOT + jogador),
  logo do app e play laranja. Falha na miniatura não derruba a
  compilação: o log avisa e o vídeo sai sem ela.
- **Título e descrição automáticos no upload do YouTube**:
  gerados dos dados reais da partida guardados nos clips —
  mapa, placar final do seu time, seu K/D/A e a melhor jogada
  (ex.: "jogador 4K no Mirage (13–9) | Fragmovie CS2") — e
  pré-preenchidos no formulário, editáveis antes de enviar.
  Clip antigo sem esses dados contribui só com o que o nome do
  arquivo entrega; placar/K-D nunca são inventados. A
  visibilidade continua **privada por padrão**.
- **Miniatura enviada junto no upload** (prévia na tela, dá para
  desligar): aplicada via `thumbnails.set` da API oficial com o
  mesmo escopo já concedido — não precisa reconectar a conta.
  Se o YouTube recusar (ex.: canal sem verificação para
  miniatura personalizada), o vídeo sobe mesmo assim e o PNG
  fica ao lado do MP4 para aplicar manualmente no Studio. PNG
  acima de 2 MB (teto da API) é convertido para JPEG só no
  envio.
- O metadado de cada clip renderizado agora guarda também o
  placar final e o K/D/A do jogador na demo (campos opcionais;
  clips antigos continuam válidos).

## [0.29.0] - 2026-12-12

### Adicionado

- **Fragmovie etapa 2** (aba Compilação), tudo desenhado em Go
  (PNGs com alpha) — nenhum texto básico do FFmpeg:
  - **Três estilos de intro** selecionáveis: **Clássica** (a da
    v0.26.0, padrão, sem mudança), **Minimalista** (centrada:
    logo pequeno, título com tracking largo, linha laranja fina,
    subtítulo) e **Impacto** (título gigante inclinado com sombra
    laranja deslocada, kicker sobre placa laranja e faixa
    diagonal). Título comprido agora encolhe para caber em vez de
    cortar na borda.
  - **Transições whip e zoom** entre clips, além de corte/fade/
    blur: whip é um chicote rápido (direção alternada, até
    0,35 s) com blur de movimento só durante a junção; zoom entra
    com zoom no próximo clip. As duas participam da sincronização
    — o corte continua quantizado na batida.
  - **Speed ramp antes da kill** no preset Fragmovie (ligado por
    padrão, desligável): desacelera para 0,6x nos 0,9 s antes da
    kill âncora e volta a 1x exatamente no tiro. O tempo extra é
    compensado cortando o mesmo tanto do início do clip, então a
    kill, o corte e o drop continuam na batida e a duração total
    não muda. O áudio do jogo acompanha só nessa janela com pitch
    preservado (`atempo`); a música é outra trilha e não
    desacelera. Só entra em clip com metadado exato e margem
    pré-kill suficiente (âncora aproximada pelo pico de áudio não
    desacelera no instante errado); a janela encolhe se a margem
    for curta e o log diz em quantos clips pegou.
  - **Cartão de mapa/round por clip** (ligado por padrão nos
    presets Limpo/Fragmovie, desligável): lower-third desenhado
    no início de cada clip — placa escura inclinada, barra
    laranja, nome do mapa e "ROUND N · N KILLS" do metadado. No
    primeiro clip ele entra depois da intro para não brigar com
    ela. Clip sem metadado mostra só o que o nome do arquivo
    entrega (mapa/round); sem nem isso, não mostra cartão —
    nunca inventa dado.

### Corrigido

- **Plano sem batida com `TrimEnd` zerado**: nos presets
  Limpo/Fragmovie sem música ou sem batida confiável, o plano
  neutro deixava o fim do trecho em 0 e o filtro gerava
  `trim=end=0`. Agora o trecho vai até o fim do clip (com teste
  de regressão).

## [0.28.0] - 2026-12-11

### Alterado

- **Configurações → Vídeo e HUD e Efeitos visuais redesenhadas**
  (preview aprovado pelo Yan): presets no topo (Meu padrão /
  Qualidade máxima / Leve; Meu padrão / Cinema / Competitivo
  limpo / Tudo desligado), cards em grade sem parágrafos
  explicativos (o "?" de cada card guarda os detalhes e os textos
  longos foram para o bloco recolhido), resoluções em chips com a
  personalizada atrás do chip, FPS/qualidade/encoder/exibição em
  controles segmentados, enquadramento/HUD/viewmodel/clima/
  correção de cor em miniaturas clicáveis desenhadas no app, cores
  do killfeed em swatches com prévia ao vivo (smoke/trilha/x-ray
  seguem o preset combinado do backend, em chips de par de cores),
  FOV com slider, arco de campo de visão e número grande (90 =
  padrão do jogo), toggles no lugar de sim/não e avançado/
  experimental recolhido no fim (voz no POV, plugin POV próprio,
  motion blur, limpeza de câmera). Nenhuma opção removida, nenhum
  padrão alterado e settings salvos preservados — é só a camada
  visual sobre os mesmos campos.

## [0.27.0] - 2026-12-11

### Corrigido

- **Intro da compilação sem texto básico duplicado.** Com o preset
  de edição desligado (padrão antigo) e o texto/cartões da v0.20
  ligados, o começo do vídeo saía com o título em texto branco
  básico duplicado (cartão + texto pontual), sem a intro desenhada
  da v0.26.0. O caminho antigo foi removido de vez: não existe
  mais texto/cartão básico em nenhum preset, settings/pedidos
  antigos são neutralizados na migração, o preset **Fragmovie**
  virou o padrão (desligado explícito continua respeitado) e, se a
  geração da intro desenhada falhar, o log avisa e a compilação
  sai sem intro — nunca com texto básico.

### Adicionado

- **Qualidade gráfica alta só na gravação** (Configurações →
  Vídeo e HUD, padrão Alta): sombras/textura/shader/partículas/AO
  no máximo, MSAA 8x, anisotrópico 16x, HDR qualidade e FSR
  desligado, aplicados via `cs2_video.txt` semeado apenas na
  pasta isolada da sessão (`USRLOCALCSGO` +
  `-afxDisableSteamStorage`). As configurações pessoais do CS2
  para jogar não são tocadas. Opção "Como está" desliga o preset.
  As opções de Vídeo Avançado do CS2 não são convars de console,
  por isso o preset entra pelo arquivo isolado lido na abertura
  do jogo, não por comandos inventados.
- **Sobre com a versão atual** do app, slogan, crédito e links
  (GitHub/YouTube). As capturas de tela e a gravação de tela
  durante a renderização foram para a nova sub-aba **Opções do
  desenvolvedor**.

### Removido

- **Aba de vídeo curto/vertical** (Edição automática 9:16):
  removida da interface e desativada na migração de settings
  antigos (vertical/intro/outro/textos de kill/barra de progresso
  não geram mais arquivo adicional). A música configurada
  continua valendo para a Compilação.

## [0.26.0] - 2026-12-11

### Adicionado

- **Edição fragmovie na compilação (etapa 1)** — preset novo na aba
  Compilação, desligado por padrão (desligado = comportamento de
  antes, travado por teste):
  - **Limpo:** intro animada sobreposta aos primeiros segundos do
    primeiro clip (logo, kicker, título grande com blur de entrada
    que resolve, barra laranja, scrim em gradiente — sequência de
    PNGs desenhada em Go com a fonte bold/black do sistema, nada de
    texto básico do FFmpeg) + cortes.
  - **Fragmovie:** tudo do Limpo mais sincronização com a música.
    A batida é detectada em Go puro (FFmpeg decodifica a música;
    fluxo espectral com peso nos graves, autocorrelação para o BPM,
    programação dinâmica para a grade, detecção do drop), sem
    download nem dependência nova. A kill principal de cada clip é
    alinhada a uma batida forte ajustando o trim da margem pré-kill
    em até ±0,5 s, os cortes entre clips caem na batida, o drop da
    música é posicionado na melhor jogada deslocando o início da
    faixa, e um flash curto marca a kill sincronizada. Botão
    "Analisar batida" mostra BPM/drop detectados; BPM e offset
    manuais corrigem a grade se a detecção errar. Sem batida
    confiável, degrada para intro + cortes com aviso no log.
  - **Metadado de kills por clip:** ao renderizar, o app grava
    `<clip>.cs2clipei.json` ao lado do MP4 (mapa, jogador, round,
    kills com offset exato em segundos vindo dos ticks da demo) —
    é o que permite sincronizar a kill ao frame. Clips antigos sem
    metadado entram com âncora aproximada pelo pico de áudio
    (avisado no log) ou só com corte na batida; a listagem mostra o
    selo "sincronizável" nos clips com metadado.
  - Ducking, loudnorm, transições e upload ao YouTube continuam os
    mesmos. Speed ramp pré-kill ficou para uma etapa seguinte.

## [0.25.0] - 2026-12-11

### Corrigido

- **Resolução de gravação separada da resolução de saída do vídeo.**
  Antes havia uma resolução só (`width`/`height`), que era ao mesmo
  tempo o `-w`/`-h` de abertura do CS2, o tamanho da gravação do
  HLAE e o do MP4 final, sem escala no encode. Quem joga em
  1280×960 (4:3) e configurava isso achando que era só a resolução
  do jogo recebia clips 1280×960 — e o YouTube, que classifica o
  vídeo pela altura, entregava no máximo 720p. Agora
  Configurações → Vídeo e HUD tem os dois campos, com explicação
  na tela: **gravação** (como o CS2 abre para gravar, pode ser a
  que o jogador usa) e **saída** (mesma da gravação, 1920×1080,
  2560×1440 ou 3840×2160), com upscale lanczos aplicado já no
  encode da gravação (um encode só). Quando os formatos diferem
  (4:3 → 16:9), o **enquadramento** é à escolha: barras laterais
  (padrão, sem distorcer nem cortar), esticar para 16:9 (estilo
  stretched) ou crop (preenche cortando topo/base). A compilação
  16:9 e o input overlay acompanham a resolução de saída.
  Migração: settings antigos gravando abaixo de 1080 de altura
  passam a sair em 1920×1080 automaticamente (visível e editável
  na tela); quem já gravava em 1080+ fica com saída igual à
  gravação, sem mudança.

## [0.24.0] - 2026-12-11

### Adicionado

- **Logo oficial do app** (play laranja fundido com a mira, em fundo
  quase preto — opção escolhida pelo Yan): o executável agora sai
  com o ícone embutido (16–256px), aparecendo na barra de tarefas,
  no Explorer, no atalho e na janela. Antes o `.exe` não tinha
  recurso de ícone nenhum, porque o build oficial usa `go build`
  direto em vez do `wails build`. O `build.sh` gera o recurso
  Windows (ícone + manifesto + informações de versão) com
  `app/tools/genicon` a partir de `app/build/windows/icon.ico` e
  falha se a seção de recursos não entrar no binário.
  `app/build/appicon.png` (1024×1024) guarda a arte-fonte.

## [0.23.0] - 2026-12-11

### Adicionado

- **Captura automática da gravação** (Configurações → Sobre →
  "Gravar tela durante a renderização (para vídeo)", desligada
  por padrão): com a opção ligada, a renderização grava a tela
  do lançamento do CS2 até o fim da sessão (FFmpeg gdigrab,
  15 fps, largura máxima de 1280px, sem áudio — custo modesto
  para não disputar com a gravação do HLAE) e gera, numa pasta
  `capturas-video-<data>` na pasta de saída, o vídeo bruto
  (`07-gravacao-tela.mp4`), o timelapse acelerado de 4–16x para
  caber em ~12s com carimbo da velocidade
  (`08-gravacao-timelapse-Nx.mp4`) e uma cópia do clip final
  (`09-clip-final.mp4`) — a cena "clica → CS2 grava sozinho →
  clip pronto" do vídeo de apresentação, junto das capturas de
  tela da v0.21.0. Aviso claro na interface de que a tela inteira
  será gravada; nada é enviado automaticamente, os arquivos
  ficam só na pasta local, e falha na captura vira aviso no
  `job.log` sem derrubar a renderização.

## [0.22.0] - 2026-12-11

### Alterado

- **Design minimalista** (pedido do Yan a partir do artigo "Como
  fazer o Claude criar interfaces sem cara de IA", @soareso):
  folha de estilos reescrita do zero com DNA visual mensurável —
  neutros, muito respiro, cor só onde comunica (laranja na ação
  primária, seleção e foco; azul/âmbar só CT/T), tipografia em
  caixa de frase, um sistema único de botões/campos/chips/abas,
  sem gradiente decorativo, sem glow, sem emoji, sem título em
  caixa alta. Substitui a direção "Scoreboard broadcast" da
  v0.19.0. Só visual: nenhuma funcionalidade removida, nenhum
  padrão ou fluxo alterado. Revisão por screenshot de todas as
  telas e sem rolagem horizontal em 900/1280/1600px.

## [0.21.0] - 2026-12-11

### Adicionado

- **Modo captura para o vídeo de apresentação** (Configurações →
  Sobre → "Gerar capturas para vídeo"): fotografa a janela real do
  app em alta resolução (janela ajustada para 1920×1080 durante a
  captura) com os dados reais já carregados — Biblioteca,
  Momentos de kill com radar, Downloads da FACEIT, Skins, Efeitos
  visuais e Compilação — navegando sozinho pelas telas e
  restaurando aba e tamanho da janela ao final. Gera uma pasta
  `capturas-video-<data>` na pasta de saída com os PNGs,
  `manifesto.json` (versão, telas, resolução) e um LEIA-ME curto,
  pronta para zipar e enviar a quem monta o vídeo. Tela vazia
  (sem demo, partidas não listadas, sem skins, sem clips
  selecionados) é pulada e anotada no manifesto em vez de virar
  captura vazia. Nada é enviado automaticamente e campos de
  credencial (chave da FACEIT, ID/segredo do YouTube) são
  escondidos durante a captura. Limitação: a foto é da janela
  real (PrintWindow, com fallback BitBlt), então a resolução
  final é a da janela no monitor — em tela menor que 1920×1080,
  sai no tamanho que couber, registrado no manifesto.

## [0.20.0] - 2026-12-11

### Adicionado

- **Aba Compilação (fragmovie 16:9)**: escolher clips já
  renderizados de diferentes partidas/demos (grade com miniatura,
  mapa, jogador e duração; arquivos avulsos também), ordenar
  arrastando ou com setas, remover e ver a duração total ao vivo.
  A montagem normaliza resolução/fps para 16:9, junta com corte
  seco ou transição curta (fade/blur), aplica música contínua do
  usuário com ducking sob o áudio do jogo e fade in/out, texto
  estilizado pontual (título/canal no início ou no meio),
  intro/outro curtos opcionais e loudness consistente (-14 LUFS).
  Saída é um MP4 novo na pasta de saída, pronto para o YouTube; os
  clips originais nunca são tocados e falha não apaga nada.
- **Upload ao YouTube pela API oficial** (YouTube Data API v3,
  OAuth 2.0 do próprio usuário com credenciais do projeto dele no
  Google Cloud — nada embutido, nada de login automatizado):
  conectar conta pelo navegador, título/descrição/tags/
  visibilidade (privado por padrão), upload resumível com
  progresso e link ao final. Passo a passo em
  `docs/YOUTUBE-UPLOAD.md`. Projeto ainda não verificado/auditado
  pode ter uploads mantidos privados pelo YouTube até a
  verificação.

### Alterado

- A edição automática 9:16 (vertical) vira opção secundária por
  clip; o foco de edição passa a ser a compilação longa 16:9.

## [0.19.2] - 2026-12-11

### Corrigido

- **Auditoria de código (gosec, govulncheck, staticcheck, gitleaks,
  cargo-audit)**: nenhum achado crítico/alto; os reais foram
  corrigidos. Downloads e descompressões agora têm teto de tamanho
  generoso (ferramenta 512 MB, entrada de zip 1 GB, total extraído
  2 GB, demo e URL assinada da FACEIT 2 GB) — arquivo malicioso ou
  gigante não enche mais o disco, e exceder o limite é erro claro.
- **Download da URL assinada da FACEIT** saiu do cliente HTTP padrão
  sem timeout: agora tem timeouts de conexão/header e watchdog de
  inatividade (30s sem dados cancela), como o download de
  ferramentas.
- **Erro ao fechar arquivo não passa mais despercebido** antes de
  renomear a demo baixada ou considerar a ferramenta instalada
  (disco cheio gerava arquivo truncado tratado como válido).
- **Guarda de faixa** no tamanho de mip comprimido ao decodificar
  textura do jogo (arquivo corrompido não gera tamanho negativo).
- **Overrides de ambiente** `CS2CLIPEI_FFMPEG`/`CS2CLIPEI_FFPROBE`/
  `CS2CLIPEI_FONT` só são honrados se apontarem para arquivo
  existente, e estão documentados no LEIA-ME.
- Removidas 3 funções mortas apontadas pelo staticcheck.

### Adicionado

- **CI no GitHub Actions** (`.github/workflows/ci.yml`): a cada
  push, `go vet`/`go test` (Linux e Windows), staticcheck,
  govulncheck e gitleaks. A publicação do workflow exige a
  permissão "workflows" do GitHub App, que a integração atual não
  tem — o arquivo está pronto para ser adicionado pelo dono do
  repositório.

## [0.19.1] - 2026-12-11

### Corrigido

- **Botão "Baixar demo" da FACEIT abria página 404**: a Data API
  devolve o `faceit_url` com o placeholder `{lang}` no caminho
  (`/en/{lang}/cs2/room/...`), que virava `%7Blang%7D` no
  navegador. A URL da sala agora é normalizada para o formato real
  `/en/cs2/room/<match_id>` antes de abrir.
- **Lista de partidas sumia ao trocar de aba**: a aba Downloads
  era desmontada ao sair dela e a lista precisava ser buscada de
  novo. Ela agora fica montada (só escondida), então partidas,
  estatísticas abertas e estado persistem sem nova chamada à API.
- **Placar da Biblioteca errado depois do halftime**: o placar
  somava vitórias por LADO (CT/T), misturando os times depois da
  troca de lados (uma partida 13:6 aparecia como 9:10). O parse
  agora segue a identidade de cada time através da troca
  (`TeamSideSwitch`) e o placar soma o time vencedor. Demos já
  importadas com placar errado: reimportar o `.dem` corrige.
- **Jogador fantasma "Operator"**: o slot de operador/caster do
  GOTV (comum em demos da FACEIT) entrava na lista de jogadores
  como um sexto jogador. Pseudo-jogadores (Operator, DemoRecorder)
  não aparecem mais na Biblioteca.
- **Filtro "só do jogador" nos Momentos de kill**: a lista já
  filtrava, mas os marcadores do radar mostravam as kills de
  todos os jogadores do round. Com a opção marcada, lista e mapa
  mostram só kills e assistências do jogador selecionado.

## [0.19.0] - 2026-12-11

### Alterado

- **Novo visual "Scoreboard broadcast"**: o app inteiro foi
  redesenhado na direção aprovada a partir dos previews de design
  — preto chapado, tipografia condensada em caixa alta, placar
  gigante com as cores CT/T, tabelas de time com faixa de cor
  cheia, sidebar preta com régua laranja e botões em caixa alta.
  Saíram os emojis como ícones, os cards arredondados genéricos e
  os gradientes decorativos que davam "cara de programa feito com
  IA". Os Momentos de kill ganharam o elemento radar da direção
  "Radar tático": moldura verde-oliva, grade de coordenadas,
  marcas de registro e legenda em fonte mono. Nenhuma opção foi
  removida, nenhum padrão ou fluxo mudou, e o layout continua
  responsivo sem rolagem horizontal.

## [0.18.0] - 2026-12-11

### Adicionado

- **Skins para várias armas ao mesmo tempo**: além de faca e luva,
  agora dá para adicionar um slot por arma (AK-47, M4A4, M4A1-S,
  AWP, Desert Eagle e qualquer outra do catálogo) pelo seletor
  "+ Adicionar arma", cada um com imagem, seed e wear próprios.
  Todas as trocas entram no mesmo render, em cadeia sobre a cópia
  temporária da demo. Limite honesto mantido: arma/luva só trocam
  o finish de item que já tinha skin na demo, mesmo modelo; a faca
  troca de modelo. Escolhas salvas das versões anteriores são
  migradas sem perda.
- **Sub-abas em Configurações**: Setup, Vídeo e HUD, Efeitos
  visuais, Skins, Edição automática e Clips e saída viraram abas
  dentro de Configurações, sem rolagem longa. Nenhuma opção foi
  removida e nenhum padrão mudou.

### Corrigido

- **Ícones de M4A1 e HE Grenade nos Momentos de kill**: o nome que
  a demo traz ("M4A1", "HE Grenade", "CZ75 Auto") não batia com o
  nome do catálogo de ícones ("M4A1-S", "High Explosive Grenade",
  "CZ75-Auto"), então apareciam em texto. Mapeamento auditado
  contra a lista completa de armas/utilidades que a demo pode
  trazer, com regressão cobrindo todos os nomes; o que não tem
  ícone de killfeed (World, colete, kit) cai num chip legível com
  o nome, em vez de texto solto.

## [0.17.1] - 2026-12-11

### Corrigido

- **Layout responsivo**: com muitos rounds (ex.: 41), a timeline de
  rounds estourava a largura e criava rolagem horizontal da página,
  cortando o painel T e o K/D/A. Agora a timeline quebra em linhas,
  os painéis CT/T dividem a largura igualmente (empilham em janela
  estreita) e nenhuma tela gera rolagem horizontal — grades
  redimensionam abaixo do conteúdo em qualquer largura. Auditoria
  aplicada também a Downloads, Fila, Configurações e Momentos de
  kill; regressão visual headless em 900/1280/1600px com demo de 41
  rounds sem overflow.

### Alterado

- **Versão no nome do executável entregue**: o build oficial gera
  `dist/cs2-clipei-vX.Y.Z.exe` e `dist/cs2-clipei-vX.Y.Z-windows.zip`
  (versão lida de `productVersion` em `app/wails.json`), padrão
  permanente de entrega documentado no `BUILD.md`.

## [0.17.0] - 2026-12-11

### Alterado

- **Biblioteca menos poluída**: o essencial primeiro (demo, placar,
  jogador, gerar clips) e detalhes sob demanda. Jogadores separados
  em dois grupos claros, **CT** (azul) e **T** (amarelo), com K/D/A.
  Os blocos de rounds saíram: a seleção virou uma **timeline
  compacta** de uma linha só — número do round, cor do vencedor e
  pontos das suas kills (vermelho = headshot); passar o mouse ou
  clicar mostra placar acumulado e os ícones das armas do round.
  Filtros de mínimo de kills ficam na mesma linha do título.
  **Momentos de kill** (radar) agora abre sob demanda, recolhido
  por padrão. Nenhuma funcionalidade removida.

### Adicionado

- **Estatísticas da partida nos Downloads**: botão **Stats** em cada
  card da FACEIT expande, sem mudar o layout aprovado, placar por
  tempo, seus K/D/A, ADR, HS% e MVPs e a tabela dos dois times
  (jogadores ordenados por kills, sua linha destacada). Dados da
  Data API oficial com a sua chave, com cache local por partida.

## [0.16.0] - 2026-12-11

### Alterado

- **Redesenho das telas** guiado pela skill **frontend-design**
  oficial da Anthropic (Apache-2.0, incorporada com atribuição à
  skill de design do projeto): identidade tirada do próprio CS2 —
  placar grande como conteúdo na Biblioteca, geometria afiada com
  canto cortado na ação primária, grade de mapa sutil no fundo,
  seleção por barra laranja, títulos com régua laranja e rótulos
  de seção em caixa de frase. Saem o visual genérico de cards
  idênticos arredondados com sombra suave e gradiente decorativo.
  Biblioteca, Downloads, Fila e Configurações seguem a mesma
  linguagem; barra de progresso listrada e status com fundo
  semântico na Fila; respeito a `prefers-reduced-motion`.
  Nenhuma opção removida, nenhum padrão ou fluxo alterado.

### Corrigido

- **Setup nas Configurações**: nome/versão da ferramenta aparecia
  colado na direita da linha; agora fica junto do indicador.

## [0.15.0] - 2026-12-11

### Adicionado

- **Downloads visuais**: partidas da FACEIT como cards com foto do
  mapa (radar lido em runtime da instalação do CS2 do usuário,
  nada redistribuído; sem imagem, gradiente com o nome do mapa),
  placar grande do ponto de vista do jogador, selo
  vitória/derrota, K/D, data relativa ("há 2h", "ontem") e estado
  da demo como selo. Navegação lateral com ícones, foco visível e
  transições suaves nas telas.

### Corrigido

- **Nomes dos times na FACEIT** apareciam como "?" — no histórico
  da Data API o nome vem em `nickname` (com `players`), não em
  `name`. O parse aceita os dois formatos, identifica a faction do
  jogador e omite o que a API não trouxer, sem interrogação.

## [0.14.0] - 2026-12-11

### Adicionado

- **Edição automática v1** (Configurações → Edição automática,
  tudo desligado por padrão; desligado, nenhum FFmpeg extra roda e
  o pipeline é idêntico ao de antes, travado por teste).
  Pós-produção com o FFmpeg do setup sobre cada clip individual já
  gerado (não sobre o vídeo único), gerando arquivo **adicional**
  ao lado do original — `-vertical.mp4` ou `-editado.mp4` — sem
  tocar no clip original nem no concat; falha na edição só avisa
  no `job.log` e o original é entregue. Inclui: vertical 9:16
  1080×1920 com crop central ou fundo desfocado (picker visual);
  preset "Pronto para postar" (vertical blur + textos de kill);
  textos de kill do jogador escolhido sincronizados pelos ticks
  do clip ("Jogador eliminou Vítima com AK-47 — headshot", caixa
  escura/laranja do app, via `drawtext`+textfile com
  `expansion=none` — nick/canal nunca viram sintaxe de filtro);
  intro/outro curtos com nome do jogador/canal configurável
  (fonte bold do sistema); música de fundo de arquivo do usuário
  com volume configurável e ducking via `sidechaincompress` sob
  o áudio do jogo (ou volume fixo), em loop com fade, só sob o
  clip; e barra de progresso opcional. Encoder configurado com
  fallback x264; `job.log` registra o que foi aplicado. Validado
  com FFmpeg real em teste sintético (dimensões/duração/áudio via
  ffprobe). Fora da v1: HyperFrames, upload para plataformas.

## [0.13.0] - 2026-12-11

### Adicionado

- **Downloads FACEIT (Fase A)**: aba Downloads funcional. Lista as
  partidas recentes de CS2 pela Data API v4 oficial usando a API
  key client-side do próprio usuário (criada grátis no Developer
  Portal, guardada só nas settings locais — sem chave embutida),
  com mapa, placar, data, K/D e estado da demo (disponível,
  processando, expirada após 30 dias, já importada), cache local
  de detalhes por match_id e mensagens claras para chave inválida
  e rate limit (429). "Baixar demo" abre a sala da partida no
  navegador para o usuário clicar em "Watch demo" logado
  normalmente — sem automatizar login nem reusar sessão — e o app
  monitora a pasta de downloads, detecta o `.dem.zst`/`.dem.gz`/
  `.dem`, descompacta (zstd/gzip), valida o header `PBDEMS2` e
  importa sozinho para a Biblioteca, sem importar duas vezes a
  mesma partida. Alternativa: colar a URL assinada copiada do
  navegador e baixar direto com progresso/cancelamento. Texto do
  caso de uso para a aplicação à Downloads API (download em 1
  clique, depende de aprovação da FACEIT) em
  `docs/FACEIT-DOWNLOADS-API.md`. Valve por share code continua
  "Em breve".

## [0.12.1] - 2026-12-11

### Corrigido

- **Kills fora do mapa no radar da Biblioteca**: marcadores caíam
  na margem preta e a linha atacante→vítima cruzava para fora.
  Causa: a projeção mundo→radar rotacionava os pontos quando o
  overview tinha `rotate=1` (ex.: de_dust2), mas a imagem do
  radar já vem orientada — os ícones de bomb/spawn do próprio
  overview batem com a fórmula direta. Rotação removida da
  projeção (backend e UI). Na demo de referência, 0 das 164
  kills com posição caem fora de [0,1]² com a fórmula certa;
  posição legitimamente fora da área do overview agora vira
  marcador contido na borda com seta de direção (linha também
  contida), sem esconder a kill da lista. Imagem do radar sem
  crop (`object-fit: fill`) para não desalinhar marcadores.

## [0.12.0] - 2026-12-11

### Adicionado

- **Biblioteca visual — momentos de kill** (referência de layout
  enviada pelo Yan, design próprio): demos importadas com
  miniatura do mapa (radar lido da instalação do CS2 em runtime,
  sem redistribuir asset), jogadores em cards com K/D/A (parse
  agora captura assist e assist de flash por kill), e a seção de
  momentos com as kills do jogador agrupadas por round à
  esquerda — tempo do round, atacante + assist, ícone da arma,
  selo de headshot, vítima colorida por time — e o radar à
  direita com os marcadores de TODAS as kills do round em foco,
  destaque da selecionada e clique sincronizado nos dois
  sentidos. Filtro "só do jogador" ligado por padrão (inclui
  assists do jogador); desligado lista todas. Seleção de
  rounds/clips para renderizar integrada na mesma tela, como
  antes. Summaries antigos sem assist continuam importáveis
  (reimportar preenche).

## [0.11.0] - 2026-12-11

### Adicionado

- **Motion blur** (Efeitos visuais, desligado por padrão): sampler
  do `mirv_streams` (wiki oficial Source2:mirv_streams, seção
  screen recording) com amostragem 300/600/900 FPS gerando o clip
  no FPS configurado (`settings add sampler cs2clipeiBlur`,
  `method rectangle`, `exposure 0.65`, `strength 1`, saída no fps
  do clip; `record fps` vira o fps de entrada). Encode continua
  só no fps final; custo é render frame-a-frame proporcional à
  amostragem (~5×/10×/15× a 60 FPS, estimativa na UI e no
  `job.log`), e a HUD embutida também borra em flicks rápidos.
  Áudio via `startMovieWav` inalterado. Vale nos dois modos
  (oficial e mirv_pov); desligado ou amostragem ≤ fps de saída =
  cfg idêntico ao padrão, travado por teste. Falta validar
  sampler+áudio num clip real no PC do Yan.

## [0.10.0] - 2026-12-11

### Corrigido

- **Radar do mapa de kills em branco**: no PC do Yan a imagem caía
  no fundo esquemático com "COMPRESSED_MIP_SIZE inconsistente". O
  formato real guarda o array de tamanhos de mip depois do header
  de 12 bytes, fora do `size` declarado do extra-data, com
  `mipsOffset` relativo ao próprio campo — o parser antigo
  validava contra o `size` e rejeitava o arquivo. Agora lê como o
  ValveResourceFormat atual (método 0/1/2 = nenhum/LZ4/Zstd,
  array em `payload+4+mipsOffset`, limitado ao bloco DATA), com
  decodificador Zstd (klauspost/compress) e skip de mips no
  tamanho cru quando o "comprimido" é maior. Regressões com o
  layout real (size curto, offset com padding, Zstd).

### Adicionado

- **Rounds e kills visuais na Biblioteca**: cards de round com
  placar acumulado, vencedor (barra CT/T) e ícones das armas das
  kills do jogador no round (headshot com ponto vermelho); na
  lista de kills do mapa, ícone da arma entre atacante e vítima
  e selo de headshot. Ícones do catálogo público
  ByMykel/CSGO-API (`base_weapons.json`, MIT) baixado em runtime
  com cache de 7 dias — nenhum asset da Valve no app/repo; sem
  rede/cache, fallback para o nome da arma em texto. Seleção de
  rounds/clips para renderizar inalterada.

## [0.9.0] - 2026-12-11

### Adicionado

- **Mapa de kills na Biblioteca** (estilo HLTV): radar do mapa com
  X onde cada vítima morreu (cor por time), ponto do atacante,
  linha entre os dois e anel em headshot; lista de kills do round
  ao lado sincronizada por clique (tempo do round, atacante →
  vítima, arma), troca de round, filtro "só do jogador" e andar
  em mapas de dois níveis (verticalsections). O parse agora captura
  posição (x/y/z) e time de atacante e vítima em cada kill
  (validado na demo real: 164/165 kills com posição, contagens
  idênticas, parse ~7s); summaries antigos sem posição continuam
  importáveis e a UI pede reimportação. O radar é lido em runtime
  da instalação do CS2 do usuário — overview
  (`resource/overviews/<map>.txt`, pos_x/pos_y/scale) e imagem
  (`panorama/images/overheadmaps/<map>_radar_psd.vtex_c`) dentro do
  `pak01_dir.vpk`, com leitor de VPK e decodificador de textura
  próprios em Go (PNG/JPEG passthrough, RGBA/BGRA, DXT1/DXT5, BC7,
  mips LZ4). Nenhum asset da Valve no app/repo; sem CS2/overview/
  imagem, fundo esquemático com grade e pontos normalizados.

## [0.8.0] - 2026-12-11

### Adicionado

- **Troca de modelo de faca**: o slot Faca agora troca modelo +
  finish (ex.: Classic → Butterfly Doppler), reescrevendo a cópia
  temporária da demo — defindex, modelo 3D, subclass e esqueleto
  na AnimAssetData. Spike validado na demo real (Classic 503/1478
  → Butterfly 515 Doppler Ruby 415; parse íntegro nos dois parsers,
  original intacta; inserção de esqueleto exercitada com Kukri).
  Sidecar Rust com source2-demo 0.6.2 vendorizado + patch de hooks
  (`skins/vendor/`, MIT/Apache; patch originário do FragLight, MIT,
  com atribuição em `skins/vendor/PATCH.md`). Arma/luva seguem só
  finish do mesmo modelo; sem agentes. Falta o teste visual no
  CS2/HLAE.

## [0.7.0] - 2026-12-11

### Adicionado

- **Skins visuais e múltiplas**: a troca de skin virou três slots
  visuais — **Arma**, **Faca** e **Luva** — cada um com busca no
  catálogo, grade com imagem da skin (URL do ByMykel/CSGO-API
  baixada em runtime, nada redistribuído), seed, wear e botão
  limpar. Várias trocas no mesmo render, aplicadas em cadeia numa
  cópia temporária da demo; se uma falhar, as outras seguem e o
  `job.log` avisa. Escolhas persistem nas settings (a skin única
  da v0.6.0 migra para o slot correspondente).
- **Posição visual do input overlay**: miniatura da tela clicável
  (clicar/arrastar posiciona em %, com prévia das teclas) e botões
  rápidos para os quatro cantos.
- **UI mais visual**: configurações agrupadas em cards com ícones
  (Setup, Vídeo e HUD, Efeitos visuais, Skins, Clips e saída) e
  textos longos recolhidos em "Detalhes" expansível — avisos de
  licença/segurança continuam acessíveis. Nenhuma opção removida,
  padrão inalterado.

## [0.6.0] - 2026-12-11

### Adicionado

- **Trocar skin na demo (experimental)**, desligado por padrão:
  troca o finish (paint kit/seed/wear) de uma arma ou faca que já
  tem skin na demo, reescrevendo uma cópia temporária da demo com
  sidecar Rust próprio (`skins/`, source2-demo MIT/Apache;
  abordagem FragLight MIT com atribuição), embutido com hash
  conferido. A demo original nunca é tocada e a cópia é apagada no
  fim da sessão; falha = renderiza a original com aviso no
  `job.log`. Catálogo de skins do ByMykel/CSGO-API (MIT) baixado
  em runtime com cache local de 7 dias — nenhum asset da Valve no
  app/repo. Subconjunto honesto: sem skin em item default, sem
  trocar modelo de faca/luva e sem agentes; luva só finish do
  mesmo modelo (validado: Hydra Mangrove → Emerald). Spike validado na demo real: AK-47
  Asiimov (801) → Slate (1035), cópia parseando idêntica no
  demoinfocs (mapa/rounds/kills iguais), original intacta.

## [0.5.1] - 2026-12-11

### Adicionado

- **Posição do input overlay**: além dos cantos inferiores, agora
  cantos superiores e posição personalizada com sliders X/Y em %
  do espaço livre (0 encosta numa borda, 100 na outra, nunca sai
  do frame), persistida nas settings. Padrão continua inferior
  direito.

### Corrigido

- **Fog/skybox mudando de clip para clip** (relato do Yan): os
  efeitos visuais agora são reaplicados no tick do record start de
  todos os clips do batch — o jogo pode resetar o fog do mapa no
  seek (`demo_gototick`) e na virada de round, depois dos prepares
  pós-seek. Além disso, o app salva as configurações ao iniciar um
  render: mudança não salva (ex.: trocar o fog e renderizar sem
  clicar em Salvar) era descartada no refresh pós-render e parecia
  "mudar sozinha".

## [0.5.0] - 2026-12-11

### Adicionado

- **Input overlay (WASD + mouse)** — nova opção em Configurações →
  Efeitos visuais, desligada por padrão: as teclas do jogador
  (WASD, M1/M2, Shift, Ctrl, Space) acendem no canto do vídeo em
  sincronia com o clip. Os dados vêm dos usercmds da própria demo
  (buttonstate1 por tick, amostrado no tick da demo — validado na
  demo real: M1 aceso exatamente no tick da kill), incluindo os
  subtick moves: pulo no scroll, que nunca aparece "segurado",
  acende o SPACE com um flash de ~200 ms (taps de mouse idem).
  Posição (canto inferior direito/esquerdo), tamanho P/M/G e offset
  de sincronia em ms configuráveis. A composição é na
  pós-produção (PNG alpha por estado único + filtro overlay do
  FFmpeg no mux de cada clip): ligado, cada clip é re-encodado —
  um pouco mais lento, barato no NVENC — e o vídeo único continua
  stream-copy. Se a extração de inputs falhar, o render segue sem
  overlay com aviso no `job.log`; desligado, o pipeline é idêntico
  ao de antes (travado por teste).

### Alterado

- **demoinfocs-golang v5.3.0 → v6.0.0-rc.2** (pin exato, app e
  core): a v5 não entregava os botões dos usercmds nas demos
  atuais; a v6 entrega (parsing Full sob demanda, só com o overlay
  ligado). Regressão na demo real: summary idêntico ao da v5
  (mapa, rounds, kills, duração, top player e entityId).

## [0.4.1] - 2026-12-11

### Corrigido

- **Fog/clima sem efeito perceptível**: no teste real da v0.4.0,
  FOV 100, viewmodel compacto, DOF forte e cor vívido funcionaram,
  mas a "Névoa escura" não apareceu (céu azul limpo). Causa: o CS2
  tem dois sistemas de fog — o app só configurava o override do
  mundo (`fog_override_*`, sem flag clientdll na lista de convars
  atual), enquanto o fog que o cliente de demo desenha é o
  clássico `fog_*` (clientdll cheat), que com `fog_override 1` usa
  `fog_color`/`fog_start`/`fog_end`/`fog_maxdensity` e os
  `*skybox` — todos no padrão -1 (valores do mapa). Os presets
  também eram sutis demais (start 300/end 2200/densidade 0.55 com
  exponent 2 = <8% de fog a 1000 unidades; céu nunca afetado sem
  fog de skybox). Agora os dois sistemas recebem os mesmos
  valores, incluindo skybox, com `fog_override_exponent 1`
  (linear) e presets mais fortes (escuro: start 80/end 1300/
  densidade 0.88). Desligado continua idêntico a antes, travado
  por teste; regressões atualizadas em `app/visual_test.go`.
  DOF "suave" conferido e mantido (far_crisp 180/far_blurry 2000;
  o forte funcionou no teste e o suave é o meio-termo esperado).

## [0.4.0] - 2026-12-11

### Adicionado

- **Pacote visual (Efeitos visuais)** — nova seção em Configurações,
  tudo desligado/padrão por default (desligado = cfg e encode
  idênticos aos de antes, travado por teste), valendo nos dois modos
  (HLAE oficial e mirv_pov). Sintaxes validadas na wiki oficial do
  HLAE e na lista de convars do CS2:
  - **FOV da câmera** via `mirv_fov` com `handleZoom` (zoom da mira
    preservado);
  - **Viewmodel** compacto/clássico via `mirv_viewmodel set`, ou
    oculto via `r_drawviewmodel 0`;
  - **Cores do killfeed** T/CT via `mirv_deathmsg colors`;
  - **Cores de smoke/trails/glow/teamid** por time via
    `mirv_colors` — comandos ativos antes do `playdemo` e
    reaplicados na preparação de cada clip (smoke/trails só valem
    na criação da entidade; glow/teamid atualizam no spec lock);
  - **DOF** suave/forte via `r_dof_override_*`;
  - **Fog/tint** via `fog_override_*`;
  - **Limpeza de câmera** (`view_punch_decay 999`, `cl_usenewbob 0`);
  - **Correção de cor** no encode via FFmpeg `eq`/`colorbalance`
    (vívido, cinema, frio, quente, preto e branco) — atinge o
    vídeo inteiro, HUD incluída (limitação da v1); o concat não
    aplica a cor duas vezes.
  Valores inválidos em settings viram desligado. Efeitos ativos são
  registrados no `job.log`. Regressões em `app/visual_test.go`.

## [0.3.1] - 2026-12-11

### Corrigido

- **Barra de controle da demo gravada no vídeo (mirv_pov e caminho
  padrão)**: no primeiro teste real da v0.3.0, o mirv_pov funcionou
  (vida/munição/loadout e radar de POV no vídeo, linhas
  `[mirv_pov_*]` no console), mas a barra da demo (timeline, Round,
  Quit) apareceu gravada. Causa: o fork não esconde essa barra —
  quem usa manualmente a esconde com `demoui` — e o padrão do jogo
  é `demo_ui_mode 2` (barra completa); o app nunca enviava o
  convar. Agora o cfg envia `demo_ui_mode 0` antes do `playdemo` e
  reaplica nos pontos de preparação de cada clip, em todos os
  modos. No modo mirv_pov voltaram também os convars de espectador
  que o fork não gerencia e que não brigam com o estado que ele
  salva/restaura (`cl_spec_show_bindings 0`, `cl_spec_stats 0`,
  `cl_drawhud_specvote 0`, `cl_trueview_show_status 0`,
  `cl_drawhud 1`, `cl_draw_only_deathnotices 0`,
  `cl_observercrosshair 1`); os panelstyle de opacidade e os
  convars de radar/loadout continuam fora desse modo, para não
  brigar com o fork. A barra de avatares/score no topo e os nomes
  de companheiros são a HUD de POV do próprio jogo (o fork
  sanitiza a vida dos inimigos nela); x-ray de espectador segue
  desligado por padrão. Regressões novas em `app/mirvpov_test.go`
  travam `demo_ui_mode 0` antes do `playdemo` nos dois modos.

## [0.3.0] - 2026-12-11

### Adicionado

- **HUD POV (mirv_pov experimental)** — opção nova em Configurações
  → Vídeo e HUD, **desligada por padrão**, que usa o `mirv_pov` do
  fork aberto [WangChuDi/advancedfx](https://github.com/WangChuDi/advancedfx)
  (baseado em MulNX_CS2, de Co1Swet) para HUD/radar/voz de POV de
  verdade em demo GOTV: sem painéis de espectador, vida/munição/
  loadout do jogador, radar de POV e voz só do time (configurável
  para o áudio original da demo). Buy menu/scoreboard ficam
  desligados. Análise aprovada pelo Yan em 2026-12-11: fork real e
  ativo, binário compilado em CI pública a partir do código aberto,
  fonte correspondente em cada release, sem sinais de malware na
  inspeção estática.
- **Licença AGPL-3.0-only respeitada no desenho**: a DLL do fork
  nunca é embutida no executável/zip nem no repositório. O setup
  baixa a prerelease-116 (commit `1426798be891`) direto do GitHub do
  fork, com SHA-256 do zip pinado e conferido antes de extrair e
  SHA-256 da DLL conferido depois e antes de cada sessão; os
  arquivos de licença do zip ficam junto da DLL e a fonte
  correspondente está linkada na UI, no LEIA-ME e no `job.log`.
- **Pasta separada `tools/hlae-pov`**: cópia do HLAE oficial pinado
  (2.193.2, release oficial vigente e compatível, com o snippet
  `mirv_script_voice.js` que o mirv_pov carrega) + DLL do fork por
  cima em `x64/`, sem tocar na instalação padrão `tools/hlae`.
  Ligado, o plugin POV próprio não é injetado; o cfg liga
  `mirv_pov 1` uma vez, após o spec lock pós-seek e antes do
  primeiro `record start`, e `mirv_pov 0` no fim da sessão. Se o
  download/hash falhar ou a sessão não gravar nada, o erro manda
  desligar a opção e usar o caminho padrão. Desligado, cfg e linha
  de lançamento são idênticos aos de antes (travado por teste).

## [0.2.3] - 2026-12-11

### Corrigido

- **Plugin POV travava o CS2 ("não respondendo") — agora em modo
  seguro** — evidência decisiva do `cs2clipei_pov.log` do Yan
  (sessões 09:14 e 09:18, plugin ligado): a DLL 0.2.1 chamava
  `FindConCommand("echo")` via ICvar (índice de vtable 17 derivado
  dos headers públicos) e recebia **access violation determinístico
  0xc0000005** nas 3 tentativas, nas duas sessões; capturar o AV com
  VEH+longjmp não destravava o jogo, que ficava "não respondendo"
  com o `console.log` parado em `[Workshop] Requesting subscribed
  files...`. O monitoramento novo funcionou como projetado (processo
  vivo ~116 s travado, loader OK, conclusão com graça esgotada).
  Correção: **não fazer a chamada errada**. Sem índice de
  `RegisterConCommand` comprovado em fonte pública atual para esta
  build, a DLL 0.2.3 não chama nenhuma interface do jogo — carrega,
  loga e fica inerte; o cfg não consulta mais `cs2clipei_pov status`.
  O comando volta quando houver mecanismo de registro comprovado,
  com validação que não seja uma chamada destrutiva e uma única
  tentativa. A etapa 2 segue pendente por esse motivo, e o render
  com o preset POV sem plugin continua o caminho padrão.
- Mantida a detecção de travamento de subida da v0.2.2 (aviso aos
  30 s sem progresso no `console.log`, erro claro aos 75 s).

## [0.2.2] - 2026-12-11

### Corrigido

- **CS2 travando "não respondendo" na subida sem diagnóstico** — no
  teste real de 2026-12-11 09:14, o `console.log` parou em
  `[Workshop] Requesting subscribed files...`, antes de o cfg do
  cs2-clipei executar (na sessão que funcionou, às 08:40, essa linha
  levava ao menu/`Source2Init OK` em ~5 s). É um travamento na fase
  Steam/Workshop da subida, e o app só percebia no watchdog de
  4 minutos. Agora o monitoramento acompanha o crescimento do
  `console.log`: 30 s sem progresso gera aviso no `job.log` e 75 s
  sem progresso (CS2 vivo, gravação não começou) encerra com erro
  claro e instrução prática — fechar CS2 residual, abrir o CS2 uma
  vez pela Steam até o menu para o Workshop sincronizar, verificar
  os arquivos do jogo se repetir e, se o Plugin POV estava ligado,
  testar com ele desligado.
- **Plugin POV sem handler de exceção permanente (0.2.2)** — a DLL
  0.2.1 mantinha um VEH instalado como primeiro handler do processo
  inteiro, para sempre, tocando estado thread-local em exceções de
  qualquer thread do jogo/Steam: um vetor plausível de interferência
  durante a subida. Agora o handler só existe durante cada chamada
  estrangeira guardada (milissegundos), confere a thread antes de
  tocar qualquer estado e é removido ao sair. O registro do comando
  também foi adiado (módulos estáveis por 5 s e ≥15 s desde o
  carregamento da DLL). A etapa 2 (comando responder no console)
  continua aguardando validação no PC do Yan.

## [0.2.1] - 2026-12-11

### Corrigido

- **CS2 fechando durante a subida encerrava a sessão em ~16 s** — no
  teste real de 2026-12-11 08:59, o PID detectado (308) sumiu
  durante a inicialização, nenhum `console.log` novo foi escrito e a
  graça de 15 s do monitoramento concluiu a sessão com erro ("o
  jogo nem abriu"). Acontecia também com o plugin POV desligado, ou
  seja, não era crash da DLL; e o monitoramento nunca matou o jogo
  nesse caminho — ele saiu sozinho e o app desistiu cedo demais de
  esperar um processo substituto. Agora, antes de qualquer gravação
  ou `console.log` novo, a graça inicial é de **90 s**, com detecção
  contínua de novos PIDs `cs2.exe`; depois que a gravação começa,
  volta a 15 s. O `job.log` registra cada PID visto/sumido, como o
  loader do HLAE terminou (sempre, com erro ou não) e o motivo de
  concluir a sessão.
- **Encoder GPU sem pré-teste** — a sessão que falhou era a primeira
  com NVENC. Encoder GPU (NVENC/AMF/QSV) agora passa por um
  pré-teste de encode de 1 frame com o FFmpeg do HLAE antes de
  lançar o CS2; se falhar (placa/driver/limite de sessão), a sessão
  usa x264 e o `job.log` explica, em vez de queimar uma sessão
  inteira para descobrir.
- **Inicialização do plugin POV defensiva (0.2.1)** — a DLL chamava
  o ICvar a cada 250 ms desde o carregamento, de uma thread
  estranha durante a inicialização do motor, e o log só tinha a
  linha de carregamento quando algo morria no meio. Agora ela só
  inicializa em `cs2.exe`, espera tier0+engine2+client carregados e
  estáveis (sem tocar em interface nesse período), loga **cada
  etapa** em `cs2clipei_pov.log` antes/depois de cada chamada ao
  jogo, e cada chamada estrangeira roda sob guarda de exceção
  (VEH+setjmp): exceção vira log + desistência do registro, nunca
  crash. Sem `IsBadReadPtr`. A etapa 2 (comando responder no
  console) continua aguardando validação no PC do Yan.

## [0.2.0] - 2026-12-11

### Adicionado

- **Plugin POV (experimental) — etapa 2: comando no console** — a
  DLL própria `cs2clipei_pov.dll` (v0.2.0) agora registra o comando
  `cs2clipei_pov <0|1|status>` no console do CS2 via ICvar
  (`VEngineCvar007` do tier0, registro handle-based da build atual),
  responde com o estado (`cs2clipei-pov 0.2.0: estado=off/on, etapa
  2 (comando) - HUD ainda nao muda`) e guarda o estado para a etapa
  3. **A HUD ainda não muda nesta etapa.** Registro fail-closed: a
  DLL valida a vtable do ICvar e um comando conhecido (`echo`) antes
  de registrar; se a assinatura não bater (ex.: atualização do
  CS2), nada é registrado, o motivo vai para `cs2clipei_pov.log` e
  o jogo/render seguem normais com o preset POV sem plugin.
- Com a opção ligada, o cfg consulta `cs2clipei_pov status` logo
  após a demo carregar (tick 48, antes do primeiro record) e o
  `job.log` registra se a resposta apareceu no `console.log`
  ("Plugin POV: comando cs2clipei_pov respondeu no console ✔") ou
  não. O POV não é ligado ainda (só status, sem efeito visual).
- DLL nova embutida no executável com SHA-256 pinado atualizado;
  extração/reparo como na etapa 1. Testes novos: cfg com/sem
  plugin e detecção da resposta em console.log sintético.

## [0.1.9] - 2026-12-11

### Adicionado

- **Plugin POV (experimental) — etapa 1: carregamento** — nova
  opção em Configurações → Vídeo e HUD, **desligada por padrão**.
  Ligada, o app injeta a DLL própria `cs2clipei_pov.dll` no CS2
  como 2º `-hookDllPath` do HLAE (depois do AfxHookSource2, mesmo
  caminho do `pov_plugin` do CS Chrono). Nesta etapa a DLL ainda
  não muda a HUD: ela só registra o carregamento em
  `cs2clipei_pov.log`, e o app confirma no log da Fila/`job.log`
  ("Plugin POV: DLL carregou no CS2 ✔"). A DLL vai embutida no
  executável, é extraída para
  `%LOCALAPPDATA%\cs2-clipei\tools\plugin` na primeira utilização
  e tem o SHA-256 conferido antes de cada lançamento. Código-fonte
  em `plugin/` (plano em `plugin/PLAN.md`); próximas etapas: comando
  no console e a troca da HUD de demo pela do POV. Avisos: só
  reprodução de demo com `-insecure`, nunca partida; atualizações
  do CS2 podem quebrar o plugin; DLL sem assinatura. Se falhar,
  desligue a opção — sem o plugin o render funciona como antes
  (linha de lançamento idêntica, travada por teste).

## [0.1.8] - 2026-12-11

### Corrigido

- **Hotfix: v0.1.7 compilada sem as build tags do Wails** — o
  executável da v0.1.7 foi gerado com `go build` puro, sem as tags
  `desktop production`, e ao abrir mostrava "Wails applications will
  not build without the correct build tags" em vez do app (15,3 MB,
  contra ~18 MB das versões corretas). A v0.1.8 é o mesmo código da
  v0.1.7 recompilado corretamente. Para não repetir, o build oficial
  agora é o script `build.sh` (documentado em `BUILD.md`), que
  compila frontend + app com as tags certas e falha se o executável
  sair pequeno demais, contiver o stub de erro do Wails ou estiver
  sem o frontend embutido.

## [0.1.7] - 2026-12-11

### Adicionado

- **Velocidade de gravação visível e encoder mais rápido** — a
  gravação é frame a frame: a demo anda na velocidade do encode, então
  abaixo do tempo real é o esperado (também no CS Chrono/HLAE). O log
  da Fila agora mostra a velocidade medida de cada clip (x o tempo
  real). Presets x264 mais rápidos no mesmo CRF (alta: fast; máxima:
  medium), NVENC p4, QSV faster, AMF speed nos níveis leves, e sem
  scale identidade (o jogo já renderiza na resolução alvo). Para
  acelerar mais: encoder GPU ou FPS/resolução menores.

### Corrigido

- **HUD POV: parte replicável do CS Chrono** — investigação na
  análise REA+Ghidra: a HUD "Demo like POV" do CS Chrono é um plugin
  próprio dentro do CS2 (`mirv_pov_plugin`, do `server.dll` deles),
  não comandos de console. Sem plugin, o preset POV agora aplica tudo
  que é replicável via console/HLAE e estava nas strings deles:
  telemetria/build info desligados, radar redondo centrado igual ao
  do jogador, loadout visível, kill assists, além dos elementos de
  espectador já desligados e painéis Panorama ocultos. Limitação
  restante documentada: cartões de espectador podem exigir plugin
  próprio para sumir por completo.

## [0.1.6] - 2026-12-11

### Adicionado

- **Vídeo único com todos os clips, com áudio** — pedido do teste
  real: o HLAE grava cada take como `video.mp4` (sem som) +
  `audio.wav` separados. Agora cada clip é entregue como **um MP4
  com áudio AAC** (mux automático; se o WAV vier um pouco mais curto
  ou mais longo que o vídeo, o áudio é completado/cortado na duração
  do vídeo, sem truncar a imagem; se não houver WAV, entra uma trilha
  silenciosa para o clip nunca sair mudo nem quebrar a junção). Ao
  final do batch, com a opção **"vídeo único com todos os clips (com
  áudio)"** marcada (padrão), o app gera automaticamente
  `cs2-clipei-<mapa>-<jogador>-<data>.mp4` na pasta de saída, com
  todos os clips na ordem da demo. Os clips individuais com áudio
  continuam na pasta também.

### Corrigido

- **Junção dos clips validada, com fallback** — a concatenação tenta
  stream-copy e valida o resultado com ffprobe (duração ≈ soma dos
  clips e trilha de áudio presente); se não validar, re-encoda com
  os settings escolhidos (e com x264 como último recurso). O vídeo
  final só aparece na pasta de saída depois de validado, a Fila
  mostra o progresso das etapas de mux/concat, e os takes brutos só
  são apagados após a entrega final validada — em caso de falha eles
  ficam guardados para diagnóstico/recuperação manual.

## [0.1.5] - 2026-12-11

### Corrigido

- **Gravação ia para o lugar errado e o app não coletava** — o
  `console.log` real da v0.1.4 mostrou a gravação acontecendo, mas
  em `game\bin\win64\C\take0013` a `take0016`: o caminho absoluto
  do `mirv_streams record name` dentro do comando agendado
  (`mirv_cmd addAtTick`) quebra no dois-pontos do drive e vira
  caminho relativo `C`. Agora o record name é relativo e sem
  dois-pontos/espaços (`cs2clipei-record/<batch>/clipNN`), o HLAE
  escreve sob `game\bin\win64` e o app coleta exatamente de lá
  (incluindo as subpastas `takeNNNN`), removendo a pasta do batch
  após coletar. As gravações do teste anterior ficaram em
  `D:\SteamLibrary\steamapps\common\Counter-Strike Global Offensive\game\bin\win64\C\`
  (`take0013`–`take0016`), caso queira aproveitar ou apagar.
- **Spam de `spec_player` e HUD POV** — o mesmo log tinha 24.406
  linhas `spec_player 7` e 24.406 avisos de buffer de comandos
  cheio, gerados pelo `mirv_script_spec_lock` a cada frame; buffer
  cheio pode engolir os comandos de HUD agendados, mantendo a HUD
  de espectador. O lock agora é `spec_lock_to_accountid` + um
  `spec_player` por clip (o log prova que ele trava no jogador), e
  os painéis de espectador do Panorama (`HudSpectator`/
  `HudSpecPlayer`) são ocultados via `mirv_panorama`, além dos
  comandos de espectador já existentes, reaplicados após o load e
  antes de cada gravação. Limitação honesta: se a Valve renomear
  os painéis numa atualização, algum elemento de espectador pode
  voltar — nesse caso mande o `job.log`.

## [0.1.4] - 2026-12-11

### Corrigido

- **Clips ainda não gravavam (demo passava pelos clips, pasta vazia)**
  — o cfg usava o sistema primitivo de streams múltiplos do HLAE
  (`record screen enabled 0` + `mirv_streams add normal clip`), com
  a gravação de tela explicitamente desligada. Agora usa o caminho
  documentado de screen recording da wiki oficial do advancedfx
  (`record screen enabled 1` + preset FFmpeg no `afxDefault` +
  `record start/end`), que captura a HUD exatamente como exibida —
  o que o preset POV configura.
- Setup de gravação reaplicado após o carregamento da demo (tick 32,
  antes do seek), para o caso de o estado do `mirv_streams` definido
  no menu não sobreviver ao `playdemo`; `engine_no_focus_sleep 0`
  evita lentidão com a janela sem foco.
- `console.log` do CS2 agora é procurado também em `game/csgo` e na
  pasta do executável (antes só na pasta isolada de cfg, onde ele
  nunca aparecia), copiado para a pasta do job e anexado ao
  `job.log` com o local onde foi encontrado; gravações recentes na
  pasta do CS2 (destino padrão do HLAE) também são listadas no log.
- Caminho de gravação registrado no `job.log` (pasta e caminho
  exato escrito no cfg, sem espaços) e `record name` com barras
  invertidas, como no exemplo oficial; cópia do FFmpeg para a pasta
  do HLAE refeita se estiver truncada.

## [0.1.3] - 2026-12-11

### Corrigido

- **Clips não gravavam (demo passava pelos clips, nenhum arquivo)** —
  revisão do pipeline de gravação após o teste real da v0.1.2:
  - O preset FFmpeg do HLAE só funciona se `ffmpeg.exe` existir em
    `<hlae>/ffmpeg/bin` (wiki oficial do advancedfx); sem ele a
    gravação falha dentro do CS2 e nenhum arquivo é gerado, embora a
    demo toque normalmente. A cópia só acontecia na instalação das
    ferramentas; agora ela é garantida antes de cada render, com erro
    claro se não for possível.
  - HUD/spec deixaram de depender de aliases do console (expansão de
    alias dentro de comandos agendados via `mirv_cmd` não é
    documentada): os comandos agora são agendados inline, em linhas
    curtas, e o `record start` tem linha própria, para nenhuma falha
    de HUD/spec engolir o início da gravação.
  - Caminho de gravação sem espaços garantido: se o formato curto do
    Windows (8.3) não estiver disponível no volume, o caminho longo
    com espaço (ex.: `C:\Users\<nome com espaço>`) quebrava as aspas
    do comando agendado; nesse caso a gravação usa uma pasta sem
    espaços na raiz do volume.
  - Preset FFmpeg aplicado também como `afxDefault` e sintaxe de
    caminho igual à dos exemplos oficiais; qualidade "alta" usa
    preset x264 `medium` (antes `slow`, que deixava a reprodução
    lenta durante a gravação).
  - Erro de clip sem vídeo agora lista o que foi encontrado na pasta
    de gravação, e a pasta é mantida para diagnóstico quando algum
    clip falha (antes era apagada sempre).

## [0.1.2] - 2026-12-11

### Corrigido

- **Batch não carregava a demo (CS2 parado no menu)** — duas causas
  combinadas, introduzidas na sessão única/HUD POV:
  - O cfg de render repetia a cadeia expandida de HUD em cada linha
    `mirv_cmd`, gerando linhas de ~764 caracteres com aspas aninhadas
    (`spec_player "nome"`, `record name "C:/Users/<nome com
    espaço>/..."`), acima do limite de comando do console Source
    (~512) e quebrando o tokenizer; com 6 clips o cfg chegava a
    ~19,7 KB com o `playdemo` na última linha, então qualquer
    truncamento de leitura perdia justamente o carregamento da demo.
    Agora HUD/spec são aliases curtos definidos uma vez, nenhuma
    linha passa de 360 caracteres, caminhos de gravação usam o
    formato curto do Windows (sem espaços/aspas aninhadas) e o cfg é
    dividido em partes encadeadas de até 9 KB — 6 clips geram um cfg
    de ~7,2 KB.
  - O monitoramento acompanhava um único PID do CS2 e encerrava a
    sessão no instante em que ele sumia; o primeiro processo do CS2
    pode ser transitório (bootstrap substituído pelo processo real),
    então a sessão terminava no mesmo segundo da detecção, com o CS2
    real aberto no menu. Agora o app acompanha o conjunto de
    processos novos com período de graça, roda o loader do HLAE de
    forma assíncrona (watchdogs ativos desde o lançamento) e avisa
    antes se já houver um CS2 aberto.

## [0.1.1] - 2026-12-11

### Corrigido

- **Regressão de render da v0.1.0** — a opção de lançamento
  `-vconport <porta>`, adicionada para contornar o diálogo
  "VConComm failed to listen on port 29000", quebrou a gravação:
  o CS2 abria sem o modo `-insecure` fazer efeito, o HLAE não
  aparecia e a demo não carregava. A opção foi removida e a linha
  de lançamento do CS2 via HLAE voltou exatamente à que funcionava
  (travada por teste de regressão com a ordem completa dos
  argumentos).
- **Conflito de porta 29000 sem mexer no lançamento** — antes de
  abrir o CS2, o app confere se a porta do VConsole está livre e
  aguarda ela liberar (a colisão é intermitente); se continuar
  ocupada, avisa com erro claro sem abrir o jogo. O watchdog que
  detecta o erro VConComm no `console.log` e fecha o CS2 em vez de
  travar no diálogo foi mantido.

## [0.1.0] - 2026-12-11

Primeira versão utilizável: importar uma demo do CS2, escolher o
jogador, gerar os clips das kills e receber o MP4 — tudo local, sem
conta, no Windows e em português (pt-BR).

### Adicionado

- **App desktop completo** (Wails: Go + React, WebView2 no Windows),
  executável único, sem assinatura de código (o SmartScreen pode
  avisar na primeira execução).
- **Biblioteca** — importar um `.dem` (Source 2) com parse real via
  demoinfocs-golang: mapa, placar, rounds, jogadores e kills. Escolha
  do jogador, seleção de rounds específicos e filtros de mínimo de
  kills por round/clipe.
- **Clips automáticos** — sequências de kill (janela padrão −5s/+3s),
  multi-kill agrupado (kills até 8s de distância) e merge de janelas
  próximas, com regras ajustáveis e testadas.
- **Render em sessão única** — todos os clips selecionados são
  gravados numa única abertura do CS2 via HLAE + `mirv_streams`, com
  seek entre os clips sem fechar o jogo, progresso por clip,
  cancelamento do lote, logs por job e opção de vídeo único
  concatenado ao final.
- **HUD do clipe** — presets POV (igual ao que o jogador via, sem os
  elementos de espectador), Limpa (só killfeed e mira) e Sem HUD,
  além de toggles de x-ray e killfeed.
- **Vídeo/qualidade** — resolução de 720p a 4K ou personalizada
  (largura × altura livres), modo de exibição do CS2 durante a
  gravação (tela cheia, janela ou janela sem bordas), FPS de gravação
  (30/60/120/240), níveis de qualidade e encoder por CPU (x264) ou
  GPU (NVENC/AMF/Quick Sync).
- **Setup guiado** — detecta o CS2 via Steam e baixa, só com o clique
  do usuário, HLAE e FFmpeg das fontes oficiais com SHA-256 conferido,
  instalados numa pasta própria do app, sem administrador.
- **Núcleo em Go** (`core/`) com parse de demo e geração de sequências
  reutilizáveis via CLI, com testes.

### Corrigido

- **Seek automático** — o render abria o CS2 e a demo, mas não pulava
  para o momento do clip; o seek agora é agendado e a câmera trava no
  jogador antes de cada gravação.
- **Download do FFmpeg** — a instalação parecia travada num download
  lento sem indicação; agora há barra de progresso, timeout por
  inatividade, novas tentativas automáticas e fonte espelhada oficial.
- **Conflito de porta do CS2** — o jogo podia mostrar o erro
  "VConComm failed to listen on port 29000" quando a porta estava
  ocupada; o CS2 agora é lançado numa porta livre (`-vconport`).

### Em breve

- Downloads de demo da Valve e da FACEIT (por enquanto, importe o
  arquivo `.dem` na Biblioteca).
