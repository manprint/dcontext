# Phase 1: Scaffold, Registry & List - Discussion Log

> **Audit trail only.** Do not use as input to planning, research, or execution agents.
> Decisions are captured in CONTEXT.md — this log preserves the alternatives considered.

**Date:** 2026-08-13
**Phase:** 1-Scaffold, Registry & List
**Areas discussed:** Design registry, Output list, Politica reconcile, Install & layout

---

## Design registry

| Option | Description | Selected |
|--------|-------------|----------|
| Per-env | Un file env.json per ambiente — dati accanto al bind mount, export semplice | ✓ |
| Registry unico | Un registry.json centrale — più semplice da leggere, conflitti su scrittura | |
| Ibrido index+per-env | index.json centrale + env.json per-ambiente | |

**User's choice:** Per-env
**Notes:** Scelta coerenza con persistenza bind mount e export/import futuri

| Option | Description | Selected |
|--------|-------------|----------|
| Minimo+prevCtx | name, version, createdAt, status, previousContext, porta, digest | ✓ |
| Esteso con cache | + lastUsed, sizeCache, containerID | |
| Minimalista stateless | Solo name e createdAt, resto dedotto live | |

**User's choice:** Minimo+prevCtx
**Notes:** sizeCache scartato — SIZE calcolata live (D-08)

| Option | Description | Selected |
|--------|-------------|----------|
| Scan dir | List legge ~/.dcontext/environments/ e concilia con live | ✓ |
| Registry guidato | Registry centrale elenca nomi, dir orfane ignorate | |

**User's choice:** Scan dir

| Option | Description | Selected |
|--------|-------------|----------|
| Dir = identity | La dir è l'identità canonica | ✓ |
| ID nel file | ID stabile, dir rinominabile | |

**User's choice:** Dir = identity

| Option | Description | Selected |
|--------|-------------|----------|
| Atomic+flock | temp+rename con fsync + flock globale per mutanti | ✓ |
| Solo atomic | temp+rename, rischio concorrenza | |
| Defer a Phase 4 | Nessuna protezione in Phase 1 | |

**User's choice:** Atomic+flock
**Notes:** Infra lock preparata subito, enforcement pieno in Phase 4 (STATE-02)

| Option | Description | Selected |
|--------|-------------|----------|
| Sì, schema versionato | schemaVersion nel file, struttura stabile documentata | ✓ |
| No | Schema implicito | |

**User's choice:** Sì, schema versionato

---

## Output list

| Option | Description | Selected |
|--------|-------------|----------|
| 7 colonne | NAME STATUS ACTIVE VERSION IMAGE SIZE CREATED | ✓ |
| 4 colonne + verbose | Meno pulito con --verbose per dettagli | |
| Esteso | + CONTEXT e DATADIR | |

**User's choice:** 7 colonne

| Option | Description | Selected |
|--------|-------------|----------|
| Stile docker | Tabella con spazi, stile docker context ls | ✓ |
| Bordi ASCII | Tabella con bordi | |
| Fisso | Colonne larghezza fissa | |

**User's choice:** Stile docker

| Option | Description | Selected |
|--------|-------------|----------|
| Dal demone | du via docker exec nel dind — autorevole, lento; "-" se fermo | ✓ |
| Cache con refresh | sizeCache nel env.json, rinfrescata su reconcile | |
| du su dir host | Veloce, ignora contenuti runtime | |

**User's choice:** Dal demone

| Option | Description | Selected |
|--------|-------------|----------|
| Sì table|json|-q | Come da LIFE-04, campi stabili | ✓ |
| Rinvio json | Solo table e -q in v1 | |

**User's choice:** Sì table|json|-q

| Option | Description | Selected |
|--------|-------------|----------|
| * su currentContext | ACTIVE = currentContext in config.json | ✓ |
| * su container running | Stato container = attivo | |
| No active | Nessuna indicazione | |

**User's choice:** * su currentContext

| Option | Description | Selected |
|--------|-------------|----------|
| 4 stati + hint | running/stopped/missing/partial + hint riparazione | ✓ |
| 2 stati | Solo running/stopped, rotti omessi | |
| Stati + exit code | Stati estesi | |

**User's choice:** 4 stati + hint

---

## Politica reconcile

| Option | Description | Selected |
|--------|-------------|----------|
| On-demand | Ogni comando riconcilia, scrive solo se necessario; list rilegge live | ✓ |
| Sempre | Riscrittura del file a ogni comando | |
| Solo mutanti | list solo lettura, reconcile solo a comandi mutanti | |

**User's choice:** On-demand

| Option | Description | Selected |
|--------|-------------|----------|
| Mai distruggere | Corrotto → partial + hint; mai riscritto se ambiguo | ✓ |
| Quarantena e rebuild | .corrupt + ricreato con quanto deducibile | |
| Fail hard | Crash con errore chiaro | |

**User's choice:** Mai distruggere

| Option | Description | Selected |
|--------|-------------|----------|
| List read-only | List compone la vista, mai scrive stato | ✓ |
| List auto-repair | List riscrive env.json su drift | |

**User's choice:** List read-only

| Option | Description | Selected |
|--------|-------------|----------|
| Hints sì, auto-clean no | Hint "remove per pulire", niente auto-cancellazione | ✓ |
| Auto-repair | Ricreamento context se mancante | |

**User's choice:** Hints sì, auto-clean no

---

## Install & layout

| Option | Description | Selected |
|--------|-------------|----------|
| Make install | make install → go build + install -m 755 | ✓ |
| Script dedicato | install.sh con gestione versione/upgrade | |
| Manuale | Istruzioni README | |

**User's choice:** Make install

| Option | Description | Selected |
|--------|-------------|----------|
| Overwrite | Sovrascrittura binario, nessun check | ✓ |
| Version check | Verifica e chiede conferma su downgrade | |
| Niente | Nessun supporto upgrade esplicito | |

**User's choice:** Overwrite

| Option | Description | Selected |
|--------|-------------|----------|
| cmd+internal pkgs | cmd/dcontext + internal/dockerops/contextops/registry/list | ✓ |
| Package unico | Monolitico main | |
| Core+infra | Layout a livelli | |

**User's choice:** cmd+internal pkgs

| Option | Description | Selected |
|--------|-------------|----------|
| Modulo singolo | Go 1.24+, docker/cli, moby/moby, cobra | ✓ |
| Moduli multipli | Monorepo multi-module | |

**User's choice:** Modulo singolo

| Option | Description | Selected |
|--------|-------------|----------|
| Framework plugin ufficiale | plugin.Run, metadata auto | ✓ |
| Manuale | Metadata manuale + main custom | |

**User's choice:** Framework plugin ufficiale

| Option | Description | Selected |
|--------|-------------|----------|
| Test unitari | Registry atomicità/corruzione/scan + golden list | ✓ |
| No unitari | Solo e2e manuali | |

**User's choice:** Test unitari

---

## the agent's Discretion

Nessuna area delegata all'agente — tutte le decisioni esplicite. Dettagli implementativi liberi.

## Deferred Ideas

- `--format json` esteso (LIFE-09) → v2
- `sizeCache` nel env.json → scartato (size live)
- Auto-repair context mancanti → scartato (hint soltanto)
