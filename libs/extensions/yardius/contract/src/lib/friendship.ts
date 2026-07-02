import { InjectionToken } from '@angular/core';
import { Observable } from 'rxjs';

// Space friendship contract (yardius/yardius-mvp#ac:befriend-two-spaces).
//
// A friendship is a symmetric NON-JOINING space↔space edge: accepting a
// friendship invite links two family spaces without anyone joining anyone
// else's space. Mirrors the Go DTOs in
// github.com/sneat-co/yardius/backend/facade4yardius (friendship_*.go).

/** Space↔space relationship roles supported by yardius friendships. */
export type SpaceFriendshipRole = 'friend' | 'neighbour';

export interface ICreateFriendshipInviteRequest {
  /** The inviting space; the caller must be an adult member of it. */
  readonly spaceID: string;
  /** Relationship role to establish on accept; defaults to 'friend'. */
  readonly role?: SpaceFriendshipRole;
}

export interface ICreateFriendshipInviteResponse {
  /** Invite ID — together with the pin it composes the shareable link. */
  readonly id: string;
  readonly pin: string;
}

export interface IAcceptFriendshipInviteRequest {
  readonly inviteID: string;
  readonly pin: string;
  /** The claimer's own space that accepts the friendship (adult members only). */
  readonly toSpaceID: string;
}

export interface IAcceptFriendshipInviteResponse {
  readonly invitingSpaceID: string;
  readonly toSpaceID: string;
  readonly role: SpaceFriendshipRole;
}

export interface IFriendSpace {
  readonly id: string;
  readonly roles: readonly SpaceFriendshipRole[];
  /** Empty for family spaces — family space titles are not published. */
  readonly title?: string;
}

export interface IListFriendSpacesResponse {
  readonly friendSpaces?: readonly IFriendSpace[];
}

export interface IRemoveFriendshipRequest {
  /** The caller's own space; the caller must be an adult member of it. */
  readonly spaceID: string;
  /** The other side of the friendship edge to remove. */
  readonly friendSpaceID: string;
}

/**
 * Friendship lifecycle operations. Implemented in
 * `@sneat/extension-yardius-internal` and bound to
 * {@link YARDIUS_FRIENDSHIP_SERVICE} by `provideYardiusInternal()`.
 */
export interface IYardiusFriendshipService {
  createFriendshipInvite(
    request: ICreateFriendshipInviteRequest,
  ): Observable<ICreateFriendshipInviteResponse>;

  acceptFriendshipInvite(
    request: IAcceptFriendshipInviteRequest,
  ): Observable<IAcceptFriendshipInviteResponse>;

  listFriendSpaces(spaceID: string): Observable<IListFriendSpacesResponse>;

  removeFriendship(request: IRemoveFriendshipRequest): Observable<void>;
}

export const YARDIUS_FRIENDSHIP_SERVICE =
  new InjectionToken<IYardiusFriendshipService>('YardiusFriendshipService');

/** App-root path of the accept screen (see `yardiusBefriendRoute`). */
export const BEFRIEND_SPACE_PAGE_PATH = 'befriend';

/**
 * App-root relative path of the accept screen for a created invite, e.g.
 * `befriend?id=abc123&pin=1234`. Prepend the app origin to get the shareable
 * link.
 */
export function friendshipInvitePath(inviteID: string, pin: string): string {
  const query = new URLSearchParams({ id: inviteID, pin });
  return `${BEFRIEND_SPACE_PAGE_PATH}?${query.toString()}`;
}
