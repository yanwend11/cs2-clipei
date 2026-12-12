# Build do cs2-clipei (Windows)

O único caminho oficial de build é o script [`build.sh`](build.sh):

```bash
./build.sh
```

Ele compila o frontend (`npm run build` em `app/frontend`), compila o
app para Windows e verifica o executável gerado em
`dist/cs2-clipei-vX.Y.Z.exe` — a versão no nome do arquivo é o padrão
permanente de entrega (pedido do Yan), lida de `productVersion` em
`app/wails.json`. O script também gera o zip da entrega,
`dist/cs2-clipei-vX.Y.Z-windows.zip` (exe + LEIA-ME). Antes de buildar,
atualize `productVersion`, o CHANGELOG e o `dist/LEIA-ME.md` para a
versão da entrega.

## Por que não `go build` puro

O Wails v2 exige as build tags `desktop production`. Sem elas, o
binário compila, mas ao abrir mostra o erro:

> Wails applications will not build without the correct build tags.
> Please use "wails build"...

Foi exatamente isso que quebrou a v0.1.7 (15,3 MB, contra ~18 MB das
versões corretas). O comando equivalente ao do script é:

```bash
cd app/frontend && npm run build && cd ..
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build \
  -tags "desktop production" \
  -ldflags "-s -w -H windowsgui" \
  -o ../dist/cs2-clipei-vX.Y.Z.exe .
```

## Verificação anti-regressão

O `build.sh` falha se qualquer uma destas condições ocorrer:

- executável menor que 16,5 MB (build sem tags cai para ~15 MB);
- binário contendo a string do stub de erro do Wails
  (`will not build without the correct build tags`);
- frontend não embutido (`frontend/dist/assets` ausente do binário).

Pré-requisitos: Go e Node/npm no PATH (ou `GO=/caminho/do/go ./build.sh`).

## Ícone do executável

O script gera `app/rsrc_windows_amd64.syso` com
`app/tools/genicon` (ícone de `app/build/windows/icon.ico`,
manifesto e informações de versão) antes de compilar; o linker do
Go embute o recurso no `.exe`. Sem isso o executável sai sem
ícone, porque não usamos o `wails build`. A arte-fonte é
`app/build/appicon.png` (1024×1024). O `.syso` é gerado e não é
versionado.

## Sidecar de skins (Rust)

A troca de skin usa um sidecar Rust próprio em `skins/` (source2-demo
MIT/Apache; abordagem FragLight MIT com atribuição no fonte),
embutido no app via `go:embed` como `app/skin/cs2clipei-skins.exe`
(binário gerado, fora do repo — igual à DLL do plugin). Para gerar:

```bash
cd skins && ./build-windows.sh   # cargo-zigbuild + zig, ver o script
cp target/x86_64-pc-windows-gnu/release/cs2clipei-skins.exe ../app/skin/
# atualizar skinSidecarSHA256 em app/skin.go com o sha256 do exe
```
