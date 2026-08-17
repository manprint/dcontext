# Pitfalls Research — v1.3 custom-image support

**Domain:** Adding `create --custom-image <name>` curated-image selection to the dcontext dind create pipeline
**Researched:** 2026-08-17
**Confidence:** HIGH (live source analysis of both GHCR image entrypoints + official 29.x dockerd-entrypoint.sh + current create/import Go code)

## Verified Facts (basis for this research)

| Fact | Verification |
|------|--------------|
| `ghcr.io/manprint/dind-official-full` exists, tags `1.0.0`–`1.0.3`, `v1.0.x`, `latest`; multi-arch index (amd64+arm64) | GHCR registry API, live |
| `ghcr.io/manprint/dind-official-full-minimal` exists, tags `1.0`, `1.0.3`, `v1.0.3`, `latest` | GHCR registry API, live |
| Full image config: `User: alpine` (uid 1000), `Entrypoint: /usr/local/bin/dev-entrypoint.sh`, `DOCKER_TLS_CERTDIR=/certs` baked in, `DOCKER_VERSION=29.7.2`, `JAVA_HOME=…/java-21-openjdk`; created 2026-08-17 | Image config blob, live |
| Minimal image config: `Entrypoint: /usr/local/bin/dev-entrypoint-minimal.sh` — a **different script** (no pm2), same dispatch skeleton; `DOCKER_VERSION=29.7.2`, buildx 0.36.1, compose 5.4.0 | Image config blob, live |
| Both entrypoints dispatch: no args → background `dockerd-entrypoint.sh` (root via `sudo -n`) → certs+dockerd; `dockerd <args>` → `exec sudo -n -- dockerd-entrypoint.sh dockerd <args>` → official entrypoint → cert gen → `exec dockerd <explicit args>` (args **preserved**); other argv → `docker-entrypoint.sh` as alpine | Entrypoint layer contents, live |
| Official 29.x `_tls_generate_certs` is idempotent: `[ -s ]` guards keep existing CA/server/client keys+certs; client key `chmod 0644`; `fix_runtime` does `chmod -R a+rX /certs` after socket ready | docker-library/docker master `29/dind/dockerd-entrypoint.sh`, live |
| `docker:29.7.2-dind` exists on Docker Hub | Hub API, live |
| Import re-creates env containers as `imageReference(env) = "docker:" + env.Version + "-dind"` — custom envs would re-import as **stock** dind | `internal/lifecycle/import.go:638` |
| `Env` struct has no image-ref field (SchemaVersion, Name, Version, CreatedAt, Status, Port, Digest, PreviousContext) | `internal/registry/env.go:30` |
| Current create captures digest **pre-pull** via `DistributionInspect` (index digest); `PullImageState` (pull → `InspectImage` → `RepoDigests`) exists for post-pull capture | `internal/create/create.go:172`, `internal/dockerops/dockerops.go:137` |
| t-09 asserts `env_ver == host_ver` — copying it into a custom-image UAT would fail (29.7.2 ≠ host 20) | `scripts/uat/t-09-create-basic.sh:42` |
| HLP-06: help must not contact the daemon (v1.2 contract) — curated names in help are static data | `.planning/milestones/v1.2-REQUIREMENTS.md` |

---

## Critical Pitfalls

### Pitfall 1: Export/import silently substitutes a custom image with stock dind

**What goes wrong:**
A custom-image env records `env.json.Version = 29.7.2` (the env daemon's actual version, per the existing mismatch-recording path). `internal/lifecycle/import.go:638` rebuilds any env container as `docker:<Version>-dind` → `docker:29.7.2-dind`, the **stock** official image. Export a custom env (pm2 home, custom entrypoint, java) → import it → the container comes back as plain official dind: same data, different runtime behavior, no signal to the user.

**Why it happens:**
`Env` has no image-reference field, and import's image choice is derived from `Version` alone. The v1.0–v1.2 assumption "Version uniquely identifies the image" breaks the moment a custom image shares the version chain namespace.

**How to avoid:**
- Decide in requirements, before coding: (a) add `ImageRef` (or `CustomImage`) to `Env` (schema bump + import uses it verbatim, pull by ref), (b) reject export/import of custom-image envs with a clear error, or (c) explicitly document+accept substitution. (a) is the only behavior-preserving option and matches the milestone's "preserving existing behavior, data streams, and safety guarantees".
- Import must pull by the recorded ref (use the existing `PullImageState` seam) and record the pulled digest, exactly like create.

**Warning signs:**
`env.json` for a custom env contains no image marker; `docker dcontext import` of a custom env boots with no pm2 and no custom entrypoint behavior; list output cannot distinguish custom from stock.

**Phase to address:**
Phase 11 (requirements/design — schema decision) + Phase 12 (Env field + import path).

---

### Pitfall 2: `latest` tag mutability vs the "curated TESTED" claim — digest capture TOCTOU

**What goes wrong:**
Both curated refs are `:latest`, which moves. The map claims "tested", but the tested artifact is a moving target: today's pull ≠ the digest that was validated. Worse, the digest captured into `env.json` may not be the digest of the image actually pulled: the existing create path inspects **before** the pull (`DistributionInspect` → index digest), so a tag move between inspect and pull records a digest for a manifest that was never pulled.

**Why it happens:**
`latest` is mutable by definition; the v1.0 rule "never implicit latest" applied to the *version chain*, and the custom path intentionally uses `latest` refs. Versioned tags (1.0.3, v1.0.3) exist on both images — verified live — so pinning is possible.

**How to avoid:**
- Capture the digest **after** the pull from the local image (`PullImageState` → `RepoDigests`), not from a pre-pull `DistributionInspect`. This makes `env.json.Digest` truthfully "the digest that was pulled" (t-09 already asserts `sha256:` prefix — keep that contract).
- Prefer mapping curated names to **versioned tags** (`1.0.3`) or even `@sha256:` pinned refs. If `latest` must stay, record the tested digest in the curated map and emit a non-blocking stderr warning when the pulled digest differs ("curated image moved from tested digest …").
- Decide and document the digest semantics for multi-arch: index digest (DistributionInspect) vs stored platform manifest digest (RepoDigests). Consumers (list, export metadata) treat digest as opaque — consistency matters more than which level.

**Warning signs:**
`env.json.Digest` differs between two identical creates; a "tested" image whose behavior changed without a version bump; flaky "tested at digest X" claims in docs.

**Phase to address:**
Phase 12 (custom resolve + digest capture). The versioned-tag pin decision belongs in Phase 11.

---

### Pitfall 3: Version-mismatch warning fires on EVERY custom create — UAT must not reuse stock assertions

**What goes wrong:**
Host daemon is 20; curated images run dockerd 29.7.2 (verified `DOCKER_VERSION=29.7.2` in both image configs). The existing post-boot verify (`create.go:298`) therefore emits the pairing warning and records `env.Version = 29.7.2` on every single custom create. A custom-image UAT written by copying t-09 (`assert_eq "${env_ver}" "${host_ver}"`, t-09:42) fails by design. Additionally, a 29.7.2 dockerd on a host-20 daemon's kernel may land on the vfs driver (old kernels/iptables) — the existing "warn on vfs, never assert" rule (Pitfall 5 in v1.0 research) must be preserved, not turned into a failure.

**Why it happens:**
The pairing logic was built for the version chain, where mismatch is the exception. For custom images mismatch is the *default state*, so "warning" becomes routine noise and tests need an inverted expectation.

**How to avoid:**
- Custom-image UAT asserts: exit 0; **warning present** on stderr; `env.json.version == "29.7.2"` (recorded actual); digest `sha256:` prefix; context TLS-reachable; no vfs *failure* (warning tolerated).
- The warning text should name the custom image ("custom image … runs daemon 29.7.2, host is 20") so users understand the mismatch is expected for curated images, not a bug.
- Keep `recordedVersion = envVersion` semantics — do not record the host version for custom envs (that would poison import image choice even harder).

**Warning signs:**
Custom UAT failing on version equality; users reporting the pairing warning as a bug; env.json recording the host version instead of the env daemon version.

**Phase to address:**
Phase 12 (verify path) + Phase 13 (custom UAT scenario).

---

### Pitfall 4: Unknown/invalid `--custom-image` names — silent fallback or late validation

**What goes wrong:**
`--custom-image bogus` must fail loudly with the list of valid names. Two failure modes are common: (1) silently falling back to the default version-chain image (user believes a custom image is running — P1's trust problem compounds), or (2) validating the name only after daemon contact / lock acquisition / port allocation, mutating state or wasting time on a pure-input error.

**Why it happens:**
`--custom-image` is a new flag grafted onto a pipeline whose validation stage (D-31, `ValidateName`) predates it. It is tempting to validate against the map lazily inside the resolve step.

**How to avoid:**
- Validate the name against the curated map as a pure lookup in the same early stage as `ValidateName`, before locks, port reservation, `ServerVersion`, or any `Host` call. Unknown name → error naming valid choices (exact strings, case-sensitive).
- Never branch to the default path when the flag is present-but-unknown; an explicit flag always wins or errors.
- Unit-test: each valid name resolves to its internal ref; each invalid name errors without any `Host` interaction (fake Host with panic-on-call map).

**Warning signs:**
Create succeeding with the default image while `--custom-image` was passed; validation happening after pull starts; help implying names that create rejects.

**Phase to address:**
Phase 11 (flag + map + validation).

---

### Pitfall 5: Help lists curated names but must not contact the daemon

**What goes wrong:**
`create --help` must document the flag and list both tested images (milestone target). v1.2 contract HLP-06/HLP-07: help performs no daemon contact, registry mutation, lock, or prompt, with stable stream/exit behavior. If the help text is generated from live resolution (`DistributionInspect` to confirm tags) or from the curated map after a daemon call, help breaks offline and in isolated-HOME tests.

**Why it happens:**
The curated list lives in code (a map) but "tested" invites live verification; the temptation is to refresh/validate it at help time.

**How to avoid:**
- Render help names from the static in-code map; zero `Host` usage in the help path (same discipline as v1.2).
- Extend the existing help matrix UAT: `docker dcontext create --help` under isolated HOME / no-daemon shows the flag + exactly the two names, exit 0, no daemon contact (assert via fake/error-injection or no-daemon env).
- Keep the help listing byte-stable for the automated test (do not append registry-derived data).

**Warning signs:**
Help hanging or failing offline; help output changing between runs; help triggering pulls.

**Phase to address:**
Phase 11 (flag/help) + Phase 13 (help-matrix UAT extension).

---

## Moderate Pitfalls

### Pitfall 6: e2e/clean-host impact — ghcr pulls, registry access, cached images

**What goes wrong:**
The custom UAT pulls ~750 MB+ (full image: 732 MB base layer) from ghcr.io on every run. Risks: offline/air-gapped dev hosts can't run the scenario; GHCR anonymous rate limits flake CI; pulls make the suite slow and network-dependent; the pulled image stays cached on the host daemon after the suite (POST-CLEANUP only checks containers/contexts/dirs per the host-clean contract); `latest` re-resolves on every pull.

**Why it happens:**
The existing suite runs entirely on the host daemon with already-present `docker:*` images. Custom images introduce the first external-registry dependency.

**How to avoid:**
- Pre-flight registry reachability check with a clear abort message (mirror the existing PRE-FLIGHT abort style) — never silently skip the scenario (contract: all behaviors auto-verified).
- One pull per variant per run, reused across assertions; if both variants are used, pull each once.
- Decide image-residue policy explicitly: either the suite `docker rmi` its own pulled refs in POST-CLEANUP (guarded by "owned" markers) or document that cached images are accepted residue; make the choice visible in the runner.
- Prefer pulling the versioned tag (`1.0.3`) in tests to avoid `latest` re-resolution drift between runs.
- Consider a `--pull` reuse check: skip re-pull when the exact digest is already local (digest-pinned test ref).

**Warning signs:**
Suite failing offline; rate-limit errors mid-run; POST-CLEANUP complaining or silently leaving 1.5 GB of images; test runtime dominated by pulls.

**Phase to address:**
Phase 13 (custom UAT scenario + runner policy).

---

### Pitfall 7: Bootstrap cert generation timing vs the 30s WaitForCertFiles window

**What goes wrong:**
The bootstrap container runs the custom entrypoint's no-args branch: `dockerd-entrypoint.sh &` (background) generates certs, then `wait_docker` polls the unix socket, then (full image) `start_pm2` runs `pm2 install pm2-logrotate` (npm network activity), then `sleep infinity`. The plugin's `WaitForCertFiles` allows 30s. Certificates appear quickly (verified path: official entrypoint cert-gen runs before dockerd starts), but any first-boot slowness on the host-20 kernel (iptables/overlay init) can push past 30s → create fails and rolls back.

**Why it happens:**
Cert generation is entrypoint-owned, not dockerd-owned, and the custom entrypoint layers pm2 startup after socket-ready in the same bootstrap. The plugin's timeout predates custom images.

**How to avoid:**
- Verify empirically on the actual host-20 dev machine (the UAT host) that both images produce certs well inside 30s; if margins are thin, bump the bootstrap timeout for the custom path or keep 30s and accept rollback (existing, loud, ownership-safe).
- Do not wait for the bootstrap container to *exit* — it never self-exits (`sleep infinity`, same as stock). Force-remove on certs-found is the design; keep it.
- The pm2 `npm install` in the bootstrap is noise, not a blocker (`|| true` everywhere, stderr suppressed, container force-removed after certs) — do not add waits for it.

**Warning signs:**
Intermittent "TLS cert files not generated within 30s" on custom creates; slow first boot on older kernels.

**Phase to address:**
Phase 12 (timing verification) + Phase 13 (UAT asserts bootstrap timing).

---

### Pitfall 8: Security/trust boundary — third-party images run privileged with host network

**What goes wrong:**
Curated images run `--privileged` with host networking (required for dind). The curated list is a trust claim about a third-party GHCR org (`manprint`), and with `latest` refs the content at pull time is not the content that was vetted. The entrypoint controls the daemon's listen addresses: current entrypoints correctly preserve the explicit `127.0.0.1:<port>` args (verified), but the post-boot verify only proves 127.0.0.1 reachable — it never checks that dockerd did **not** also bind 0.0.0.0 (SEC-02's core guarantee). A future image update could silently expose a TLS-secured but host-network dockerd on all interfaces.

**Why it happens:**
The existing SEC-02 guarantees rest on the *official* entrypoint + explicit CMD. Custom entrypoints are outside that trust model; nothing re-asserts the listener set after boot.

**How to avoid:**
- Vetting must include entrypoint source review (this research did it for both images — record it as the acceptance evidence).
- Consider a post-boot listener assertion in the custom path (e.g. `ss -tlnp`/`/proc/net/tcp` exec in the env container) that the daemon listens on exactly the allocated loopback port + unix socket; fail loudly otherwise. At minimum document the accepted risk for curated images.
- Digest-pin (P2) so "vetted" refers to a fixed artifact.

**Warning signs:**
Dockerfile/entrypoint changes upstream; `docker inspect` of a custom env showing extra listen hosts; curated list growing faster than vetting capacity.

**Phase to address:**
Phase 12 (post-boot verification decision) + Phase 11 (vetting/digest-pin policy).

---

### Pitfall 9: pm2 management never runs in the env container — don't promise it

**What goes wrong:**
The full image's pm2 ecosystem (logrotate, resurrect) only starts in the entrypoint's **no-args/interactive branch**. The env container dispatches via `exec sudo -n -- dockerd-entrypoint.sh dockerd <args>` — `exec` replaces the entrypoint, so `start_pm2` never runs there. The env daemon is managed directly by dockerd (PID1 chain: entrypoint→sudo→dockerd-entrypoint→dockerd, exec'd), which is what makes `docker stop` graceful shutdown work. Any design or doc that assumes pm2 supervises the env daemon is wrong.

**Why it happens:**
The image is built for interactive/full-stack use; dcontext's explicit-CMD dispatch intentionally bypasses the interactive branch. Easy to misread the entrypoint and assume pm2-managed restart.

**How to avoid:**
- State in docs/help: custom envs run dockerd directly; pm2 features apply only to interactive shells (`docker exec`/`docker attach` into the container), not to daemon supervision.
- Rely on docker's own stop/start for daemon lifecycle (existing behavior); do not add pm2-aware teardown.
- UAT: `docker stop` the custom env container and assert clean exit (dockerd receives SIGTERM through the exec chain).

**Warning signs:**
Docs promising pm2-supervised daemons; attempts to read pm2 status for the env daemon; extra teardown logic for pm2 processes.

**Phase to address:**
Phase 11 (docs/help wording) + Phase 13 (stop-lifecycle UAT).

---

### Pitfall 10: The two curated images diverge — two different entrypoint scripts

**What goes wrong:**
`dind-official-full` uses `/usr/local/bin/dev-entrypoint.sh` (with pm2) and `dind-official-full-minimal` uses `/usr/local/bin/dev-entrypoint-minimal.sh` (no pm2) — verified from both image configs. Fixes or behavioral findings about one do not propagate to the other. Testing only the full variant misses the minimal variant's dispatch differences.

**Why it happens:**
"Minimal" was implemented as a separate entrypoint script, not a trimmed copy of the same script.

**How to avoid:**
- The custom UAT must exercise **both** names (create, TLS-reach, stop) — cheap after the first pull each.
- Curated-list docs note the divergence (pm2 presence is the headline difference).
- Any vetting/review checklist item applies per-image, not per-list.

**Warning signs:**
A bug fixed in one image's entrypoint reappearing in the other; UAT covering only one variant.

**Phase to address:**
Phase 13 (two-variant UAT).

---

### Pitfall 11: `cleanup_stale_runtime_state` on container restart — stale-pidfile kill

**What goes wrong:**
Both entrypoints run `cleanup_stale_runtime_state` on every start. For `docker start` of an existing custom env (stop→start lifecycle), the stale `/var/run/docker.pid` from the previous run may reference a pid that is now **reused by an unrelated process** in the restarted container's namespace; `kill -0` succeeds and the entrypoint sends SIGTERM/SIGKILL to an innocent process. Low probability, entrypoint-owned, but the plugin enables the restart path.

**Why it happens:**
Container restart reuses the PID namespace with new pids; stale pidfiles are the image's own mitigation, imperfect by construction.

**How to avoid:**
- Accept as upstream risk (document in research/known-issues) OR mitigate at plugin level by removing `/var/run/docker.pid` (and `/var/run/docker.sock`) from the env container before `docker start` — intrusive; decide explicitly.
- UAT: stop→start a custom env and assert daemon still healthy (catches the obvious regression, not the rare pid-reuse).

**Warning signs:**
Random processes dying inside a restarted custom env; daemon failing to bind after restart.

**Phase to address:**
Phase 13 (stop→start UAT) + explicit decision in Phase 11.

---

## Technical Debt Patterns

| Shortcut | Immediate Benefit | Long-term Cost | When Acceptable |
|----------|-------------------|----------------|-----------------|
| Keep `latest` in the curated map, digest captured after pull | Simple map; no version churn | "Tested" claim unverifiable; env.json digests drift; P1 import substitution silently uses drifting versions | Never for a "curated TESTED" list — pin versioned tags or digest |
| Record only `Version` for custom envs (no image ref) | No Env schema change | Import substitutes stock image; list can't show which custom image | Never — P1 is a data-fidelity break |
| Reuse t-09 assertions for the custom UAT | Zero new test code | Fails immediately on version pairing (29.7.2 ≠ 20); misleading failure | Never — needs its own assertions |
| Validate `--custom-image` inside resolve | One code path | Errors after locks/port/pull; violates D-31 | Never |
| Skip minimal-variant testing | Faster suite | Divergent entrypoint bugs surface in the field | Never |
| `docker rmi` pulled images in POST-CLEANUP unguarded | "Cleaner" host | Deletes images other envs may use | Only with ownership markers; else document acceptance |

## Integration Gotchas

| Integration | Common Mistake | Correct Approach |
|-------------|----------------|------------------|
| Custom entrypoint + bootstrap (no Cmd) | Waiting for container exit / expecting official entrypoint | Entrypoint runs dockerd-entrypoint in background → certs → `sleep infinity`; force-remove on certs-found (30s) |
| Custom entrypoint + env Cmd dispatch | Assuming args dropped or pm2 manages daemon | Verified: `exec sudo -n -- dockerd-entrypoint.sh dockerd <args>` preserves explicit 127.0.0.1:<port> args; assert reachability only on that port |
| Cert regeneration in env container | Fearing CA rotation breaks the pinned context | Verified idempotent: `[ -s ]` guards preserve CA/keys across both entrypoint passes; context CA stays valid |
| UID-1000 / non-root USER | Fearing certs unreadable by host user | Non-issue: certs written as root via sudo; client key chmod 0644; `fix_runtime` chmod `a+rX /certs` — do not add chown hacks |
| Import of custom envs | Assuming Version chain rebuild is faithful | It is a stock-image substitution — P1; decide schema/ref recording |
| ghcr.io pulls in UAT | Assuming suite works offline / images cached | Pre-flight registry check + one pull per variant + explicit residue policy |

## Performance Traps

| Trap | Symptoms | Prevention | When It Breaks |
|------|----------|------------|----------------|
| Image pull dominates suite runtime | Custom UAT takes minutes; repeated runs re-resolve `latest` | Pull versioned tag; reuse local image when digest matches | Every run on cold cache; slow networks |
| First-boot dockerd 29.7.2 on host-20 kernel | Bootstrap certs near 30s; WaitReady near 60s | Verify margins on real host; bump timeout for custom path if needed | Old kernels, slow disks, cold caches |
| pm2-logrotate npm install in bootstrap | Bootstrap container busy with network while plugin waits on certs | None needed — certs appear first; force-remove wins | Never (blocked by certs-found design) |
| Host daemon image cache growth | Repeated custom creates accumulate digests | Digest-pinned refs share blobs; doc residue policy | Many distinct `latest` generations pulled |

## Security Mistakes

| Mistake | Risk | Prevention |
|---------|------|------------|
| Unvetted/undigested third-party images in curated list | Privileged + host-network container runs unknown content | Entrypoint source review (done for both); digest/versioned-tag pinning (P2) |
| Trusting post-boot verify to prove SEC-02 listener set | Entrypoint could add 0.0.0.0 binds; verify only proves 127.0.0.1 works | Optional listener assertion on exactly `<port>` + unix socket; document residual risk |
| `latest` tag drift between vetting and pull | Pulled artifact ≠ vetted artifact | Pin digest or versioned tag in the map (P2) |
| Help triggering registry contact | Info disclosure / network dependency in a no-daemon path | Static help text; extend HLP-06 matrix test (P5) |

## UX Pitfalls

| Pitfall | User Impact | Better Approach |
|---------|-------------|-----------------|
| Pairing warning on every custom create | Users think create is broken | Warning names the custom image: expected for curated images, not a bug (P3) |
| Unknown `--custom-image` value | Confusing error or silent wrong image | Hard error listing valid names before any work (P4) |
| Curated list claim "tested" vs moving `latest` | User gets untested content silently | Digest mismatch warning on pull (P2) |
| Export/import custom env → stock image | Silent behavior change after restore | Record ref; import faithfully or reject explicitly (P1) |

## "Looks Done But Isn't" Checklist

- [ ] **Curated map:** each name resolves to an internal ref; unknown name hard-errors before any `Host` call — verify with panic-on-call fake
- [ ] **Digest:** captured **after** pull from the local image (`RepoDigests`), `sha256:` prefix, consistent semantics documented — verify two identical creates record identical digest
- [ ] **env.json:** records enough to re-import faithfully (image ref) or the import substitution is an explicit, documented decision — verify export→import roundtrip of a custom env
- [ ] **Help:** `create --help` shows flag + both names, no daemon contact, byte-stable — verify via isolated-HOME/no-daemon matrix
- [ ] **UAT:** custom scenario asserts warning-present + recorded `29.7.2` + vfs tolerance — NOT copied from t-09; covers **both** variants; stop→start lifecycle
- [ ] **Clean host:** pulled images either rmi'd with ownership markers or accepted as documented residue — verify POST-CLEANUP evidence
- [ ] **Bootstrap margin:** both images generate certs well inside 30s on the real host-20 machine — verify in UAT (implicitly: create succeeds)

## Recovery Strategies

| Pitfall | Recovery Cost | Recovery Steps |
|---------|---------------|----------------|
| P1 import substitution | MEDIUM (recreate env) | Re-import, then `remove` + `create --custom-image` the same name; data dir preserved |
| P2 wrong/moved digest | LOW | Remove + recreate; warning already on stderr |
| P3 pairing noise | LOW | None needed (by design); re-read warning text |
| P7 bootstrap timeout | MEDIUM (rollback already safe) | Env left `creating`; `remove` it; retry (cold-cache first boot) |
| P6 offline suite | LOW | Pre-flight abort message; run with network |

## Pitfall-to-Phase Mapping

| Pitfall | Prevention Phase | Verification |
|---------|------------------|--------------|
| P1 import substitution (schema/ref) | Phase 11 (decision) + 12 (Env field/import) | Export→import roundtrip UAT asserts image identity |
| P2 digest capture TOCTOU + pinning | Phase 11 (pin policy) + 12 (post-pull capture) | Two identical creates → identical digest; unit test capture point |
| P3 pairing warning semantics | Phase 12 (verify text) + 13 (UAT) | Custom UAT asserts warning + recorded 29.7.2 |
| P4 unknown-name validation | Phase 11 | Unit: invalid names error with zero Host calls |
| P5 help no-daemon + listing | Phase 11 + 13 (matrix) | Help matrix UAT under no-daemon/isolated HOME |
| P6 e2e registry/clean-host | Phase 13 | Runner PRE-FLIGHT + POST-CLEANUP evidence; runtime budget |
| P7 bootstrap 30s timing | Phase 12 (measure) + 13 (UAT) | Custom UAT create succeeds on host-20 machine |
| P8 security/trust + listener | Phase 11 (vetting/pin) + 12 (listener decision) | Vetting record in research; optional listener assertion |
| P9 pm2 not in env container | Phase 11 (docs) + 13 (stop UAT) | Stop→start UAT asserts clean shutdown |
| P10 two-script divergence | Phase 13 | UAT exercises both variants |
| P11 stale-pidfile restart kill | Phase 11 (decision) + 13 (UAT) | Stop→start health assert |

## Sources

- Live registry inspection (2026-08-17): GHCR tag lists, image config blobs, entrypoint layers for `manprint/dind-official-full` and `manprint/dind-official-full-minimal` (HIGH)
- docker-library/docker `master/29/dind/dockerd-entrypoint.sh` (cert idempotency, client-key 0644) (HIGH)
- Docker Hub API: `docker:29.7.2-dind` exists (HIGH)
- Source: `internal/create/create.go`, `internal/create/tag.go`, `internal/dockerops/dind.go`, `internal/dockerops/distribution.go`, `internal/lifecycle/import.go:638`, `internal/registry/env.go:30` (HIGH)
- `scripts/uat/t-09-create-basic.sh:42` (pairing assertion), `.planning/milestones/v1.2-REQUIREMENTS.md` HLP-06/07 (HIGH)
- v1.0 research pitfalls (ownership, vfs-warn-only, teardown-by-ID, cert-file waits) referenced as inherited constraints (HIGH)

---
*Pitfalls research for: v1.3 custom-image — dcontext create*
*Researched: 2026-08-17*