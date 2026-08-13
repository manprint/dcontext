---
status: complete
phase: 01-scaffold-registry-list
source: [01-01-SUMMARY.md, 01-02-SUMMARY.md]
started: 2026-08-13T10:00:00Z
updated: 2026-08-13T10:05:00Z
---

## Current Test

[testing complete]

## Tests

### 1. Installazione e discovery plugin
expected: `make install` copia il binario in ~/.docker/cli-plugins/docker-dcontext con mode 0755. `docker help` elenca dcontext. `docker info` non segnala plugin invalidi.
result: pass

### 2. List con zero ambienti
expected: Con `~/.dcontext/environments/` vuota, `docker dcontext list` mostra solo l'header (7 colonne) ed esce con codice 0. Nessun contatto col demone.
result: pass

### 3. Tabella completa con ambienti
expected: Con un ambiente presente e container in esecuzione, `docker dcontext list` mostra riga con NAME, STATUS (running), VERSION, IMAGE, SIZE (dimensione o `-`), CREATED. Con container fermo, STATUS=stopped e SIZE=`-`.
result: pass

### 4. Marcatore ACTIVE
expected: Dopo `docker context use dcontext-<nome>`, `docker dcontext list` mostra `*` nella colonna ACTIVE accanto all'ambiente il cui context è corrente in ~/.docker/config.json.
result: pass

### 5. Stato missing con hint
expected: Se il container di un ambiente viene rimosso esternamente (`docker rm -f`), `docker dcontext list` mostra STATUS=missing con hint di riparazione su stderr (stato riconciliato, nessun crash).
result: pass

### 6. Output --format json
expected: `docker dcontext list --format json` emette JSON puro parsabile (jq), stdout senza testo spurio, campi stabili name/status/active/version/image/size/created.
result: pass

### 7. Output -q
expected: `docker dcontext list -q` elenca solo i nomi, uno per riga. `-q` ha precedenza su `--format`.
result: pass

### 8. Stato corrotto gestito senza crash
expected: Con env.json corrotto (JSON invalido) in una dir ambiente, `docker dcontext list` mostra STATUS=partial con hint, esce senza crash e senza riscrivere/distruggere il file.
result: pass

### 9. Daemon host irraggiungibile
expected: Con ambienti presenti ma demone host fermo/irraggiungibile, `docker dcontext list` esce con errore chiaro su stderr e codice non-zero (nessuna tabella degradata).
result: pass

## Summary

total: 9
passed: 9
issues: 0
pending: 0
skipped: 0

## Gaps

[none yet]
