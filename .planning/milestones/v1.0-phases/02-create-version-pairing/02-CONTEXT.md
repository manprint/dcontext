# Phase 2: Create & Version Pairing - Context

**Gathered:** 2026-08-13
**Status:** Ready for planning

<domain>
## Phase Boundary

`dcontext create <name>` consegna ambienti dind funzionanti, sicuri per default (TLS ON, loopback), persistenti (bind mount) e appaiati alla versione del demone host; un create fallito non lascia orfani. Requisiti: LIFE-01, LIFE-08, VER-01, SEC-02, STATE-03. Qui si decidono (come da research locked): modalità TLS (cambia tutto il plumbing endpoint/cert), allocazione porta per-ambiente (altrimenti due ambienti non convivono su rete host), tag chain versione, write-ahead + rollback.
</domain>

<decisions>
## Implementation Decisions

### Porta per-ambiente
- **D-20:** Scan ascendente da 2375 — bind-test `net.Listen("tcp4", "127.0.0.1:<port>")`, chiusura immediata, prima porta bindable allocata e registrata in `env.json.port`. — **Reversibility:** reversible — race TOCTOU teorica accettata (finestra tra bind-test e start del dind)
- **D-21:** Nessun flag `--port` in questa fase; la porta è sempre allocata automaticamente

### Certificati TLS (SEC-02)
- **D-22:** Auto-generazione da parte del dind ufficiale: `DOCKER_TLS_CERTDIR=<dir-ambiente>/certs` (mount persistito); l'entrypoint ufficiale genera `ca.pem`/`server.pem` con SAN `127.0.0.1` al primo start. Zero crypto nel plugin. — **Reversibility:** costly — un cambio a pre-generazione Go (crypto/x509) richiederebbe lifecycle cert ed expiry nel plugin
- **D-23:** Context `dcontext-<name>` creato con cert paths verso i file generati; wait-ready attende i file cert prima del ping
- **D-24:** Verifica TLS end-to-end via ping con client moby dedicato: `client.New(WithHost("tcp://127.0.0.1:<port>"), WithTLSClientConfig(ca.pem, server cert paths))` — fallisce se porta aperta ma non-TLS o SAN errato

### Wait-ready + storage driver
- **D-25:** Poll 500ms, timeout 60s: prima attesa dei file cert (auto-gen al primo start), poi ping TLS. Errore chiaro con ultimo stato
- **D-26:** Al termine del wait-ready: `docker --context dcontext-<name> info` → confronto `ServerVersion` con quella host (ri-verifica pairing) + `StorageDriver`: `vfs` → warning esplicito di performance, nessun forcing del driver
- **D-27:** Nessun forcing storage driver — il dind si adegua da solo al filesystem del bind mount (overlay2 se supportato, altrimenti vfs)

### Rollback su fallimento (STATE-03)
- **D-28 [SUPERSEDED — do not follow]:** The earlier wording `env.json` (status `creating`) → context create → pull immagine → container create/start → wait-ready → `env.json` (status `running`, porta + digest registrati) is superseded by the approved addendum below.
- **D-28 approved update/addendum:** Write-ahead `env.json` (status `creating`) → resolve/pull resolved image → bootstrap container create/start → context create → real environment container create/start → wait-ready → `env.json` (status `running`, porta + digest registrati). Bootstrap image use MUST occur only after the resolved image pull succeeds; bootstrap then generates the TLS files required by context creation. Rationale: bootstrap `ContainerCreate` cannot use an absent image on a cold host.
- **D-28 preserved constraints:** D-29/D-30 ownership-aware teardown remains unchanged; D-22 official dind TLS certificate generation and D-23 context certificate paths remain unchanged.
- **D-29:** Teardown parziale su failure: `container rm -f` se esiste, `context rm` se esiste; dir dati MAI cancellata (D-13: dati irreversibili); `env.json` resta in `creating`/`partial` con hint. — **Reversibility:** one-way — la dir può contenere dati scritti dal dind durante il wait; la sua cancellazione è irreversibile
- **D-30:** Il teardown usa gli stessi comandi del create (container rm -f, context rm), nessuna dipendenza dalle funzioni di Phase 3 remove
- **D-31:** Nome invalido rifiutato PRIMA di qualunque mutazione di stato

### Validazione nomi (LIFE-08)
- **D-32:** Regex `[a-z0-9._-]` + lunghezza max 63 (limite nome container docker) + divieto prefix `dcontext-` (evita ambiguità nella scan/list)
- **D-33:** Errore chiaro con caratteri consentiti esposti, prima di ogni mutazione

### Porta & digest nello stato (D-02 completion)
- **D-34:** `env.json` guadagna `port` (int, da D-20) e `digest` (string, digest manifest dell'immagine dind risolta) come da D-02 Phase 1

### Version pairing (VER-01, research locked)
- **D-35:** Rilevazione `ServerVersion()` del demone host; tag chain `docker:<X.Y.Z>-dind` → `<X.Y>` → `<X>` con verifica manifest; mai `latest`; tag risolto + digest registrati in env.json. Se nessun tag della chain esiste → errore chiaro, niente fallback implicito

## the agent's Discretion
- Meccanismo esatto di attesa dei file cert (glob retry) e formato messaggi di progresso del pull — libertà implementativa del planner
- Comando esatto per la verifica pairing `info` (re-exec vs client TLS) — flusso wait-ready usa client TLS per il ping, la verifica finale pairing può usare re-exec o TLS a scelta planner (consistente con D-24/D-26)
</domain>
