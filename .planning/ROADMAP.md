# Roadmap: dcontext

## Overview

Milestone v1.0 "Core dind Environments": plugin CLI Docker in Go che crea ambienti docker-in-docker isolati con persistenza su bind mount, gestiti tramite docker context nativi. Percorso: fondamenta (scaffold plugin, registro stato, `list`) → creazione con appaiamento versione e sicurezza TLS → switch attiva/disattiva e rimozione con guardia e recupero stati rotti → export/import con locking. L'ordine segue le dipendenze di ricerca: registry+dockerops prima di create; create prima di activate (lifecycle) e di export/import (logica riusata); guardia env-var nel primo comportamento user-facing.

## Phases

**Phase Numbering:**

- Integer phases (1, 2, 3): Planned milestone work
- Decimal phases (2.1, 2.2): Urgent insertions (marked with INSERTED)

Decimal phases appear between their surrounding integers in numeric order.

- [x] **Phase 1: Scaffold, Registry & List** - Plugin installabile/rilevabile, registro env.json affidabile, `list` con stato riconciliato
- [x] **Phase 2: Create & Version Pairing** - Ambienti dind sicuri (TLS), persistenti, appaiati alla versione del demone host, senza orfani
- [x] **Phase 3: Activate, Deactivate & Remove** - Switch di context affidabile con guardia env-var, restore del context precedente, rimozione sicura e recupero stati rotti (completed 2026-08-13)
- [x] **Phase 4: Export, Import & Locking** - Backup/restore in tar.zstd consistente e sicuro, lock contro corruzione concorrente (completed 2026-08-14)

## Phase Details

### Phase 1: Scaffold, Registry & List

**Goal**: Il plugin è installabile e rilevabile da Docker CLI 27+, mantiene un registro stato affidabile per ambiente e mostra gli ambienti con stato riconciliato contro container/context live.
**Depends on**: Nothing (first phase)
**Requirements**: VER-02, LIFE-04, STATE-01, SEC-03
**Success Criteria** (what must be TRUE):

  1. Utente installa il plugin: binario `docker-dcontext` in `~/.docker/cli-plugins/` con mode 0755; `docker help` elenca dcontext; `docker info` non segnala plugin invalidi
  2. Contratto metadata valido: il subcomando nascosto emette JSON puro (SchemaVersion "0.1.0", Vendor); log e diagnosi su stderr, stdout riservato all'output dei comandi (script-safe con `--format`)
  3. `dcontext list` mostra NAME, STATUS, ACTIVE (`*`), VERSION, IMAGE, SIZE, CREATED con `--format table|json` e `-q`; funziona con zero ambienti, con ambienti fermi (SIZE `-` per fermi) e con ambienti il cui container/context è stato rimosso esternamente (stato riconciliato + hint di riparazione)
  4. Lo stato è autorevole: env.json scritto atomicamente (temp+rename); ogni comando riconcilia metadati vs container/context live; stato mancante o corrotto gestito senza crash
  5. Tutte le operazioni host passano dal client esplicito pinnato a `unix:///var/run/docker.sock` (mai il client ambientale che segue il context corrente): `list` e reconcile funzionano anche mentre un ambiente dcontext è attivo

**Plans**: 2 plans

Plans:

- [ ] 01-01-PLAN.md — Plugin contract + registry core (tracer: plugin.Run entrypoint, env.json schema, atomic write + flock, zero-env list render)
- [ ] 01-02-PLAN.md — List reconcile live (dockerops pinned client SEC-03, contextops re-exec, status mapping, SIZE, golden tests)

### Phase 2: Create & Version Pairing

**Goal**: L'utente crea ambienti dind funzionanti, sicuri per default (TLS ON, loopback), persistenti e appaiati alla versione del demone host; un create fallito non lascia orfani. Fase più grande: qui si decidono TLS/SAN/persistenza cert, allocazione porta per-ambiente e verifica/registrazione storage driver.
**Depends on**: Phase 1
**Requirements**: LIFE-01, LIFE-08, VER-01, SEC-02, STATE-03
**Success Criteria** (what must be TRUE):

  1. `dcontext create <nome>` consegna un ambiente funzionante: container `dcontext-<nome>` (privileged, rete host), bind mount `~/.dcontext/environments/<nome>/` su `/var/lib/docker`, context `dcontext-<nome>`; `docker --context dcontext-<nome> info` riesce subito dopo il create (wait-ready con timeout)
  2. La versione dind è appaiata al demone host: rilevazione `ServerVersion()`, tag chain `<X.Y.Z>-dind` → `<X.Y>` → `<X>` con verifica manifest; tag risolto e digest registrati nello stato (mai `latest`)
  3. L'ambiente è sicuro per default: TLS ON con SAN localhost/127.0.0.1, certificati persistiti nel dir ambiente (sopravvivono ai restart), daemon esposto solo su `127.0.0.1:<porta allocata>`, context creato con cert paths
  4. Nomi fuori `[a-z0-9._-]` rifiutati con errore chiaro prima di qualunque mutazione di stato
  5. Un create fallito non lascia orfani: cleanup di container/context/dir parziali (write-ahead + rollback idempotente); verifica storage driver con warning

**Plans**: 3/3 plans executed

Plans:

- [x] 02-01-PLAN.md — Foundation: name validation (LIFE-08), port allocation (D-20), version pairing detection (VER-01 tag chain + digest), env.json port/digest schema (D-34) — unit tests
- [x] 02-02-PLAN.md — Create orchestration: two-phase dind start, TLS wait-ready, pairing verify, write-ahead + rollback, e2e t-09..t-14, SUMMARY coverage
- [x] 02-03-PLAN.md — Gap closure: pull resolved image before bootstrap, deterministic image-absent coverage, and rollback evidence (INT-01)

### Phase 3: Activate, Deactivate & Remove

**Goal**: L'utente passa in modo affidabile tra ambiente e demone host (guardia env-var, restore del context precedente) e rimuove ambienti in sicurezza, inclusi quelli in stati parziali/rotti. Cuore del valore: lo switch che "funziona davvero", pattern Guard → Verify → Activate.
**Depends on**: Phase 2
**Requirements**: LIFE-02, LIFE-03, LIFE-05, SEC-01, STATE-04
**Success Criteria** (what must be TRUE):

  1. `dcontext activate <nome>` avvia il container se fermo (wait-ready con timeout, log su crash), esegue `docker context use dcontext-<nome>`, salva `previousContext` nello stato e verifica `currentContext` rileggendo config.json; activate ripetuto subito dopo create funziona senza errori
  2. `dcontext deactivate <nome>` ripristina il context registrato all'attivazione (non `default`, non quello corrente) e ferma il container con graceful timeout
  3. `activate`/`deactivate` bloccano se `DOCKER_HOST`/`DOCKER_CONTEXT` sono settate: errore chiaro che elenca la variabile e l'istruzione `unset`, nessuna mutazione di stato
  4. `dcontext remove <nome>` blocca se l'ambiente è attivo; chiede conferma (o `--force`); ordine sicuro: stop → `docker context rm` → rimozione dir via helper container (file root-owned), con verifica dell'eliminazione
  5. Stati parziali/rotti recuperabili: `list` mostra `missing`/`partial` con hint di riparazione; `remove` gestisce ambienti rotti; deactivate dopo uno switch manuale dell'utente ripristina comunque il context dell'attivazione

**Plans**: 3/3 plans executed

Plans:

- [x] 03-03-PLAN.md

- [x] 03-01-PLAN.md
- [x] 03-02-PLAN.md

- TBD (da pianificare con /gsd-plan-phase)

### Phase 4: Export, Import & Locking

**Goal**: L'utente esporta/importa ambienti come singolo file tar.zstd consistente e sicuro (dind fermo, xattr/ACL preservate, anti tar-slip); comandi concorrenti non corrompono lo stato (flock globale + per-ambiente).
**Depends on**: Phase 2 (riusa la logica di create; helper lock scaffoldato in Phase 1, enforcement pieno qui)
**Requirements**: LIFE-06, LIFE-07, SEC-04, STATE-02
**Success Criteria** (what must be TRUE):

  1. `dcontext export <nome>` produce `<nome>-<timestamp>.tar.zst` con dind fermo e tenuto fermo durante l'archiviazione, pipeline in streaming (niente buffer in memoria), scrittura su temp + rename atomico
  2. `dcontext import <file>` ripristina l'ambiente end-to-end: blocco se il nome esiste (salvo `--force`), estrazione in dir temp + swap atomico, avvio del daemon e context ricreato; rollback completo su fallimento
  3. Integrità e sicurezza dei dati: xattr/ACL preservate (PAX), validazione anti tar-slip su ogni entry, verifica archive (`zstd -t` + lista contenuti) prima di scrivere, check spazio libero
  4. Comandi concorrenti non corrompono lo stato: flock globale + per-ambiente non bloccante con errore "busy" chiaro
  5. Golden test di identità: create → pull immagine → export → destroy → import → immagini/container identici all'originale

**Plans**: 5/7 plans executed

Plans:

- [x] 04-01-PLAN.md — Global/per-environment locking enforcement and module provenance gate
- [x] 04-02-PLAN.md — Streaming PAX/zstd archive engine and export command
- [x] 04-03-PLAN.md — Validated import, atomic force replacement, and rollback
- [x] 04-04-PLAN.md — Automated UAT t-22 through t-26 and coverage evidence
- [x] 04-05-PLAN.md — Gap closure: semantic t-25 mount comparison, owned EXIT cleanup, repeated full-gate evidence
- [ ] 04-06-PLAN.md — Gap closure: independent create lock handoff, durable port reservation, repeated t-12 proof (INT-02)
- [ ] 04-07-PLAN.md — Gap closure: semantic t-22 mounts, owned failure cleanup, fresh Phase 4 evidence (INT-03)

## Progress

**Execution Order:**
Phases execute in numeric order: 1 → 2 → 3 → 4

| Phase | Plans Complete | Status | Completed |
|-------|----------------|--------|-----------|
| 1. Scaffold, Registry & List | TBD | Complete | 2026-08-13 |
| 2. Create & Version Pairing | 3/3 | Complete | 2026-08-14 |
| 3. Activate, Deactivate & Remove | 3/3 | Complete    | 2026-08-13 |
| 4. Export, Import & Locking | 5/5 | Complete    | 2026-08-14 |

## Backlog

### Phase 999.1: Follow-up — CR-01 fresh-host bootstrap ordering (BACKLOG)

**Goal:** Confirm `dcontext create` succeeds on a host where the resolved dind image is not cached (daemon auto-pull during bootstrap).
**Source phase:** Phase 2 — Create & Version Pairing
**Deferred at:** 2026-08-13 (Phase 2 verification — CR-01)
**Reason:** Code review CR-01 flagged pull-before-bootstrap ordering. Verification assessed the daemon auto-pulls missing images on `ContainerStart` (documented Docker behavior), so the architecture is sound — but no image-absent fixture existed to exercise it. This is a verification gap, not a goal failure: all 5 Phase 2 success criteria passed under cached-image conditions.
**Action:** On a host without `docker:29.7.2-dind` cached, run `docker dcontext create env-x`; expect exit 0, `env.json` reaches `running`, context TLS-reachable. (If `docker pull` is ever required, the pipeline must explicitly pull before bootstrap — swap steps 6/8 in `internal/create/create.go`.)
