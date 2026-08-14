# Phase 1: Scaffold, Registry & List - Context

**Gathered:** 2026-08-13
**Status:** Ready for planning

<domain>
## Phase Boundary

Il plugin `docker dcontext` è installabile e rilevabile da Docker CLI 27+, mantiene un registro stato affidabile per-ambiente e mostra gli ambienti con stato riconciliato contro container/context live. Questo phase copre: contratto plugin (VER-02), lista ambienti (LIFE-04), registro env.json (STATE-01) e il client host pinnato (SEC-03). Nessun comando di mutazione ambienti (create/activate/remove) in questo phase — solo `list` come comando user-facing.

</domain>

<decisions>
## Implementation Decisions

### Registry (stato per-ambiente)
- **D-01:** Stato per-env: un `env.json` per ambiente in `~/.dcontext/environments/<name>/` — dati accanto al bind mount, export/import semplice, nessun lock globale sul registry — **Reversibility:** costly — export/import (Phase 4) e `list` dipendono dalla posizione; spostare dopo richiede migrazione dati
- **D-02:** Campi env.json: `schemaVersion`, `name`, `version` (versione dind), `createdAt`, `status`, `previousContext` (settato al primo activate), `port` (allocata in Phase 2), `digest` immagine (Phase 2). Nessuna cache size nel file (D-08 risolve size live)
- **D-03:** Discovery lista via scan della dir `~/.dcontext/environments/`: ogni sottodir è un ambiente; dir senza env.json leggibile mostrata come `partial`
- **D-04:** Identità canonica = dir ambiente. Se la dir sparisce l'ambiente è morto; il nome ambiente coincide con il nome della dir
- **D-05:** Scrittura atomica: temp file + rename, con fsync. Flock globale (`~/.dcontext/.lock`) per comandi che mutano stato (Phase 1: nessuno, ma infra preparata); letture senza lock
- **D-06:** Schema versionato: campo `schemaVersion` in ogni env.json; struttura stabile documentata (ARCHITECTURE.md), migrazione su bump

### Output list
- **D-07:** 7 colonne: NAME, STATUS, ACTIVE, VERSION, IMAGE, SIZE, CREATED; ordine ambienti: per stato (running/stopped/missing/partial), poi alfabetico
- **D-08:** Stile tabella docker (spazi, stile `docker context ls`, tabwriter); SIZE calcolata dal demone dind (du via docker exec), `-` se ambiente fermo
- **D-09:** Flag `--format table|json` e `-q` in Phase 1; JSON con campi stabili `name/status/active/version/image/size/created` (niente `sizeCache`)
- **D-10:** ACTIVE = `*` accanto all'ambiente il cui context `dcontext-<name>` è il `currentContext` attuale in `~/.docker/config.json`
- **D-11:** 4 stati: `running`/`stopped`/`missing` (container assente ma dir+env.json presenti)/`partial` (dir senza env.json valido); hint di riparazione mostrati come nota (es. "remove per pulire")

### Politica reconcile
- **D-12:** Reconcile on-demand: ogni comando riconcilia (rilegge container/context live), aggiorna il file solo se necessario; `list` è read-only e compone la vista da live + env.json — **Reversibility:** reversible
- **D-13:** Mai distruggere stato: env.json corrotto (JSON invalido) → `partial` con hint "corrotto"; stato ambiguo mai riscritto automaticamente; nessuna auto-cancellazione — **Reversibility:** one-way — cancellare dati è irreversibile, quindi la politica è per design
- **D-14:** Hint di riparazione sì, auto-repair no: container/context mancanti → stato `missing` + hint; nessun ricreamento automatico di context/container

### Install & layout
- **D-15:** Install via Makefile: `make install` → `go build` + `install -m 755` a `~/.docker/cli-plugins/docker-dcontext`
- **D-16:** Aggiornamento = overwrite binario; il plugin funziona anche con ambiente attivo (re-exec usa la CLI originale via `DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND`)
- **D-17:** Layout: modulo singolo Go con `cmd/dcontext` (main + plugin.Run) e package interni `internal/dockerops` (host client pinnato), `internal/contextops` (re-exec CLI per context store), `internal/registry` (env.json), `internal/list` — **Reversibility:** costly — molti call site dipendono dai nomi package; rinominare dopo Phase 3+ tocca tutto
- **D-18:** Entrypoint: framework plugin ufficiale `github.com/docker/cli/cli-plugins/plugin.Run` — metadata subcomando hidden auto-registrato, stdout pulito, gestione flag globali
- **D-19:** Test unitari obbligatori: registry (atomicità, corruzione, dir scan) + golden test output list (table, json, -q, zero ambienti)

### the agent's Discretion
- Nessuna area ha delegato scelte all'agente: tutte le decisioni sono esplicite sopra. Restano discrezionali solo dettagli implementativi (nomi file, helper funzioni, messaggi errore non definiti).

</decisions>

<canonical_refs>
## Canonical References

**Downstream agents MUST read these before planning or implementing.**

### Roadmap e requisiti
- `.planning/ROADMAP.md` — Phase 1: goal, success criteria, requirements VER-02, LIFE-04, STATE-01, SEC-03
- `.planning/REQUIREMENTS.md` — definizioni complete di VER-02, LIFE-04, STATE-01, SEC-03
- `.planning/PROJECT.md` — contesto progetto, vincoli piattaforma/versioni, decisioni chiave

### Ricerca milestone
- `.planning/research/SUMMARY.md` — sintesi: stack (Go 1.24+, docker/cli v29.7.2+incompatible, moby/moby client v0.5.1, cobra), doppio canale, decisioni create-time
- `.planning/research/STACK.md` — dettaglio librerie/versioni, contratto plugin SchemaVersion "0.1.0", pattern re-exec, host client pinned
- `.planning/research/ARCHITECTURE.md` — componente `registry/`, `dockerops/` (client pinnato `unix:///var/run/docker.sock`), `contextops/` (re-exec), struttura env.json, pattern write-ahead
- `.planning/research/PITFALLS.md` — pitfall: demone sbagliato (SEC-03), env-var override, packaging plugin, output stdout/stderr

### Specifiche rilevanti
- Nessun external spec — decisioni sopra complete per il planning

</canonical_refs>

<code_context>
## Existing Code Insights

### Reusable Assets
- Nessun codice esistente (progetto greenfield). Ricerca milestone come unica fonte

### Established Patterns
- Doppio canale: moby SDK per engine ops (host client pinnato) + re-exec CLI per context store — pattern vincolante dall'architettura
- stdout riservato all'output dei comandi, stderr a log/diagnosi — vincolo contratto plugin
- SchemaVersion "0.1.0" per metadata plugin (non esiste "metadata v2")

### Integration Points
- `~/.docker/config.json` — lettura `currentContext` per ACTIVE (mai scrittura)
- `~/.docker/cli-plugins/docker-dcontext` — binario plugin
- `unix:///var/run/docker.sock` — host client per reconcile (container inspect)
- `~/.dcontext/environments/<name>/env.json` + `~/.dcontext/.lock` — nuovo state layer

</code_context>

<specifics>
## Specific Ideas

Nessun riferimento specifico dell'utente oltre le decisioni — approcci standard accettati dove non esplicitato.

</specifics>

<deferred>
## Deferred Ideas

- `--format json` completo con campi estesi — rinviato a v2 (LIFE-09), in Phase 1 solo campi stabili base
- `sizeCache` nel env.json — scartato per scelta D-08 (size live dal demone)
- Auto-repair context mancanti — scartato (D-14), resta hint di riparazione

</deferred>

---

*Phase: 1-Scaffold, Registry & List*
*Context gathered: 2026-08-13*
