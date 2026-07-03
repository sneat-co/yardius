import { Route } from '@angular/router';
import {
  yardiusFriendshipSpaceRoutes,
  yardiusListingSpaceRoutes,
  yardiusViewerListingSpaceRoutes,
} from '@sneat/extension-yardius-shared';
import { SpaceComponentBaseParams } from '@sneat/space-components';

// Thin, yardius-only space shell. It provides SpaceComponentBaseParams (which
// resolves the active space from the :spaceType/:spaceID route params) to all
// children, then mounts yardius's own route arrays — unlike sneat-app's
// @sneat/space-pages, which bundles every extension. This keeps yardius.app
// decoupled while reusing the published @sneat/space-components context wiring.
//
// yardius has no aggregate "all routes" export (unlike e.g. sizeus's
// sizeusRoutes) — the shared lib exports three separate route arrays that this
// shell combines: the friendship flow (friends / new-friend-invite), the
// owner-side listing flow (our-listings / publish-listing / listing/:id) and
// the viewer-side listing flow (available-listings / my-requests).
//
// No custom space-menu component exists yet for yardius (unlike sizeus's
// SizeusSpaceMenuComponent), so — deliberately — no `outlet: 'menu'` child
// route is mounted here; the app shell's named "menu" outlet (app.ts) simply
// stays empty on a space route until one is added.
export const yardiusSpaceRoutes: Route[] = [
  {
    path: '',
    providers: [SpaceComponentBaseParams],
    children: [
      {
        path: '',
        pathMatch: 'full',
        redirectTo: 'our-listings',
      },
      ...yardiusFriendshipSpaceRoutes,
      ...yardiusListingSpaceRoutes,
      ...yardiusViewerListingSpaceRoutes,
    ],
  },
];
