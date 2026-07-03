# yardius-app — the standalone Yardius product (yardius.app)

This app is the standalone surface of the **yardius** extension, served at
**yardius.app**.

Yardius is a relationship-powered sharing layer: families connect their
Sneat Spaces as **friends** (a symmetric, non-joining space↔space link), then
lend, borrow, or give away things they already own within that trusted
circle — without joining each other's Space or exposing it publicly.

## One model, two surfaces

The same friendships and listings are visible from two surfaces:

1. **Sneat.app extension** — sneat-apps mounts the same
   `@sneat/extension-yardius-shared` route arrays under its own space route.
2. **yardius.app standalone** — this app mounts the very same
   routes/pages under its own space shell
   (`src/app/space/yardius-space.routes.ts`).

They share one model because they share every layer below the shell:

- **Same libraries** — both surfaces lazy-load the identical page components
  from `@sneat/extension-yardius-shared`; there is no standalone-only fork of
  any Yardius UI.
- **Same contract package** — all model types (friendship + listing DTOs,
  tokens) come from `@sneat/extension-yardius-contract`, mirrored by the Go
  backend in `backend/`.
- **Same Space-scoped API** — every read/write goes through the
  `YARDIUS_FRIENDSHIP_SERVICE` / `YARDIUS_LISTING_SERVICE` tokens, whose real
  implementation targets the per-Space backend — the same records regardless
  of which surface wrote them.
- **Same Sneat auth, same people** — the app reuses the shared Sneat Firebase
  project (`sneat-eur3-1`, see `src/environments/environment.ts`) for sign-in
  and spaces; there is no separate account or people database in this repo.
  `yardius.app` needs to be added to the Sneat platform allowed-origins list
  (`sneat-go` `pkg/sneatmain`) before sign-in works there.

## What this app mounts

- `/` — authenticated home (the user's spaces).
- `/space/:spaceType/:spaceID/…` — the space shell
  (`yardius-space.routes.ts`), combining three route arrays exported by
  `@sneat/extension-yardius-shared`:
  - `yardiusFriendshipSpaceRoutes` — `friends`, `new-friend-invite`.
  - `yardiusListingSpaceRoutes` — `our-listings`, `publish-listing`,
    `listing/:id` (owner side).
  - `yardiusViewerListingSpaceRoutes` — `available-listings`, `my-requests`
    (viewer/borrower side).
- `/befriend?id=…&pin=…` — app-root accept screen for a shared
  friendship-invite link (`yardiusBefriendRoute`).
- `/my` — profile (linked auth accounts, country).

There is no custom space-menu component for yardius yet (unlike some other
Sneat extensions) — the app shell's side menu falls back to the generic
signed-in-user row on space routes until one is added.

## What remains to flip on the real backend

The composition root (`src/main.ts` → `provideYardiusInternal()`) binds the
contract tokens to their `libs/extensions/yardius/internal` implementations.
See that library's README for what is backed by the real Go service
(`backend/`, facade4yardius) versus still in-memory/local.

No page, route, or contract changes are needed to flip a binding — both
surfaces pick up the real backend from the same binding.
