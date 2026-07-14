import { Route } from '@angular/router';
import { BEFRIEND_SPACE_PAGE_PATH } from '@sneat/extension-yardius-contract';

// Route definitions of the friendship flow
// (yardius/yardius-mvp#ac:befriend-two-spaces). The host app mounts:
//   - `yardiusFriendshipSpaceRoutes` under its space route
//     (`space/:spaceType/:spaceID/…`) — friends list + invite creation;
//   - `yardiusBefriendRoute` at the app root — the accept screen the
//     shareable link (`/befriend?id=…&pin=…`) lands on.
//
// Flow map:
//   space page ── "Friends" ──▶ friends ── "Invite" ──▶ new-friend-invite
//   shared link ──▶ befriend ── confirm ──▶ friends (of the accepting space)

/** Space-scoped screens: `friends` (list + remove) and `new-friend-invite`. */
export const yardiusFriendshipSpaceRoutes: Route[] = [
  {
    path: 'friends',
    loadComponent: () =>
      import('./friends-page.component').then(
        (m) => m.YardiusFriendsPageComponent,
      ),
  },
  {
    path: 'new-friend-invite',
    loadComponent: () =>
      import('./new-friend-invite-page.component').then(
        (m) => m.YardiusNewFriendInvitePageComponent,
      ),
  },
];

/** App-root accept screen the shareable invite link lands on. */
export const yardiusBefriendRoute: Route = {
  path: BEFRIEND_SPACE_PAGE_PATH,
  loadComponent: () =>
    import('./befriend-page.component').then(
      (m) => m.YardiusBefriendPageComponent,
    ),
};
