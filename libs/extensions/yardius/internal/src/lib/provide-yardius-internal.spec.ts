import { YARDIUS_FRIENDSHIP_SERVICE } from '@sneat/extension-yardius-contract';
import { provideYardiusInternal } from './provide-yardius-internal';
import { YardiusFriendshipService } from './yardius-friendship.service';

describe('provideYardiusInternal', () => {
  it('binds the friendship contract token to the concrete service', () => {
    const providers = provideYardiusInternal();
    expect(providers).toContain(YardiusFriendshipService);
    expect(providers).toContainEqual({
      provide: YARDIUS_FRIENDSHIP_SERVICE,
      useExisting: YardiusFriendshipService,
    });
  });
});
