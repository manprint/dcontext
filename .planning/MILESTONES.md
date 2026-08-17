# Milestones

## v1.3 v1.3 (Shipped: 2026-08-18)

**Phases completed:** 0 phases, 0 plans, 0 tasks

**Key accomplishments:**

- (none recorded)

---

## v1.3 v1.3 (Shipped: 2026-08-18)

**Phases completed:** 3 phases, 5 plans, 10 tasks

**Key accomplishments:**

- Curated image map + exact case-sensitive validation contract in `internal/create` (accessor-only, single source of truth), pinned by 8 unit tests including distribution/reference ref grammar, with go.mod direct promotion of v0.6.0 and locked digest-pin/import-substitution policy records for Phase 12
- Custom-image create path wired through create.Run: exclusive branch resolves the curated ref with zero daemon contact, captures the post-pull RepoDigests digest with fail-closed rollback, records Env.Image + actual daemon version, and keeps the default path byte-identical (D-50)
- Reachability-aware UAT harness: run.sh PRE-FLIGHT ghcr probe with skip recording (D-60/CIM-19), t-31 create-with-both-curated-names certification, and t-33 identity+digest roundtrip (CIM-18) — no product code changed, `go test ./...` stays green
- t-32 no-daemon help-matrix UAT certifying the custom-image help/validation surface (HLP-06), plus a full D-61 docs sweep matching every user-facing and testing doc to the shipped custom-image behavior — final stale `:latest` shipped-surface ref removed from PROJECT.md

---

## v1.2 v1.2 (Shipped: 2026-08-15)

**Phases completed:** 3 phases, 3 plans, 0 tasks

**Key accomplishments:**

- (none recorded)

---

## v1.1 Import/Export Streaming (Shipped: 2026-08-15)

**Phases completed:** 3 phases, 4 plans, 3 tasks

**Key accomplishments:**

- Stdin import via io.Reader spooling with --name override and TTY detection for pipe composition
- Explicit `--stdout` export now streams archive bytes directly while preserving atomic file export and stderr-only diagnostics.
- Regression suite locks explicit stdout metadata, byte-pure archive routing, stderr diagnostics, no-file behavior, and selective broken-pipe success.

---

## v1.0 Core dind Environments (Shipped: 2026-08-14)

**Phases completed:** 4 phases, 15 plans, 31 tasks

**Key accomplishments:**

- Installable docker-dcontext plugin (plugin.Run + contract-exact metadata "0.1.0") with a corruption-tolerant, atomically-written env.json registry (`~/.dcontext/environments/<name>/env.json`) and a zero-environment `list` render path (table/json/-q) — 5 registry unit tests green.
- `docker dcontext list` now reconciles live state through the dual-channel architecture — moby SDK pinned to `unix:///var/run/docker.sock` (SEC-03, wrong-daemon prevention) for container state + SIZE via `du` exec, docker CLI re-exec for context existence + ACTIVE — with 4 statuses (running/stopped/missing/partial), English hints on stderr, and 7 daemon-free golden tests pinning every discretionary format.
- env.json additive Port+Digest schema (D-34/A3), ValidateName (LIFE-08) + loopback AllocatePort (D-20), and manifest-verified dind tag-chain resolution with digest capture (VER-01/D-35) — all unit-proven with a mapper tested against both error classes
- 1. [Rule 3 - Blocking] Bootstrap certs moved BEFORE context create
- Resolved dind image pull now precedes bootstrap image use, with deterministic cold-host ordering, pull-failure write-ahead rollback, and targeted t-09 evidence.
- Guarded, readiness-aware activate/deactivate pipelines with previous-context restoration and idempotent pinned-host container stop semantics.
- Safe dind removal with force reconstruction, current-context protection, guard-first Cobra commands, and automated t-15..t-20 UAT coverage.
- Fail-closed normal `remove` confirmation with stderr-only parsing, mutation-safety tests, and t-21 end-to-end coverage while preserving `--force` teardown semantics.
- Fail-fast state-root locking now protects every existing mutator while preserving guard-first ordering and lock-free list reads.
- Pure-Go PAX/zstd streaming now preserves Linux metadata, validates hostile archives before staging, and exposes cleaned Docker helper transport with separated archive/diagnostic channels.
- Guarded export and descriptor-stable import now protect archive identity, image provenance, current Docker context, and recoverability through normal and forced replacement.
- Automated t-01..t-26 Docker UAT now proves archive fidelity, validation-before-mutation, force rollback, fail-fast locking, exact status accounting, and zero host/WORK residue.
- Semantic t-25 rollback comparison and ownership-scoped failure cleanup now pass repeated rollback and full strict t-01..t-26 certification.
- Independent creates now share only short global acquisition, retain exact per-environment fail-fast locks, reserve distinct ports across processes, and pass repeated TLS-backed t-12 UAT with owned cleanup.
- t-22 now compares Docker mounts semantically, cleans owned fixtures on assertion failure, and closes INT-03 with fresh exact full-gate evidence.

**Known technical debt:**

- Phase 1 SUMMARY metadata lacks `requirements-completed` for four requirements.
- `HostVersion` and `RunOptions.Archive.Inspect` remain unused seams.
- Optional physical cold-host confirmation and pre-existing formatting cleanup remain deferred.

---
