# Phase 2 Discussion Log — Create & Version Pairing

**Date:** 2026-08-13
**Mode:** default (interactive)

## Selection
Tutte e 4 le aree proposte selezionate: Porta per-ambiente, Certificati TLS, Wait-ready + storage driver, Rollback su fallimento. Bonus: validazione nomi (LIFE-08).

## Area 1 — Porta per-ambiente
| # | Domanda | Opzioni | Scelta |
|---|---------|---------|--------|
| 1 | Allocazione porta | Scan ascendente da 2375 / Random range alto / Scan + --port | **Scan ascendente da 2375** |
| 2 | Verifica porta senza race | Bind-test poi rilascia / Passare il socket | **Bind-test poi rilascia** |

Note: TOCTOU teorico accettato; porta registrata in env.json.port (D-02 completion).

## Area 2 — Certificati TLS (SEC-02)
| # | Domanda | Opzioni | Scelta |
|---|---------|---------|--------|
| 1 | Chi genera i cert | Auto-gen dind (DOCKER_TLS_CERTDIR) / Pre-genera in Go (crypto/x509) | **Auto-gen dind** |
| 2 | Verifica TLS funzionante | Ping TLS con i cert generati / docker context info via re-exec | **Ping TLS con i cert generati** |
| 3 | Client per il ping | Client TLS moby dedicato / Dial + handshake manuale | **Client TLS moby dedicato** |

## Area 3 — Wait-ready + storage driver
| # | Domanda | Opzioni | Scelta |
|---|---------|---------|--------|
| 1 | Semantica poll | Poll 500ms timeout 60s / Poll 1s timeout 120s | **Poll 500ms, timeout 60s** |
| 2 | Verifica fine wait-ready | Verifica pairing + vfs warning / Solo ping TLS | **Verifica pairing + vfs warning** |
| 3 | Storage driver | Nessun forcing, solo warning / Forcing esplicito | **Nessun forcing, solo warning** |

## Area 4 — Rollback su fallimento (STATE-03)
| # | Domanda | Opzioni | Scelta |
|---|---------|---------|--------|
| 1 | Scope teardown | Teardown parziale, dir preservata / Teardown completo incl. dir | **Teardown parziale, dir preservata** |
| 2 | Implementazione teardown | Stessi comandi del create / Riutilizza funzioni remove | **Stessi comandi del create** |

## Validazione nomi (LIFE-08)
| # | Domanda | Opzioni | Scelta |
|---|---------|---------|--------|
| 1 | Limiti oltre la regex | Regex + 63 + vieta prefix dcontext- / Solo regex roadmap | **Regex + 63 + vieta prefix dcontext-** |

## Risultato
16 domande, 16 risposte. Decisioni D-20..D-35 registrate in 02-CONTEXT.md. Nessuna area rinviata.
