---
phase: 12-create-pipeline-branch-and-cli-surface
reviewed: 2026-08-17T00:00:00Z
depth: standard
files_reviewed: 8
files_reviewed_list:
  - internal/create/create.go
  - internal/create/create_test.go
  - internal/registry/env.go
  - internal/lifecycle/import.go
  - internal/lifecycle/import_test.go
  - cmd/dcontext/create.go
  - cmd/dcontext/help_test.go
  - cmd/dcontext/mutation_lock_test.go
findings:
  critical: 0
  warning: 1
  info: 6
  total: 7
status: issues_found
---

# Phase 12: Code Review Report

**Reviewed:** 2026-08-17
**Depth:** standard
**Files Reviewed:** 8
**Status:** issues_found

## Summary

Reviewed the Phase 12 custom-image vertical slice: `create.Run` exclusive custom-XOR-default branch (step 3/5/6/11), `HostOps.PullImageState` seam, post-pull RepoDigests digest capture with fail-closed rollback, `Env.Image` additive omitempty field, `imageReference` import honoring with legacy fallback, and the `--custom-image` CLI flag with locked validation order and map-sourced help.

**Verified correct (no findings):**
- Default-path byte-identity (CIM-14): diff of `create.go` confirms the default arm carries only branch-wrapping — same `ServerVersion`/`ResolveTag` chain, same error strings, same transient env.json field order (struct-field marshaling), same warning condition. `PullImageState` never invoked on default path; `env.Image` empty; digest from `DistributionInspect`.
- D-57 precedence (custom-image validated before env name) implemented at both cmd layer (after `Guard`, before `ValidateName`) and `Run` top-of-function; re-validation precedes any daemon event.
- D-49/D-41: digest captured post-pull via `PullImageState` → `repoDigestOf` (first `@`-suffix); empty RepoDigests fails closed before any container/context mutation; env.json stays `creating` without digest key. Immediate digest-persisting `WriteEnv` honors D-28/D-41 crash-window resolution.
- D-51/D-52: custom-path warning fires iff best-effort host read succeeds AND versions differ; read failure omits and proceeds. Warning text byte-identical on both paths.
- D-53/D-54/D-58: `Env.Image` additive omitempty, schema stays "1"; `imageReference` honors verbatim with `docker:<Version>-dind` fallback (all 4 call sites via single function); help names sourced from `CustomImageNames()` at construction, side-effect-free.
- Scope discipline: no UAT (Phase 13), no shell completion / did-you-mean / config-list; diff touches exactly the planned files + docs.
- `go vet` clean; `go test` green on all three modified packages.

One security-relevant warning: the new `imageReference` verbatim honoring widens the import attack surface from the `docker:*-dind` namespace to fully arbitrary refs, and the threat model's acceptance rationale ("trusted local state") is factually wrong for import archives.

## Warnings

### WR-01: Import honors archive-controlled `env.Image` verbatim — arbitrary image pulled and run privileged; digest gate bypassable

**File:** `internal/lifecycle/import.go:641-646` (+ consumers at 377, 493, 555, 584, 595)
**Issue:** `imageReference` now returns `env.Image` verbatim when non-empty. `env.Image` (and `env.Digest`) live inside the import archive — an *external, untrusted input* (spooled from stdin/file/rclone per SpoolFromReader/SpoolImport), not "trusted local state" as the 12-02 threat model T-12-02 row claims. The resulting ref is passed to `preflightImage` (pull) and `EnvContainerConfig` (privileged:true, host network, data+certs binds — dockerops/dind.go:68-70). Pre-Phase-12 the ref was constrained to `docker:<Version>-dind` (Docker Hub dind namespace — attacker-controlled Version could not escape it because `@`-digests and extra `:` segments are invalid in that concatenation); Phase 12 removes that constraint entirely — a crafted archive can name any registry/image and it will be pulled and executed privileged on the host. The `verifyImageState` digest gate (import.go:620-636) is bypassable by design: both `env.Digest` and `env.Image` come from the same attacker-controlled archive, so the attacker sets `env.Digest` to the RepoDigest their own image will report. The "daemon rejects malformed refs" backstop only catches syntactically invalid refs.
**Fix:** Treat `env.Image` as untrusted input at import: (a) validate ref grammar (e.g., `reference.ParseNormalizedNamed` from `distribution/reference`, already a direct dependency) AND (b) restrict to an allowlist (the curated refs from `create.CustomImageRef`, or at minimum a registry allowlist such as `ghcr.io`), or (c) pin the pull by digest — pull `env.Image@env.Digest` so the daemon verifies content identity at pull time rather than trusting post-pull RepoDigests. At minimum, correct the threat-model rationale: the boundary is *untrusted archive → privileged container*.

## Info

### IN-01: `list` A1 fallback misreports custom envs' image

**File:** `internal/list/list.go:76` (interacts with new `Env.Image`)
**Issue:** When a custom-path env's container is missing, the pre-existing fallback `row.Image = "docker:" + env.Version + "-dind"` now prints a ref that is factually wrong for the env (it was created from the curated ref). Display of `Image` in list was explicitly deferred (CONTEXT.md deferred list), but the new field silently invalidates the A1 fallback's assumption for custom envs.
**Fix:** Either extend the fallback to prefer `env.Image` when non-empty, or add a deferred-item note so the FUT work covers the fallback too.

### IN-02: cmd-layer D-57 ordering (custom-image before env-name) not test-pinned

**File:** `cmd/dcontext/mutation_lock_test.go:248-276`
**Issue:** `TestCreateValidatesCustomImageBeforeHostConstruction` uses a valid env name (`"demo"`), so it proves validation precedes host construction but not the locked D-57 precedence between `ValidateCustomImage` and `ValidateName`. A regression that swapped the two validations would still pass. `TestRunRevalidatesCustomImageAtTop` has the same gap at the Run level.
**Fix:** Add a case with both invalid (`--custom-image bogus BAD_NAME`) asserting the error names the custom image, not the env name.

### IN-03: help test substring collision masks a missing shorter name

**File:** `cmd/dcontext/help_test.go:77-81`
**Issue:** `"dind-official-full"` is a substring of `"dind-official-full-minimal"`. If help listed only the minimal name, the loop assertion for the shorter name would pass vacuously, masking drift.
**Fix:** Assert exact word boundaries (e.g., `regexp.MustCompile(`\b`+regexp.QuoteMeta(name)+`\b`)`) or compare the joined names string against `strings.Join(create.CustomImageNames(), ", ")` appearing in the output.

### IN-04: fail-closed error text says "RepoDigests empty" for a different failure

**File:** `internal/create/create.go:296`
**Issue:** When RepoDigests entries exist but none carries an `@`-digest, the error reads "no digest captured (RepoDigests empty)" — misleading diagnostic.
**Fix:** Wording like "no digest captured (no RepoDigests entry carried a digest)".

### IN-05: `repoDigestOf` accepts any digest algorithm

**File:** `internal/create/create.go:390-397`
**Issue:** The plan/CIM-05 contract states "digest (sha256: prefix)", and the happy-path test enforces the prefix, but `repoDigestOf` itself accepts any non-empty `@`-suffix (e.g., `@md5:...`). If a future registry/daemon reports a non-sha256 RepoDigest, the non-sha256 digest would be persisted without fail-closed.
**Fix:** Enforce `strings.HasPrefix(d, "sha256:")` inside `repoDigestOf` (fail closed otherwise), keeping the CIM-05 contract enforced at the helper, not just the test.

### IN-06: transient "creating" record on custom path carries no Version (crash-window asymmetry)

**File:** `internal/create/create.go:235-245, 303-305`
**Issue:** On the custom path, Version is absent from env.json until step 11 (Image+Digest present from step 5/6). A crash after the digest-persisting write leaves a `creating` env with empty version; `list` shows an empty version column and the env is unrecoverable (remove-only). Documented/accepted by the D-28/D-41 resolution, but asymmetric with the default path (Version present from step 5). Worth a note for the recovery tooling.
**Fix:** None required for Phase 12; document the asymmetry in the D-28 resolution or have recovery paths tolerate empty Version.

---

_Reviewed: 2026-08-17_
_Reviewer: Claude (gsd-code-reviewer)_
_Depth: standard_