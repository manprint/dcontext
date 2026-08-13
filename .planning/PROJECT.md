# dcontext

## What This Is

Plugin CLI per Docker (`docker dcontext <command>`) che crea ambienti Docker isolati con docker-in-docker (dind). Ogni ambiente è un container `docker:dind` con persistenza su bind mount host, gestito tramite i meccanismi nativi `docker context`: `activate` punta il client verso il demone dell'ambiente, `deactivate` ripristina il demone host originario.

## Core Value

Switchare avanti e indietro tra ambienti Docker isolati e il demone host in modo affidabile e trasparente, senza mai perdere dati né rompere il puntamento al demone.

## Requirements

### Validated

(None yet — ship to validate)

### Active

- [ ] Plugin CLI Docker in Go, installabile in `~/.docker/cli-plugins/docker-dcontext`
- [ ] `dcontext create [name]` — avvia ambiente dind con persistenza e context dedicato
- [ ] `dcontext activate [name]` — attiva l'ambiente (switch context)
- [ ] `dcontext deactivate [name]` — disattiva e ripristina il context precedente
- [ ] `dcontext list` — elenca ambienti con stato, attività, dimensione, data creazione
- [ ] `dcontext remove [name]` — rimuove ambiente (container + context + dati)
- [ ] `dcontext export [name]` — esporta ambiente in tar.zstd
- [ ] `dcontext import [name]` — importa ambiente da tar.zstd
- [ ] Compatibilità con Docker CLI 27+ (formato plugin); demone dind appaiato alla versione del demone host

### Out of Scope

- Supporto macOS / Windows — Linux only
- dind rootless — si usa `docker:dind` ufficiale (privileged)
- Cluster multi-host / orchestrazione remota
- Web UI o interfaccia grafica

## Context

- L'utente usa Docker 20 sull'host: il plugin deve rilevare la versione del demone in esecuzione e scaricare la stessa versione di dind (il client supporta versioni 27+, ma l'ambiente deve appaiarsi al demone host)
- Directory ambiente: `~/.dcontext/environments/<name>/` (bind mount su `/var/lib/docker` del container dind)
- Context docker creato dal plugin: `dcontext-<name>`
- Container dind: nome `dcontext-<name>`, image `docker:dind-<versione>`, `--privileged`, rete host
- Problema noto: `DOCKER_HOST`/`DOCKER_CONTEXT` env var sovrascrivono il context docker — activate deve bloccare con errore chiaro se settate

## Constraints

- **Piattaforma**: Linux only — socket unix, no Docker Desktop
- **Versioni**: Docker CLI 27+ (metadata plugin v2); dind appaiato alla versione del demone host rilevata
- **Persistenza**: bind mount su host, non named volume
- **Attivazione**: esclusivamente tramite docker context nativo (nessun wrapper/eval di shell, nessuna env var)
- **Export**: tar del filesystem con dind fermo, compresso zstd (non split save+tar)
- **Docker Host**: Linux — si usa `docker:dind` ufficiale (privileged)

## Key Decisions

| Decision | Rationale | Outcome |
|----------|-----------|---------|
| Attivazione via docker context nativo | Un CLI plugin non può esportare env var nella shell padre; context è nativo, affidabile, persistente | — Pending |
| Docker context custom + switch | Ripristino del context precedente in deactivate (non solo `default`) | — Pending |
| Blocca activate se DOCKER_HOST/DOCKER_CONTEXT settate | Le env var sovrascrivono il context — activate sarebbe inefficace | — Pending |
| deactivate stoppa il container dind | Risparmio risorse; riavvio automatico all'activate | — Pending |
| remove blocca se ambiente attivo | Evita di rimuovere un ambiente in uso | — Pending |
| remove con conferma sì/--force | Cancellazione irrecuperabile della directory dati | — Pending |
| Persistenza su bind mount `~/.dcontext/environments/<name>/` | Export/import come tar diretto della directory; controllo diretto dei dati | — Pending |
| Export = tar.zstd del filesystem con dind fermo | Semplice e completo (immagini, volumi, tutto incluso) | — Pending |
| Import blocca se nome esiste, --force sovrascrive | Previene sovrascritture accidentali | — Pending |
| dind appaiato alla versione del demone host | Coerenza client/demone; il plugin funziona con qualunque versione host | — Pending |
| list ricca (stato, attivo, dimensione, data) | Utile per gestire più ambienti | — Pending |

## Testing & UAT Automation Contract

**Vincolo globale del ciclo di vita GSD: nessun test manuale.** Tutti i comportamenti user-facing devono essere verificati da test automatizzati — unit Go e/o script e2e bash. Un utente non deve mai eseguire step a mano per convalidare una fase.

- **Suite e2e:** `scripts/uat/t-*.sh` (harness condivisa `lib.sh`, HOME isolata, idempotenti, self-cleaning). Runner: `bash scripts/uat/run.sh` → esegue unit + tutti gli scenari, scrive `scripts/uat/results/RESULTS.json`, exit non-zero se un scenario fallisce.
- **Host clean (obbligatorio):** ogni esecuzione di test deve lasciare l'host pulito e non deve intaccare risorse esistenti. Il runner esegue PRE-FLIGHT (se esistono container `dcontext-*`, context `dcontext-*` o dir `/tmp/dctx-uat.*` pre-esistenti → ABORT senza toccarli, messaggio esplicito) e POST-CLEANUP (ogni risorsa creata dalla suite deve essere rimossa; altrimenti FAIL).
- **Gate di verifica:** con `workflow.test_automation: true` in `.planning/config.json`, il workflow verify-work esegue un gate deterministico prima dei checkpoint UAT: (1) la suite deve passare per intero, (2) ogni SUMMARY.md della phase deve avere `coverage:` block (mode legacy → HALT), (3) nessun deliverable può finire in `present[]` (tutti `human_judgment: false` con test passante). Il gate è implementato in `.opencode/gsd-core/workflows/verify-work.md` → step `uat_automation_gate`.
- **Entry point:** `make test-e2e` (runner), `make test-all` (unit + e2e + vet). Il gate completo è `make test-all`.
- **Ciclo di vita:** ogni PLAN.md deve includere nei `<verify>` l'esecuzione della suite e ogni SUMMARY.md DEVE avere un blocco `coverage:` nel frontmatter con UN ENTRY PER OGNI DELIVERABLE — `verification[].ref` punta al test che lo prova (unit Go o script `scripts/uat/t-XX.sh`) con `status` reale dell'ultima run, `human_judgment: false`. `uat.classify-coverage` deve dare `all_auto_covered: true`.
- **Vincolo hard:** nessun deliverable con `human_judgment: true` o `verification` vuota se esiste un modo per automatizzarlo. In caso contrario, motivazione obbligatoria.
- **Nuovi comportamenti:** ogni nuova feature richiede il suo scenario `t-*.sh` (o unit test) PRIMA della chiusura del plan.

## Current Milestone: v1.0 Core dind Environments

**Goal:** Plugin CLI Docker in Go per creare ambienti Docker isolati docker-in-docker, gestiti in modo affidabile e trasparente tramite docker context nativo.

**Target features:**
- create/activate/deactivate/list/remove ambienti dind con persistenza bind mount
- export/import ambiente in tar.zstd
- appaiamento versione dind ↔ demone host
- blocco activate con errore chiaro se DOCKER_HOST/DOCKER_CONTEXT settate

## Evolution

This document evolves at phase transitions and milestone boundaries.

**After each phase transition** (via `/gsd-transition`):
1. Requirements invalidated? → Move to Out of Scope with reason
2. Requirements validated? → Move to Validated with phase reference
3. New requirements emerged? → Add to Active
4. Decisions to log? → Add to Key Decisions
5. "What This Is" still accurate? → Update if drifted

**After each milestone** (via `/gsd-complete-milestone`):
1. Full review of all sections
2. Core Value check — still the right priority?
3. Audit Out of Scope — reasons still valid?
4. Update Context with current state

---
*Last updated: 2026-08-13 after milestone v1.0 start*
