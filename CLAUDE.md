# dcontext

Plugin Docker CLI (Go 1.27, `go.mod` toolchain go1.27.5). Entry: `cmd/dcontext`.

## Comandi
- `make build` — binario `docker-dcontext` (CGO off, trimpath)
- `make test` — unit (`go test ./...`)
- `make test-race` — unit con race detector
- `make test-e2e` — UAT bash in `scripts/uat/` (richiede Docker; installa plugin in `~/.docker/cli-plugins`)
- `make test-all` — unit + race + e2e + `go vet`

## Dipendenze
- Go: `go list -m -u all` per verificare aggiornamenti; `go get -u ./... && go mod tidy`; poi `make test-all`.
- Residui non aggiornati (transitivi, pinnati da stack GCP/otel): non forzare senza motivo.
- `.opencode/` (tooling GSD): `@opencode-ai/plugin` pinnato esatto in `package.json`.

## Ambiente UAT
- Richiede tool di sistema: `attr` (getfattr), `acl` (getfacl), `jq`, `tar`.
- t-34 (whiteout overlay) fallisce se il daemon dind non monta overlayfs nel sandbox: problema di ambiente, non di codice.

## Regole
- Non committare né pushare senza richiesta esplicita.
- Pulire container/volumi/reti di test a fine run; non toccare container di altri progetti.
