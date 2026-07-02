import { Provider } from '@angular/core';

// The extension's single root register function: binds EVERY always-on contract
// token to its concrete implementation in one place, so a host enables the whole
// extension by calling provideYardiusInternal() once at bootstrap. Consumers
// depend only on the contract tokens/interfaces and never import this factory or
// the impl classes directly.
//
// Heavy, route-only capabilities (a details page that pulls in a sibling
// extension's service, etc.) are NOT bound here — ship them as lazy, route-scoped
// provider bundles instead, so they load only when their route is opened. See the
// README "Wiring extension services (DI)" section and the frontend-apps standard:
// https://github.com/sneat-co/sneat-libs/blob/main/docs/extension-standards/frontend-apps.md
//
// Intentionally empty for now: @sneat/extension-yardius-contract exports no
// tokens yet, so there is nothing to bind. Add a provider entry here for every
// token the contract lib introduces in a follow-up task.
export function provideYardiusInternal(): Provider[] {
  return [];
}
