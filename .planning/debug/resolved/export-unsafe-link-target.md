---
status: resolved
trigger: "L'esportazione degli ambienti non funziona. Ho creato un ambiente odoo19 e l'ho attivato, installando le immagini. docker dcontext export odoo19 fails: pack environment 'odoo19': archive helper protocol failure: DCTX-HELPER-ERR ARCHIVE / archive invalid: unsafe link target \"/bin/busybox\". Expected: export completes correctly. Actual: export fails. Do not just patch the symptom. Identify the root cause, add or update regression tests, implement the smallest robust fix, and verify that the existing functionality is not broken."
created: 2026-08-14T00:00:00Z
updated: 2026-08-14T12:35:00Z
---

## Current Focus

bug_class: Bohrbug (deterministic — any env whose data dir contains absolute symlinks / special files / setgid-sticky dirs fails export)
hypothesis: CONFIRMED — validateLink rejected path.IsAbs(target) + Pack rejected special files + headerFor mis-encoded Go FileMode bits; env data dir (dind docker storage) legitimately contains all three
test: fix all three; regression tests for absolute symlink round-trip, special-file skip, setgid+sticky mode round-trip; real export verified
expecting: export/import of odoo19 completes; escape protection intact
next_action: DONE — real `docker dcontext export odoo19` succeeds, archive inspects valid (122,757 entries), full suite green

## Symptoms

expected: `docker dcontext export odoo19` completes successfully and produces a portable environment archive
actual: export fails with `pack environment 'odoo19': archive helper protocol failure: DCTX-HELPER-ERR ARCHIVE` and `archive invalid: unsafe link target "/bin/busybox"`
error: "pack environment 'odoo19': archive helper protocol failure: DCTX-HELPER-ERR ARCHIVE" / "archive invalid: unsafe link target \"/bin/busybox\""
timeline: after creating odoo19 environment, activating it, and installing images (odoo + postgres containers running on host daemon)
reproduction: `docker dcontext export odoo19` while environment running (deactivated first in user transcript); environment contains odoo19 image with busybox-based symlinks

## Eliminated
<!-- APPEND only - prevents re-investigating -->

- hypothesis: env.json schema/name mismatch breaks export
  evidence: export reached the archive helper and Pack's validation — Pack reads/validates env.json first (readAuthoritativeEnv, L142) and failed later at symlink validation; no state error observed
  timestamp: 2026-08-14T00:00:00Z

- hypothesis: absolute symlink targets allow archive escape on extraction
  evidence: extractPass creates symlinks verbatim via os.Root.Symlink (never follows); metadata via Lchown/AT_SYMLINK_NOFOLLOW; os.Root uses RESOLVE_BENEATH; validateHeader ancestor-symlink check (L462-471) rejects entries under symlink dirs; dockerops size/remove run in rootfs-scoped containers
  timestamp: 2026-08-14T00:00:00Z

## Evidence
<!-- APPEND only - facts discovered -->

- timestamp: 2026-08-14T00:00:00Z
  checked: internal/archive/archive.go validateLink (L498-508)
  found: rejects target=="" OR path.IsAbs(target) OR NUL — /bin/busybox is absolute → "unsafe link target"
  implication: validation over-strict for rootfs symlinks

- timestamp: 2026-08-14T00:00:00Z
  checked: Pack (L241-245) + Inspect/validateHeader (L441-445)
  found: both call validateLink; h.Linkname is raw os.Readlink result (headerFor L301-305)
  implication: any env tree containing absolute symlink fails export AND import validation

- timestamp: 2026-08-14T00:00:00Z
  checked: env dir layout (create.go L193-194) + dockerops
  found: env dir = certs/ + data/ + env.json; data/ is docker-in-docker storage → image layer rootfs trees (busybox-based layers contain absolute symlinks like /bin/sh -> /bin/busybox)
  implication: absolute symlink targets are legitimate, expected env content

- timestamp: 2026-08-14T00:00:00Z
  checked: extractPass (L664-766) + applyMetadata
  found: root.Symlink(h.Linkname, rel) creates symlink verbatim, never follows; all metadata ops use Lchown / AT_SYMLINK_NOFOLLOW; os.OpenRoot (RESOLVE_BENEATH) confines later resolution; validateHeader ancestor-symlink check (L462-471) still blocks entries under symlink dirs
  implication: absolute symlink targets are safe to extract — no escape vector

- timestamp: 2026-08-14T00:00:00Z
  checked: remove_dir.go + size.go + lifecycle walkers
  found: data dir deletion/measurement happen inside rootfs-scoped containers (rm/du in dind/alpine) — absolute symlinks resolve inside container root, no host escape
  implication: no other consumer depends on absolute-target rejection

- timestamp: 2026-08-14T00:00:00Z
  checked: archive_test.go + lifecycle tests + archive_helper_test.go
  found: no existing test pins rejection of absolute symlink targets (the "absolute" Inspect-reject test uses an absolute entry NAME, unaffected)
  implication: behavior change is testable without contradicting existing contract

- timestamp: 2026-08-14T12:15:00Z
  checked: real `docker dcontext export odoo19` after first fix (symlink fix only)
  found: symlink error gone; NEW error "archive type is not allowed" — Pack walk (L205-207) rejects special files; real dind data contains block device /data/volumes/backingFsBlockDev + char devices in containerd overlayfs snapshots/*/work/work/#*
  implication: second root cause — Pack must skip non-portable special files (dind daemon recreates them)

- timestamp: 2026-08-14T12:22:00Z
  checked: real export after special-file skip fix
  found: NEW error "cannot encode header: PAX cannot encode Mode=5243389" — postgresql dir drwxrwsr-t (setgid+sticky); headerFor OR-ed Go FileMode bits (1<<22|1<<20 = 5242880) into tar Mode instead of syscall bits (0o2000|0o1000)
  implication: third root cause — mode conversion bug in headerFor; extraction applyMetadata has the mirror bug (os.Chmod ignores syscall-style bits → setgid/sticky silently dropped)

- timestamp: 2026-08-14T12:28:00Z
  checked: real export after mode fixes
  found: NEW error "link target escapes root" — Debian /etc/localtime -> /usr/share/zoneinfo//UTC (non-canonical double-slash absolute target); debugger's canonicality check on absolute targets over-strict — absolute targets are rootfs-anchored regardless of spelling
  implication: validateLink must accept ANY absolute target (canonical or not); relative-escape check (linkTarget) unchanged

- timestamp: 2026-08-14T12:29:00Z
  checked: real `docker dcontext export odoo19` (env deactivated first)
  found: SUCCESS — "environment 'odoo19' exported to odoo19-20260814T102848Z.tar.zst" (1.58 GB); archive Inspect OK: root=odoo19 env=odoo19 entries=122757
  implication: end-to-end fix verified on the user's real environment

## Resolution
<!-- OVERWRITE as understanding evolves -->

root_cause: Three independent defects in internal/archive made Pack reject legitimate docker-in-docker storage content: (1) validateLink rejected absolute symlink targets (rootfs-anchored, e.g. busybox /bin/sh -> /bin/busybox and Debian /etc/localtime -> /usr/share/zoneinfo//UTC) — extraction never follows symlinks (os.Root + ancestor check) so absolute targets are safe; (2) Pack walk rejected special files (block/char devices, sockets, FIFOs) that docker's volumes + containerd overlayfs leave in data/ — runtime artifacts, not portable content; (3) headerFor OR-ed Go FileMode bits (1<<20/1<<22/1<<23) into tar Mode instead of syscall bits (0o1000/0o2000/0o4000), producing modes like 5243389 that PAX rejects (postgres drwxrwsr-t dirs); applyMetadata had the mirror bug dropping setgid/sticky on extraction.
fix: validateLink accepts all absolute targets (empty/NUL + relative-escape rejection unchanged); Pack skips non-regular/non-dir/non-symlink entries; headerFor converts Go FileMode special bits to syscall bits; applyMetadata converts tar syscall bits to Go FileMode bits for os.Chmod. Regression tests: absolute-symlink round-trip, non-canonical-absolute acceptance (/bin/../etc, //UTC), special-file skip (FIFO+socket), setgid+sticky dir round-trip, relative-escape rejection retained.
verification: go test ./... all packages pass; go vet clean; real `docker dcontext export odoo19` succeeds producing 1.58GB archive; archive Inspect valid (root=odoo19, 122,757 entries); import path validates (env name collision check reached — only expected rejection).
files_changed: [internal/archive/archive.go, internal/archive/archive_test.go]

## Prevention

why not caught: no gate existed for this class — archive tests used synthetic fixtures (plain files, relative symlinks, no special files, no setgid/sticky dirs, no non-canonical absolute targets); the archive round-trip suite never exercised a real dind data tree. guard: regression tests now pin absolute-symlink round-trip, special-file skip, setgid+sticky mode round-trip, and non-canonical-absolute acceptance; real-environment export verification is the final gate.