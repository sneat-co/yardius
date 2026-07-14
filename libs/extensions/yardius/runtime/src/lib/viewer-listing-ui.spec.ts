import { IAvailableListingDto, IMyRequestDto } from '@sneat/extension-yardius-contract';
import {
  canActOnAvailableListing,
  groupAvailableListingsBySpace,
  indexPendingMyRequests,
  isOutstandingRequestStatus,
  myRequestKey,
  myRequestOwnerSpaceContext,
  viewerListingAction,
  viewerListingActionLabel,
  YARDIUS_MVP_SPACE_TYPE,
} from './viewer-listing-ui';

const listing = (
  overrides: Partial<IAvailableListingDto> = {},
): IAvailableListingDto => ({
  spaceID: 's1',
  spaceTitle: 'The Smiths',
  listingID: 'l1',
  assetID: 'a1',
  type: 'borrow',
  state: 'available',
  visibility: 'friends',
  source: 'friend',
  ...overrides,
});

describe('groupAvailableListingsBySpace', () => {
  it('groups listings by owning Space, sorted by display title', () => {
    const listings = [
      listing({ spaceID: 's2', spaceTitle: 'Zeta', listingID: 'l2' }),
      listing({ spaceID: 's1', spaceTitle: 'Alpha', listingID: 'l1' }),
      listing({ spaceID: 's1', spaceTitle: 'Alpha', listingID: 'l1b' }),
    ];
    const groups = groupAvailableListingsBySpace(listings);
    expect(groups.map((g) => g.spaceID)).toEqual(['s1', 's2']);
    expect(groups[0].listings.map((l) => l.listingID)).toEqual(['l1', 'l1b']);
  });

  it('falls back to the Space ID when spaceTitle is missing (member-source groups)', () => {
    const groups = groupAvailableListingsBySpace([
      listing({ spaceID: 's3', spaceTitle: undefined, source: 'member' }),
    ]);
    expect(groups[0].spaceTitle).toBe('s3');
    expect(groups[0].source).toBe('member');
  });
});

describe('canActOnAvailableListing', () => {
  it('is true only for friend-source listings', () => {
    expect(canActOnAvailableListing(listing({ source: 'friend' }))).toBe(true);
    expect(canActOnAvailableListing(listing({ source: 'member' }))).toBe(false);
  });
});

describe('indexPendingMyRequests / myRequestKey', () => {
  const requests: readonly IMyRequestDto[] = [
    {
      id: 'r1',
      ownerSpaceID: 's1',
      listingID: 'l1',
      assetID: 'a1',
      type: 'borrow',
      status: 'pending',
      createdAt: '2026-01-01T00:00:00Z',
    },
    {
      id: 'r2',
      ownerSpaceID: 's1',
      listingID: 'l2',
      assetID: 'a2',
      type: 'giveaway',
      status: 'withdrawn',
      createdAt: '2026-01-01T00:00:00Z',
    },
  ];

  it('indexes only pending requests by ownerSpaceID:listingID', () => {
    const index = indexPendingMyRequests(requests);
    expect(index.get(myRequestKey('s1', 'l1'))?.id).toBe('r1');
    expect(index.has(myRequestKey('s1', 'l2'))).toBe(false);
  });
});

describe('viewerListingAction', () => {
  it('offers "request" for an available/requested friend borrow listing', () => {
    expect(viewerListingAction(listing({ state: 'available' }), undefined)).toBe(
      'request',
    );
    expect(viewerListingAction(listing({ state: 'requested' }), undefined)).toBe(
      'request',
    );
  });

  it('offers nothing once a borrow listing is approved/borrowed and the viewer has no pending ask', () => {
    expect(
      viewerListingAction(listing({ state: 'approved' }), undefined),
    ).toBeUndefined();
  });

  it('offers "claim" only while a friend giveaway listing is available', () => {
    const giveaway = listing({ type: 'giveaway', state: 'available' });
    expect(viewerListingAction(giveaway, undefined)).toBe('claim');
    expect(
      viewerListingAction({ ...giveaway, state: 'claimed' }, undefined),
    ).toBeUndefined();
  });

  it('never offers an action on a member-source (own) listing', () => {
    expect(
      viewerListingAction(listing({ source: 'member', state: 'available' }), undefined),
    ).toBeUndefined();
  });

  it('offers "withdraw" whenever the viewer has a pending request/claim, regardless of state', () => {
    const myRequest: IMyRequestDto = {
      id: 'r1',
      ownerSpaceID: 's1',
      listingID: 'l1',
      assetID: 'a1',
      type: 'borrow',
      status: 'pending',
      createdAt: '2026-01-01T00:00:00Z',
    };
    expect(viewerListingAction(listing({ state: 'requested' }), myRequest)).toBe(
      'withdraw',
    );
  });
});

describe('viewerListingActionLabel', () => {
  it('labels each action', () => {
    expect(viewerListingActionLabel('request')).toBe('Request to borrow');
    expect(viewerListingActionLabel('claim')).toBe('Claim');
    expect(viewerListingActionLabel('withdraw')).toBe('Withdraw');
  });
});

describe('isOutstandingRequestStatus', () => {
  it('treats pending and approved as outstanding', () => {
    expect(isOutstandingRequestStatus('pending')).toBe(true);
    expect(isOutstandingRequestStatus('approved')).toBe(true);
    expect(isOutstandingRequestStatus('declined')).toBe(false);
    expect(isOutstandingRequestStatus('withdrawn')).toBe(false);
  });
});

describe('myRequestOwnerSpaceContext', () => {
  it('builds a family-typed Space context from the owning Space ID (MVP: every Space is family)', () => {
    const request: IMyRequestDto = {
      id: 'r1',
      ownerSpaceID: 's9',
      listingID: 'l1',
      assetID: 'a1',
      type: 'borrow',
      status: 'pending',
      createdAt: '2026-01-01T00:00:00Z',
    };
    expect(myRequestOwnerSpaceContext(request)).toEqual({
      id: 's9',
      type: YARDIUS_MVP_SPACE_TYPE,
    });
  });
});
