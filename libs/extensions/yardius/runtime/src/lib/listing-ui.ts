import {
  allowedListingVisibilities,
  AssetusVisibility,
  ASSETUS_VISIBILITIES,
  IListingDto,
  IListingRequestDto,
  LISTING_VISIBILITIES,
  listingVisibilityLabel,
  ListingVisibility,
} from '@sneat/extension-yardius-contract';

// Pure view helpers of the listing screens — kept template-free so they are
// cheaply unit-testable with the lib's bare vitest setup (mirrors
// `friendship-ui.ts`). `spaceContextFromRoute` is reused from friendship-ui.

export { spaceContextFromRoute } from './friendship-ui';

/** One selectable option of the publish form's visibility picker. */
export interface IListingVisibilityOption {
  readonly value: ListingVisibility;
  readonly label: string;
  /**
   * False when the option exceeds the asset's Assetus visibility ceiling — the
   * radio is disabled and, if it is the current value, the form shows the
   * ceiling error (REQ listing-visibility-ceiling).
   */
  readonly allowed: boolean;
}

/**
 * The visibility picker options for an asset with the given Assetus
 * visibility. Every listing visibility is listed (stable order), each flagged
 * `allowed` per the ceiling so the picker can disable — and explain — the ones
 * above the asset's ceiling. When `assetVisibility` is unknown (e.g. a cold
 * deep link that did not carry it) every option is allowed and the backend
 * re-enforces the ceiling.
 */
export function listingVisibilityOptions(
  assetVisibility: AssetusVisibility | undefined,
): readonly IListingVisibilityOption[] {
  const allowed = assetVisibility
    ? allowedListingVisibilities(assetVisibility)
    : LISTING_VISIBILITIES;
  return LISTING_VISIBILITIES.map((value) => ({
    value,
    label: listingVisibilityLabel(value),
    allowed: allowed.includes(value),
  }));
}

/**
 * The actionable ceiling error for a chosen listing visibility, or '' when the
 * choice is within the asset's ceiling. Tells the user to raise the asset's
 * visibility in Assetus first (REQ listing-visibility-ceiling).
 */
export function ceilingError(
  assetVisibility: AssetusVisibility | undefined,
  chosen: ListingVisibility,
): string {
  if (!assetVisibility || allowedListingVisibilities(assetVisibility).includes(chosen)) {
    return '';
  }
  return `"${listingVisibilityLabel(chosen)}" visibility is higher than this asset allows. Raise the asset's visibility in Assetus first, or pick a lower listing visibility.`;
}

/** True when `value` is one of the known Assetus visibility wire values. */
export function isAssetusVisibility(
  value: string | null | undefined,
): value is AssetusVisibility {
  return !!value && (ASSETUS_VISIBILITIES as readonly string[]).includes(value);
}

/** Short "who is asking" label for a pending request row. */
export function requesterLabel(request: IListingRequestDto): string {
  return request.requesterTitle?.trim() || request.requesterMemberID;
}

/** Owning-Space label of a pending request row. */
export function requesterSpaceLabel(request: IListingRequestDto): string {
  return request.requesterSpaceTitle?.trim() || request.requesterSpaceID;
}

/** The pending (still-awaiting-decision) requests of a listing. */
export function pendingRequests(
  requests: readonly IListingRequestDto[] | undefined,
): readonly IListingRequestDto[] {
  return (requests ?? []).filter((r) => r.status === 'pending');
}

/**
 * The owner action buttons applicable to a listing in its current state,
 * discriminated by the listing `type`. Kept as pure data so the details page
 * template stays declarative and the mapping is unit-testable.
 *
 *   - approve/decline are per-request (rendered on each pending request), so
 *     they are NOT in this list — this covers the whole-listing actions.
 *   - handover: borrow 'approved' → 'borrowed'; giveaway handover is
 *     represented by the transfer the backend performs on confirm.
 *   - return: borrow 'borrowed' → 'returned'.
 *   - cancel: legal only before handover/transfer (never on a 'borrowed'
 *     listing) — REQ owner-cancel.
 */
export type OwnerListingAction = 'handover' | 'return' | 'cancel';

export function ownerListingActions(
  listing: IListingDto,
): readonly OwnerListingAction[] {
  if (listing.type === 'borrow') {
    switch (listing.state) {
      case 'available':
      case 'requested':
        return ['cancel'];
      case 'approved':
        return ['handover', 'cancel'];
      case 'borrowed':
        return ['return']; // a borrowed listing MUST NOT be cancellable
      default:
        return [];
    }
  }
  // giveaway
  switch (listing.state) {
    case 'available':
      return ['cancel'];
    case 'claimed':
      return ['handover', 'cancel'];
    default:
      return [];
  }
}
