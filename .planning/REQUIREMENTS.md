# Requirements: dcontext

**Defined:** 2026-08-13
**Core Value:** Switchare avanti e indietro tra ambienti Docker isolati e il demone host in modo affidabile e trasparente, senza mai perdere dati né rompere il puntamento al demone.

## v1 Requirements

Requisiti per milestone v1.0 "Core dind Environments". Ogni requisito mappa a una fase del roadmap.

### Lifecycle

- [x] **LIFE-01**: User can create an environment with `dcontext create [name]` — container `docker:<ver>-dind` privileged, rete host, bind mount `~/.dcontext/environments/<name>/` su `/var/lib/docker`, context `dcontext-<name>`
- [x] **LIFE-02**: User can activate an environment with `dcontext activate [name]` — avvia il container se fermo (wait-ready con timeout), esegue `docker context use dcontext-<name>`, salva il context precedente nello stato
- [x] **LIFE-03**: User can deactivate an environment with `dcontext deactivate [name]` — ripristina il context precedente registrato all'attivazione (non `default`), ferma il container
- [x] **LIFE-04**: User can list environments with `dcontext list` — tabella con NAME, STATUS, ACTIVE (`*`), VERSION, IMAGE, SIZE, CREATED; supporta `--format table|json`, `-q`
- [x] **LIFE-05**: User can remove an environment with `dcontext remove [name]` — blocco se attivo, conferma (o `--force`), pulizia container + context + dir dati
- [x] **LIFE-06**: User can export an environment to tar.zstd (`dcontext export [name]`) — dind fermo, stream in Go puro, naming `<name>-<timestamp>.tar.zst`
- [x] **LIFE-07**: User can import an environment from tar.zstd (`dcontext import <file>`) — blocco su nome esistente salvo `--force`, rollback completo su fallimento
- [x] **LIFE-08**: User can give environments names validi `[a-z0-9._-]` — nomi invalidi rifiutati con errore chiaro

### Versione

- [x] **VER-01**: User gets an environment whose dind version pairs with the host daemon — rilevazione `ServerVersion()` del demone host, tag chain `docker:<X.Y.Z>-dind` → `<X.Y>` → `<X>` con verifica manifest e digest registrato nello stato
- [x] **VER-02**: User on Docker CLI 27+ can install the plugin — metadata `SchemaVersion "0.1.0"`, binario `docker-dcontext` in `~/.docker/cli-plugins/`, entrypoint `plugin.Run`

### Sicurezza

- [x] **SEC-01**: User cannot activate while `DOCKER_HOST`/`DOCKER_CONTEXT` are set — blocco con errore e istruzione `unset`
- [x] **SEC-02**: User gets a secure environment by default — TLS dind ON con SAN `127.0.0.1`, certificati persistiti (bind mount `/certs`), context con cert paths, daemon esposto solo su loopback
- [x] **SEC-03**: Plugin never operates on the wrong daemon — operazioni host via client pinnato a `unix:///var/run/docker.sock` (mai client ambientale che segue il context)
- [x] **SEC-04**: User data is safe on export/import — validazione anti tar-slip, verifica archive (`zstd -t` + lista contenuti), operazioni atomiche

### Stato e Affidabilità

- [x] **STATE-01**: dcontext tracks per-environment state in `env.json` — previousContext, versione dind, createdAt, status; reconcile contro stato live (container/context) a ogni comando
- [x] **STATE-02**: Concurrent dcontext commands don't corrupt state — flock globale e per-ambiente
- [x] **STATE-03**: Failed partial create leaves no orphans — cleanup su fallimento (container senza context, dir orfana)
- [x] **STATE-04**: User can recover when environment is in partial/broken state — stati `missing`/`partial` visibili in list, remove gestisce stati rotti (helper container per dir root-owned)

## v2 Requirements

Rinviate a release future. Tracciate ma fuori dal roadmap corrente.

### Lifecycle

- **LIFE-09**: `--format json` completo su list
- **LIFE-10**: `--image-version` override manuale della versione dind
- **LIFE-11**: sha256 sidecar per export/import
- **LIFE-12**: Completion shell per il plugin
- **LIFE-13**: `--keep-running` su export (no stop del dind)
- **LIFE-14**: Warning storage driver `vfs` (fallback su fs non compatibili)

## Out of Scope

Esclusi esplicitamente. Documentati per prevenire scope creep.

| Feature | Reason |
|---------|--------|
| Supporto macOS / Windows | Linux only — socket unix, no Docker Desktop |
| dind rootless | Si usa `docker:dind` ufficiale (privileged) |
| Cluster multi-host / orchestrazione remota | Fuori dal valore core |
| Web UI o interfaccia grafica | CLI plugin, niente dashboard |
| Eval/wrapper di shell | Un plugin non può esportare env nella shell padre |
| Scrittura manuale `~/.docker/contexts/` o `config.json` | Formato non documentato, rompe il puntatore al demone |
| Named volume | Rompe export come tar di una dir |
| Pruning automatico ambienti | Mai cancellare dati senza richiesta esplicita |
| docker/go-sdk/context sul path critico | WIP pre-1.0, API instabile |

## Traceability

Popolata durante la creazione del roadmap.

| Requirement | Phase | Status |
|-------------|-------|--------|
| LIFE-01 | Phase 2 | Complete |
| LIFE-02 | Phase 3 | Complete |
| LIFE-03 | Phase 3 | Complete |
| LIFE-04 | Phase 1 | Complete |
| LIFE-05 | Phase 3 | Complete |
| LIFE-06 | Phase 4 | Complete |
| LIFE-07 | Phase 4 | Complete |
| LIFE-08 | Phase 2 | Complete |
| VER-01 | Phase 2 | Complete |
| VER-02 | Phase 1 | Complete |
| SEC-01 | Phase 3 | Complete |
| SEC-02 | Phase 2 | Complete |
| SEC-03 | Phase 1 | Complete |
| SEC-04 | Phase 4 | Complete |
| STATE-01 | Phase 1 | Complete |
| STATE-02 | Phase 4 | Complete |
| STATE-03 | Phase 2 | Complete |
| STATE-04 | Phase 3 | Complete |

**Coverage:**

- v1 requirements: 18 total
- Mapped to phases: 18
- Unmapped: 0 ✓

---
*Requirements defined: 2026-08-13*
*Last updated: 2026-08-14 after v1.0 integration re-audit*
