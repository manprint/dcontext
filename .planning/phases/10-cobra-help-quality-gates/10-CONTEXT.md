# Phase 10 Context

## Goal

Complete side-effect-free Cobra help and automate certification of logging,
stream, and archive-helper contracts.

## Scope

- Declarative root and seven user-command help surfaces.
- Help aliases, invalid input, Docker global flags, and no-daemon execution.
- Archive-helper protocol isolation.
- Unit/UAT gates and documentation reconciliation.

## Constraints

- Preserve stdout data streams and existing errors.
- Hidden helper remains absent from normal command listings.
- Help must not initialize logging or contact Docker.
- TST-04 clean-host evidence remains environment-dependent when unavailable.
