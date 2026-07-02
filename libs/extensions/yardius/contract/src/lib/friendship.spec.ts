import {
  BEFRIEND_SPACE_PAGE_PATH,
  friendshipInvitePath,
  YARDIUS_FRIENDSHIP_SERVICE,
} from './friendship';

describe('friendshipInvitePath', () => {
  it('composes the accept-screen path with invite id & pin', () => {
    expect(friendshipInvitePath('abc123', '1234')).toBe(
      'befriend?id=abc123&pin=1234',
    );
  });

  it('URL-encodes the invite id and pin', () => {
    expect(friendshipInvitePath('a&b', 'p n')).toBe(
      'befriend?id=a%26b&pin=p+n',
    );
  });

  it('starts with the befriend page path', () => {
    expect(friendshipInvitePath('x', 'y').split('?')[0]).toBe(
      BEFRIEND_SPACE_PAGE_PATH,
    );
  });
});

describe('YARDIUS_FRIENDSHIP_SERVICE', () => {
  it('is a stable injection token', () => {
    expect(YARDIUS_FRIENDSHIP_SERVICE.toString()).toContain(
      'YardiusFriendshipService',
    );
  });
});
