# Build do cs2-clipei (Windows)

O único caminho oficial de build é o script [`build.sh`](build.sh):

```bash
./build.sh
```

Ele compila o frontend (`npm run build` em `app/frontend`), compila o
app para Windows e verifica o executável gerado em `dist/cs2-clipei.exe`.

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
  -o ../dist/cs2-clipei.exe .
```

## Verificação anti-regressão

O `build.sh` falha se qualquer uma destas condições ocorrer:

- executável menor que 16,5 MB (build sem tags cai para ~15 MB);
- binário contendo a string do stub de erro do Wails
  (`will not build without the correct build tags`);
- frontend não embutido (`frontend/dist/assets` ausente do binário).

Pré-requisitos: Go e Node/npm no PATH (ou `GO=/caminho/do/go ./build.sh`).

## Plugin POV (DLL embutida)

Desde a v0.1.9 o app embute a DLL do plugin POV
(`app/plugin/cs2clipei_pov.dll`, via `go:embed`). O binário não é
versionado: gere-o antes do build do app com

```bash
./plugin/build.sh   # requer zig (ver plugin/poc/README.md)
./build.sh
```

O `build.sh` falha com mensagem clara se a DLL estiver ausente. Se o
código do plugin mudar, atualize também o hash pinado
`povPluginSHA256` em `app/plugin.go` (o teste
`TestEnsurePovPluginExtractsAndVerifies` cobra isso).
