# yardius

The **implementation repo** for the yardius Sneat extension, per the Sneat
[repository-naming standard](https://github.com/sneat-co/sneat-specs/blob/main/standards/repo-naming.md):
every Sneat extension is two repos — `yardius` (this repo: Go backend module,
Angular/Ionic frontend libraries, and — once built — a standalone app) and
[`yardius-contract`](https://github.com/sneat-co/yardius-contract) (the frozen
cross-repo contract surface other repos import).

Scaffolded from [`sneat-ext-template`](https://github.com/sneat-co/sneat-ext-template).

## Stack

- **Nx** workspace (`@nx/angular` 22)
- **Angular 21** + **Ionic 8**
- **Vitest** unit tests

## Layout

```
libs/extensions/yardius/
  contract/            # @sneat/extension-yardius-contract  — tokens & DTOs
  internal/            # @sneat/extension-yardius-internal   — service impls + provideYardiusInternal()
  shared/              # @sneat/extension-yardius-shared     — pages/components
```

All three libs are intentionally empty for now — this is the bootstrap task.
DTOs, tokens, service implementations, and UI land in follow-up tasks.

## Wiring extension services (DI)

Consumers depend only on **`contract`** tokens; the **`internal`** lib binds those
tokens to implementations via a single root register function —
`provideYardiusInternal()` — that the host app calls once at bootstrap. Full
rationale in the
[frontend-apps standard](https://github.com/sneat-co/sneat-libs/blob/main/docs/extension-standards/frontend-apps.md).

**The `internal` lib is deliberately excluded from this workspace's
`tsconfig.base.json` `paths`.** Nothing may import `@sneat/extension-yardius-internal`
by path alias except the eventual app's composition root (bootstrap file), which
must reach it a different way (a relative import, or a real workspace package
link) once that app exists — this keeps the internal implementation tier from
leaking into `shared` or other libs by accident.

## Go backend

Not yet scaffolded — the Go module (mounted into
[`sneat-go`](https://github.com/sneat-co/sneat-go)) is deferred to the backend
implementation tasks.
