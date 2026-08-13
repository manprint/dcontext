# Project Research Summary

**Progetto:** dcontext — plugin CLI Docker (Go) per ambienti docker-in-docker isolati con docker context nativi
**Dominio:** CLI plugin Docker / docker-in-docker / gestione contesti — Linux only
**Ricercato:** 2026-08-13
**Confidence:** MEDIUM-HIGH (decisioni core verificate su fonti primarie: sorgente docker/cli, docs.docker.com, manifest docker-library; più MEDIUM su aspetti web-only)

## Executive Summary

dcontext è un plugin CLI Docker (`docker dcontext <cmd>`) che crea ambienti Docker isolati: ogni ambiente è un container `docker:dind-<versione>` con persistenza su bind mount (`~/.dcontext/environments/<name>/` → `/var/lib/docker`), gestito interamente tramite `docker context` nativo. Il valore core è uno switch avanti/indietro tra ambienti e demone host **affidabile, trasparente e senza mai rompere il puntamento al demone**. Gli esperti costruiscono questo tipo di tool con due canali d'integrazione ben separati: la **moby SDK** (github.com/moby/moby/client) per tutte le operazioni engine sul demone host — con client esplicito pinnato a `unix:///var/run/docker.sock`, mai il client del framework che segue il context corrente — e il **re-exec della CLI docker** (`DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND`) per le operazioni sul context store (`docker context create/use/rm`), che non ha API engine. Struttura consigliata: `plugin.Run` (framework ufficiale docker/cli) + cobra, stato persistente per-ambiente in `env.json` con `previousContext` catturato al momento dell'attivazione, export/import come tar.zstd streamed in Go puro (archive/tar + klauspost/compress, niente binari esterni).

I rischi principali, tutti documentati con failure mode reali su docker/cli e moby, sono quattro: (1) `DOCKER_HOST`/`DOCKER_CONTEXT` che svuotano silenziosamente l'attivazione via context — da bloccare con guardia preflight; (2) il plugin che, usando il client ambientale, opera sul demone **sbagliato** (quando un ambiente è attivo, ogni operazione host finisce dentro il dind — trappola ricorsiva); (3) integrità di export/import su una dir `/var/lib/docker` root-owned, driver-specific e con xattr/ACL da preservare — stop del dind obbligatorio, pipeline interamente in Go, validazione anti tar-slip; (4) pairing di versione dind↔host su un tag space irregolare (tag mancanti, breaking major 29.x con containerd snapshotter, SDK Go docker/docker deprecato da v29). Mitigazioni: guardia env-var condivisa, host client pinnato, TLS dind **ON** con SAN + certificati persistiti (bind mount `/certs`), tag chain `docker:<X.Y.Z>-dind` → `<X.Y>` → `<X>` con `manifest inspect` e digest registrato nello stato, SDK moby con negoziazione API.

L'ordine di costruzione raccomandato dai pattern di dipendenza: scaffold+registro+`list` → `create` con pairing versione (fase più grande, dove si decidono TLS, porta, storage driver) → `activate`/`deactivate` con guardia e restore del context precedente → `remove` con gestione orfani → `export`/`import` con locking e hardening di sicurezza. Due decisioni di architettura devono essere **landate in create**, non posticipate: la modalità TLS (cambia tutto il plumbing endpoint/cert) e l'allocazione porta per-ambiente (altrimenti due ambienti non convivono).

## Key Findings

### Stack Consigliato

Stack compatto e tutto pure-Go (static binary, niente cgo). Il modulo docker/cli non ha go.mod root → tag `+incompatible`. Fonte: STACK.md (confidenza MEDIUM, cross-verificata su sorgente docker/cli e pkg.go.dev).

**Tecnologie core:**
- **Go 1.24+** (verificare floor esatto al phase start, vedi gap) — i plugin CLI Docker devono essere eseguibili standalone
- **github.com/docker/cli** (`cli-plugins/plugin`, `cli-plugins/metadata`, `cli/command`, `cli/config`) **v29.7.2+incompatible** (floor v27.x) — framework plugin ufficiale: `plugin.Run()` è l'entrypoint sanzionato, aggiunge da solo il subcomando nascosto `docker-cli-plugin-metadata`, gestisce i flag globali (`-D`, `--context`, `--config`) e setta `DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND` per il re-exec; 305 plugin lo importano
- **github.com/moby/moby/client v0.5.1** — SDK Engine API canonico dopo lo split docker/docker→moby/moby; `client.New(client.FromEnv)` con negoziazione API **default** (corretto contro demone host di qualunque versione); il vecchio path `github.com/docker/docker/client` è legacy e **deprecato da Docker v29** — mai usarlo per codice nuovo
- **github.com/spf13/cobra v1.9.x** — obbligatorio: `plugin.Run` firma `func(command.Cli) *cobra.Command`; stdlib `flag` non si innesta nel framework
- **github.com/klauspost/compress/zstd v1.19.2** — zstd puro Go (2.565 importers, fuzzed, STABLE), streaming su `io.Writer`/`io.Reader` sotto `archive/tar`, formato standard interop con CLI `zstd`; niente DataDog/zstd (cgo)

**Scelte anti-pattern da evitare:** pacchetti interni `cli/command/context` e `cli/context/store` (API instabile, albero dipendenze enorme); scrittura manuale di `~/.docker/contexts/meta/…/meta.json` (formato non documentato, rompe il puntatore al demone — il failure mode esatto del progetto); docker/go-sdk/context sul path critico activate/deactivate (WIP pre-1.0, API instabile — rivalutare a milestone successivi); `docker` da PATH quando `DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND` è settato (può risolvere una versione CLI diversa → mismatch del context store).

### Funzionalità Attese

Fonte: FEATURES.md (confidenza MEDIUM). Tutto il milestone v1.0 è P1.

**Table stakes (must have, v1.0):**
- `create [name]` — validazione nome (regex `[a-z0-9._-]`), pairing versione host→dind, context + container + state file
- `activate [name]` — guardia env-var (`DOCKER_HOST`/`DOCKER_CONTEXT` → blocco con errore e istruzione `unset`), autostart con wait-ready (timeout ~60-90s, log del container su crash), salvataggio `previousContext` nello stato
- `deactivate [name]` — ripristina il context registrato **all'attivazione** (non quello corrente), solo se ancora `dcontext-<name>`; `docker stop` del container
- `list` — tabella stile `docker context ls`: NAME, STATUS (running/stopped/exited/**missing**), ACTIVE (`*`), VERSION, IMAGE, SIZE, CREATED; `--format table|json|go-template`, `-q`
- `remove [name]` — blocca se attivo, conferma y/N o `--force`, ordine sicuro: ripristina context → `docker rm` → `docker context rm` → rm dir (mai `rm -rf` come utente su dir root-owned — helper container)
- `export`/`import` — tar.zstd con dind **fermo**; verifica archive (`zstd -t`, lista contenuti) prima di scrivere; import su nome esistente → blocco salvo `--force`; rollback completo su fallimento
- Pairing versione dind↔host automatico + TLS dind ON con context con cert paths

**Differentiators (vantaggio competitivo):**
- **Pairing versione automatico** — nessun mismatch client↔demone; GitLab/GitHub CI richiedono pin manuale
- **deactivate ripristina il context precedente, non `default`** — utenti con colima/remoto/desktop non sbalzati; richiede state file (nessun tool equivalente lo fa)
- **Blocco env var con diagnosi actionable** — il CLI nativo solo WARNING, non blocca (docker/cli#1932)
- **Export/import a file unico con dind fermo** — snapshot consistente di immagini+volumi+container
- **list con dimensione + stato container** — `docker context ls` non li mostra

**Defer (v1.x / v2+):** `--format json` completo, `--image-version` override, sha256 sidecar, completion shell, `--keep-running` su export, warning storage driver vfs; v2+: multi-profilo, pause, companion web, rootless dind (esplicitamente out of scope).

**Anti-features:** eval/shell-wrapper (un plugin non può esportare env nella shell padre), TLS dind off (con rete host = root RCE su LAN), multi-host, named volume (rompe export come tar di una dir), pruning automatico, UI/dashboard, forzare compose.

### Architettura

Fonte: ARCHITECTURE.md (confidenza HIGH — sorgente docker/cli, context store locale verificato, manifest official-images). Doppio canale d'integrazione:

1. **moby SDK per le operazioni engine host** (`dockerops/`) — client esplicito pinnato a `unix:///var/run/docker.sock` con `WithAPIVersionNegotiation`; mai `dockerCLI.Client()` (segue il context corrente → quando un ambiente è attivo parlerebbe al dind; `create B` durante `A` attivo creerebbe B **dentro** A)
2. **re-exec CLI docker per il context store** (`contextops/`) — `exec.Command(os.Getenv(DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND), "context", "create/use/rm", …)`, args slice senza shell; il context store non ha API engine, la CLI è l'interfaccia supportata; dcontext non scrive mai `~/.docker/contexts/` né `config.json`

**Componenti:** `cmd/` (cobra, unico punto che tocca il plugin SDK) · `state/` (registro ambienti `~/.dcontext/environments/<name>/env.json`: name, created, daemonVersion, dindImage, containerID, status, **previousContext**; scritture atomiche temp+rename; è l'unica verità persistente scritta dal plugin) · `dockerops/` (host client, version detection, container lifecycle, wait-ready) · `contextops/` (guardia env-var, context create/use/rm, verifica su config.json) · `export/` (pipeline tar+zstd in Go, unico componente con I/O pesante e input non fidato) · `lock/` (flock globale `~/.dcontext/.lock` + per-env, `LOCK_NB` → errore "busy").

**Pattern chiave:** (1) write-ahead metadata + reconciliation — `env.json` con `status` scritto prima di ogni op, ogni comando riconcilia metadati vs realtà (container/context sono attori esterni); (2) Guard → Verify → Activate — preflight env-var, cattura `currentContext` da config.json, `docker context use`, ri-lettura di config.json per verifica; (3) explicit host client; (4) pipeline con rollback idempotente (create/import/remove); (5) lock globali vs per-env.

**Dettagli operativi chiave:** container dind `dcontext-<name>`, `--privileged`, rete host, bind `data:/var/lib/docker`; endpoint context `tcp://127.0.0.1:<porta>`; pairing via `ServerVersion()` (mai `Ping().APIVersion`, che è il livello API) con fallback tag `docker:<X.Y.Z>-dind` → `<X.Y>` → `<X>`; export: stop dind → `tar.NewWriter(zstd.NewWriter(out))` con `--xattrs-include='*' --acls` (PAX) → `Close()` del frame zstd obbligatorio; import: validazione path di ogni header tar prima di scrivere.

### Pitfall Critici

Fonte: PITFALLS.md (confidenza MEDIUM, cross-check su incident report GitLab, issue docker/cli+moby, post-mortem LXD). Top 5:

1. **`DOCKER_HOST`/`DOCKER_CONTEXT` svuotano silenziosamente l'attivazione** (precedenza: env > `--host` > `DOCKER_CONTEXT` > `--context` > `currentContext`) — `docker context use` edita solo config.json e non può vincere sulle env var; l'ambiente sembra rotto e i comandi vanno sul demone sbagliato. → Preflight condiviso all'inizio di ogni comando che switcha/ispettiona, con errore che elenca la variabile e il fix `unset`. (Phase: create/activate)
2. **Il plugin parla al demone sbagliato** — operazioni host risolte via context corrente: con un ambiente attivo, `create` lancia il dind *dentro* l'ambiente, `remove` cancella dal demone sbagliato, version detection prende la versione del dind. Catastrofico ma silenzioso; funziona solo nel happy path (proprio quando girano i test). → Un solo host client esplicito pinnato a `unix:///var/run/docker.sock`; nei subprocess: `--context default` + `DOCKER_HOST` esplicita. (Phase: create — astrazione host-client prima di tutto)
3. **Integrità export/import di `/var/lib/docker` live, root-owned, driver-specific** — tar a caldo = archive inconsistenti; xattr (`trusted.overlay.*`) e ACL perse dal tar classico; file root-owned (0700) non leggibili da `du`; non portabile tra major engine (29.x snapshotter = hard break); tar-slip = arbitrary file write (CVE-2025-3445, CVE-2026-32288 in archive/tar Go <1.25.9). → Stop del dind prima del tar e tenuto fermo durante; pipeline **in Go** (PAX xattrs + klauspost zstd, niente binari host); validazione path di ogni entry; estrazione in temp dir + swap atomico; Go ≥1.25.9; dimensione via daemon (`system df`), non `du`; manifest con engine/driver nell'archive. (Phase: export/import + hardening dedicato)
4. **Startup race del dind + rigenerazione certificati TLS che rompe il context** — `docker run -d` non garantisce dockerd pronto (2-10s, fino a 16s con generazione TLS); senza persistire `/certs`, ogni restart genera cert nuovi → il context con i vecchi CA/cert/key fallisce TLS per sempre. → Readiness loop con backoff (1s, timeout 60-90s) sull'endpoint **salvato** nello stato; **decisione TLS in create**: TLS ON con **SAN** per `localhost`/`127.0.0.1` e **bind mount dei cert** (`~/.dcontext/environments/<name>/certs` → `/certs`) così sopravvivono ai restart; mai ricreare il context dopo la creazione. (Phase: create + activate)
5. **Rete host: collisioni porta, esposizione 0.0.0.0, effetti iptables** — default dell'entrypoint: bind `0.0.0.0:2375/2376` → due ambienti non convivono e il daemon è esposto sulla LAN senza autenticazione (root RCE); il dind privileged manipola le iptables **dell'host**. → Override del comando: bind esplicito `127.0.0.1:<porta-allocata>` (+ TLS); porta unica per ambiente (base 2375+incremento o porta libera via `net.Listen`), salvata in stato e nell'endpoint del context; mai montare il socket host nel container; warning a create. (Phase: create — decisioni di create-time)

Altri da tenere presenti: storage driver dind (fallback vfs lento, overlay2 non disponibile su xfs senza `ftype=1`, 29+ snapshotter — verificare e registrare in stato); dir root-owned in remove (helper container `docker run --rm -v … alpine rm -rf`, mai `rm -rf` utente, ordine con stato "partial" riprendibile); orfani e corruzione `previousContext` (stato autorevole in state file catturato **all'attivazione**, repair idempotente in list/activate, `docker context rm` su context attivo fallisce — #1955 context rotto rompe TUTTI i comandi docker); packaging plugin (metadata `SchemaVersion "0.1.0"` obbligatorio — non esiste "metadata v2", Vendor obbligatorio, stdout solo output comandi, mode 0755 verificata, log a stderr).

## Implicazioni per Roadmap

L'ordine di build è dettato dalle dipendenze (ARCHITECTURE.md "Build Order Recommendation" + PITFALLS.md "Pitfall-to-Phase Mapping"). Fasi suggerite:

### Phase 1: Scaffold plugin + registry + list
**Rationale:** `plugin.Run` e l'installazione sono il primo acceptance criterion (Pitfall 10 — packaging); registry/env.json è l'osso dorsale di ogni comando (Pitfall 8); `list` valida subito il doppio canale (SDK host + exec context) e la reconciliation contro attori esterni.
**Delivers:** entrypoint plugin funzionante (`docker dcontext --help`, metadata valido, mode 0755, CI-asserted), validazione nomi, env.json read/write atomico, reconcile scaffold, `list` con stato/attivo/dimensione/`--format json`.
**Addresses:** table stakes plugin-discoverable + `list`; decisioni SDK (moby/moby client + negoziazione) che hanno effetto a catena su tutto (Pitfall 9).
**Avoids:** P10 (packaging), base di P2 (client sbagliato — host client nasce qui), P8 (stato autorevole).
**Ricerca:** SDK pin con floor versione — vedere gap.

### Phase 2: create + version pairing (fase più grande)
**Rationale:** tutto il resto dipende dalla creazione (activate su container, export/import riusa create logic). Qui si decidono le tre cose di create-time che non si possono posticipare: **TLS ON con SAN + cert persistiti**, **porta per-ambiente**, **verifica/registrazione storage driver**.
**Delivers:** detection versione host (`ServerVersion`), tag chain `docker:<X.Y.Z>-dind` con `manifest inspect` + fallback `<X.Y>`→`<X>` e digest registrato, pull, container create (`--privileged`, network host, bind data), start + wait-ready con timeout, context create con endpoint TLS (`host=tcp://127.0.0.1:<porta>,ca=…,cert=…,key=…`), write-ahead + rollback idempotente.
**Addresses:** `create` completo (P1), pairing automatico (P1, differentiator), TLS P1.
**Avoids:** P2 (host client esplicito — integration test: `create B` con `A` attivo deve atterrare sull'host), P3 (driver check + registrazione), P5 (readiness + cert persistiti + SAN), P6 (porta allocata + loopback), P9 (tag verificato, mai `latest`).

### Phase 3: activate/deactivate + guardia env-var
**Rationale:** dipende da Phase 2 (lifecycle container) e Phase 1 (contextops). Il cuore del valore del prodotto — lo switch che "funziona davvero" — con il pattern Guard → Verify → Activate.
**Delivers:** guardia `DOCKER_HOST`/`DOCKER_CONTEXT` (blocco con errore + fix), cattura `previousContext` da config.json **prima** dello switch, autostart + wait-ready su ambiente fermo, deactivate con restore del context registrato all'attivazione (solo se ancora `dcontext-<name>`), verifica rileggendo config.json.
**Addresses:** `activate`/`deactivate` P1, differentiator restore-precedente.
**Avoids:** P1 (env-var), P8 (previous context da stato, mai da config al momento del deactivate; container stoppato con `docker stop -t 30`).
**Ricerca:** spike di verifica — confermare che il read target di verifica sia `currentContext` in config.json e la precedenza vs `DOCKER_CONTEXT` env (la guardia lo rende in pratica ininfluente, ma va confermato).

### Phase 4: remove + gestione orfani
**Rationale:** dipende da Phase 1-3 (teardown riusa lifecycle + contextops). La gestione delle dir root-owned è il pezzo tecnicamente delicato.
**Delivers:** conferma/`--force` con riepilogo dimensione, blocco se attivo, ordine sicuro (stop → restore context → `docker rm` → `docker context rm` → rm dir via helper container root), stati "partial" riprendibili, rilevamento orfani (container/context/dir disallineati) in `list` con hint di repair.
**Addresses:** `remove` P1, robustezza `list` (STATUS missing/incomplete).
**Avoids:** P7 (helper container per dir root-owned; verifica eliminazione), P8 (mai context attivo rimosso — #1955).

### Phase 5: export/import + locking
**Rationale:** l'ultima perché riusa create logic (import) e ha il maggior numero di failure mode; va programmato un hardening dedicato + security review (Pitfall 4).
**Delivers:** flock globale + per-env con errore "busy" (helper può atterrare in Phase 1, enforcement pieno qui), pipeline tar+zstd in Go con PAX xattr/ACL, stop del dind durante il tar, temp+rename, validazione path anti tar-slip, estrazione in temp dir + swap atomico, cleanup stale-state containerd, check spazio libero, verifica archive prima di scrivere, rollback su import fallito.
**Addresses:** `export`/`import` P1, differentiator file-unico.
**Avoids:** P4 (tutti i sotto-failure mode), P3 cross-host (banner compatibilità driver/major da manifest), P8 (lock concorrenza).
**Ricerca:** spike obbligatorio — cleanup `rm -rf data/containerd data/tmp` pre-primo-start dopo restore (confidenza MEDIUM: serve verifica), e golden test export→destroy→import con assert di identità immagini/container.

### Fase ordering rationale

- **Dipendenze:** registry+dockerops prima di create; create prima di activate (lifecycle) e di export/import (create logic riusata); contextops in Phase 1 serve a tutte.
- **Decisioni create-time non rimandabili:** TLS (modalità + SAN + persistenza cert) e porta per-ambiente cambiano il plumbing endpoint di ogni fase successiva — sbagliarle in Phase 3/5 significa rifare il context model. La guardia env-var va nel primo comportamento user-facing (create/activate), come da UAT.
- **Evita i pitfall per fase:** ogni fase ha la sua mappa pitfall→verifica in PITFALLS.md (tabella "Pitfall-to-Phase Mapping"), con UAT espliciti (es. `create B` con `A` attivo, activate×20 dopo create, remove dopo container root-owned).
- **Concorrenza:** i lock si introducono come helper in Phase 1 ma si enforceano in Phase 5; l'allocazione porta (Phase 2) garantisce che due ambienti convivano anche prima del locking pieno.

### Research Flags

Fasi che probabilmente richiedono ricerca approfondita in planning:
- **Phase 2 (create):** decisione TLS finale (SAN, persistenza `/certs`, wiring `DOCKER_CERT_PATH` nei subprocess), allocazione porta, storage driver detection — tre decisioni con ripple effect; serve spike su dind reale.
- **Phase 5 (export/import):** cleanup stale-state containerd (confidenza MEDIUM — fonti community, da verificare con spike), golden test cross-version (overlay2-era ↔ 29.x snapshotter).

Fasi con pattern ben documentati (ricerca standard, senza ricerca dedicata):
- **Phase 1 (scaffold):** framework plugin e packaging sono contratto stabile e documentato (docker/cli#1534, plugin_api.md).
- **Phase 3 (activate/deactivate):** guardia e restore sono pattern noti; resta solo lo spike di verifica precedenza config.json.

## Confidence Assessment

| Area | Confidence | Note |
|------|------------|------|
| Stack | MEDIUM | Decisioni core verificate su sorgente docker/cli, pkg.go.dev, docs.docker.com, docker-library; floor Go e compatibilità moby v0.5.1 vs host 20.x da confermare al phase start |
| Features | MEDIUM | Standard di settore (docker context ls/buildx ls, offen backup, GitLab dind) + issue docker/cli verificate; assenza di validazione utenti reali (progetto greenfield) |
| Architettura | HIGH | Fonti primarie: sorgente docker/cli, context store locale verificato (sha256-of-name confermato), manifest official-images, moby#31600 |
| Pitfalls | MEDIUM | Cross-check su incident report GitLab, issue docker/cli+moby, post-mortem LXD, advisory CVE; alcune voci (cleanup containerd, 16s TLS race) di origine community |

**Overall confidence:** MEDIUM-HIGH — l'architettura poggia su fonti primarie e la maggior parte dei failure mode è documentata con issue reali; le incertezze sono concentrate in dettagli operativi (storage driver 29.x, cleanup post-restore, floor di compatibilità SDK) da validare con spike nelle fasi 2 e 5.

### Gaps to Address

- **Floor compatibilità SDK vs host 20.x:** PROJECT.md richiede pairing col demone host (anche 20.x); STACK.md dichiara moby client v0.5.1 "daemons 27+"; Pitfall 9 raccomanda negoziazione **limitata** [1.41, 1.51] (moby#46890: auto-negoziazione illimitata è una footgun). → Da verificare in Phase 1: quale versione moby client negozia fino a API 1.41 (host 20.x) e come limitare il range; decidere la matrice UAT (20.x, 28.x, 29.x).
- **Go floor esatto:** CVE-2026-32288 (archive/tar sparse-map DoS) richiede Go ≥1.25.9/1.26.2 per la pipeline import — STACK dice 1.24+. → Portare il floor a ≥1.25.9 in Phase 1 (riguarda solo export/import, ma il floor si fissa una volta sola).
- **TLS: dettaglio SAN non verificato in sorgente:** la modalità TLS ON con SAN per `localhost`/`127.0.0.1` è coerente con la ricerca (Pitfall 5 Option B + anti-feature TLS off) ma il formato esatto dei cert generati dall'entrypoint dind va verificato nello spike di Phase 2 (SAN inclusi? → se no, serve override comando con generazione propria dei cert).
- **Modalità TLS vs rete host:** TLS ON + `--network host` implica bind su `127.0.0.1:2376` (override comando) e persistenza `/certs`; il trade-off con l'opzione semplice (no-TLS loopback, accettabile solo con bind 127.0.0.1) va deciso esplicitamente in Phase 2 — la ricerca segnala entrambe valide; il prompt di progetto sceglie **TLS ON**.
- **Cleanup stale-state post-import:** confidenza MEDIUM (segnalazioni community devcontainers/tteck) — da validare con spike dedicato in Phase 5, non in produzione.
- **Cache dimensione in `list`:** `du` su dir root-owned fallisce/è lento — decidere in Phase 1/4 se cache in env.json con refresh su stop/export o query daemon (`system df`).

## Domande Aperte (da risolvere in planning)

1. **TLS ON: binding porta** — con TLS, porta standard 2376 su `127.0.0.1`? L'override comando dind diventa `dockerd --host unix:///var/run/docker.sock --host tcp://127.0.0.1:<porta> --tlsverify --tlscacert/--tlscert/--tlskey <certs>`. Confermare nel spike Phase 2.
2. **SAN nei cert dind** — i cert generati dall'entrypoint includono `localhost`/`127.0.0.1`? Se no, generare i cert nel plugin (prima del primo start) invece di affidarsi all'entrypoint. Da verificare.
3. **Interazione `list`/`remove` con ambiente attivo in un'altra shell** — impossibile da rilevare (nessun hook plugin): documentare come limite noto (Pitfall 8).
4. **Snapshotter containerd 29+**: il tag chain appaia `docker:29.x-dind` (snapshotter) a host 29.x — coerente; ma export da host 27/28 (overlay2) importato su host 29 fallisce. Serve il banner compatibilità da manifest (Phase 5) o è accettabile come limite documentato? Decidere.
5. **Ordine remove (context vs dir)** — ricerca: preferire stop → `docker context rm` → dir (helper) → state, con stati "partial" riprendibili; la sequenza esatta va fissata in Phase 4 (entrambi gli orfani sono visibili da `list`/`docker context ls`).

## Sources

### Primarie (confidenza HIGH)
- Sorgente docker/cli (v29.5.3/master): `cli-plugins/plugin/plugin.go`, `cli-plugins/manager/{manager,plugin}.go`, `cli-plugins/metadata/metadata.go`, `defaultcontextstore.go` — schema metadata, SchemaVersion "0.1.0", ReexecEnvvar, precedenza DOCKER_HOST > DOCKER_CONTEXT, discovery plugin
- pkg.go.dev/github.com/docker/cli@v29.7.2+incompatible/cli-plugins/plugin e pkg.go.dev/github.com/moby/moby/client v0.5.1 — API `plugin.Run`, `client.New`, opzioni, `ServerVersion`/`Ping`, `WithHost`
- docs.docker.com/reference/api/engine/sdk/ + sdk/examples — modulo canonico `github.com/moby/moby/client`, negoziazione API, ImagePull draining
- pkg.go.dev/github.com/klauspost/compress@v1.19.2/zstd — API streaming, stabilità
- docker-library/official-images PR #18442/#18492 + docs docker/README + hub.docker.com — schema tag `<ver>-dind`, famiglie `<full>`/`<major.minor>`/`<major>`, versioni correnti (29.7.1-dind), default TLS 19.03+, `DOCKER_TLS_CERTDIR`, entrypoint
- Context store locale `~/.docker/contexts/meta/<sha256(name)>/meta.json` — formato store, sha256-of-name verificato
- moby/moby #31600 — bind-mounting `/var/lib/docker` per-daemon, regola accesso esclusivo
- moby/moby #46890 — negoziazione API limitata (bounded) vs illimitata

### Secondarie (confidenza MEDIUM)
- Issue docker/cli: #1534 (design plugin), #1809/#3765/#6151 (env var vs context, warning), #1932 (warning DOCKER_HOST), #1955 (currentContext rotto), #1831 (hang context unreachable)
- GitLab dind docs + incident report (pin immagine, privileged, overlay2 vs vfs, API mismatch #20827, containerd snapshotter 29.x nei job log) — MEDIUM-HIGH
- docker-library/docker#88 + StackOverflow 75093142 — fallback vfs; LXD/Incus post-mortem — xattr/ACL persi (`trusted.overlay.origin` EPERM), SO 73782128 — restore /var/lib/docker dopo engine upgrade
- Advisory CVE: CVE-2025-3445 (mholt/archiver tar-slip), CVE-2026-7774 (tarfile symlink), CVE-2026-32288 (archive/tar Go <1.25.9) — HIGH (advisory DB)
- moby/moby discussion #52404 (2026-04) — deprecazione github.com/docker/docker da v29
- StackOverflow 68120970 (15k views) + 61105333 (16s TLS race dind v20) — precedenza env var e race di startup
- offen/docker-volume-backup docs — convenzione filename, stop-during-backup, restore; Potato Energy backup guide — verifica tar/sha256
- Colima docs FAQ, Testcontainers docs, devcontainers/features #952/#1645/#1653 — failure mode socket, stale-state restore
- github.com/docker/go-sdk README — stato WIP pre-1.0.0 (contestualizza il no su activate path)

### Terziarie (confidenza LOW, da validare)
- Segnalazioni community su cleanup `rm -rf data/containerd data/tmp` post-restore (tteck/Proxmox #615, SO 73782128) — da verificare con spike Phase 5
- Formato SAN dei certificati generati dall'entrypoint dind (necessario per decisione TLS finale) — da verificare in Phase 2

---
*Ricerca completata: 2026-08-13*
*Ready for roadmap: sì*
