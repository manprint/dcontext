# COVERAGE.md — Docker Daemon API Surface

**Phase:** 04-export-import-locking
**Scope:** Every Docker Engine API capability consumed by the dcontext plugin.
**Policy:** All capabilities are INTEGRATE (required for function). No OPT-OUT
entries exist. Client is pinned to the host daemon socket (`/var/run/docker.sock`,
`client.go:28`) — no external registry, cloud, or third-party API is called
outside the Docker Engine API.

## Integration Matrix

| capability | decision | reason |
|---|---|---|
| container-list | INTEGRATE | Resolve container by name for state/precondition checks (ContainerByName, container.go:34) |
| container-inspect | INTEGRATE | Snapshot exact identity for import rollback (ContainerSnapshot, dockerops.go:164) |
| container-create | INTEGRATE | Create env container and root-cleanup helper (RunContainer, RemoveDataDir) |
| container-start | INTEGRATE | Start env or cleanup helper (RunContainer, RemoveDataDir, StartContainer) |
| container-stop | INTEGRATE | Graceful stop with timeout (StopContainer, stop.go:20) |
| container-remove | INTEGRATE | Forced teardown and helper cleanup (RemoveContainer, dind.go:107) |
| container-wait | INTEGRATE | Wait for cleanup helper exit (RemoveDataDir, remove_dir.go:15) |
| exec-create | INTEGRATE | `du -s` inside env container (SizeViaExec, size.go:25) |
| exec-attach | INTEGRATE | Read exec output (SizeViaExec, size.go:25) |
| image-pull | INTEGRATE | Pull dind image on create (PullImage, pull.go:20) |
| image-inspect | INTEGRATE | Import preflight and identity capture (InspectImage/ImageAvailable, dockerops.go:112,148) |
| image-remove | INTEGRATE | Image cleanup on env remove (RemoveImage, dockerops.go:159) |
| distribution-inspect | INTEGRATE | Manifest digest verification D-35 (DistributionInspect, distribution.go:24) |
| server-version | INTEGRATE | Daemon reachability/version VER-01 (ServerVersion, dockerops.go:77) |
| client-close | INTEGRATE | Release connection (Close, dockerops.go:211) |

## Client Construction

| Item | Detail |
|---|---|
| Transport | Unix socket `unix:///var/run/docker.sock` (env `DOCKER_HOST` guarded, `internal/dockerops/client.go:28`) |
| Version negotiation | `WithAPIVersionNegotiation` in tests; production uses pinned host socket (SEC-03) |
| Security | All calls go through the local daemon's permission model; plugin never holds registry credentials |

## Verification

- Every capability exercised by `go test ./internal/dockerops/...` (unit, httptest
  daemon seam) and `scripts/uat/` t-01..t-26 (E2E).
- No endpoint listed above is called without a failure-path test
  (missing-container no-op, error propagation, TLS-negative).