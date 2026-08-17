# Phase 12: Create Pipeline Branch and CLI Surface - Pattern Map

**Mapped:** 2026-08-17
**Files analyzed:** 6 (5 MODIFY + 1 MODIFY/EXTEND test + 1 READ-only consumer)
**Analogs found:** 6 / 6

## File Classification

| New/Modified File | Role | Data Flow | Closest Analog | Match Quality |
|-------------------|------|-----------|----------------|---------------|
| `internal/create/create.go` (MODIFY) | service/pipeline | event-driven (write-ahead pipeline) | itself — `create.go` current step-3/6/11 (verified seams) | exact (in-place) |
| `internal/create/create_test.go` (MODIFY/EXTEND) | test | — | itself — `fakeHost` + `testOpts` + `assertRollbackState` | exact (in-place) |
| `internal/registry/env.go` (MODIFY) | model | CRUD | itself — `Env` struct, `Digest` omitempty precedent (D-34) | exact (in-place) |
| `internal/lifecycle/import.go` (MODIFY) | service | CRUD | itself — `imageReference` (line 638), `verifyImageState` (620-636) | exact (in-place) |
| `cmd/dcontext/create.go` (MODIFY) | controller/CLI | request-response | itself — RunE order (44-50); flag precedent `cmd/dcontext/export.go:50` | exact (in-place) |
| `internal/create/custom.go` (READ only) | utility/model | — | — (Phase 11 artifact, unchanged — accessor consumer) | n/a |

## Pattern Assignments

### `internal/create/create.go` (service/pipeline, event-driven)

**Analog:** itself (current file — the 3 modified seams are verified in place)

**Imports pattern** (lines 3-16): `context`, `fmt`, `io`, `os`, `path/filepath`, `strings`, `time`, `github.com/moby/moby/client`, `dcontext/internal/dockerops`, `dcontext/internal/registry`. No new imports needed for the branch — `strings` already imported (used by `strings.Join` at line 240).

**HostOps interface — additive seam** (lines 44-51): copy the verbatim interface, add one method after `PullImage`:
```go
type HostOps interface {
	ServerVersion(ctx context.Context) (client.ServerVersionResult, error)
	DistributionInspect(ctx context.Context, ref string) (client.DistributionInspectResult, error)
	PullImage(ctx context.Context, ref string, w io.Writer) error
	PullImageState(ctx context.Context, ref string, w io.Writer) (dockerops.ImageState, error) // ADD
	RunContainer(ctx context.Context, cfg client.ContainerCreateOptions) (string, error)
	RemoveContainer(ctx context.Context, id string) error
	ContainerExists(ctx context.Context, name string) (bool, error)
}
```
Production `dockerops.Host` already implements it — `dockerops.go:137-142` (`PullImageState` = `PullImage` + `InspectImage`). Direct interface addition (not type assertion): only 2 implementers (`dockerops.Host` + test fake) → compile-enforced, forces fake update.

**RunOptions gain** (lines 22-40): add `CustomImage string` field with doc comment "empty = default path" — same shape as existing `PortReserve` field.

**Validation-first pattern — top of `Run`** (lines 136-139, verbatim current):
```go
	// 1. Validation first — before ANY state mutation (D-31).
	if err := ValidateName(name); err != nil {
		return err
	}
```
Insert BEFORE this block (D-57 — custom-image first, cheap, no daemon):
```go
	if opts.CustomImage != "" {
		if err := ValidateCustomImage(opts.CustomImage); err != nil {
			return err
		}
	}
```

**Step-3 resolution branch** (lines 166-175 verbatim, must stay byte-identical on default):
```go
	// 3. Host version + resolved tag chain (D-35) — never implicit latest.
	sv, err := opts.Host.ServerVersion(ctx)
	if err != nil {
		return fmt.Errorf("read host version: %w", err)
	}
	hostVersion := sv.Version
	tag, digest, err := ResolveTag(ctx, resolverDistributor{opts.Host}, hostVersion)
	if err != nil {
		return err
	}
```
Branch: `custom` → pure `CustomImageRef(opts.CustomImage)` lookup (NO daemon call — CIM-04); default → the block above verbatim. `imageRef := "docker:" + tag + "-dind"` (line 195) moves inside the default branch; custom branch sets `imageRef = ref` (full curated ref). `hostVersion`/`tag` only assigned on default path; `digest` starts `""` on custom (filled post-pull, Pattern 3).

**Step-5 env construction** (lines 203-214): `env := registry.Env{...}` — add `Image: imageRef` on custom path only (D-53). The `Digest` field keeps `omitempty` — custom path leaves it absent at creating-write (transient), default keeps pre-pull `digest` (byte-identical, D-50).

**Step-6 pull branch** (line 249-251 verbatim):
```go
	if err := opts.Host.PullImage(ctx, imageRef, opts.Stderr); err != nil {
		return rollback(fmt.Errorf("pull %s: %w", imageRef, err))
	}
```
Custom branch: `opts.Host.PullImageState(ctx, imageRef, opts.Stderr)` → extract digest from `state.RepoDigests` via `strings.Cut(candidate, "@")` (stdlib helper `repoDigestOf`, suffix form matches `verifyImageState` contract `import.go:630-634`) → empty/absent → `rollback(...)` BEFORE any container mutation (D-41 fail-closed) → immediate `registry.WriteEnv` rewriting env.json (still `"creating"`) with the digest (D-28/D-41 resolution). Default branch: verbatim `PullImage` — never `PullImageState` (D-50; extra `InspectImage` = behavior change).

**Step-11 warning/version block** (lines 293-305 verbatim):
```go
	recordedVersion := tag
	if envVersion != hostVersion {
		fmt.Fprintf(opts.Stderr, "warning: env daemon version %s does not match host %s (recorded actual)\n", envVersion, hostVersion)
		recordedVersion = envVersion
	}
```
Pattern 4 (default output byte-identical): `recordedVersion := envVersion` first; default path overrides with `tag`; custom path does best-effort `ServerVersion` read guarded by `err == nil` (D-52 — fail → omit warning, proceed), warns only when versions differ. Warning text unchanged both paths. vfs block (302-305) untouched.

**Success line** (line 313) unchanged — `digest` variable is `""`-safe on custom path only if pull succeeded (fail-closed guarantees non-empty before this line). Note: `%.12s…` truncation on empty string is harmless, but fail-closed makes it unreachable-empty.

**Rollback closure** (lines 221-243) — no change; custom-path fail-closed happens before any `bootID`/`envID`/`ctxCreated` ownership exists → rollback just reports the pull cause + stateHint (same shape as `TestRunFailPull`).

### `internal/create/create_test.go` (test)

**Analog:** itself — extend existing fakes, never add new ones.

**fakeHost extension** (lines 29-98): add fields `pullState dockerops.ImageState`, `pullStateSeen bool` to the struct (line 29-44 area); add method mirroring `PullImage` (lines 54-62) but returning `dockerops.ImageState`:
```go
func (f *fakeHost) PullImageState(_ context.Context, ref string, _ io.Writer) (dockerops.ImageState, error) {
	f.events = append(f.events, "pullstate:"+ref)
	f.pulled = append(f.pulled, ref)
	f.pullStateSeen = true
	if f.pullErr != nil {
		return dockerops.ImageState{}, f.pullErr
	}
	f.pullSeen = true // coldImage bootstrap guard parity (TestRunMissingImagePullsBeforeBootstrap)
	return f.pullState, nil
}
```

**testOpts** (lines 137-157): default `h` gains `pullState: dockerops.ImageState{Exists: true, RepoDigests: []string{"ghcr.io/manprint/dind-official-full@sha256:bb80..."}}` so custom-path tests default to digest-carrying pulls.

**Assertion helpers reused as-is:** `readEnv` (159-170) — assert `env.Image`, `env.Digest`, `env.Version`; `assertRollbackState` (175-195) — fail-closed test asserts env.json stays `"creating"`.

**Test-shape precedents to mirror:**
- `TestRunSuccess` (199-237): full success assertions — `h.pulled` joined (line 228), `h.events` joined (line 231), stderr success line (line 234). Custom success test asserts `h.pulled == "ghcr.io/…:1.0.3"` (never `docker:*-dind`), `h.pullStateSeen`, `env.Image == full ref`, `env.Digest` prefix `sha256:`.
- `TestRunPairingMismatchWarnsAndRecordsActual` (366-384): warning assertion pattern (`strings.Contains(stderr, "warning: env daemon version …")`) + actual-version recording.
- `TestRunFailPull` (262-286): fail-before-mutation assertions (`len(h.created)==0`, rollback state) — template for fail-closed-on-empty-RepoDigests test.
- `TestRunPrecheckContainerExists` (420-435): zero-mutation assertions — template for `TestRunRevalidatesCustomImageAtTop` (bad CustomImage → error, zero events).
- New `fakeVerifier{version: "29.7.2"}` + `opts.Host.(*fakeHost).sv = client.ServerVersionResult{Version: "20.10.0"}` drives warning-on-mismatch custom test (pattern from line 369).

### `internal/registry/env.go` (model, CRUD)

**Analog:** itself — `Env` struct.

**Field-set doc comment** (lines 26-29): update the D-02+D-34 locked field list to mention `image` (D-53 additive, no schema bump — D-34 precedent).

**Field addition** — verbatim current tail (lines 44-46):
```go
	// Digest is the resolved dind image manifest digest (D-35).
	Digest string `json:"digest,omitempty"`
```
Add after it (D-53, additive omitempty — same shape as Digest/Port):
```go
	// Image is the curated image ref the env was created from (D-53).
	// Written on the custom path only; empty on the default path.
	Image string `json:"image,omitempty"`
```
No other schema change; `EnvSchemaVersion = "1"` (line 21) unchanged — additive field, D-34 precedent.

### `internal/lifecycle/import.go` (service, CRUD)

**Analog:** itself — single substitution site.

**`imageReference`** (line 638, verbatim current):
```go
func imageReference(env registry.Env) string { return "docker:" + env.Version + "-dind" }
```
Replace with verbatim-honor + legacy fallback (D-54):
```go
// imageReference returns the ref to pull for an imported env: the recorded
// curated image ref verbatim (D-54, custom envs), else the host-paired
// docker:<Version>-dind (D-37, legacy archives — backward compatible).
func imageReference(env registry.Env) string {
	if env.Image != "" {
		return env.Image
	}
	return "docker:" + env.Version + "-dind"
}
```
One function fixes all 4 call sites: `normalImport` line 377, `forceImport` rollback-recreate line 493, `forceImport` new container line 555, `preflightImage` line 584. No signature change — no other edits in import.go.

**Verification contract (unchanged, reused):** `verifyImageState` (620-636) accepts `candidate == digest || strings.HasSuffix(candidate, "@"+digest)` — the digest suffix captured by create's `repoDigestOf` (strings.Cut at `@`) matches this contract exactly. `preflightImage` (595) already calls `host.PullImageState` — the same method the custom create path now uses.

### `cmd/dcontext/create.go` (controller/CLI, request-response)

**Analog:** itself — RunE (44-50) + flag precedent `cmd/dcontext/export.go:50` (`cmd.Flags().BoolVar(&stdout, "stdout", false, …)`).

**Imports:** add `fmt`, `strings` to current import block (lines 3-12: `context`, `github.com/spf13/cobra`, `dcontext/internal/contextops`, `dcontext/internal/create`, `dcontext/internal/lifecycle`, `dcontext/internal/registry`).

**RunE validation order** (lines 44-50 verbatim):
```go
			if err := lifecycle.Guard(cmd.Context(), true); err != nil {
				return err
			}
			if err := create.ValidateName(args[0]); err != nil {
				return err
			}
```
Insert `ValidateCustomImage` between Guard and ValidateName, guarded by `customImage != ""` (D-57 precedence — Guard first, custom-image second, env-name third; pre-lock, pre-mutation, pre-host-construction D-56).

**RunOptions passthrough** (lines 67-74): add `CustomImage: customImage` to the existing `create.RunOptions{Stderr, Host, Ctx, PortReserve}` literal — same shape as `PortReserve` closure.

**Flag registration** — pattern from `export.go:50`:
```go
	usage := fmt.Sprintf("use a curated custom dind image instead of the host-version-paired one (choices: %s)", strings.Join(create.CustomImageNames(), ", "))
	cmd.Flags().StringVar(&customImage, "custom-image", "", usage)
```
Built at command construction from the SAME map (D-58, no drift); pure map read — side-effect-free help (HLP-06). `var customImage string` declared at top of `newCreateCommand` (cobra closure-capture pattern, same as `stdout` in export.go). No shorthand.

**Long help text** (line 42): extend to mention `--custom-image` (wording discretion).

### `internal/create/custom.go` (READ — unchanged, Phase 11 artifact)

**Consumer contract:** read-only accessor consumption only — never mutate `curatedImages` map (package-private by design). Used by:
- `create.Run` step 3 branch: `CustomImageRef(opts.CustomImage)` (line 24-27) → `(ref string, ok bool)`; `ok=false` unreachable after top-of-Run `ValidateCustomImage` (D-56), defensive fallback returns the validation error.
- `ValidateCustomImage` (lines 47-52): pure, exact case-sensitive match, error lists choices from `CustomImageNames()` — no drift.
- `CustomImageNames()` (lines 33-40): sorted slice, fresh allocation per call — safe for help usage strings.

## Shared Patterns

### Interface seam addition (consumer-side)
**Source:** `internal/create/create.go:44-51` + `internal/dockerops/dockerops.go:137-142`
**Apply to:** `create.HostOps` only
Direct interface method addition (not type assertion — RESEARCH Alternative 1 rejected because `create.HostOps` has exactly 2 implementers, compile-enforced). Production implementation already exists; the fake gains one method. `PullImage` stays untouched for the default path (D-50).

### Dual validation placement (D-31/D-56)
**Source:** cmd layer `cmd/dcontext/create.go:48` + domain layer `internal/create/create.go:136-139`
**Apply to:** `--custom-image` in both files
Cmd-layer pre-check (cheap, pre-lock, pre-mutation) + `Run` top-of-function re-validation (programmatic callers). Order locked by D-57: Guard → `ValidateCustomImage` → `ValidateName` in cmd; `ValidateCustomImage` → `ValidateName` in `Run`.

### Fail-closed + rollback with state hint (D-29/D-41)
**Source:** `internal/create/create.go:125-127` (stateHint), 221-243 (rollback closure), 249-251 (pull-fail rollback)
**Apply to:** custom-path step-6 (empty RepoDigests → rollback before container mutation; env.json stays `"creating"`)
Error format: `create failed: %v; cleanup: %s — environment '%s' left in state 'creating' …` — test asserts via `assertRollbackState` (`create_test.go:175-195`).

### Stderr-only diagnostics, stdout pure
**Source:** `internal/create/create.go:22` (RunOptions doc), 313 (success line to stderr); `cmd/dcontext/create.go:37` (comment)
**Apply to:** all new warning/success output — `fmt.Fprintf(opts.Stderr, …)` everywhere; never stdout. Warning text: `"warning: env daemon version %s does not match host %s (recorded actual)\n"` unchanged on both paths.

### Validation-before-host-construction test shape
**Source:** `cmd/dcontext/mutation_lock_test.go:90-129` (`TestMutatingCommandsGuardBeforePathsOrHost` — stubs `newPinnedHost`, asserts `called == false`)
**Apply to:** new cmd-layer test `TestCreateValidatesCustomImageBeforeHostConstruction` — `cmd.SetArgs([]string{"--custom-image", "bogus", "demo"})`, assert error contains `"invalid custom image"` and host never constructed. Also `clearMutationEnv(t)` helper from line 132.

### Help test shape
**Source:** `cmd/dcontext/help_test.go:9-33` (`root.SetOut(&out)`, `cmd.Help()`, `strings.Contains`)
**Apply to:** new `TestCreateHelpListsCustomImageFlagAndNames` — iterate `create.CustomImageNames()` (same map, D-58), assert each name + `--custom-image` in help output; `TestHelpDoesNotInitializeLogger` (35-47) pattern guards side-effect-free help.

## No Analog Found

None — all 6 files are in-place modifications of files with verified seams; every analog is the file itself. No new files created this phase.

## Metadata

**Analog search scope:** `internal/create/`, `internal/registry/`, `internal/lifecycle/`, `internal/dockerops/`, `cmd/dcontext/`
**Files scanned:** 12 (create.go, create_test.go, custom.go, env.go, import.go, dockerops.go, cmd/dcontext/create.go, export.go, help_test.go, mutation_lock_test.go, lifecycle tests, import_test.go)
**Pattern extraction date:** 2026-08-17
**Key invariant:** default path byte-identical (D-50/CIM-14) — branch is exclusive; `PullImageState` never called on default; `env.Image` empty on default; `strings.Cut` digest format matches `verifyImageState` `HasSuffix("@", …)` contract.