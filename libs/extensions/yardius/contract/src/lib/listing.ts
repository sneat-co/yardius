import { InjectionToken } from '@angular/core';
import { Observable } from 'rxjs';

// Listing domain + lifecycle contract (yardius/yardius-mvp#ac:publish-borrow-listing).
//
// The domain types/consts below MIRROR the yardius-contract npm package
// sources (this workspace does not depend on that package yet — same approach
// as friendship.ts mirroring its Go DTOs):
//   - listing.ts            → LISTING_TYPES / IListingDto
//   - borrow-state.ts       → BORROW_STATES
//   - giveaway-state.ts     → GIVEAWAY_STATES
//   - assetus-visibility.ts → ASSETUS_VISIBILITIES
//   - listing-visibility.ts → LISTING_VISIBILITIES + ceiling mapping
//   - listing-request.ts    → LISTING_REQUEST_STATUSES / IListingRequestDto
//   - listings-endpoint.ts  → IGetListingsResponse
// The endpoint request/response DTOs mirror the Go facades in
// github.com/sneat-co/yardius/backend/facade4yardius (*_listing.go,
// *_request.go, confirm_*.go).

// ---------------------------------------------------------------------------
// Listing type & lifecycle states (yardius-contract: listing.ts,
// borrow-state.ts, giveaway-state.ts).

/** A Listing's transaction type: exactly `borrow` or `giveaway` in MVP. */
export const LISTING_TYPES = ['borrow', 'giveaway'] as const;
export type ListingType = (typeof LISTING_TYPES)[number];

/** Borrow lifecycle: Available → Requested → Approved → Borrowed → Returned → Closed. */
export const BORROW_STATES = [
  'available',
  'requested',
  'approved',
  'borrowed',
  'returned',
  'closed',
] as const;
export type BorrowState = (typeof BORROW_STATES)[number];

/** Give-away lifecycle: Available → Claimed → Transferred → Closed. */
export const GIVEAWAY_STATES = [
  'available',
  'claimed',
  'transferred',
  'closed',
] as const;
export type GiveawayState = (typeof GIVEAWAY_STATES)[number];

/** Any listing state; which lifecycle applies follows from the Listing's `type`. */
export type ListingState = BorrowState | GiveawayState;

/**
 * True while the listing is OPEN ('closed' is the single terminal state of
 * both lifecycles). An asset has at most one open Listing at a time.
 */
export function isOpenListingState(state: ListingState): boolean {
  return state !== 'closed';
}

// ---------------------------------------------------------------------------
// Visibility + the asset-visibility → listing-visibility ceiling
// (yardius-contract: assetus-visibility.ts, listing-visibility.ts).

/** Assetus asset-visibility wire values (source of truth: assetus-mvp contract). */
export const ASSETUS_VISIBILITIES = [
  'private',
  'family',
  'friends',
  'friends_of_friends',
  'specific_space',
  'public',
] as const;
export type AssetusVisibility = (typeof ASSETUS_VISIBILITIES)[number];

/** A Listing's own visibility (display names Private / Members / Friends). */
export const LISTING_VISIBILITIES = ['private', 'members', 'friends'] as const;
export type ListingVisibility = (typeof LISTING_VISIBILITIES)[number];

/** Per REQ listing-visibility-ceiling `members` is the default. */
export const DEFAULT_LISTING_VISIBILITY: ListingVisibility = 'members';

/**
 * The asset's Assetus visibility is a CEILING on the listing's visibility
 * (REQ listing-visibility-ceiling). Publishing outside this mapping is
 * rejected by the backend with an actionable error telling the user to raise
 * the asset's visibility in Assetus first.
 */
export const LISTING_VISIBILITY_CEILING: Readonly<
  Record<AssetusVisibility, readonly ListingVisibility[]>
> = {
  private: ['private'],
  family: ['private', 'members'],
  specific_space: ['private'], // MVP simplification.
  friends: ['private', 'members', 'friends'],
  friends_of_friends: ['private', 'members', 'friends'],
  public: ['private', 'members', 'friends'],
};

/** The listing visibilities permitted for an asset with the given visibility. */
export function allowedListingVisibilities(
  assetVisibility: AssetusVisibility,
): readonly ListingVisibility[] {
  return LISTING_VISIBILITY_CEILING[assetVisibility];
}

/** Human display label of a listing visibility (spec display names). */
export function listingVisibilityLabel(visibility: ListingVisibility): string {
  switch (visibility) {
    case 'private':
      return 'Private';
    case 'members':
      return 'Members';
    case 'friends':
      return 'Friends';
  }
}

/** Human display label of a listing type. */
export function listingTypeLabel(type: ListingType): string {
  return type === 'borrow' ? 'Borrow' : 'Give away';
}

/** Human display label of any listing state (title-cased wire value). */
export function listingStateLabel(state: ListingState): string {
  return state.charAt(0).toUpperCase() + state.slice(1);
}

/** Human display label of a listing request/claim status (title-cased wire value). */
export function listingRequestStatusLabel(status: ListingRequestStatus): string {
  return status.charAt(0).toUpperCase() + status.slice(1);
}

/** True when `listingVisibility` is within the asset's visibility ceiling. */
export function isListingVisibilityAllowed(
  assetVisibility: AssetusVisibility,
  listingVisibility: ListingVisibility,
): boolean {
  return LISTING_VISIBILITY_CEILING[assetVisibility].includes(
    listingVisibility,
  );
}

// ---------------------------------------------------------------------------
// Listing DTOs (yardius-contract: listing.ts; wire shape of the Go
// dbo4yardius.ListingDbo).

/**
 * The persisted listing fields as serialized by the backend facades
 * (dbo4yardius.ListingDbo). Per REQ publish-listing a Listing references the
 * Assetus asset BY ID only — it never duplicates title/condition/owner
 * fields; those are rendered via the Assetus read contract.
 */
export interface IListingDbo {
  readonly assetID: string;
  readonly type: ListingType;
  readonly state: ListingState;
  readonly visibility: ListingVisibility;
  /** ISO timestamp, server-assigned at publish. */
  readonly createdAt?: string;
  /** The publishing user (a member of the owning Space). */
  readonly createdBy?: string;
}

/**
 * A Listing with its identity. `id` and `spaceID` live in the record key
 * (/spaces/{spaceID}/ext/yardius/listings/{listingID}); query endpoints
 * return them explicitly, action endpoints return `{id, listing}` and the
 * caller already knows the owning `spaceID`.
 */
export interface IListingDto extends IListingDbo {
  readonly id: string;
  /** The owning Space (the Space that owns the referenced asset). */
  readonly spaceID: string;
}

// ---------------------------------------------------------------------------
// Borrow requests / give-away claims (yardius-contract: listing-request.ts).

export const LISTING_REQUEST_STATUSES = [
  'pending',
  'approved',
  'declined',
  'withdrawn',
] as const;
export type ListingRequestStatus = (typeof LISTING_REQUEST_STATUSES)[number];

/**
 * A request to borrow (on a `borrow` Listing) or a claim (on a `giveaway`
 * Listing). Owning-Space members see each pending request with the
 * requester's name and Space (REQ borrow-request) — the display labels are
 * resolved by the backend.
 */
export interface IListingRequestDto {
  readonly id: string;
  /** The requester's Space — never the owning Space. */
  readonly requesterSpaceID: string;
  /** The requester's member (contactus contact) ID within their Space. */
  readonly requesterMemberID: string;
  /** Requester display name, backend-resolved; absent when locally resolvable. */
  readonly requesterTitle?: string;
  /** Requester Space display title, backend-resolved. */
  readonly requesterSpaceTitle?: string;
  readonly status: ListingRequestStatus;
  /** ISO timestamp, server-assigned at creation. */
  readonly createdAt: string;
}

// ---------------------------------------------------------------------------
// Endpoint request/response DTOs (Go facade4yardius mirrors).

/** Request of `yardius/publish_listing` (PublishListingRequest). */
export interface IPublishListingRequest {
  /** The owning Space; the caller must be a member of it. */
  readonly spaceID: string;
  /** The Assetus asset owned by the Space, referenced by ID. */
  readonly assetID: string;
  readonly type: ListingType;
  /** Optional; the backend defaults it to `members`. */
  readonly visibility?: ListingVisibility;
}

/**
 * Response of the listing action endpoints (publish/cancel/request/withdraw/
 * decline/handover/return): the acted-on entity's ID plus the listing after
 * the operation.
 */
export interface IListingActionResponse {
  readonly id: string;
  readonly listing: IListingDbo;
}

/** Request of `yardius/cancel_listing`, `confirm_handover`, `confirm_return`. */
export interface IListingActionRequest {
  /** The owning Space; the caller must be a member of it. */
  readonly spaceID: string;
  readonly listingID: string;
}

/** Request of `yardius/approve_request` and `yardius/decline_request`. */
export interface IListingRequestActionRequest extends IListingActionRequest {
  readonly requestID: string;
}

/** Response of `yardius/approve_request` (ApproveRequestResponse). */
export interface IApproveRequestResponse extends IListingActionResponse {
  /** Pending requests auto-declined because this one was approved. */
  readonly declinedRequestIDs?: readonly string[];
}

/**
 * Request of `yardius/request_to_borrow` (RequestToBorrowRequest): here
 * `spaceID` is the REQUESTER's own Space; the Listing's owning Space is
 * `ownerSpaceID`.
 */
export interface IRequestToBorrowRequest {
  /** The requester's own Space; the caller must be a member of it. */
  readonly spaceID: string;
  readonly ownerSpaceID: string;
  readonly listingID: string;
}

/** Request of `yardius/withdraw_request` (WithdrawRequestRequest). */
export interface IWithdrawRequestRequest extends IRequestToBorrowRequest {
  readonly requestID: string;
}

// Discovery endpoint (mirrors the Go facade4yardius.GetAvailableListings /
// AvailableListing shape exactly — backend.facade4yardius/available_listings.go
// is the source of truth; there is no separate yardius-contract npm package
// definition of this endpoint yet).

/** How the caller can see a returned listing (labelled by the backend). */
export type AvailableListingSource = 'member' | 'friend';

/**
 * One open listing visible to the caller, labelled by its owning Space. The
 * response is a FLAT list — grouping by owning Space (REQ this-screen:
 * "Available from your friends and spaces" groups by Space) is a client-side
 * concern; see `groupAvailableListingsBySpace` in `@sneat/extension-yardius-shared`.
 */
export interface IAvailableListingDto {
  readonly spaceID: string;
  /** Backend-resolved; empty for `member`-source listings (the caller's own display name is already known client-side). */
  readonly spaceTitle?: string;
  readonly listingID: string;
  readonly assetID: string;
  readonly type: ListingType;
  readonly state: ListingState;
  readonly visibility: ListingVisibility;
  readonly source: AvailableListingSource;
}

/** Response of `yardius/get_available_listings`. */
export interface IGetListingsResponse {
  readonly listings: readonly IAvailableListingDto[];
}

// ---------------------------------------------------------------------------
// Viewer's own outstanding requests/claims ("My requests" screen, Task 12).
//
// NOTE: unlike get_available_listings (backed by facade4yardius.GetAvailableListings)
// and claim_listing/request_to_borrow/withdraw_request (backed by
// facade4yardius.ClaimListing/RequestToBorrow/WithdrawRequest), there is no
// Go facade for this endpoint yet — no reverse index from requester Space to
// the listings they've requested/claimed exists in dbo4yardius.YardiusSpaceDbo
// today. This DTO/method is defined ahead of that backend work, the same way
// `getOurListings`/`getListing` were defined ahead of their (still-missing)
// facades in Task 10.

/** One of the viewer's own requests/claims, across every listing they've acted on. */
export interface IMyRequestDto {
  /** The request/claim ID (what `withdrawRequest` needs as `requestID`). */
  readonly id: string;
  /** The Space that owns the requested/claimed listing. */
  readonly ownerSpaceID: string;
  readonly ownerSpaceTitle?: string;
  readonly listingID: string;
  readonly assetID: string;
  readonly type: ListingType;
  readonly status: ListingRequestStatus;
  /** ISO timestamp, server-assigned at creation. */
  readonly createdAt: string;
}

/** Response of `yardius/get_my_requests`. */
export interface IGetMyRequestsResponse {
  readonly requests: readonly IMyRequestDto[];
}

/** One listing + its requests, as needed by the listing details screen. */
export interface IGetListingResult {
  /** Undefined when the listing is not visible to the caller (or closed). */
  readonly listing?: IListingDto;
  /**
   * The listing's requests/claims (owning-Space members only). Undefined
   * until a backend read serves them — see the TODO seam in
   * `YardiusListingService.getListing()`.
   */
  readonly requests?: readonly IListingRequestDto[];
}

// ---------------------------------------------------------------------------
// Service contract.

/**
 * Listing lifecycle + discovery operations. Implemented in
 * `@sneat/extension-yardius-internal` and bound to
 * {@link YARDIUS_LISTING_SERVICE} by `provideYardiusInternal()`.
 */
export interface IYardiusListingService {
  publishListing(
    request: IPublishListingRequest,
  ): Observable<IListingActionResponse>;

  cancelListing(
    request: IListingActionRequest,
  ): Observable<IListingActionResponse>;

  requestToBorrow(
    request: IRequestToBorrowRequest,
  ): Observable<IListingActionResponse>;

  /**
   * Claims a `giveaway` Listing owned by another Space (mirrors
   * `requestToBorrow` for the give-away lifecycle — same request shape:
   * `spaceID` is the CLAIMANT's own Space, `ownerSpaceID` the Listing's).
   */
  claimListing(
    request: IRequestToBorrowRequest,
  ): Observable<IListingActionResponse>;

  /**
   * Withdraws the caller's own PENDING request or claim. One operation for
   * both lifecycles — `dbo4yardius.ListingRequestDbo` (and its withdraw
   * facade) is shared between borrow requests and give-away claims.
   */
  withdrawRequest(
    request: IWithdrawRequestRequest,
  ): Observable<IListingActionResponse>;

  approveRequest(
    request: IListingRequestActionRequest,
  ): Observable<IApproveRequestResponse>;

  declineRequest(
    request: IListingRequestActionRequest,
  ): Observable<IListingActionResponse>;

  confirmHandover(
    request: IListingActionRequest,
  ): Observable<IListingActionResponse>;

  confirmReturn(
    request: IListingActionRequest,
  ): Observable<IListingActionResponse>;

  /**
   * All open listings available to the caller (across their member Spaces
   * and those Spaces' direct friend edges), flat — group by owning Space
   * client-side via `groupAvailableListingsBySpace`.
   */
  getAvailableListings(): Observable<IGetListingsResponse>;

  /** The open listings of the caller's own Space (the "our listings" view). */
  getOurListings(spaceID: string): Observable<readonly IListingDto[]>;

  /** One listing of the given Space, with its requests when served. */
  getListing(spaceID: string, listingID: string): Observable<IGetListingResult>;

  /** The caller's own outstanding requests/claims, across every listing (the "my requests" view). */
  getMyRequests(): Observable<IGetMyRequestsResponse>;
}

export const YARDIUS_LISTING_SERVICE =
  new InjectionToken<IYardiusListingService>('YardiusListingService');
