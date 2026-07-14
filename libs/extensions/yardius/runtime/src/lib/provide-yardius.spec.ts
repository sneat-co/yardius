import {
  YARDIUS_FRIENDSHIP_SERVICE,
  YARDIUS_LISTING_SERVICE,
} from '@sneat/extension-yardius-contract';
import { provideYardius } from './provide-yardius';
import { YardiusFriendshipService } from './yardius-friendship.service';
import { YardiusListingService } from './yardius-listing.service';

describe('provideYardius', () => {
  it('binds the friendship contract token to the concrete service', () => {
    const providers = provideYardius();
    expect(providers).toContain(YardiusFriendshipService);
    expect(providers).toContainEqual({
      provide: YARDIUS_FRIENDSHIP_SERVICE,
      useExisting: YardiusFriendshipService,
    });
  });

  it('binds the listing contract token to the concrete service', () => {
    const providers = provideYardius();
    expect(providers).toContain(YardiusListingService);
    expect(providers).toContainEqual({
      provide: YARDIUS_LISTING_SERVICE,
      useExisting: YardiusListingService,
    });
  });
});
