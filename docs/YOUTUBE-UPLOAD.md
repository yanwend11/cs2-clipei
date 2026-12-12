# Upload para o YouTube (API oficial)

A aba **Compilação** envia o vídeo longo 16:9 direto para o seu
canal usando a **YouTube Data API v3** com OAuth 2.0 da **sua**
conta. Nada de login automatizado, cookie ou credencial do
cs2-clipei embutida: as credenciais são do seu projeto no Google
Cloud e ficam só no seu PC.

## Passo a passo (uma vez só, ~10 minutos)

1. Acesse <https://console.cloud.google.com> logado na conta do
   seu canal e **crie um projeto** (ex.: `cs2-clipei`).
2. **APIs e serviços → Biblioteca** → procure **YouTube Data API
   v3** → **Ativar**.
3. **APIs e serviços → Tela de consentimento OAuth** → tipo
   **Externo** → preencha nome do app e e-mails → em **Usuários de
   teste**, adicione o e-mail da sua conta. (Não precisa publicar
   o app para uso próprio.)
4. **APIs e serviços → Credenciais → Criar credenciais → ID do
   cliente OAuth** → tipo de aplicativo **App para computador**
   (Desktop) → criar.
5. Copie o **client ID** e o **client secret** gerados.
6. No cs2-clipei, aba **Compilação → YouTube**: cole os dois,
   **Salvar credenciais** e clique em **Conectar conta do
   YouTube**. O navegador abre o consentimento do Google na sua
   conta; autorize e volte ao app — o canal conectado aparece na
   tela. O app nunca vê sua senha.

## Como o upload funciona

- Upload **resumível** oficial, em partes, com progresso na Fila e
  cancelamento; queda de rede retoma do ponto confirmado.
- Título, descrição e tags nascem **pré-preenchidos dos dados
  reais da partida** (mapa, placar, seu K/D/A e a melhor jogada,
  vindos do metadado dos clips) e são editáveis antes de enviar;
  dado que não existe não é inventado. A visibilidade padrão é
  **privada** — confira o vídeo no YouTube Studio e mude a
  visibilidade quando quiser.
- A **miniatura automática** da compilação (PNG 1280×720 ao lado
  do MP4, frame da melhor kill) é enviada junto via
  `thumbnails.set`, com o mesmo escopo já concedido. Se o
  YouTube recusar — canal sem verificação para miniatura
  personalizada é o caso comum — o vídeo sobe mesmo assim e o
  PNG pode ser aplicado manualmente no YouTube Studio.
- Categoria enviada: **Gaming (20)**.
- Cota gratuita da API: 10.000 unidades/dia; cada upload consome
  ~1.600, ou seja, cerca de **6 uploads por dia** no projeto
  gratuito.

## Limites honestos

- **Projeto não verificado/auditado:** enquanto o projeto do
  Google Cloud não passar pela verificação do Google e pela
  auditoria da YouTube API, o YouTube pode manter os uploads
  **privados** mesmo se você escolher "público" no app. Para uso
  pessoal, o fluxo prático é enviar privado/não listado e ajustar
  no Studio. Publicar para terceiros exigiria a verificação.
- O refresh token fica em `youtube-token.json` na pasta de dados
  do app (permissão 0600), e o client secret nas settings locais.
  **Desconectar** no app apaga o token; o acesso também pode ser
  revogado em <https://myaccount.google.com/permissions>.
- Direitos da música são responsabilidade de quem posta: o
  Content ID pode reivindicar o vídeo mesmo com upload oficial.
