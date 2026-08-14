# API Coverage — Docker Engine API (via moby SDK)

> Full coverage by default. Opt-outs are explicit, reasoned decisions.

Phase 1 (Scaffold, Registry & List) integra Docker Engine API esclusivamente tramite `github.com/moby/moby/client` v0.5.1, host client pinnato a `unix:///var/run/docker.sock` (SEC-03). La matrice copre la surface del motore rilevante per dcontext: le capability INTEGRATE sono quelle esercitate in questo phase; le OPT-OUT sono esplicite perché servono a fasi successive (2: create/version pairing; 3: activate/deactivate/remove; 4: export/import).

| capability | decision | reason |
|---|---|---|
| ContainerList | INTEGRATE | reconcile stati (all + filtro nome) — usata in dockerops/container.go |
| ExecCreate / ExecAttach | INTEGRATE | calcolo SIZE via `du` nel container (dockerops/size.go) |
| ContainerInspect | OPT-OUT | stato dettagliato servire a Phase 3 (activate/deactivate); ContainerList basta al Phase 1 |
| ContainerCreate | OPT-OUT | Phase 2 (create) |
| ContainerStart / Stop | OPT-OUT | Phase 3 (activate/deactivate) |
| ContainerRemove | OPT-OUT | Phase 3 (remove) |
| ContainerLogs | OPT-OUT | wait-ready crash log a Phase 2/3; non necessario al Phase 1 |
| ImagePull / ImageList / ImageInspect | OPT-OUT | Phase 2 (pairing versione dind, manifest check) |
| ManifestInspect | OPT-OUT | Phase 2 (tag chain docker:<X.Y.Z>-dind) |
| ServerVersion / Ping | OPT-OUT | rilevazione versione demone a Phase 2 (VER-01); il Phase 1 non tocca il daemon se zero ambienti |
| SystemInfo | OPT-OUT | storage driver check a Phase 2 |
| NetworkCreate / NetworkInspect | OPT-OUT | nessuna rete custom — rete host (vincolo PROJECT.md) |
| VolumeCreate / VolumeInspect | OPT-OUT | persistenza su bind mount, mai named volume (vincolo) |
| BuildKit / ImageBuild | OPT-OUT | nessun build in dcontext |
| RegistryAuth / ImagePush | OPT-OUT | nessun push di immagini |
| Events (demone) | OPT-OUT | nessun watch eventi in v1 — list fa polling su richiesta |

Capability non elencate della Docker Engine API: non rilevanti per il dominio dcontext (nessun uso previsto in alcuna fase del milestone).
