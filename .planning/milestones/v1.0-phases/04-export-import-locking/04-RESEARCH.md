# Phase 4: Export, Import & Locking - Research

**Researched:** 2026-08-13
**Domain:** Linux Go archiving, tar/PAX metadata, zstd streaming, Docker dind lifecycle, atomic replacement, and flock concurrency
**Confidence:** HIGH for repository integration; MEDIUM for archive metadata implementation

<user_constraints>
## User Constraints (from CONTEXT.md)

### Locked Decisions
- **D-41:** Archive uses a single validated top-level `<name>/` root. Import derives environment identity from this root name and rejects malformed or mismatched identity before writes.
- **D-42:** Existing `env.json` remains authoritative archive metadata; no second manifest is required. Import validates schema and identity from `env.json`.
- **D-43:** Export/import preserve complete filesystem content plus modes, ownership, timestamps, extended attributes, and ACLs using PAX-compatible tar handling.
- **D-44:** Export output keeps roadmap contract `<name>-<UTC-timestamp>.tar.zst`, written to a temporary file then atomically renamed.
- **D-45:** Export includes the entire environment directory, including `env.json`, persisted certificates, and all dind data.

### Export lifecycle
- **D-46:** Export requires the environment container to be stopped.
- **D-47:** Export also fails when current Docker context is `dcontext-<name>`, even if the container is stopped or state is inconsistent. Export must not silently switch context.
- **D-48:** Export failure leaves environment stopped and otherwise unchanged; no best-effort restart or context restoration is attempted.

### Import replacement and validation
- **D-49:** Import derives name from the archive root `<name>/`, validates it with existing name rules, and cross-checks `env.json` name.
- **D-50:** Normal import fails before mutation when environment name already exists. No prompt or merge behavior.
- **D-51:** `import --force` performs atomic replacement: validate and stage archive in a temporary directory, then replace old data/resources with rollback protection. Direct in-place overlay is forbidden.
- **D-52:** Archive integrity, zstd validity, entry listing, tar-slip/path/device/link safety, schema/name, and free-space checks complete before any host/context/registry mutation.

### Concurrency and locking
- **D-53:** All mutating commands acquire locks; read-only commands such as list remain lock-free.
- **D-54:** Canonical acquisition order is global `~/.dcontext/.lock` first, then per-environment lock. Multi-environment operations acquire environment locks in lexical name order.
- **D-55:** Per-environment acquisition is non-blocking. Busy lock returns stable error `environment '<name>' is busy` and performs no mutation. All locks already acquired are released on failure.

### Claude's Discretion
- Exact tar/zstd Go implementation and dependency selection, provided archive behavior stays streaming and metadata-safe.
- Exact temporary-directory naming, fsync details, rollback journal shape, and lock file placement below the decided global/per-environment semantics.
- Exact CLI flag spelling for import force if existing command conventions require it; preserve explicit `--force` behavior.

### Deferred Ideas (OUT OF SCOPE)
None — discussion stayed within phase scope.
</user_constraints>

The constraint block is copied verbatim from `.planning/phases/04-export-import-locking/04-CONTEXT.md:13-44,104-107`. [VERIFIED: .planning/phases/04-export-import-locking/04-CONTEXT.md:13-44,104-107]

<phase_requirements>
## Phase Requirements

| ID | Description | Research Support |
|----|-------------|------------------|
| LIFE-06 | User can export an environment to tar.zstd (`dcontext export [name]`) — dind fermo, stream in Go puro, naming `<name>-<timestamp>.tar.zstd` | PAX tar writer wrapped by pure-Go zstd stream; stopped/current-context preconditions; temp-file rename. [VERIFIED: .planning/REQUIREMENTS.md:17] Quote: `LIFE-06`: `User can export an environment to tar.zstd (`dcontext export [name]`) — dind fermo, stream in Go puro, naming `<name>-<timestamp>.tar.zstd` |
| LIFE-07 | User can import an environment from tar.zstd (`dcontext import <file>`) — blocco su nome esistente salvo `--force`, rollback completo su fallimento | Two-pass validation, sibling staging, resource journal, directory swap, recreation and rollback tests. [VERIFIED: .planning/REQUIREMENTS.md:18] Quote: `LIFE-07`: `User can import an environment from tar.zstd (`dcontext import <file>`) — blocco su nome esistente salvo `--force`, rollback completo su fallimento` |
| SEC-04 | User data is safe on export/import — validazione anti tar-slip, verifica archive (`zstd -t` + lista contenuti), operazioni atomiche | Validate every tar header/link/type; fully consume zstd/tar; check space; mutate only after validation. [VERIFIED: .planning/REQUIREMENTS.md:31] Quote: `SEC-04`: `User data is safe on export/import — validazione anti tar-slip, verifica archive (`zstd -t` + lista contenuti), operazioni atomiche` |
| STATE-02 | Concurrent dcontext commands don't corrupt state — flock globale e per-ambiente | Extend global helper, add per-name TryLock, use lexical order, stable busy error, reverse release. [VERIFIED: .planning/REQUIREMENTS.md:36] Quote: `STATE-02`: `Concurrent dcontext commands don't corrupt state — flock globale e per-ambiente` |
</phase_requirements>

## Summary

Use Go `archive/tar` in explicit PAX mode, a pure-Go streaming zstd package, Linux `x/sys/unix` xattr calls, and `os.Root`-bounded extraction. `archive/tar` exposes streamed `Reader`/`Writer`, PAX timestamps/IDs/long names, and `SCHILY.xattr.*` through `Header.PAXRecords`; `zstd` exposes streaming `NewWriter`/`NewReader` and finalizing `Close`. [CITED: https://pkg.go.dev/archive/tar] [CITED: https://pkg.go.dev/github.com/klauspost/compress/zstd]

Root-owned dind data is a hard boundary. Existing code says deleting dind data from the plugin is unreliable and uses a root helper container. The implementation should therefore run the same archive Go code in an internal helper container, with archive bytes streamed through Docker attach, rather than relying on direct unprivileged `filepath.WalkDir`. [VERIFIED: internal/dockerops/remove_dir.go:12-15] Quote: `dind writes root-owned directories into the bind mount, so deleting the path from the plugin process is not reliable.` [ASSUMED]

Import needs a read-only validation pass followed by extraction to a sibling staging directory. Only after complete zstd/tar validation, identity/schema checks, link/device policy, and free-space checks may it mutate Docker resources, context state, registry state, or the live environment directory. [VERIFIED: .planning/phases/04-export-import-locking/04-CONTEXT.md:29-32] Quote: `Archive integrity, zstd validity, entry listing, tar-slip/path/device/link safety, schema/name, and free-space checks complete before any host/context/registry mutation.` The validated input must then be copied to an immutable spool outside the target environment, reopened by descriptor, and used for every later validation and extraction pass; extraction must never resolve the caller's mutable archive pathname. Replacement of the original archive pathname after validation must not change imported bytes.

Export must re-read and revalidate `env.json` plus source-directory identity after acquiring the per-environment lock and again immediately before the pack call. The pack seam receives that expected identity and aborts if source changes, so archive cannot represent stale environment while command is locked.

Force import image preflight completes before any old container stop/remove, context removal, directory rename, or live-directory swap. Pinned HostOps image contract distinguishes a pre-existing matching image from an image pulled by this attempt and verifies expected tag digest and local availability after pull.

Rollback journal records old filesystem, container, image, context, and current-context state plus ownership of every new resource. Fault seams cover stage extraction/cleanup, old stop/remove, old context removal, both directory renames, new resource creation/start/readiness/state commit, old resource recreation, current-context restoration, and backup cleanup. Every rollback path returns original failure plus separately named rollback/cleanup failures.

**Primary recommendation:** add `internal/archive` with custom PAX/xattr-safe pack/validate/extract, execute it through a root helper for dind-owned content, and centralize global/per-environment lock acquisition in `internal/registry`. [ASSUMED]

## Architectural Responsibility Map

| Capability | Primary Tier | Secondary Tier | Rationale |
|------------|-------------|----------------|-----------|
| Pack, validate, extract | Plugin process / archive helper | Host filesystem | Go owns tar policy and streaming; helper supplies root access. [CITED: https://pkg.go.dev/archive/tar] [CITED: https://pkg.go.dev/os#Root] [ASSUMED] |
| zstd framing | Plugin process / archive helper | Archive file | Encoder/decoder wraps tar without archive-sized memory. [CITED: https://pkg.go.dev/github.com/klauspost/compress/zstd] |
| Stopped/current-context preconditions | API/backend orchestration | Docker config store | Pinned host API reports container state; `contextops` reads Docker config and re-execs mutations. [VERIFIED: internal/dockerops/dockerops.go:31-39] Quote: `func (h *Host) ContainerState(ctx context.Context, name string) (ContainerState, error)`; [VERIFIED: internal/contextops/context.go:48-61] Quote: `func CurrentContext() (string, error)` |
| Staging and swap | Storage tier | Root helper | Sibling paths permit same-filesystem rename and rollback. [CITED: https://man7.org/linux/man-pages/man2/rename.2.html] |
| Context/container recreation | API/backend | Docker context store | Host client stays pinned; context writes remain CLI re-exec. [VERIFIED: internal/dockerops/client.go:17-28] Quote: `const hostSocket = "unix:///var/run/docker.sock"`; [VERIFIED: internal/contextops/reexec.go:18-32] Quote: `return exec.CommandContext(ctx, bin, args...).Output()` |
| Concurrency | Plugin process | Registry filesystem | File locks coordinate separate CLI processes. [CITED: https://pkg.go.dev/github.com/gofrs/flock] |

## Standard Stack

### Core

| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| Go `archive/tar` | Project go line `1.25.9`; runtime Go 1.26.1 | Streamed tar, PAX metadata | Standard library; PAX and header fields cover required archive metadata. [VERIFIED: go.mod:1-3] Quote: `go 1.25.9` [CITED: https://pkg.go.dev/archive/tar] |
| `github.com/klauspost/compress/zstd` | v1.19.2; published 2026-08-05 | Pure-Go zstd stream | Official docs expose `NewWriter`, `NewReader`, `ReadFrom`, `Read`, and `Close`; `go list -m` returned v1.19.2. [CITED: https://pkg.go.dev/github.com/klauspost/compress/zstd] [VERIFIED: go list -m -json github.com/klauspost/compress@latest] |
| `golang.org/x/sys/unix` | v0.47.0 existing indirect | Linux `Llistxattr`, `Lgetxattr`, `Lsetxattr`, filesystem statistics | Phase is Linux-only; existing module already provides these APIs. [VERIFIED: go.mod:57-59] Quote: `golang.org/x/sys v0.47.0 // indirect` [CITED: https://pkg.go.dev/golang.org/x/sys/unix] |
| `github.com/gofrs/flock` | v0.13.0 existing direct | Global/per-environment advisory locks | Existing dependency has non-blocking `TryLock` and 0600 default lock files. [VERIFIED: go.mod:6-10] Quote: `github.com/gofrs/flock v0.13.0` [CITED: https://pkg.go.dev/github.com/gofrs/flock] |
| `github.com/moby/moby/client` | v0.5.1 existing direct | Pinned Docker inspect/start/stop/create/remove/attach | Existing `dockerops.Host` is the SEC-03 seam. [VERIFIED: go.mod:6-10] Quote: `github.com/moby/moby/client v0.5.1`; [VERIFIED: internal/dockerops/client.go:21-28] Quote: `return client.New(client.WithHost(hostSocket))` |
| `github.com/spf13/cobra` | v1.10.2 existing direct | `export`/`import` command wiring | Matches existing command layer. [VERIFIED: go.mod:6-10] Quote: `github.com/spf13/cobra v1.10.2` |

### Supporting

| API | Version | Purpose | When to Use |
|-----|---------|---------|-------------|
| `os.Root` / `os.OpenRoot` | Go 1.24+ | Root-contained extraction and symlink-safe operations | Use for staging operations; still reject special types and unsafe link targets. [CITED: https://go.dev/doc/go1.24] [CITED: https://pkg.go.dev/os#Root] |
| `filepath.IsLocal` | Go 1.20+ | Lexical path safety | Use as first path check; it does not account for symlinks. [CITED: https://pkg.go.dev/path/filepath#IsLocal] |
| `os.Rename` + file/parent `Sync` | Linux stdlib | Atomic visible output and durable directory entry | Temp and final must be siblings on same filesystem. [CITED: https://man7.org/linux/man-pages/man2/rename.2.html] [CITED: https://man7.org/linux/man-pages/man2/fsync.2.html] |
| Moby `go-archive` patterns | v0.3.3 | Reference for root extraction, PAX, xattrs, hardlink checks | Use as design reference or dependency alternative; do not assume it meets this phase's exact ACL/device policy without tests. [CITED: https://pkg.go.dev/github.com/moby/go-archive] |

### Alternatives Considered

| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| Custom `archive/tar` policy | `github.com/moby/go-archive` | Provides streaming helpers and recent `os.Root` extraction patterns, but archive-root identity, complete ACL policy, and device/link policy remain application decisions. [CITED: https://pkg.go.dev/github.com/moby/go-archive] |
| Same-binary root helper | Direct unprivileged walk | Direct walk cannot reliably read/chown root-owned dind data. [VERIFIED: internal/dockerops/remove_dir.go:12-15] Quote: `dind writes root-owned directories into the bind mount, so deleting the path from the plugin process is not reliable.` |
| Pure-Go zstd | External `zstd` process | External process violates Go-only production streaming and adds executable/version dependency. [CITED: https://pkg.go.dev/github.com/klauspost/compress/zstd] [ASSUMED] |
| Raw ACL xattr preservation | GNU textual `SCHILY.acl.access` records | Raw `system.posix_acl_*` preserves Linux kernel bytes without libacl; textual records improve portability but require an ACL parser/serializer. Use raw Linux xattrs for this Linux-only phase and test GNU inputs as a compatibility decision. [CITED: https://man7.org/linux/man-pages/man7/xattr.7.html] [CITED: https://www.gnu.org/software/tar/manual/html_node/Extended-File-Attributes.html] [ASSUMED] |

**Installation:** add only `github.com/klauspost/compress`; direct-import `golang.org/x/sys/unix` and run `go mod tidy`. [ASSUMED]

```bash
go get github.com/klauspost/compress@v1.19.2
go mod tidy
```

**Version verification:** `go list -m -json github.com/klauspost/compress@latest` returned v1.19.2, module Go version 1.24, repository `https://github.com/klauspost/compress`; pkg.go.dev reports publication 2026-08-05. [VERIFIED: go list -m -json github.com/klauspost/compress@latest] [CITED: https://pkg.go.dev/github.com/klauspost/compress/zstd]

## Package Legitimacy Audit

The configured legitimacy seam accepts only npm, PyPI, and crates ecosystems. Its attempted check for the Go module therefore returned `SUS` with unknown age/download/repository signals; this is a tooling limitation, not evidence that the module is malicious. Keep install behind a human checkpoint. [VERIFIED: `gsd-tools query package-legitimacy check --ecosystem npm github.com/klauspost/compress`] [ASSUMED]

| Package | Registry | Age | Downloads | Source Repo | Verdict | Disposition |
|---------|----------|-----|-----------|-------------|---------|-------------|
| `github.com/klauspost/compress` | Go module proxy | Published 2026-08-05 | Not available from Go legitimacy seam | `github.com/klauspost/compress` | **UNRESOLVED** | `checkpoint:human-verify` before install. [CITED: https://pkg.go.dev/github.com/klauspost/compress/zstd] |
| `golang.org/x/sys` | Go module proxy | Existing | Existing | `go.googlesource.com/sys` | Existing dependency | Approved for direct import after tidy. [VERIFIED: go.mod:57-59] Quote: `golang.org/x/sys v0.47.0 // indirect` |

**Packages removed due to [SLOP] verdict:** none.
**Packages flagged as suspicious [SUS]:** `github.com/klauspost/compress` is not approved by the configured Go-incompatible seam; planner must gate it. [ASSUMED]

## Architecture Patterns

### System Architecture Diagram

```text
export <name>
  → guard Docker override variables
  → derive paths only; safe lock-parent bootstrap
  → global reservation, then per-env TryLock; release global
  → re-read/revalidate env.json + source identity after lock
  → pinned ContainerState + CurrentContext
  → require stopped and current != dcontext-<name>
  → re-read/revalidate env.json + source identity immediately before pack
  → root helper: PAX tar stream → zstd → temp archive
  → close/fsync temp → rename to <name>-<UTC-timestamp>.tar.zst → fsync parent

import <file> --force?
  → open regular seekable input; validate and copy to immutable spool outside target
  → pass 1 from spool: zstd/tar integrity, one <name>/ root, env.json, path/link/device policy,
             size/free-space accounting; no host/context/registry mutation
  → acquire locks; compare original identity; re-spool/reinspect on change
  → extract pass 2 from opened immutable spool into sibling staging directory through root helper
  → acquire required locks and re-check collision/preconditions
  → force: image tag/digest/availability preflight before old teardown or directory swap
  → normal: reject existing name; force: journal old resources and swap directories
  → recreate context/container, wait TLS, atomically write env.json
  → success removes backup; failure removes new resources and restores old directory/resources
```

Archive validation must precede mutation per D-52. [VERIFIED: .planning/phases/04-export-import-locking/04-CONTEXT.md:29-37] Quote: `Archive integrity, zstd validity, entry listing, tar-slip/path/device/link safety, schema/name, and free-space checks complete before any host/context/registry mutation.`

### Exact Repository Integration Points

| Area | Source-of-truth | Phase 4 action |
|------|-----------------|----------------|
| Root paths | `cmd/dcontext/create.go` computes `root := filepath.Join(home, ".dcontext", "environments")`. [VERIFIED: cmd/dcontext/create.go:49-55] Quote: `root := filepath.Join(home, ".dcontext", "environments")` | Keep environment root; derive state root `~/.dcontext` for global lock and a sibling `locks/` directory. |
| Full environment contents | Create computes `envDir`, `certDir`, and `dataDir`. [VERIFIED: internal/create/create.go:138-182] Quote: `envDir := filepath.Join(root, name)`; `certDir := filepath.Join(envDir, "certs")`; `dataDir := filepath.Join(envDir, "data")` | Archive whole `envDir`, including `env.json`, `certs`, and `data`. |
| Metadata | `registry.Env` has schema/name/version/createdAt/status/previousContext/port/digest. [VERIFIED: internal/registry/env.go:18-47] Quote: `const EnvSchemaVersion = "1"` and `type Env struct` | Require schema `"1"`, root identity == `Env.Name`, valid existing fields; no manifest. |
| Name validator | `ValidateName` uses regex, max 63, reserved prefix. [VERIFIED: internal/create/name.go:15-26] Quote: `var nameRe = regexp.MustCompile(...)`; `const maxNameLen = 63`; `const reservedPrefix = "dcontext-"` | Reuse validator, then separately reject archive root `.`/`..`; current tests intentionally accept `".."`. [VERIFIED: internal/create/name_test.go:14-23] Quote: `"..",                  // allowed chars` |
| Atomic state write | Existing temp/fsync/rename/dir-sync implementation. [VERIFIED: internal/registry/write.go:9-13] Quote: `fsync file data, rename over the target, then fsync the directory entry` | Reuse only for final state commit. |
| Host API | Pinned `dockerops.Host`. [VERIFIED: internal/dockerops/client.go:17-28] Quote: `const hostSocket = "unix:///var/run/docker.sock"` | Add narrow helper/archive methods; never use ambient clients. |
| Container lifecycle | Existing state and stop wrappers. [VERIFIED: internal/dockerops/container.go:10-20] Quote: `Running reports whether the container is in the "running" state.` [VERIFIED: internal/dockerops/stop.go:17-29] Quote: `ContainerStop stops a container with Docker's SIGTERM/SIGKILL grace period.` | Export fails if running; import journal handles stop/remove/start. |
| Docker contexts | Existing CLI re-exec and `CurrentContext`. [VERIFIED: internal/contextops/reexec.go:18-32] Quote: `args are passed as a slice — never through a shell`; [VERIFIED: internal/contextops/context.go:48-61] Quote: `A "" return means Docker's default context is current` | Reject export from exact current environment context; recreate via `contextops.Create`. |
| Lifecycle seams | `lifecycle.RunOptions` injects host/context/state/waiter. [VERIFIED: internal/lifecycle/lifecycle.go:17-60] Quote: `type RunOptions struct` and `type HostOps interface` | Add `export.go`, `import.go`, and archive interfaces; preserve fake-driven tests. |
| Root helper | Existing `RemoveDataDir` creates Alpine helper and defers removal. [VERIFIED: internal/dockerops/remove_dir.go:23-40] Quote: `Image: "alpine"` and `defer func() { _ = remove() }()` | Generalize to a streaming archive helper with observed container ID and cleanup. |
| Commands | Root registers existing commands. [VERIFIED: cmd/dcontext/root.go:18-23] Quote: `root.AddCommand(newRemoveCommand())` | Register `newExportCommand` and `newImportCommand`; keep stdout pure and diagnostics on stderr. |
| UAT | Harness isolates HOME and checks leftovers. [VERIFIED: scripts/uat/lib.sh:7-15] Quote: `export HOME="${WORK}/home"`; [VERIFIED: scripts/uat/run.sh:34-47] Quote: `POST-CLEANUP FAIL: suite left resources behind` | Add archive, precondition, rollback, metadata, and busy-lock scenarios; use root cleanup. |

### Recommended Project Structure

```text
internal/archive/          # pack, validate, extract; Linux xattr/ACL helpers
internal/lifecycle/export.go
internal/lifecycle/import.go
internal/registry/lock.go  # global + per-environment TryLock helpers
internal/dockerops/archive_helper.go
cmd/dcontext/export.go
cmd/dcontext/import.go
scripts/uat/t-22-export-import-roundtrip.sh
scripts/uat/t-23-archive-validation-no-mutation.sh
scripts/uat/t-24-export-preconditions.sh
scripts/uat/t-25-import-force-rollback.sh
scripts/uat/t-26-lock-busy.sh
```

The new lifecycle and command locations follow the context integration points. [VERIFIED: .planning/phases/04-export-import-locking/04-CONTEXT.md:86-90] Quote: `Add export/import lifecycle orchestration beside internal/lifecycle` [ASSUMED]

### Pattern 1: Streaming PAX + zstd

Use `tar.Writer` over `zstd.Encoder`; emit one header at a time and `io.Copy` regular-file content. Explicit `FormatPAX` is required for sub-second timestamps and PAX records. Close tar before zstd so both end markers/checksums are written. [CITED: https://pkg.go.dev/archive/tar] [CITED: https://pkg.go.dev/github.com/klauspost/compress/zstd]

```go
// [ASSUMED] implementation skeleton; API capabilities cited above.
enc, err := zstd.NewWriter(out)
if err != nil { return err }
tw := tar.NewWriter(enc)
// Walk Lstat entries, set hdr.Format = tar.FormatPAX, WriteHeader, io.Copy.
if err := tw.Close(); err != nil { _ = enc.Close(); return err }
return enc.Close()
```

Do not use `EncodeAll`, `io.ReadAll`, or a bytes buffer for the complete environment. [CITED: https://pkg.go.dev/github.com/klauspost/compress/zstd] [ASSUMED]

### Pattern 2: Two-Pass Import

Open the archive twice. Pass one fully consumes the decoder and tar reader, validates all entries, parses bounded `env.json`, and counts regular-file bytes. Pass two repeats decoding and extracts to staging. A tar reader is sequential, so a seekable archive file is the simplest way to validate before extraction without buffering the archive. [CITED: https://pkg.go.dev/archive/tar] [CITED: https://pkg.go.dev/github.com/klauspost/compress/zstd] [ASSUMED]

Consume every entry body with `io.Copy(io.Discard, tr)`, including rejected-policy candidates after recording their header; full decoder consumption is needed to detect truncated input/checksum errors. [CITED: https://pkg.go.dev/archive/tar] [CITED: https://pkg.go.dev/github.com/klauspost/compress/zstd] [ASSUMED]

### Pattern 3: PAX xattrs and ACLs

Build headers from `os.Lstat` and `syscall.Stat_t`; set `FormatPAX`; read no-follow xattrs with `unix.Llistxattr` and `unix.Lgetxattr`; write `PAXRecords["SCHILY.xattr."+key]`. Go documents `Header.Xattrs` as the same namespace but deprecated in favor of `PAXRecords`. [CITED: https://pkg.go.dev/archive/tar] [CITED: https://pkg.go.dev/golang.org/x/sys/unix]

On Linux, enumerate and preserve every xattr returned by no-follow `Llistxattr`, including `user.*`, `trusted.*`, `security.*`, and `system.*`; `system.posix_acl_access` and `system.posix_acl_default` are required ACL records when present. Missing namespace support, permission denial, list/read/set failure, malformed ACL bytes, or inability to encode a required record is fatal with stable `archive metadata unsupported: ...` errors. GNU textual `SCHILY.acl.access` and `SCHILY.acl.default` records are rejected with stable `archive metadata unsupported: textual ACL record ...`; they are never silently dropped. [CITED: https://man7.org/linux/man-pages/man7/xattr.7.html] [CITED: https://man7.org/linux/man-pages/man5/acl.5.html] [CITED: https://www.gnu.org/software/tar/manual/html_node/Extended-File-Attributes.html] [ASSUMED]

Extraction order: create object, copy regular bytes, apply ownership, apply all xattrs in deterministic lexical key order, apply POSIX ACL xattrs before the final mode, apply mode, then restore directory timestamps after children. `Lsetxattr` avoids following a symlink; root helper privileges are needed for root-owned files and protected namespaces. Any required ACL/xattr/chown/mode/timestamp operation failure aborts extraction and is returned with stable metadata error classification. [CITED: https://pkg.go.dev/golang.org/x/sys/unix] [ASSUMED]

### Pattern 4: Root-Bounded Validation

Normalize archive names with POSIX `path`, require exactly one validated `<name>/` root, reject empty/root-confusing names, and use `os.OpenRoot(stageParent)` for filesystem operations. `filepath.IsLocal` rejects absolute and lexical `..` paths, while `os.Root` prevents existing symlinks from escaping. `os.Root` still permits device files and filesystem boundaries, so archive policy must reject those explicitly. [CITED: https://pkg.go.dev/path/filepath#IsLocal] [CITED: https://pkg.go.dev/os#Root]

Reject absolute symlink targets; resolve relative targets against their archive parent and require containment beneath `<name>`. Require hardlink targets to be local, contained, and already-seen regular entries. Reject `TypeChar`, `TypeBlock`, `TypeFifo`, sockets/unknown types, and malformed PAX/link records. [CITED: https://pkg.go.dev/archive/tar] [CITED: https://pkg.go.dev/os#Root] [ASSUMED]

### Pattern 5: Same-Filesystem Swap Journal

Create staging and backup siblings under the environments parent. After extraction and image preflight, rename old target to backup, rename staging target to final, fsync the parent, then commit Docker resources and state. Linux `rename` atomically replaces an existing path; directory replacement requires an empty target directory. `renameat2(RENAME_EXCHANGE)` can swap existing paths but is Linux-specific, so a backup journal is easier to test and report. [CITED: https://man7.org/linux/man-pages/man2/rename.2.html] [CITED: https://man7.org/linux/man-pages/man2/fsync.2.html]

Journal old directory, backup/staging paths, old `Env`, exact old container ID/config/image/running state, old image presence/digest, context existence, and prior current context. On post-swap failure, remove only resources created by this import, restore directory backup, recreate old context/container, verify readiness, restore current context, and report rollback errors separately. Fault seams must cover stage extraction/cleanup, old stop/remove, old context removal, directory swap/rename, new context/container creation/start/readiness/state write, old resource recreation, current-context restoration, and backup cleanup. [ASSUMED]

### Pattern 6: Lock Acquisition

Use `flock.New(path, flock.SetPermissions(0o600))` and `TryLock`; `false` maps to exact `environment '<name>' is busy`; defer reverse release. Official flock docs state `TryLock` uses non-blocking OS locking and `Unlock` closes/releases but does not remove the file. [CITED: https://pkg.go.dev/github.com/gofrs/flock]

Place locks under `~/.dcontext/locks/<name>.lock`, outside archived environment directories. The current helper uses `filepath.Join(root, ".lock")`, while current callers pass the environments directory; current behavior therefore lands at `~/.dcontext/environments/.lock`, not the locked `~/.dcontext/.lock`. [VERIFIED: internal/registry/lock.go:9-18] Quote: `filepath.Join(root, ".lock")`; [VERIFIED: cmd/dcontext/create.go:53-60] Quote: `root := filepath.Join(home, ".dcontext", "environments")` and `registry.AcquireGlobalLock(root)`

Acquire global before per-environment, sort multiple names lexically, release reverse order. A design choice remains: holding an exclusive global lock for the whole long archive operation serializes all environments and can hide per-environment busy behavior. If parallel independent environments are desired, use a shared/read global phase plus exclusive global lock for registry-wide create/import allocation; otherwise explicitly accept global serialization and test it. [VERIFIED: .planning/phases/04-export-import-locking/04-CONTEXT.md:35-42] Quote: `Canonical acquisition order is global ... first, then per-environment lock.` [ASSUMED]

### Anti-Patterns to Avoid

- **Direct in-place extraction:** violates D-51 and corrupts the old environment on later failure. [VERIFIED: .planning/phases/04-export-import-locking/04-CONTEXT.md:29-32] Quote: `Direct in-place overlay is forbidden.`
- **Prefix-only tar-slip checks:** lexical cleanup does not protect against symlink traversal. Use `os.Root` and explicit link policy. [CITED: https://pkg.go.dev/path/filepath#Clean] [CITED: https://pkg.go.dev/os#Root]
- **Accepting `..` archive roots:** current shared validator accepts `".."`; import must add archive-root safety. [VERIFIED: internal/create/name_test.go:14-23] Quote: `"..",                  // allowed chars`
- **Restoring untrusted devices/FIFOs/sockets:** `os.Root` does not reject devices. [CITED: https://pkg.go.dev/os#Root]
- **Ambient Docker clients:** current code forbids them because active dcontext routes calls to dind. [VERIFIED: internal/dockerops/client.go:1-10] Quote: `Ambient client constructors ... are forbidden ... they would route requests into that environment's dind daemon`
- **Restart/context restore after export failure:** explicitly forbidden by D-48. [VERIFIED: .planning/phases/04-export-import-locking/04-CONTEXT.md:25-27] Quote: `no best-effort restart or context restoration is attempted.`
- **Archiving only data:** D-45 includes `env.json`, certs, and all dind data. [VERIFIED: .planning/phases/04-export-import-locking/04-CONTEXT.md:19-20] Quote: `Export includes the entire environment directory, including env.json, persisted certificates, and all dind data.`
- **Lock inside environment:** it would be archived and could restore stale lock state. [VERIFIED: .planning/phases/04-export-import-locking/04-CONTEXT.md:19-20] Quote: `Export includes the entire environment directory` [ASSUMED]

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Tar/PAX serialization | Manual 512-byte headers | `archive/tar.Writer`, `FormatPAX`, `PAXRecords` | Header/PAX encoding edge cases. [CITED: https://pkg.go.dev/archive/tar] |
| zstd framing | Custom compressor or shell process | `github.com/klauspost/compress/zstd` stream API | Handles frame lifecycle/checksum and stream I/O. [CITED: https://pkg.go.dev/github.com/klauspost/compress/zstd] |
| Root containment | String-prefix checks | `os.Root` plus archive policy | Handles traversal and existing symlink containment. [CITED: https://pkg.go.dev/os#Root] |
| Cross-process locks | `sync.Mutex`, PID files | `github.com/gofrs/flock` | Coordinates separate CLI processes and has non-blocking API. [CITED: https://pkg.go.dev/github.com/gofrs/flock] |
| xattr operations | `getfattr`/`setfattr` subprocesses | `golang.org/x/sys/unix` L* APIs | Go-only, no-following control. [CITED: https://pkg.go.dev/golang.org/x/sys/unix] |
| Root-owned cleanup | `sudo`, chown tree | Existing helper-container pattern | Matches project and host-clean behavior. [VERIFIED: internal/dockerops/remove_dir.go:23-59] |
| Context writes | Editing Docker config/contexts | Existing `contextops` re-exec + read-back | Project forbids manual context-store writes. [VERIFIED: internal/contextops/reexec.go:3-7] Quote: `dcontext NEVER writes ~/.docker/contexts/ or config.json.` |

**Key insight:** byte streaming alone does not satisfy safe backup. Path containment, metadata fidelity, root privilege, durable rename, and rollback must be designed together. [CITED: https://pkg.go.dev/os#Root] [CITED: https://man7.org/linux/man-pages/man7/xattr.7.html] [ASSUMED]

## Common Pitfalls

### Pitfall 1: Global lock path mismatch

Current `AcquireGlobalLock(root)` appends `.lock`; callers pass the environments directory, but D-54 requires `~/.dcontext/.lock`. [VERIFIED: internal/registry/lock.go:9-18] Quote: `filepath.Join(root, ".lock")`; [VERIFIED: cmd/dcontext/create.go:53-60] Quote: `root := filepath.Join(home, ".dcontext", "environments")`.

**Prevention:** centralize state-root calculation and test exact path/mode. [ASSUMED]

### Pitfall 2: `..` passes shared name validation

The regex accepts dots and current tests list `".."` as valid. [VERIFIED: internal/create/name.go:15-18] Quote: `^[a-z0-9._-]+$`; [VERIFIED: internal/create/name_test.go:14-23] Quote: `"..",                  // allowed chars`.

**Prevention:** reject `.`/`..` and non-local archive roots before path joining; decide whether shared validator should be tightened. [ASSUMED]

### Pitfall 3: Docker archive endpoint metadata assumption

Docker `CopyFromContainer` returns a tar stream, but required xattr/ACL fidelity must be proven rather than assumed. [VERIFIED: go doc `github.com/moby/moby/client.Client`] Quote: `func (cli *Client) CopyFromContainer(...)`; [CITED: https://github.com/moby/go-archive/blob/v0.3.3/archive.go] [ASSUMED]

**Prevention:** make helper pack/extract the fidelity reference and test user xattrs, POSIX ACLs, ownership, timestamps, links, and modes. [ASSUMED]

### Pitfall 4: Directory metadata timing

Child creation can alter directory timestamps and inherited metadata. [CITED: https://pkg.go.dev/archive/tar] [ASSUMED]

**Prevention:** defer directory timestamp/mode finalization until children are complete. [ASSUMED]

### Pitfall 5: Unsafe link targets

Safe entry names do not make `Linkname` safe; relative links can escape through `..`, and hardlinks can target outside/future entries. [CITED: https://pkg.go.dev/os#Root] [CITED: https://pkg.go.dev/path/filepath#IsLocal]

**Prevention:** validate symlink target relative to link parent; require hardlink local/seen target. [ASSUMED]

### Pitfall 6: Free-space undercount

Regular-file bytes omit PAX headers, directory blocks, xattrs, ACLs, and filesystem rounding. Linux xattr values have filesystem limits. [CITED: https://man7.org/linux/man-pages/man7/xattr.7.html] [ASSUMED]

**Prevention:** use an overflow-safe required-byte formula with no undocumented margin: `required = payloadBytes + paxBytes + xattrBytes + aclBytes + estimatedMetadataBytes`, rejecting every addition that exceeds `math.MaxInt64`; call `unix.Statfs` on the actual staging target parent after resolving the sibling stage filesystem, compute `available = Bavail * Bsize` with checked multiplication, and fail with stable `insufficient archive space: required=%d available=%d target=%s` when `available < required`. Still handle `ENOSPC` by rollback. [ASSUMED]

### Pitfall 7: Force rollback lacks old resources

If old context/container is removed before new readiness succeeds, directory rollback alone cannot restore the environment. [ASSUMED]

**Prevention:** verify archived image tag/digest and local availability before stopping/removing any old resource; journal old `Env` and live resources, retain backup directory, fault-inject every post-validation external step, and verify rollback. [ASSUMED]

### Pitfall 8: Context state is independent from env.json

Docker stores current context separately; environment variables can override it. Existing guard checks `DOCKER_HOST`, `DOCKER_CONTEXT`, `DOCKER_TLS_VERIFY`, and `DOCKER_CERT_PATH`. [VERIFIED: internal/contextops/guard.go:9-34] Quote: `DOCKER_HOST`, `DOCKER_CONTEXT`, `DOCKER_TLS_VERIFY`, `DOCKER_CERT_PATH`.

**Prevention:** export reads live `CurrentContext()` and rejects exact `dcontext-<name>` without switching. [VERIFIED: .planning/phases/04-export-import-locking/04-CONTEXT.md:25-27] Quote: `Export must not silently switch context.`

### Pitfall 9: Lock-order deadlock

Mixed lock order or unsorted multi-name acquisition can deadlock. [VERIFIED: .planning/phases/04-export-import-locking/04-CONTEXT.md:35-37] Quote: `global ... first, then per-environment lock` and `lexical name order`.

**Prevention:** one acquisition helper, lexical sort, reverse release, concurrent tests. [ASSUMED]

### Pitfall 10: Truncated final archive

Writing directly to the contract filename exposes partial output after interruption. Roadmap requires temp plus atomic rename. [VERIFIED: .planning/ROADMAP.md:92-96] Quote: `scrittura su temp + rename atomico`.

**Prevention:** close tar/zstd, sync temp file, close, rename, sync parent, remove temp on all errors. [CITED: https://man7.org/linux/man-pages/man2/fsync.2.html]

### Pitfall 11: Root-helper leaks

The UAT runner fails when containers, contexts, or `/tmp/dctx-uat.*` remain. [VERIFIED: scripts/uat/run.sh:34-47] Quote: `POST-CLEANUP FAIL: suite left resources behind`.

**Prevention:** observed helper ID, deferred removal, timeout cleanup, and host-clean UAT checks. [VERIFIED: internal/dockerops/remove_dir.go:36-40] Quote: `defer func() { _ = remove() }()`.

## Code Examples

### PAX stream skeleton

```go
// [ASSUMED] skeleton; API capability sources:
// https://pkg.go.dev/archive/tar
// https://pkg.go.dev/github.com/klauspost/compress/zstd
enc, err := zstd.NewWriter(out)
if err != nil { return err }
tw := tar.NewWriter(enc)
// For each Lstat entry: set FormatPAX, WriteHeader, copy regular bytes.
if err := tw.Close(); err != nil { _ = enc.Close(); return err }
return enc.Close()
```

### Entry policy skeleton

```go
// [ASSUMED] policy skeleton; sources:
// https://pkg.go.dev/path/filepath#IsLocal
// https://pkg.go.dev/os#Root
func validateEntry(h *tar.Header, seen map[string]bool) error {
    if h == nil || h.Name == "" || !filepath.IsLocal(filepath.FromSlash(h.Name)) {
        return fmt.Errorf("archive path escapes root")
    }
    switch h.Typeflag {
    case tar.TypeReg, tar.TypeDir:
    case tar.TypeSymlink:
        // Resolve relative to parent; require root containment.
    case tar.TypeLink:
        // Require local, already-seen target.
    default:
        return fmt.Errorf("archive type is not allowed")
    }
    seen[h.Name] = true
    return nil
}
```

### Non-blocking lock skeleton

```go
// [ASSUMED] skeleton; source: https://pkg.go.dev/github.com/gofrs/flock
func tryEnvironmentLock(path, name string) (*flock.Flock, error) {
    lock := flock.New(path, flock.SetPermissions(0o600))
    ok, err := lock.TryLock()
    if err != nil { return nil, err }
    if !ok { return nil, fmt.Errorf("environment '%s' is busy", name) }
    return lock, nil
}
```

### Durable output skeleton

```go
// [ASSUMED] skeleton; source: https://man7.org/linux/man-pages/man2/fsync.2.html
tmp, err := os.CreateTemp(filepath.Dir(finalPath), ".archive-*.tmp")
if err != nil { return err }
defer os.Remove(tmp.Name())
if err := pack(sourceDir, tmp); err != nil { _ = tmp.Close(); return err }
if err := tmp.Sync(); err != nil { _ = tmp.Close(); return err }
if err := tmp.Close(); err != nil { return err }
if err := os.Rename(tmp.Name(), finalPath); err != nil { return err }
dir, err := os.Open(filepath.Dir(finalPath))
if err != nil { return err }
defer dir.Close()
return dir.Sync()
```

## Runtime State Inventory

| Category | Items Found | Action Required |
|----------|-------------|------------------|
| Stored data | Environment directories under the configured HOME; `env.json` is the authoritative metadata and `data`/`certs` are filesystem content. [VERIFIED: internal/create/create.go:138-182] Quote: `envDir := filepath.Join(root, name)`; `certDir := filepath.Join(envDir, "certs")`; `dataDir := filepath.Join(envDir, "data")` | Archive full directory; force import must retain backup until resource recreation succeeds. |
| Live service config | Docker context store and host containers are live external state; existing code accesses contexts through CLI re-exec and containers through pinned API. [VERIFIED: internal/contextops/reexec.go:18-32] Quote: `reexec runs the invoking docker CLI`; [VERIFIED: internal/dockerops/client.go:1-10] Quote: `ONLY channel ... host Docker daemon` | Journal and recreate/remove context/container around force swap; no direct Docker config writes. |
| OS-registered state | None found in repository scan for service/task registration; phase is Linux CLI/plugin only. [VERIFIED: glob/code scan this session] | No registration migration; UAT must check helper/container/temp leftovers. |
| Secrets/env vars | Docker override variables are process environment, not persisted archive state. Existing guard names four variables. [VERIFIED: internal/contextops/guard.go:9-14] Quote: `DOCKER_HOST`, `DOCKER_CONTEXT`, `DOCKER_TLS_VERIFY`, `DOCKER_CERT_PATH` | Export rejects current context and mutating paths preserve guard behavior; never archive process environment. |
| Build artifacts / installed packages | Existing `docker-dcontext` binary and Go module cache; no installed archive package yet. [VERIFIED: `go list -m` and `go version -m ./docker-dcontext` this session] | Update `go.mod`/`go.sum`; rebuild; UAT installs fresh binary into isolated HOME. |

## Environment Availability

| Dependency | Required By | Available | Version | Fallback |
|------------|-------------|-----------|---------|----------|
| Go | Build/unit tests | ✓ | 1.26.1 runtime; module line 1.25.9 | — [VERIFIED: `go version`; go.mod:1-3] |
| Docker CLI/daemon | Docker lifecycle/UAT | ✓ | Server 29.7.2; current context `default` | Missing daemon blocks live UAT, not archive unit tests. [VERIFIED: `docker info` and `docker context show` this session] |
| zstd CLI | Optional independent integrity probe | ✓ | 1.5.5 | Production uses Go zstd; no CLI fallback required. [VERIFIED: `zstd --version` this session] |
| GNU tar | Optional UAT inspection | ✓ | 1.35 | Not production path; use only to inspect generated PAX archive. [VERIFIED: `tar --version` this session] |
| jq | Existing UAT assertions | ✓ | 1.7 | Existing harness requires it for JSON assertions. [VERIFIED: `jq --version` this session] |
| ACL/xattr tools | Metadata UAT fixtures | ✓ | `getfacl`, `setfacl`, `getfattr`, `setfattr` present | Go syscalls remain production path. [VERIFIED: `command -v` probes this session] |

**Missing dependencies with no fallback:** none detected.
**Missing dependencies with fallback:** Docker daemon absence skips/block live UAT; unit archive tests remain runnable. [ASSUMED]

## UAT Strictness Constraint

The project UAT contract requires every listed scenario, including historical `t-01` through `t-21`, to pass during `test-all`; exit 77 is not an acceptable result for required scenarios. The runner must enumerate the complete expected ID set, reject missing/duplicate/skip/fail statuses, and include a mixed pass/skip regression test. Shared prerequisite helpers must fail required scenarios with explicit diagnostics rather than returning skip.

## Validation Architecture

Validation is explicitly disabled by `.planning/config.json` (`"nyquist_validation": false`), so no Nyquist test-framework section is required. [VERIFIED: .planning/config.json:20-28] Quote: `"nyquist_validation": false`

Project test contract still requires automated unit/UAT coverage and host-clean checks. [VERIFIED: .planning/PROJECT.md:69-79] Quote: `**Vincolo globale del ciclo di vita GSD: nessun test manuale.**`

### Test Framework

| Property | Value |
|----------|-------|
| Framework | Go `testing`; Bash UAT scripts |
| Config file | `go.mod`; `scripts/uat/lib.sh` and `scripts/uat/run.sh` |
| Quick run command | `go test ./... -count=1` |
| Full suite command | `make test-all` |

Existing commands are defined verbatim by the Makefile. [VERIFIED: Makefile:16-25] Quote: `go test ./...`; `bash scripts/uat/run.sh`; `go vet ./...`

### Phase Requirements → Test Map

| Req ID | Behavior | Test Type | Automated Command | File Exists? |
|--------|----------|-----------|-------------------|-------------|
| LIFE-06 | Stopped env exports full named archive; output is valid zstd/PAX and final archive is atomic | unit + UAT | `go test ./internal/archive ./internal/lifecycle -count=1`; `bash scripts/uat/t-22-export-import-roundtrip.sh` | ❌ Wave 0 |
| LIFE-07 | Import validates, stages, recreates, and force-rolls back | unit + UAT | `go test ./internal/lifecycle -run 'TestImport' -count=1`; `bash scripts/uat/t-25-import-force-rollback.sh` | ❌ Wave 0 |
| SEC-04 | Malicious paths/links/devices, malformed zstd/tar, identity mismatch and low space mutate nothing | unit + UAT | `go test ./internal/archive -run 'TestValidate' -count=1`; `bash scripts/uat/t-23-archive-validation-no-mutation.sh` | ❌ Wave 0 |
| STATE-02 | Busy per-env lock fails fast and mutators do not corrupt state | unit + UAT | `go test ./internal/registry ./internal/lifecycle -run 'Test.*Lock' -count=1`; `bash scripts/uat/t-26-lock-busy.sh` | ❌ Wave 0 |

### Sampling Rate

- **Per task commit:** `go test ./... -count=1`
- **Per wave merge:** `make test-all`
- **Phase gate:** `make test-all` green, host-clean pass, and archive identity/metadata UAT pass before `/gsd-verify-work`. [VERIFIED: PROJECT.md:73-77] Quote: `make test-all` and `host-clean`

### Wave 0 Gaps

- [ ] `internal/archive/*_test.go` — PAX roundtrip, xattrs/ACLs, links, devices, duplicate roots, malformed bodies.
- [ ] `internal/lifecycle/*_test.go` — precondition ordering, staged import, swap journal, fault-injected rollback.
- [ ] `internal/registry/lock_test.go` — exact lock paths, mode, busy error, lexical multi-lock order.
- [ ] `scripts/uat/t-01..t-26.sh` — full historical and Phase 4 end-to-end scenarios; t-22..t-26 add roundtrip, no-mutation validation, preconditions, rollback, busy lock.
- [ ] Root-helper fixture — create root-owned file, user xattr, POSIX ACL, hardlink and symlink under isolated HOME; verify after import.

## Security Domain

Security enforcement is enabled at ASVS level 1. [VERIFIED: .planning/config.json:47-51] Quote: `"security_enforcement": true` and `"security_asvs_level": 1`

### Applicable ASVS Categories

| ASVS Category | Applies | Standard Control |
|---------------|---------|------------------|
| V2 Authentication | no | No user authentication surface; local Docker socket authorization remains host responsibility. [ASSUMED] |
| V3 Session Management | no | No web/session state. [ASSUMED] |
| V4 Access Control | yes | Require current-context guard, pinned host socket, lock ownership, and explicit `--force`. [VERIFIED: internal/dockerops/client.go:1-10] Quote: `ONLY channel ... host Docker daemon`; [VERIFIED: .planning/phases/04-export-import-locking/04-CONTEXT.md:31-37] |
| V5 Input Validation | yes | Validate archive path/root/schema/name/link/type/size before mutation; use `archive/tar`, `filepath.IsLocal`, and `os.Root`. [CITED: https://pkg.go.dev/archive/tar] [CITED: https://pkg.go.dev/path/filepath#IsLocal] [CITED: https://pkg.go.dev/os#Root] |
| V6 Cryptography | no | zstd integrity is compression framing, not confidentiality; encryption is out of scope. [VERIFIED: .planning/REQUIREMENTS.md:49-51] Quote: `LIFE-11 ... sha256 sidecar` is v2 and no encryption requirement appears. [ASSUMED] |

### Known Threat Patterns for Go/Linux archive stack

| Pattern | STRIDE | Standard Mitigation |
|---------|--------|---------------------|
| `../`, absolute, or symlink breakout | Tampering / Elevation | `IsLocal`, `os.Root`, link-target resolution, and no in-place extraction. [CITED: https://pkg.go.dev/os#Root] |
| Device/FIFO/socket archive entry | Elevation / Denial of service | Reject all special types during validation; `os.Root` alone permits devices. [CITED: https://pkg.go.dev/os#Root] |
| Oversized zstd/tar payload or integer overflow | Denial of service | Decoder memory/window limit, checked size arithmetic, maximum entry/count policy, full stream consumption. [CITED: https://pkg.go.dev/github.com/klauspost/compress/zstd] [ASSUMED] |
| Wrong daemon while dcontext active | Tampering | Pinned `unix:///var/run/docker.sock` client and no ambient client. [VERIFIED: internal/dockerops/client.go:17-28] Quote: `const hostSocket = "unix:///var/run/docker.sock"` |
| Concurrent swap/write | Tampering | Global then per-env flock, non-blocking busy error, lexical order, atomic env.json and directory swap. [CITED: https://pkg.go.dev/github.com/gofrs/flock] [CITED: https://man7.org/linux/man-pages/man2/rename.2.html] |
| Archive truncation or corrupted footer | Tampering | Complete zstd/tar read, close encoder/decoder, temp output, fsync, rename; reject before mutation. [CITED: https://pkg.go.dev/github.com/klauspost/compress/zstd] [CITED: https://man7.org/linux/man-pages/man2/fsync.2.html] |

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| String-based extraction containment | Go `os.Root` plus explicit type/link policy | Go 1.24 | Symlink escape defense improves; devices still need rejection. [CITED: https://go.dev/doc/go1.24] |
| Legacy `Header.Xattrs` | `Header.PAXRecords` with `SCHILY.xattr.*` | Current Go tar API | PAX metadata is explicit and xattr field is deprecated. [CITED: https://pkg.go.dev/archive/tar] |
| Blocking lock acquisition | `flock.TryLock` | Existing `gofrs/flock` v0.13.0 | Deterministic fail-fast busy UX. [CITED: https://pkg.go.dev/github.com/gofrs/flock] |
| Direct final-file writes | Temp + fsync + rename + parent fsync | Existing registry pattern and Linux fsync contract | Readers never observe a partial final archive/state file. [VERIFIED: internal/registry/write.go:18-47] Quote: `temp + fsync + rename + dir fsync`; [CITED: https://man7.org/linux/man-pages/man2/fsync.2.html] |

**Deprecated/outdated:**

- Direct edits to Docker context files: project explicitly forbids them. [VERIFIED: internal/contextops/reexec.go:3-7] Quote: `dcontext NEVER writes ~/.docker/contexts/ or config.json.`
- Shell `tar`/`zstd` as production implementation: conflicts with Go-only streaming requirement. [VERIFIED: .planning/REQUIREMENTS.md:17] Quote: `stream in Go puro`

## Assumptions Log

| # | Claim | Section | Risk if Wrong |
|---|-------|---------|---------------|
| A1 | Same-binary root helper is required for full dind data fidelity | Summary / architecture | Direct plugin walk may fail on root-owned files; helper protocol adds implementation cost. |
| A2 | Raw `system.posix_acl_access/default` xattrs are accepted fidelity representation for Linux-only phase | PAX xattrs and ACLs | GNU textual ACL interoperability could fail; UAT must define accepted input/output. |
| A3 | `github.com/klauspost/compress` can be installed after human verification despite Go legitimacy seam limitation | Package audit | Dependency addition could be blocked by supply-chain policy. |
| A4 | Global lock may need shared/read mode or shorter hold scope to make per-env busy UX useful | Lock pattern | Exclusive global lock serializes all long exports/imports. |
| A5 | Exact free-space formula uses checked payload+PAX+xattr+ACL+metadata terms with no margin and statfs on stage target | Pitfall 6 | Accounting still cannot predict late filesystem reservation failure; ENOSPC remains rollback-tested. |
| A6 | Force import can recreate old context/container from journaled resource configuration and backup data | Rollback pattern | Rollback requires explicit snapshots of Docker configuration and ownership. |
| A7 | Archive validation uses an immutable spool/opened descriptor for repeated passes | Two-pass pattern | Stream-only stdin is rejected; spool creation is required before mutation. |

## HostOps Image Contract

The lifecycle HostOps seam must expose deterministic image identity and ownership operations, not only a generic pull call. Define exact consumer-side methods before orchestration: `InspectImage(ctx, ref) (ImageState, error)` returning `Exists`, immutable image ID, canonical tag, repo digests, content digest, and locally available status; `PullImage(ctx, ref, progress io.Writer) (ImageState, error)` returning post-pull identity; `ImageAvailable(ctx, id) (bool, error)`; and `RemoveImage(ctx, id) error`. Missing image is typed absence distinct from daemon failure. Lifecycle must not infer ownership from a tag string alone:

| Operation | Required result | Ordering/ownership rule |
|-----------|-----------------|-------------------------|
| `InspectImage(ref)` | local image ID, canonical tag, repo digests, and content digest | Missing image is distinct from daemon error; pre-existing image is never owned by import. |
| `PullImage(ref)` | pull result plus observed local image identity | Pull failure is fatal before old teardown; ownership becomes true only when image was absent before pull and pull completed. |
| `InspectImage(ref)` after pull | exact expected tag and digest match, image available locally | Tag mismatch, digest mismatch, or unavailable image is fatal before old teardown. |
| `RemoveImage(id)` | removal by observed image ID | Rollback removes only an image marked newly pulled/owned and only after new container removal; pre-existing images survive every failure. |

The import journal stores `imageRef`, expected digest, pre-existing image ID/digest, post-pull image ID/digest, and `ownedImage`. Tests cover pre-existing matching image, absent image/new pull, pull failure, digest mismatch, tag mismatch, local availability failure, and rollback cleanup ordering.

## Rollback Fault Matrix

| Fault seam | Required old-state assertion | Rollback/reporting requirement |
|------------|------------------------------|----------------------------------|
| Immutable spool replacement / validation | No target filesystem, resource, context, or state mutation | Reopen/revalidate or abort before stage; report identity-change error. |
| Stage extraction | Old directory/resources/context/current context unchanged | Remove partial stage/helper; preserve original extraction error and cleanup error. |
| Stage cleanup | Old state unchanged; stage may remain diagnosable | Report cleanup failure separately; do not touch old state. |
| Old container stop/remove | Old container state matches journal; old data/context unchanged | Recreate/restore only if mutation occurred; retain old journal and report rollback failures. |
| Old context removal / switch-away | Current context is verified non-target before removal; old context identity journaled | Restore old context/current context; distinguish switch-away, removal, and restore errors. |
| Live-to-backup or stage-to-live rename | Old directory and new directory state match pre/post rename boundary | Reverse completed rename(s), fsync parent, preserve old bytes. |
| New context/container create/start/readiness | Old resources/data/context/current context restored | Remove only new owned resources; newly pulled image cleanup follows ownership. |
| State write | Old env.json and resource state restored | Atomic restore; report state-write plus rollback errors separately. |
| Old resource recreation | Backup and old Env remain available | Continue all independent rollback steps, aggregate labeled failures. |
| Current-context restoration | Current context equals journaled value or verified default representation | Return explicit current-context restoration failure without claiming full rollback. |
| Helper cleanup | No unowned helper removed | Remove observed helper ID; report cleanup failure independently. |
| Backup cleanup | Old live state already committed | Keep backup and report post-commit cleanup failure; never discard recoverable data. |

## Open Questions (RESOLVED)

1. **ACL representation:** Phase 4 is Linux-only, enumerates all xattr namespaces, and uses raw `system.posix_acl_access` and `system.posix_acl_default` xattrs in PAX `SCHILY.xattr.*` records. Import accepts those raw records and rejects GNU textual `SCHILY.acl.access`/`SCHILY.acl.default` records with stable unsupported-format errors. Any required xattr/ACL read, encode, or restore failure is fatal; metadata is never silently dropped. This resolves D-43 without adding a textual ACL parser. [DECIDED]

2. **Root-helper transport:** Pack uses a short-lived observed-ID helper with read-only source and executable bind mounts. Helper stdout carries only the zstd archive and Docker's `stdcopy.StdCopy` demultiplexes framed stdout from stderr; stderr carries bounded diagnostics. Extract uses an opened immutable spool represented by a read-only bind and a read-write sibling-stage bind, so it needs no archive stdin framing; stdout must be exactly `OK` on success. Exit code, complete stream EOF, and protocol marker are required for success. Cleanup removes observed helper ID on create, start, attach, timeout, stream, and exit errors. [DECIDED]

3. **Global lock scope:** `TryLock` reserves `stateRoot/.lock` only for lock-parent initialization, sorted per-environment `TryLock` acquisition, and any explicitly supplied registry-wide allocation callback. The helper releases the global lock before returning for long archive/Docker work while retaining per-environment locks. Global acquisition never blocks; a same-environment concurrent process reaches the per-environment `TryLock` and returns `environment '<name>' is busy`. Tests cover two processes, an absent environment root, and a held per-environment lock. [DECIDED]

4. **Import input:** Import is file-only. The command requires one regular seekable file, rejects stdin and non-regular paths, keeps an opened descriptor, and binds pre-lock and locked validation to descriptor identity plus SHA-256. If path identity, descriptor identity, size, or hash changes, it releases locks, reopens, re-inspects, and reacquires for the new identity; repeated change aborts before mutation. [DECIDED]

## Sources

### Primary (HIGH confidence)

- `.planning/phases/04-export-import-locking/04-CONTEXT.md` — locked archive, lifecycle, replacement, and lock decisions. [VERIFIED: source read this session]
- `.planning/ROADMAP.md` — Phase 4 goal, requirements, success criteria. [VERIFIED: source read this session]
- `.planning/REQUIREMENTS.md` — LIFE-06, LIFE-07, SEC-04, STATE-02. [VERIFIED: source read this session]
- `.planning/PROJECT.md` — Linux/persistence/testing/host-clean contract. [VERIFIED: source read this session]
- `internal/registry/{env.go,write.go,lock.go}` — schema, atomic state write, existing lock helper. [VERIFIED: source read this session]
- `internal/dockerops/{client.go,dockerops.go,container.go,stop.go,remove_dir.go}` — pinned host API, lifecycle, root helper. [VERIFIED: source read this session]
- `internal/contextops/{context.go,reexec.go,create.go,remove.go,use.go,guard.go}` — context read/write seams and Docker override guard. [VERIFIED: source read this session]
- `internal/create/{name.go,create.go,wait.go}` — name validation, directory layout, wait-ready and existing seams. [VERIFIED: source read this session]
- `scripts/uat/{lib.sh,run.sh}` and `Makefile` — isolated HOME, cleanup, test commands. [VERIFIED: source read this session]

### Secondary (MEDIUM confidence)

- [https://pkg.go.dev/archive/tar](https://pkg.go.dev/archive/tar) — PAX headers, streamed reader/writer, xattrs, path behavior.
- [https://pkg.go.dev/github.com/klauspost/compress/zstd](https://pkg.go.dev/github.com/klauspost/compress/zstd) — pure-Go streaming zstd API and v1.19.2 publication.
- [https://pkg.go.dev/github.com/gofrs/flock](https://pkg.go.dev/github.com/gofrs/flock) — TryLock, Unlock, permissions.
- [https://pkg.go.dev/os#Root](https://pkg.go.dev/os#Root) — root-contained operations and limitations.
- [https://pkg.go.dev/path/filepath#IsLocal](https://pkg.go.dev/path/filepath#IsLocal) — lexical local-path rule.
- [https://pkg.go.dev/golang.org/x/sys/unix](https://pkg.go.dev/golang.org/x/sys/unix) — Linux xattr/fd APIs.
- [https://pkg.go.dev/github.com/moby/go-archive](https://pkg.go.dev/github.com/moby/go-archive) — Moby streaming/root extraction reference.
- [https://man7.org/linux/man-pages/man7/xattr.7.html](https://man7.org/linux/man-pages/man7/xattr.7.html) — Linux xattr namespaces and limits.
- [https://man7.org/linux/man-pages/man5/acl.5.html](https://man7.org/linux/man-pages/man5/acl.5.html) — POSIX ACL semantics.
- [https://www.gnu.org/software/tar/manual/html_node/Extended-File-Attributes.html](https://www.gnu.org/software/tar/manual/html_node/Extended-File-Attributes.html) — GNU tar xattr/ACL PAX conventions.
- [https://man7.org/linux/man-pages/man2/rename.2.html](https://man7.org/linux/man-pages/man2/rename.2.html) and [https://man7.org/linux/man-pages/man2/fsync.2.html](https://man7.org/linux/man-pages/man2/fsync.2.html) — atomic rename and durability.
- [https://docs.docker.com/reference/cli/docker/context/use/](https://docs.docker.com/reference/cli/docker/context/use/) — persistent current-context behavior.

### Tertiary (LOW confidence)

- No websearch-only recommendations retained. Google Search was unavailable in this session; web claims above are tied to official documentation URLs or marked `[ASSUMED]`.

## Metadata

**Confidence breakdown:**
- Standard stack: MEDIUM — Go stdlib and existing modules verified; new zstd module documented/current but Go legitimacy seam cannot evaluate Go modules.
- Architecture: HIGH — repository seams and locked decisions source-read; helper/swap details are recommendations.
- Pitfalls: MEDIUM — repository pitfalls verified; ACL portability, global-lock scope, and helper transport remain assumptions.

**Research date:** 2026-08-13
**Valid until:** 2026-09-12 for stable Go/Docker APIs; 2026-08-20 for package/version and zstd supply-chain decisions.
