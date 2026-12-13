# Aplicação à Downloads API da FACEIT — texto do caso de uso

Texto pronto para colar no formulário de aplicação da Downloads API
(https://docs.faceit.com/getting-started/Guides/download-api/).
A aplicação é feita pelo dono do app no Developer Portal; a resposta
esperada da FACEIT é de até 30 dias. Ajuste nome/contato antes de enviar.

---

## Use case (cole no formulário)

cs2-clipei is a free, open-source, local desktop app (Windows) that
turns a player's own Counter-Strike 2 demos into highlight clips:
it parses the demo locally, lets the player pick rounds/kills, and
renders MP4 clips on their own PC using HLAE + FFmpeg. There is no
account system, no cloud processing and no redistribution of demos.

Today, FACEIT users must manually download each demo from the match
room in the browser and import the file into the app. We already
integrate the official Data API v4 (with each user's own client-side
API key) to list the player's recent matches, and the app detects
the browser download, decompresses (.dem.zst) and imports it
automatically.

We are applying for Downloads API access so users can download the
demo of their own matches in one click inside the app, using the
`demo_url` resource returned by the Data API and the signed
`download_url` from `POST /download/v2/demos/download`. Downloads
would only be triggered explicitly by the user, only for matches
they played in, at human pace (a few demos per session), respecting
rate limits and the 30-day demo retention. Demos are stored only on
the user's machine and never shared or re-hosted.

Project: https://github.com/yanwend11/cs2-clipei

---

## Notas para quem aplica

- O token da Downloads API é credencial de servidor: **não** embutir
  no executável distribuído. Se aprovado, decidir entre backend
  mínimo que só assina URLs ou token pessoal nas settings (uso
  próprio) — ver plano Fase B.
- Enquanto não aprova, a Fase A (lista oficial + download pelo
  navegador + importação automática) já está no app.

- Não automatizar o clique em "Watch demo" (WebView embutida, CDP
  ou extensão): os Termos da FACEIT (User conduct) proíbem
  "use automated scripts to collect information from or otherwise
  interact with the Service or the Site". Além do risco para a
  conta do usuário, o fluxo esbarra em CAPTCHA/Cloudflare. O
  caminho suportado é a Downloads API aprovada; até lá, um clique
  manual + detecção/importação automáticas.
