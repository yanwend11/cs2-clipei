<p align="center">
  <img src="assets/logo.png" alt="Logo do cs2-clipei: play laranja fundido com uma mira" width="160">
</p>

<h1 align="center">cs2-clipei</h1>

<p align="center">
  <strong>Da demo do CS2 ao fragmovie, sem editor.</strong>
</p>

<p align="center">
  <a href="CHANGELOG.md">Changelog</a> ·
  <a href="docs/MVP.md">Documentação</a> ·
  <a href="docs/YOUTUBE-UPLOAD.md">Upload para o YouTube</a> ·
  <a href="docs/FACEIT-DOWNLOADS-API.md">Downloads da FACEIT</a>
</p>

**O cs2-clipei lê a sua demo do Counter-Strike 2, encontra as suas kills
e grava os clips sozinho.** Você escolhe o jogador e os rounds, clica
em renderizar, e o app abre o CS2, grava clip a clip com a HUD que você
via jogando e entrega os MP4 prontos — e, se quiser, monta o fragmovie
16:9 e envia para o YouTube. Tudo local, sem conta, em português.

![A Biblioteca do cs2-clipei: demo importada com placar, times CT e T e a timeline de rounds](assets/biblioteca.png)

## Veja em ação

[![Assista à apresentação do cs2-clipei no YouTube](assets/video-thumb.png)](https://www.youtube.com/watch?v=acaumsLfRvU)

**Um clique e ele grava:** o app abre o CS2 em modo de reprodução de
demo, busca cada momento, grava com POV HUD, overlay de teclas e
motion blur opcionais, e fecha o jogo no fim. Os clips saem com som,
um a um e num vídeo único com todos eles.

![A aba Compilação: clips de várias partidas prontos para virar fragmovie](assets/compilacao.png)

## O que é

O cs2-clipei é um app desktop para Windows que transforma demos do CS2
em clips e fragmovies sem você precisar de editor de vídeo, de gravar a
tela jogando ou de caçar os momentos na mão.

- **Biblioteca** — importe um `.dem` e veja mapa, placar, times,
  jogadores e kills em segundos. Escolha o jogador, filtre por rounds e
  por mínimo de kills.
- **Clips automáticos** — sequências de kill e multi-kill com janelas
  ajustáveis, gravadas numa única abertura do CS2, com progresso,
  cancelamento e vídeo único ao final.
- **Momentos de kill** — cada kill no radar do mapa, sincronizada com a
  lista do round: quem matou, quem morreu, arma, headshot e assistência.
- **Downloads da FACEIT** — suas partidas recentes com placar e stats;
  baixe a demo e ela entra na Biblioteca sozinha.
- **Skins na demo** — troque arma, faca e luva na gravação, com imagem,
  seed e wear, sem tocar na demo original.
- **Visual do clip** — POV HUD, input overlay (WASD e mouse), motion
  blur, FOV, cores de killfeed e smoke, correção de cor.
- **Compilação 16:9** — clips de várias partidas num fragmovie com
  transições, música contínua com ducking e título estilizado, com
  miniatura automática da melhor kill, título/descrição gerados
  dos dados da partida e envio para o YouTube pela API oficial.

## Momentos de kill

Cada kill aparece onde aconteceu: o radar mostra atacante, vítima e a
linha entre eles, com anel vermelho no headshot. Clicar numa kill da
lista destaca o marcador, e vice-versa.

![Momentos de kill: lista do round ao lado do radar com os marcadores](assets/momentos-de-kill.png)

## Downloads da FACEIT

Suas partidas recentes em cards com foto do mapa, placar, vitória ou
derrota, seu K/D e as stats completas dos dois times. O botão abre a
sala da partida para você baixar a demo logado normalmente; o app
detecta o arquivo, descompacta e importa sozinho.

![Downloads: partidas da FACEIT com placar, K/D e stats](assets/downloads-faceit.png)

## Skins do seu jeito

Um slot visual para cada arma, faca e luva, com busca e imagem da skin.
A troca acontece numa cópia temporária da demo — a original nunca é
alterada — e vale só para a gravação.

![Skins na demo: slots de arma, faca e luva com imagem, seed e wear](assets/skins.png)

## Efeitos visuais

POV HUD igual ao que você via jogando, overlay com as suas teclas em
tempo real, motion blur, FOV da câmera, cores de killfeed, smoke e
x-ray, profundidade de campo, cores de céu (`mirv_sky`), correção
de cor e ReShade experimental com o seu preset. Tudo desligado por
padrão; você liga só o que quiser.

![Efeitos visuais: FOV, cores, overlay de teclas e motion blur](assets/efeitos-visuais.png)

## Privacidade

Não há conta, não há servidor do cs2-clipei e não há telemetria. Suas
demos, clips e configurações ficam no seu PC. O app só vai à internet
quando você pede: baixar as ferramentas de gravação (HLAE e FFmpeg, das
fontes oficiais, com hash conferido), listar suas partidas na FACEIT
com a sua própria chave de API, ou enviar um vídeo para o YouTube com a
sua conta. Suas chaves ficam só no seu computador.

## Requisitos

- Windows 10 ou 11, 64-bit
- Counter-Strike 2 instalado pela Steam
- Nenhum direito de administrador: as ferramentas de gravação são
  baixadas pelo próprio app, com o seu clique, para uma pasta dele

## Como usar

1. Baixe o executável da versão mais recente e abra. Como ele ainda não
   tem assinatura de código, o Windows SmartScreen pode avisar na
   primeira vez: **Mais informações → Executar assim mesmo**.
2. Em **Configurações → Setup**, clique em instalar HLAE e FFmpeg. O
   CS2 é detectado automaticamente pela Steam.
3. Na **Biblioteca**, importe uma demo (ou baixe uma na aba
   **Downloads**), escolha o jogador e os rounds e clique em
   **Gerar clips**.
4. Selecione os clips e renderize. O CS2 abre, grava tudo numa sessão
   só e os MP4 aparecem na sua pasta de saída.
5. Na **Compilação**, junte clips de várias partidas, escolha a música
   e gere o fragmovie — ou envie direto para o YouTube.

## Este repositório

Aqui fica o código-fonte completo do cs2-clipei: o núcleo em Go que lê
as demos (`core/`), o app desktop em Wails, Go e React (`app/`), o
sidecar de skins em Rust (`skins/`) e a documentação (`docs/`). As
notas de cada versão estão no [CHANGELOG.md](CHANGELOG.md).

O render abre o CS2 via HLAE em modo `-insecure` **somente para
reproduzir a demo** e gravar os clips. Nunca entre em partida com o
jogo aberto assim: HLAE é ferramenta de criação de vídeo e pode causar
banimento se usado em servidor protegido por VAC.

## Contato

Dúvidas, ideias e problemas: abra uma issue neste repositório.
