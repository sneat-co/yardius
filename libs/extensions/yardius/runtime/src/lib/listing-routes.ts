import { Route } from '@angular/router';

// Route definitions of the owner-side listing flow
// (yardius/yardius-mvp#ac:publish-borrow-listing). The host app mounts
// `yardiusListingSpaceRoutes` under its space route
// (`space/:spaceType/:spaceID/…`), alongside `yardiusFriendshipSpaceRoutes`.
//
// Flow map:
//   space page ── "Our listings" ──▶ our-listings ── tap ──▶ listing/:id (details)
//   Assetus asset ── "Lend / give away" ──▶ publish-listing
//                                             └─ publish ─▶ listing/:id (replaceUrl)
//
// Route naming per the frontend-ux convention: list = `our-listings`,
// create = `publish-listing`, detail = `listing/:id`.
export const yardiusListingSpaceRoutes: Route[] = [
  {
    path: 'our-listings',
    loadComponent: () =>
      import('./our-listings-page.component').then(
        (m) => m.YardiusOurListingsPageComponent,
      ),
  },
  {
    path: 'publish-listing',
    loadComponent: () =>
      import('./publish-listing-page.component').then(
        (m) => m.YardiusPublishListingPageComponent,
      ),
  },
  {
    path: 'listing/:id',
    loadComponent: () =>
      import('./listing-details-page.component').then(
        (m) => m.YardiusListingDetailsPageComponent,
      ),
  },
];
