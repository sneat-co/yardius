import {
  allowedListingVisibilities,
  DEFAULT_LISTING_VISIBILITY,
  isListingVisibilityAllowed,
  isOpenListingState,
  LISTING_VISIBILITY_CEILING,
  listingRequestStatusLabel,
  listingStateLabel,
  listingTypeLabel,
  listingVisibilityLabel,
  YARDIUS_LISTING_SERVICE,
} from './listing';

describe('listing-visibility ceiling', () => {
  it('defaults to members', () => {
    expect(DEFAULT_LISTING_VISIBILITY).toBe('members');
  });

  it('a private asset permits only a private listing', () => {
    expect(allowedListingVisibilities('private')).toEqual(['private']);
    expect(isListingVisibilityAllowed('private', 'members')).toBe(false);
    expect(isListingVisibilityAllowed('private', 'friends')).toBe(false);
  });

  it('a family asset permits private + members but not friends', () => {
    expect(allowedListingVisibilities('family')).toEqual([
      'private',
      'members',
    ]);
    expect(isListingVisibilityAllowed('family', 'members')).toBe(true);
    expect(isListingVisibilityAllowed('family', 'friends')).toBe(false);
  });

  it('a specific_space asset is capped at private (MVP simplification)', () => {
    expect(allowedListingVisibilities('specific_space')).toEqual(['private']);
  });

  it('friends / friends_of_friends / public assets permit all three', () => {
    for (const v of ['friends', 'friends_of_friends', 'public'] as const) {
      expect(allowedListingVisibilities(v)).toEqual([
        'private',
        'members',
        'friends',
      ]);
      expect(isListingVisibilityAllowed(v, 'friends')).toBe(true);
    }
  });

  it('covers every Assetus visibility', () => {
    expect(Object.keys(LISTING_VISIBILITY_CEILING).sort()).toEqual(
      [
        'family',
        'friends',
        'friends_of_friends',
        'private',
        'public',
        'specific_space',
      ].sort(),
    );
  });
});

describe('listing state helpers', () => {
  it('isOpenListingState is true for every non-closed state', () => {
    expect(isOpenListingState('available')).toBe(true);
    expect(isOpenListingState('borrowed')).toBe(true);
    expect(isOpenListingState('claimed')).toBe(true);
    expect(isOpenListingState('closed')).toBe(false);
  });

  it('labels states title-cased', () => {
    expect(listingStateLabel('available')).toBe('Available');
    expect(listingStateLabel('transferred')).toBe('Transferred');
  });

  it('labels request/claim statuses title-cased', () => {
    expect(listingRequestStatusLabel('pending')).toBe('Pending');
    expect(listingRequestStatusLabel('withdrawn')).toBe('Withdrawn');
  });
});

describe('listing display labels', () => {
  it('labels the listing type', () => {
    expect(listingTypeLabel('borrow')).toBe('Borrow');
    expect(listingTypeLabel('giveaway')).toBe('Give away');
  });

  it('labels the listing visibility with spec display names', () => {
    expect(listingVisibilityLabel('private')).toBe('Private');
    expect(listingVisibilityLabel('members')).toBe('Members');
    expect(listingVisibilityLabel('friends')).toBe('Friends');
  });
});

describe('YARDIUS_LISTING_SERVICE', () => {
  it('is a stable injection token', () => {
    expect(YARDIUS_LISTING_SERVICE.toString()).toContain(
      'YardiusListingService',
    );
  });
});
