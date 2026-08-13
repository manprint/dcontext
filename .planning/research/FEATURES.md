# Feature Research

**Domain:** Plugin CLI Docker in Go — ambienti dind isolati con docker context (`docker dcontext`)
**Researched:** 2026-08-13
**Confidence:** MEDIUM

## Feature Landscape

### Table Stakes (Users Expect These)

| Feature | Why Expected | Complexity | Notes |
|---------|--------------|------------|-------|
| Plugin discoverable da `docker` | Plugin senza `docker-cli-plugin-metadata` non appare in `docker --help`; nome binario `docker-dcontext` in `~/.docker/cli-plugins` (prima dir cercata) | LOW | Usare framework `github.com/docker/cli/cli-plugins/plugin` (cobra): gestisce metadata hidden subcommand, flag globali, `DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND`. Metadata: SchemaVersion "0.1.0", Vendor obbligatorio, Version, ShortDescription, URL |
| `create [name]` | Comando di ingresso; deve decidere nome + versione | MEDIUM | Valida nome (regex plugin-style `[a-z0-9._-]`, niente clash con context `dcontext-<name>` esistente né container omonimo). Versione: rileva demone host e usa `docker:dind-<versione>`. Output: nome container, context, endpoint, comandi suggeriti (`docker dcontext activate <name>`) |
| `list` | Stato ambienti a colpo d'occhio; standard docker = tabella + `*` su attivo | MEDIUM | Colonne stile `docker context ls`/`buildx ls`: `NAME`, `STATUS` (running/stopped/exited/missing), `ACTIVE` (`*`), `VERSION`, `IMAGE`, `SIZE`, `CREATED`. `--format table\|json\|go-template`, `-q` (solo nomi). STATUS con motivo (es. "Exited (137)") come fa `docker compose ls` |
| `activate [name]` | Switch trasparente al demone dell'ambiente | MEDIUM | Blocca con errore chiaro se `DOCKER_HOST`/`DOCKER_CONTEXT` settate (env var hanno precedenza sul context — l'attivazione sarebbe inefficace; stesso warning che emette il CLI nativo, docker/cli#1932). Se container fermo: `docker start` + attesa daemon pronto (poll `docker version` sul context, timeout ~30s; primo avvio lento: generazione cert TLS + init storage) |
| `deactivate [name]` | Ritorno al demone host senza rotture | MEDIUM | Ripristina il context precedente (salvato in state) solo se il context attivo è ancora `dcontext-<name>`; se l'utente ha cambiato context manualmente nel frattempo → stop container ma NON toccare il context (evita di sovrascrivere scelte manuali). Sempre: `docker stop` del container (decisione PROJECT.md) |
| `remove [name]` | Pulizia completa | MEDIUM | Blocca se ambiente ATTIVO (o ripristina context precedente + conferma). Conferma `y/N` o `--force` (cancellazione dir dati irreversibile). Ordine: ripristina context → `docker rm` container → `docker context rm dcontext-<name>` → rm dir `~/.dcontext/environments/<name>/`. `docker context rm` su context attivo fallisce ("context is in use") — mai lasciare `currentContext` puntare a context appena rimosso (docker/cli#1955: context rotto in config.json rompe TUTTI i comandi docker) |
| `export [name]` | Backup/spostamento ambiente | MEDIUM | Tar.zstd della dir `~/.dcontext/environments/<name>/` con dind FERMO (integrità: niente dati in scrittura durante tar). Nome file: `<name>-<timestamp>.tar.zst` (convenzione offen: `backup-<timestamp>.tar.gz`). Verifica post-tar: `zstd -t` + list tar. Se ambiente attivo: stessa semantica deactivate (ripristina context precedente + stop) e messaggio esplicito |
| `import <file.tar.zst> [name]` | Ripristino ambiente | MEDIUM | Verifica integrità archive PRIMA di toccare disco (`zstd -t`, `tar -t` lista contenuti attesi: `containers/`, `image/`, `volumes/`, ...). Nome esiste → errore, `--force` sovrascrive (decisione PROJECT.md). Estrazione → creazione container + context. Rollback pulito se creazione fallisce a metà (rimuove dir + context parziali) |
| Errore chiaro su env var | Guardia fondamentale: `DOCKER_HOST`/`DOCKER_CONTEXT` svuotano il context | LOW | Messaggio: "DOCKER_HOST is set — dcontext activate switches via docker context, which DOCKER_HOST overrides. Run: unset DOCKER_HOST DOCKER_CONTEXT". Stesso avviso che il CLI nativo dà (docker/cli#1932, #6151) |
| Pairing versione dind ↔ demone host | Client/daemon coerenti; pattern usato da GitLab runners (pin manuale `docker:24.0.5-dind`) | MEDIUM | Rileva `Server.Version` del demone host; se context attivo è già `dcontext-*`, interrogare `--context default` esplicitamente (il flag `--context` vince sulle env var). Fallback: pin minimo supportato se demone irraggiungibile |
| Attesa daemon pronto dopo start | `docker start` non aspetta che dockerd interno sia su | MEDIUM | Poll `docker --context dcontext-<name> version` con timeout + messaggio progressivo ("waiting for daemon..."); fallire con log del container in caso di crash (es. overlay non supportato) |

### Differentiators (Competitive Advantage)

| Feature | Value Proposition | Complexity | Notes |
|---------|-------------------|------------|-------|
| Pairing versione AUTOMATICO | Nessun mismatch client↔demone, funziona su qualunque host Docker 27+; GitLab/GitHub CI richiedono pin manuale | MEDIUM | Nessun tool equivalente lo fa automaticamente |
| deactivate ripristina il context PRECEDENTE, non `default` | Utenti con altri context (colima, remoto, desktop) non vengono sbalzati su default | MEDIUM | `docker context` nativo non ha "restore previous"; richiede state persistente in `~/.dcontext/environments/<name>/` |
| activate con autostart | Ambiente fermo riparte da solo; pattern "riavvio automatico all'activate" (decisione PROJECT.md) | MEDIUM | Nessun passo manuale "avvia e poi switcha" |
| Blocco env var con diagnosi | Previene il bug più comune e silenzioso (docker che punta altrove senza errori) | LOW | Il CLI nativo solo WARNING, non blocca |
| list con dimensione + stato container | `docker context ls` non mostra né stato né dimensione; utile con più ambienti | MEDIUM | `du -sb` su dir (lenta su dir grandi — valutare cache nel state file) |
| Export/import a file unico con dind fermo | Backup consistente di immagini+volumi+container in un file; semplice (no split save+tar, decisione PROJECT.md) | MEDIUM | Bind mount → tar diretto della dir; nessun tool standard offre questo per dind |
| Errori con diagnosi actionable | Ogni comando fallisce con "cosa è andato storto + come sbloccarsi" (stile: messaggio docker/cli#1932, workaround `DOCKER_CONTEXT=default` di #1831) | LOW | Costruito sulla mappa dei failure mode noti (vedi sotto) |

### Anti-Features (Commonly Requested, Often Problematic)

| Feature | Why Requested | Why Problematic | Alternative |
|---------|---------------|-----------------|-------------|
| Eval/shell-wrapper per attivazione (pattern `docker-machine env` / `minikube docker-env`) | Sembra il modo classico di puntare a un demone | Un CLI plugin NON può esportare env var nella shell padre; richiede eval con output del plugin → fragile, non trasparente, rompe in subshell | Activation esclusivamente via `docker context use` nativo (decisione PROJECT.md) |
| Disabilitare TLS dind (`DOCKER_TLS_CERTDIR=''`) per semplicità | Setup più facile, context senza cert paths | Con `--network host` il daemon dind è esposto su localhost SENZA autenticazione → root RCE per qualunque utente locale; i doc ufficiali avvertono esplicitamente (docker-library) | TLS on (default dell'immagine, 19.03+): context con `host=tcp://127.0.0.1:2376,ca=...,cert=...,key=...`; certs client nella dir ambiente |
| Multi-host / orchestrazione remota | Scalare oltre il singolo host | Riscrive il modello dati (niente bind mount locale), fuori dal valore core | Out of scope esplicito (PROJECT.md); export/import copre lo spostamento |
| Named volume per la persistenza | Pratica docker standard | Rompe export come tar semplice di una dir; path dati opachi; impossible bind-mount diretto | Bind mount `~/.dcontext/environments/<name>/` → `/var/lib/docker` (decisione PROJECT.md) |
| Retention/pruning automatica export | Sembra "gratis" | Cancella file che l'utente considera suoi (offen: pruning colpisce tutti i file della dir); sorprese | Nessuna auto-delezione; l'utente gestisce gli artifact |
| Dashboard/UI o `dcontext inspect` grafico | Comfort | Scope creep, fuori dal modello CLI puro | `list --format json` copre il consumo programmatico |
| Docker compose integration (ambienti = progetti) | Familiarità | Il modello è "uno dind per ambiente", non progetti; forzare compose complica export/import | Rimanere sul modello ambiente/context |

## Feature Dependencies

```
create
    └──requires──> version detection (docker version --format {{.Server.Version}},
                    fallback --context default se current è dcontext-*)
    └──requires──> context create (docker context create --docker host=tcp://127.0.0.1:2376,ca=...,cert=...,key=...)
    └──requires──> container create (docker run --privileged --network host
                    -v ~/.dcontext/environments/<name>:/var/lib/docker docker:dind-<ver>)
    └──requires──> state file (~/.dcontext/environments/<name>/dcontext.json:
                    versione, createdAt, previousContext su activate)

activate
    └──requires──> env-var guard (DOCKER_HOST/DOCKER_CONTEXT)
    └──requires──> state file (per salvare previousContext)
    └──enhances──> autostart (start + wait-ready) se container fermo

deactivate ──requires──> state file (previousContext)
    └──enhances──> guardia: ripristina solo se current == dcontext-<name>

list ──requires──> dir scan (~/.dcontext/environments) + docker ps -a (stato container)

remove ──requires──> deactivate-or-block (context attivo) + docker context rm + rm dir

export
    └──requires──> stop dind (o stato già fermo) + zstd
    └──conflicts──> export con ambiente ATTIVO (dati in scrittura) →
                     applicare semantica deactivate prima del tar (ripristina context, stop)

import
    └──requires──> verifica archive (zstd -t + tar -t) PRIMA di scrivere
    └──requires──> create logic riusata (container + context)
    └──conflicts──> import su nome esistente → blocco salvo --force
```

### Dependency Notes

- **activate richiede env-var guard:** `DOCKER_HOST` ha precedenza su `DOCKER_CONTEXT` che ha precedenza su `currentContext` in `~/.docker/config.json`. Con una di esse settata, `docker context use` è inefficace → activate fallirebbe in silenzio. Verificato: fonte docker/cli `defaultcontextstore.go` + docs.
- **deactivate richiede state file:** `docker context use` non ricorda il context precedente; il plugin deve persistire `previousContext` in `~/.dcontext/environments/<name>/dcontext.json` al momento di activate.
- **export richiede stop:** tar di `/var/lib/docker` a caldo produce archive inconsistenti (offen ha `stop-during-backup` proprio per questo). Con dind fermo non serve snapshot.
- **export/import vs activate/deactivate:** export di ambiente attivo = deactivate (ripristino context + stop) + tar → riusa lo stesso codice, comportamento predicibile.
- **import richiede create logic:** container, context e state file sono identici a create; differisce solo il riempimento della dir dati. Se create fallisce a metà import → rollback completo (rm dir + context + container) per non lasciare ambienti rotti.

## MVP Definition

### Launch With (v1)

- [x] `create [name]` — entry point; nome + version pairing + context + container + state
- [x] `activate [name]` — env-var guard + switch context + autostart + wait-ready
- [x] `deactivate [name]` — restore previous context (guardia) + stop container
- [x] `list` — tabella nome/stato/attivo/versione/dimensione/creazione
- [x] `remove [name]` — blocco se attivo + conferma + pulizia completa (container/context/dir)
- [x] `export [name]` — tar.zstd con dind fermo + verifica
- [x] `import [file] [name]` — verifica archive + blocco su nome esistente + rollback
- [x] Pairing versione dind ↔ demone host
- [x] Blocco activate con errore chiaro su DOCKER_HOST/DOCKER_CONTEXT

### Add After Validation (v1.x)

- [ ] `--format json` completo su list (incl. go-template custom, stile buildx) — trigger: uso scripted
- [ ] `--image-version <ver>` override pairing automatico — trigger: utenti con necessità specifiche
- [ ] Shell completion per nomi ambiente (cobra native) — trigger: usabilità a 5+ ambienti
- [ ] sha256 sidecar sugli export + verifica su import (`sha256sum` — pattern offen/potatoenergy) — trigger: export usati come backup di valore
- [ ] `--keep-running` su export (ferma, esporta, riavvia) — trigger: richiesta utenti che non vogliono downtime
- [ ] Warning storage driver: `docker info` nel dind per rilevare fallback `vfs` (lento) — trigger: ambienti su fs non-overlay2

### Future Consideration (v2+)

- [ ] Multi-profilo/workspace (più root dir ambiente) — defer: non serve al valore core
- [ ] Ambienti "sospesi" (pause) invece di stop — defer: risparmio marginale
- [ ] Web/desktop companion — defer: fuori modello CLI (PROJECT.md)
- [ ] Rootless dind — defer: esplicitamente out of scope (PROJECT.md)

## Feature Prioritization Matrix

| Feature | User Value | Implementation Cost | Priority |
|---------|------------|---------------------|----------|
| create con version pairing | HIGH | MEDIUM | P1 |
| activate con env-var guard + autostart | HIGH | MEDIUM | P1 |
| deactivate con restore previous | HIGH | MEDIUM | P1 |
| list (tabella + attivo + dimensione) | HIGH | MEDIUM | P1 |
| remove con guardie + conferma | HIGH | MEDIUM | P1 |
| export tar.zstd con dind fermo | HIGH | MEDIUM | P1 |
| import con verifica + rollback | HIGH | MEDIUM | P1 |
| TLS dind on + context con cert | HIGH (sicurezza) | LOW | P1 |
| --format json su list | MEDIUM | LOW | P2 |
| --image-version override | LOW | LOW | P2 |
| sha256 sidecar | MEDIUM | LOW | P2 |
| completion shell | MEDIUM | LOW | P2 |
| keep-running su export | LOW | MEDIUM | P3 |
| vfs warning | LOW | LOW | P3 |

**Priority key:**
- P1: Must have for launch (tutto il milestone v1.0)
- P2: Should have, add when possible
- P3: Nice to have, future consideration

## Competitor Feature Analysis

| Feature | Colima | Podman machine / Rancher | Docker Desktop | Devcontainers dind | GitLab dind | dcontext (our) |
|---------|--------|--------------------------|----------------|--------------------|-------------|----------------|
| Activation via docker context | Sì — auto-crea context `colima` e lo attiva su start | Sì (machine crea context) | Sì (`desktop-linux`) | No — env var/socket nel container | No — env var nel job | Sì — `dcontext-<name>` + restore previous |
| Restore context precedente | No (rimane su colima) | No | No | n/a | n/a | Sì |
| Isolamento ambienti multipli | 1 VM (profili da v0.6) | 1 machine | 1 engine | per-container | per-job | N dind paralleli |
| Version pairing dind | n/a | n/a | n/a | image fissa | pin manuale | automatico |
| Autostart su attivazione | start manuale (`colima start`) | start manuale | daemon sempre su | n/a | n/a | automatico |
| Export/import | backup VM (lima) | backup machine | backup pkg | n/a | n/a | tar.zstd dir dind |
| Guardia env var DOCKER_HOST | no | no | no | no | no | sì, blocco con errore |
| Persistenza | VM disk | VM disk | engine data | volume/socket | ephemeral | bind mount ~/.dcontext |
| Failure mode noti documentati | contesti convivono | socket path variabile | context da reset | socket mancante (features#952) | privileged security | guardie su context rotto (#1955) |

## Failure Modes Users Care About (verificati su docker/cli issues)

| Failure Mode | Cosa succede senza guardia | Mitigazione dcontext |
|--------------|---------------------------|----------------------|
| `currentContext` rotto in config.json | TUTTI i comandi docker falliscono, incluso `docker context use default` (docker/cli#1955) | remove ripristina SEMPRE il context prima di `docker context rm`; deactivate non tocca il context se l'utente l'ha cambiato manualmente |
| DOCKER_HOST/DOCKER_CONTEXT settate | activate silenziosamente inefficace (env > context); CLI nativo solo warning (#1932) | blocco con errore + istruzione `unset` |
| Context attivo rimosso | "context is in use" error; con `--force` il CLI cade su default ma DOCKER_CONTEXT env lo rompe | remove blocca se attivo |
| Context irraggiungibile | `docker context ls`/`use` HANG (#1831) | context di un container locale: stato verificato da list; wait-ready con timeout |
| Export a caldo | tar inconsistente (immagini corrotte) | stop obbligatorio prima del tar |
| Container rimosso a mano dall'utente | ambiente orfano: context punta a nulla | list mostra STATUS `missing` + remove pulisce context/dir residue |
| dind crash al boot (overlay non supportato) | daemon mai pronto, activate bloccato | wait-ready fallisce con log del container in output |
| Import fallito a metà | dir parziale + container orfano | verifica archive prima + rollback completo |

## Sources

- Docker docs — Docker contexts (precedenza env var, `docker context use` persistente): https://docs.docker.com/engine/manage-resources/contexts/ — MEDIUM (docs ufficiali)
- Docker docs — docker context create reference (`--docker host=tcp://...,ca=...,cert=...,key=...`): https://docs.docker.com/reference/cli/docker/context/create/ — MEDIUM
- docker/cli source — `cli-plugins/metadata/metadata.go`, `cli-plugins/manager/plugin.go`, `cli-plugins/plugin/plugin.go`, `defaultcontextstore.go` (precedenza DOCKER_HOST > DOCKER_CONTEXT) — MEDIUM (source code)
- docker/cli issues: #1534 (plugin design), #1932 (warning DOCKER_HOST), #1955 (broken currentContext), #1831 (hang su context unreachable), #6151 (visibility attivo) — MEDIUM
- docker-library/docker — dockerd-entrypoint.sh + docs content.md (TLS default 19.03+, DOCKER_TLS_CERTDIR, rete host = rischio senza TLS) — MEDIUM
- Docker Hub hardened dind guide (--privileged obbligatorio, mount /var/lib/docker) — MEDIUM
- Docker docs — select storage driver (overlay2 vs vfs, backing fs) + StackOverflow dind vfs fallback — MEDIUM
- Colima docs FAQ (context `colima` auto-attivato, switch manuale) — MEDIUM
- Testcontainers docs (runtime detection, colima context dal v0.4.0) — MEDIUM
- devcontainers/features#952 (socket path failure modes) — MEDIUM
- offen/docker-volume-backup docs (filename convention, stop-during-backup, restore via temp container) — MEDIUM
- docker compose ls / buildx ls reference (formato tabella/json, colonne, `*` attivo) — MEDIUM
- Potato Energy volume backup guide (verifica `tar -tzf`/sha256, rollback plan) — LOW
- GitLab dind docs (pin versione immagine, privileged, overlay2 vs vfs) — MEDIUM

---
*Feature research for: dcontext — plugin CLI Docker per ambienti dind isolati con docker context*
*Researched: 2026-08-13*
