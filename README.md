# yardius

The **implementation repo** for the yardius Sneat extension, per the Sneat
[repository-naming standard](https://github.com/sneat-co/sneat-specs/blob/main/standards/repo-naming.md):
every Sneat extension is two repos — `yardius` (this repo: Go backend module,
Angular/Ionic frontend libraries, and — once built — a standalone app) and
[`ext-yardius`](https://github.com/sneat-co/ext-yardius) (the frozen
cross-repo contract surface other repos import).

## Stack

- **Nx** workspace (`@nx/angular` 22)
- **Angular 21** + **Ionic 8**
- **Vitest** unit tests

## Layout

```
libs/extensions/yardius/
  runtime/             # @sneat/extension-yardius — services, providers, routes and pages
```

The public contract is owned by `ext-yardius` as
`@sneat/extension-yardius-contract`; this private repository contains the
runtime implementation only.

## Wiring extension services (DI)

Consumers depend on contract tokens; the app composition root calls
`provideYardius()` once to bind the private runtime implementation. Extension
libraries use the contract, while only app bootstrap/routing imports runtime.

## Go backend

Not yet scaffolded — the Go module (mounted into
[`sneat-go`](https://github.com/sneat-co/sneat-go)) is deferred to the backend
implementation tasks.
