import { IUserRecord } from '@sneat/auth-models';
import {
  familySpaceOptions,
  friendSpaceLabel,
  friendshipInviteLink,
} from './friendship-ui';

describe('friendSpaceLabel', () => {
  it('prefers the friend space title', () => {
    expect(friendSpaceLabel({ id: 'space1', roles: ['friend'], title: 'The Smiths' })).toBe(
      'The Smiths',
    );
  });

  it('falls back to the space ID when the title is empty (family spaces)', () => {
    expect(friendSpaceLabel({ id: 'space1', roles: ['friend'] })).toBe('space1');
    expect(friendSpaceLabel({ id: 'space1', roles: ['friend'], title: '  ' })).toBe(
      'space1',
    );
  });
});

describe('familySpaceOptions', () => {
  const user: IUserRecord = {
    title: 'Test user',
    spaces: {
      fam1: {
        title: 'Family A',
        type: 'family',
        roles: ['member', 'adult'],
        userContactID: 'c1',
      },
      fam2: {
        title: '',
        type: 'family',
        roles: ['member'],
        userContactID: 'c2',
      },
      work1: {
        title: 'Acme',
        type: 'company',
        roles: ['member', 'adult'],
        userContactID: 'c3',
      },
    },
  } as IUserRecord;

  it('returns only family spaces, with the adult flag', () => {
    const options = familySpaceOptions(user);
    expect(options.map((o) => o.id).sort()).toEqual(['fam1', 'fam2']);
    expect(options.find((o) => o.id === 'fam1')?.isAdult).toBe(true);
    expect(options.find((o) => o.id === 'fam2')?.isAdult).toBe(false);
  });

  it('labels untitled family spaces as "Family"', () => {
    const options = familySpaceOptions(user);
    expect(options.find((o) => o.id === 'fam2')?.title).toBe('Family');
  });

  it('is empty without a user record', () => {
    expect(familySpaceOptions(undefined)).toEqual([]);
    expect(familySpaceOptions(null)).toEqual([]);
    expect(familySpaceOptions({ title: 'no spaces' } as IUserRecord)).toEqual([]);
  });
});

describe('friendshipInviteLink', () => {
  it('prepends the app origin to the accept-screen path', () => {
    expect(friendshipInviteLink('https://sneat.app', 'inv1', '1234')).toBe(
      'https://sneat.app/befriend?id=inv1&pin=1234',
    );
  });

  it('tolerates a trailing slash in the origin', () => {
    expect(friendshipInviteLink('https://sneat.app/', 'inv1', '1234')).toBe(
      'https://sneat.app/befriend?id=inv1&pin=1234',
    );
  });
});
