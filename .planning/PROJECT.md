# dcontext

## What This Is

Plugin CLI per Docker (`docker dcontext <command>`) che crea ambienti Docker isolati con docker-in-docker (dind). Ogni ambiente è un container `docker:dind` con persistenza su bind mount host, gestito tramite i meccanismi nativi `docker context`: `activate` punta il client verso il demone dell'ambiente, `deactivate` ripristina il demone host originario.

## Core Value

Switchare avanti e indietro tra ambienti Docker isolati e il demone host in modo affidabile e trasparente, senza mai perdere dati né rompere il puntamento al demone.

## Requirements

### Validated

 - ✓ Plugin install/discovery, registry, live-reconciled list — v1.0
 - ✓ Create, TLS, version pairing, persistence, rollback — v1.0
 - ✓ Activate/deactivate/remove, guards, broken-state recovery — v1.0
 - ✓ Export/import tar.zstd, metadata safety, atomic rollback, locking — v1.0
 - ✓ Custom-image create (curated map, pinned refs, digest capture, non-blocking version warning), help listing, import imageReference — v1.3

### Active

(none — all v1.3 requirements shipped; see `REQUIREMENTS.md`)

### Out of Scope

- Supporto macOS / Windows — Linux only
- dind rootless — si usa `docker:dind` ufficiale (privileged)
- Cluster multi-host / orchestrazione remota
- Web UI o interfaccia grafica

## Current Milestone: v1.3 custom-image (shipped)

**Goal:** Let users select a curated, tested custom dind image via `create --custom-image <name>`, preserving existing behavior, data streams, and safety guarantees.

**Target features:**
- [x] `create --custom-image <name>` flag selecting from a built-in curated tested list; full image refs stay internal to the mapping
- [x] Curated list (verified present on GHCR): `dind-official-full` → `ghcr.io/manprint/dind-official-full:1.0.3`; `dind-official-full-minimal` → `ghcr.io/manprint/dind-official-full-minimal:1.0.3`
- [x] Custom images used as-is (no host-version chain resolution); image digest captured at pull; stderr version-mismatch warning preserved (non-blocking)
- [x] `create --help` documents the flag and lists the tested custom images
- [x] Automated unit + e2e verification incl. a dedicated custom-image UAT scenario; suite stays clean/self-cleaning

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
| Attivazione via docker context nativo | Un CLI plugin non può esportare env var nella shell padre | ✓ v1.0 |
| Docker context custom + switch | Ripristino del context precedente in deactivate | ✓ v1.0 |
| Blocca activate se override env vars settate | Le env var sovrascrivono il context | ✓ v1.0 |
| Export/import su filesystem bind-mounted | Preserva dati dind e rende possibile tar.zstd | ✓ v1.0 |
| Pull immagine prima del bootstrap | Cold-host create non deve usare immagine assente | ✓ v1.0 |
| Lock globale breve + lock per ambiente/porta | Concorrenza deterministica senza corruzione | ✓ v1.0 |

## Testing & UAT Automation Contract

**Vincolo globale del ciclo di vita GSD: nessun test manuale.** Tutti i comportamenti user-facing devono essere verificati da test automatizzati — unit Go e/o script e2e bash. Un utente non deve mai eseguire step a mano per convalidare una fase.

- **Suite e2e:** `scripts/uat/t-*.sh` (harness condivisa `lib.sh`, HOME isolata, idempotenti, self-cleaning). Runner: `bash scripts/uat/run.sh` → esegue unit + tutti gli scenari, scrive `scripts/uat/results/RESULTS.json`, exit non-zero se un scenario fallisce.
- **Host clean (obbligatorio):** ogni esecuzione di test deve lasciare l'host pulito e non deve intaccare risorse esistenti. Il runner esegue PRE-FLIGHT (se esistono container `dcontext-*`, context `dcontext-*` o dir `/tmp/dctx-uat.*` pre-esistenti → ABORT senza toccarli, messaggio esplicito) e POST-CLEANUP (ogni risorsa creata dalla suite deve essere rimossa; altrimenti FAIL).
- **Gate di verifica:** con `workflow.test_automation: true` in `.planning/config.json`, il workflow verify-work esegue un gate deterministico prima dei checkpoint UAT: (1) la suite deve passare per intero, (2) ogni SUMMARY.md della phase deve avere `coverage:` block (mode legacy → HALT), (3) nessun deliverable può finire in `present[]` (tutti `human_judgment: false` con test passante). Il gate è implementato in `.opencode/gsd-core/workflows/verify-work.md` → step `uat_automation_gate`.
- **Entry point:** `make test-e2e` (runner), `make test-all` (unit + e2e + vet). Il gate completo è `make test-all`.
- **Ciclo di vita:** ogni PLAN.md deve includere nei `<verify>` l'esecuzione della suite e ogni SUMMARY.md DEVE avere un blocco `coverage:` nel frontmatter con UN ENTRY PER OGNI DELIVERABLE — `verification[].ref` punta al test che lo prova (unit Go o script `scripts/uat/t-XX.sh`) con `status` reale dell'ultima run, `human_judgment: false`. `uat.classify-coverage` deve dare `all_auto_covered: true`.
- **Vincolo hard:** nessun deliverable con `human_judgment: true` o `verification` vuota se esiste un modo per automatizzarlo. In caso contrario, motivazione obbligatoria.
- **Nuovi comportamenti:** ogni nuova feature richiede il suo scenario `t-*.sh` (o unit test) PRIMA della chiusura del plan.

## Current State: v1.3 shipped 2026-08-17

**Result:** v1.2 shipped. v1.3 custom-image shipped — Phase 13 complete: custom-image UAT scenarios (t-31 create both names, t-32 no-daemon help matrix, t-33 roundtrip), ghcr PRE-FLIGHT + skip recording in the runner, and the docs sweep (D-61). All v1.3 requirements validated in `REQUIREMENTS.md`; phase numbering continues at 14.

**Target features:**
- create/activate/deactivate/list/remove ambienti dind con persistenza bind mount
- export/import ambiente in tar.zstd con PAX xattr/ACL e rollback
- appaiamento versione dind ↔ demone host e pull cold-host corretto
- locking concorrente globale/per-env/per-porta
- `create --custom-image <name>` con lista curata e testata di immagini dind custom

## Active Requirements And Context

- `create` resolves the image either via the host-version dind tag chain (default) or from a curated custom-image list (`--custom-image <name>`); custom refs are used as-is with digest capture.
- Preserve stdout as data plane: list output, plugin metadata, and export archives remain byte-clean.
- Preserve stderr as diagnostic plane: logs, status, prompts, and errors stay off stdout.
- Use existing automated testing contract; no manual-only acceptance.
- Detailed atomic requirements and deferred/out-of-scope decisions live in `REQUIREMENTS.md`.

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
*Last updated: 2026-08-17 after shipping v1.3 milestone*
