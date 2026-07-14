import { Route } from '@angular/router';

// Route definitions of the viewer-side (borrower/claimant) listing flow
// (yardius/yardius-mvp#ac:borrow-full-loop, frontend half — Task 12). Kept as
// its own file, additive alongside `listing-routes.ts`'s owner-side routes
// (`our-listings` / `publish-listing` / `listing/:id`), which this does not
// modify. The host app mounts `yardiusViewerListingSpaceRoutes` under its
// space route (`space/:spaceType/:spaceID/…`), alongside
// `yardiusListingSpaceRoutes` and `yardiusFriendshipSpaceRoutes`.
//
// Flow map:
//   space page ── "Available listings" ──▶ available-listings
//                   Request/Claim/Withdraw stay on the page and refresh
//   space page ── "My requests" ──▶ my-requests ── tap ──▶ listing/:id
//                   (Task 10's owner-side details route, opened under the
//                   OWNING Space, not the current one)
export const yardiusViewerListingSpaceRoutes: Route[] = [
  {
    path: 'available-listings',
    loadComponent: () =>
      import('./available-listings-page.component').then(
        (m) => m.YardiusAvailableListingsPageComponent,
      ),
  },
  {
    path: 'my-requests',
    loadComponent: () =>
      import('./my-requests-page.component').then(
        (m) => m.YardiusMyRequestsPageComponent,
      ),
  },
];
