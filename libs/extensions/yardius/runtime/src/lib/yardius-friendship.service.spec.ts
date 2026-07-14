import { HttpParams } from '@angular/common/http';
import { of } from 'rxjs';
import {
  acceptFriendshipInviteEndpoint,
  createFriendshipInviteEndpoint,
  listFriendSpacesEndpoint,
  removeFriendshipEndpoint,
  YardiusFriendshipService,
} from './yardius-friendship.service';

describe('YardiusFriendshipService', () => {
  let api: { post: ReturnType<typeof vi.fn>; get: ReturnType<typeof vi.fn> };
  let service: YardiusFriendshipService;

  beforeEach(() => {
    api = { post: vi.fn(() => of({})), get: vi.fn(() => of({})) };
    service = Object.create(
      YardiusFriendshipService.prototype,
    ) as YardiusFriendshipService;
    Object.defineProperty(service, 'sneatApiService', { value: api });
  });

  it('createFriendshipInvite POSTs the request to the create endpoint', () => {
    const request = { spaceID: 'space1' };
    service.createFriendshipInvite(request).subscribe();
    expect(api.post).toHaveBeenCalledWith(
      createFriendshipInviteEndpoint,
      request,
    );
  });

  it('acceptFriendshipInvite POSTs the claim to the accept endpoint', () => {
    const request = { inviteID: 'inv1', pin: '1234', toSpaceID: 'space2' };
    service.acceptFriendshipInvite(request).subscribe();
    expect(api.post).toHaveBeenCalledWith(
      acceptFriendshipInviteEndpoint,
      request,
    );
  });

  it('listFriendSpaces GETs with the spaceID param', () => {
    service.listFriendSpaces('space1').subscribe();
    expect(api.get).toHaveBeenCalledWith(
      listFriendSpacesEndpoint,
      expect.anything(),
    );
    const params = api.get.mock.calls[0][1] as HttpParams;
    expect(params.get('spaceID')).toBe('space1');
  });

  it('removeFriendship POSTs the request to the remove endpoint', () => {
    const request = { spaceID: 'space1', friendSpaceID: 'space2' };
    service.removeFriendship(request).subscribe();
    expect(api.post).toHaveBeenCalledWith(removeFriendshipEndpoint, request);
  });
});
