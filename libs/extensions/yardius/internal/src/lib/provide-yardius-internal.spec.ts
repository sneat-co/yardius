import { provideYardiusInternal } from './provide-yardius-internal';

describe('provideYardiusInternal', () => {
  it('returns an empty provider array until the contract exports tokens', () => {
    expect(provideYardiusInternal()).toEqual([]);
  });
});
