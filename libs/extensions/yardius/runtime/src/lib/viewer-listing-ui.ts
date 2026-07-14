import {
  IAvailableListingDto,
  IMyRequestDto,
  ListingRequestStatus,
} from '@sneat/extension-yardius-contract';

// Pure view helpers of the viewer-side (borrower/claimant) listing screens —
// available-listings-page + my-requests-page. Kept template-free so they are
// cheaply unit-testable (mirrors listing-ui.ts / friendship-ui.ts).

export { spaceContextFromRoute } from './friendship-ui';

/**
 * MVP-wide assumption (shared with befriend-page.component.ts's family-only
 * space picker — the whole yardius MVP connects family Spaces): every Space
 * referenced by the discovery/my-requests DTOs — the viewer's own member
 * Spaces and every friend Space — is a `family` Space. Those DTOs carry a
 * Space's id + resolved title only (no `type`), so this constant is what lets
 * the viewer screens build a valid `space/:spaceType/:spaceID/...` URL into a
 * Space that isn't the current route's own Space (e.g. My Requests linking
 * into a foreign owning Space's listing details page).
 */
export const YARDIUS_MVP_SPACE_TYPE = 'family' as const;

/** One owning-Space group of the "Available from your friends and spaces" list. */
export interface IAvailableListingGroup {
  readonly spaceID: string;
  readonly spaceTitle: string;
  readonly source: IAvailableListingDto['source'];
  readonly listings: readonly IAvailableListingDto[];
}

/**
 * Groups the flat discovery response by owning Space (the screen renders
 * "grouped by owning Space"), sorted by display title so list order is
 * stable across reloads. `spaceTitle` falls back to the Space ID when the
 * backend didn't resolve one — always true for `member`-source groups today
 * (facade4yardius.GetAvailableListings never resolves the caller's own Space
 * titles, only friend Spaces').
 */
export function groupAvailableListingsBySpace(
  listings: readonly IAvailableListingDto[],
): readonly IAvailableListingGroup[] {
  const bySpace = new Map<string, IAvailableListingDto[]>();
  for (const listing of listings) {
    const group = bySpace.get(listing.spaceID);
    if (group) {
      group.push(listing);
    } else {
      bySpace.set(listing.spaceID, [listing]);
    }
  }
  return Array.from(bySpace.entries())
    .map(([spaceID, spaceListings]) => ({
      spaceID,
      spaceTitle: spaceListings[0].spaceTitle?.trim() || spaceID,
      source: spaceListings[0].source,
      listings: spaceListings,
    }))
    .sort(
      (a, b) =>
        a.spaceTitle.localeCompare(b.spaceTitle) ||
        a.spaceID.localeCompare(b.spaceID),
    );
}

/**
 * True when the viewer can act (request-to-borrow / claim) on a listing.
 * Listings owned by a Space the viewer is already a MEMBER of are excluded —
 * the backend rejects a self-request/self-claim
 * (ErrOwningSpaceMemberCannotRequest / ErrOwningSpaceMemberCannotClaim)
 * regardless of which of the viewer's own Spaces initiates it, so the UI
 * never offers the action in the first place.
 */
export function canActOnAvailableListing(
  listing: IAvailableListingDto,
): boolean {
  return listing.source === 'friend';
}

/** Lookup key shared by `IAvailableListingDto` and `IMyRequestDto` (owning Space + listing). */
export function myRequestKey(ownerSpaceID: string, listingID: string): string {
  return `${ownerSpaceID}:${listingID}`;
}

/**
 * Indexes the viewer's own PENDING requests/claims by
 * `${ownerSpaceID}:${listingID}` so the available-listings screen can look up
 * "do I already have a pending ask on this listing" in O(1). Only `pending`
 * entries are indexed: the backend allows at most one pending request/claim
 * per (requester, listing) at a time, so `pending` uniquely identifies the
 * one `withdrawRequest` can act on.
 */
export function indexPendingMyRequests(
  requests: readonly IMyRequestDto[],
): ReadonlyMap<string, IMyRequestDto> {
  const index = new Map<string, IMyRequestDto>();
  for (const request of requests) {
    if (request.status === 'pending') {
      index.set(myRequestKey(request.ownerSpaceID, request.listingID), request);
    }
  }
  return index;
}

/** The viewer action available for a listing row. */
export type ViewerListingAction = 'request' | 'claim' | 'withdraw';

/**
 * Resolves which action (if any) the available-listings screen should offer
 * for a listing, given the viewer's own pending request/claim on it (if any):
 *   - a pending request/claim on the listing → `withdraw`, regardless of the
 *     listing's own state (withdrawing is always legal on one's own pending ask);
 *   - otherwise, `request`/`claim` only while the listing still accepts one
 *     per the backend's own gates (ErrListingNotRequestable / ErrListingNotClaimable)
 *     and only for `friend`-source listings (see `canActOnAvailableListing`).
 */
export function viewerListingAction(
  listing: IAvailableListingDto,
  myPendingRequest: IMyRequestDto | undefined,
): ViewerListingAction | undefined {
  if (myPendingRequest) {
    return 'withdraw';
  }
  if (!canActOnAvailableListing(listing)) {
    return undefined;
  }
  if (listing.type === 'borrow') {
    return listing.state === 'available' || listing.state === 'requested'
      ? 'request'
      : undefined;
  }
  // giveaway
  return listing.state === 'available' ? 'claim' : undefined;
}

/** Display label of a viewer listing action button. */
export function viewerListingActionLabel(action: ViewerListingAction): string {
  switch (action) {
    case 'request':
      return 'Request to borrow';
    case 'claim':
      return 'Claim';
    case 'withdraw':
      return 'Withdraw';
  }
}

/** The pending status set considered "outstanding" on the My Requests screen. */
export function isOutstandingRequestStatus(
  status: ListingRequestStatus,
): boolean {
  return status === 'pending' || status === 'approved';
}

/**
 * The Space context of a My-Requests row's owning Space, for navigating into
 * its `listing/:id` details page (Task 10's route) from a DIFFERENT Space's
 * route. See {@link YARDIUS_MVP_SPACE_TYPE}.
 */
export function myRequestOwnerSpaceContext(
  request: IMyRequestDto,
): { id: string; type: typeof YARDIUS_MVP_SPACE_TYPE } {
  return { id: request.ownerSpaceID, type: YARDIUS_MVP_SPACE_TYPE };
}
