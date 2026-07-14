import { IListingDto, IListingRequestDto } from '@sneat/extension-yardius-contract';
import {
  ceilingError,
  isAssetusVisibility,
  listingVisibilityOptions,
  ownerListingActions,
  pendingRequests,
  requesterLabel,
  requesterSpaceLabel,
} from './listing-ui';

describe('listingVisibilityOptions', () => {
  it('marks options above the ceiling as not allowed', () => {
    const options = listingVisibilityOptions('family');
    expect(options.map((o) => o.value)).toEqual([
      'private',
      'members',
      'friends',
    ]);
    expect(options.find((o) => o.value === 'members')?.allowed).toBe(true);
    expect(options.find((o) => o.value === 'friends')?.allowed).toBe(false);
  });

  it('allows every option when the asset visibility is unknown', () => {
    const options = listingVisibilityOptions(undefined);
    expect(options.every((o) => o.allowed)).toBe(true);
  });
});

describe('ceilingError', () => {
  it('is empty when the choice is within the ceiling', () => {
    expect(ceilingError('family', 'members')).toBe('');
    expect(ceilingError(undefined, 'friends')).toBe('');
  });

  it('is an actionable message when the choice exceeds the ceiling', () => {
    const error = ceilingError('family', 'friends');
    expect(error).toContain('Friends');
    expect(error).toContain('Assetus');
  });
});

describe('isAssetusVisibility', () => {
  it('accepts known wire values and rejects the rest', () => {
    expect(isAssetusVisibility('friends_of_friends')).toBe(true);
    expect(isAssetusVisibility('public')).toBe(true);
    expect(isAssetusVisibility('nope')).toBe(false);
    expect(isAssetusVisibility(null)).toBe(false);
    expect(isAssetusVisibility(undefined)).toBe(false);
  });
});

describe('pendingRequests / requester labels', () => {
  const requests: readonly IListingRequestDto[] = [
    {
      id: 'r1',
      requesterSpaceID: 's1',
      requesterMemberID: 'm1',
      requesterTitle: 'Alice',
      requesterSpaceTitle: 'The Smiths',
      status: 'pending',
      createdAt: '2026-01-01T00:00:00Z',
    },
    {
      id: 'r2',
      requesterSpaceID: 's2',
      requesterMemberID: 'm2',
      status: 'declined',
      createdAt: '2026-01-01T00:00:00Z',
    },
  ];

  it('keeps only pending requests', () => {
    expect(pendingRequests(requests).map((r) => r.id)).toEqual(['r1']);
    expect(pendingRequests(undefined)).toEqual([]);
  });

  it('prefers backend-resolved labels, falls back to IDs', () => {
    expect(requesterLabel(requests[0])).toBe('Alice');
    expect(requesterSpaceLabel(requests[0])).toBe('The Smiths');
    expect(requesterLabel(requests[1])).toBe('m2');
    expect(requesterSpaceLabel(requests[1])).toBe('s2');
  });
});

describe('ownerListingActions', () => {
  const borrow = (state: IListingDto['state']): IListingDto =>
    ({
      id: 'l1',
      spaceID: 's1',
      assetID: 'a1',
      type: 'borrow',
      state,
      visibility: 'members',
    }) as IListingDto;

  const giveaway = (state: IListingDto['state']): IListingDto =>
    ({
      id: 'l2',
      spaceID: 's1',
      assetID: 'a2',
      type: 'giveaway',
      state,
      visibility: 'friends',
    }) as IListingDto;

  it('offers cancel while a borrow listing is open before handover', () => {
    expect(ownerListingActions(borrow('available'))).toEqual(['cancel']);
    expect(ownerListingActions(borrow('requested'))).toEqual(['cancel']);
    expect(ownerListingActions(borrow('approved'))).toEqual([
      'handover',
      'cancel',
    ]);
  });

  it('a borrowed listing offers return only — never cancel', () => {
    expect(ownerListingActions(borrow('borrowed'))).toEqual(['return']);
  });

  it('a closed listing offers nothing', () => {
    expect(ownerListingActions(borrow('closed'))).toEqual([]);
    expect(ownerListingActions(giveaway('closed'))).toEqual([]);
  });

  it('a claimed giveaway offers handover + cancel', () => {
    expect(ownerListingActions(giveaway('available'))).toEqual(['cancel']);
    expect(ownerListingActions(giveaway('claimed'))).toEqual([
      'handover',
      'cancel',
    ]);
  });
});
