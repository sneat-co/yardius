import { HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { Observable } from 'rxjs';
import { SneatApiService } from '@sneat/api';
import {
  IAcceptFriendshipInviteRequest,
  IAcceptFriendshipInviteResponse,
  ICreateFriendshipInviteRequest,
  ICreateFriendshipInviteResponse,
  IListFriendSpacesResponse,
  IRemoveFriendshipRequest,
  IYardiusFriendshipService,
} from '@sneat/extension-yardius-contract';

// Endpoints of the yardius backend friendship operations
// (github.com/sneat-co/yardius/backend/facade4yardius, friendship_*.go).
// The HTTP mount of the yardius Go module follows the standard
// `<module>/<operation>` convention.
export const createFriendshipInviteEndpoint = 'yardius/create_friendship_invite';
export const acceptFriendshipInviteEndpoint = 'yardius/accept_friendship_invite';
export const listFriendSpacesEndpoint = 'yardius/list_friend_spaces';
export const removeFriendshipEndpoint = 'yardius/remove_friendship';

/**
 * Concrete {@link IYardiusFriendshipService} bound to
 * `YARDIUS_FRIENDSHIP_SERVICE` by `provideYardiusInternal()`. Consumers must
 * inject the contract token, never this class.
 */
@Injectable()
export class YardiusFriendshipService implements IYardiusFriendshipService {
  private readonly sneatApiService = inject(SneatApiService);

  public createFriendshipInvite(
    request: ICreateFriendshipInviteRequest,
  ): Observable<ICreateFriendshipInviteResponse> {
    return this.sneatApiService.post(createFriendshipInviteEndpoint, request);
  }

  public acceptFriendshipInvite(
    request: IAcceptFriendshipInviteRequest,
  ): Observable<IAcceptFriendshipInviteResponse> {
    return this.sneatApiService.post(acceptFriendshipInviteEndpoint, request);
  }

  public listFriendSpaces(
    spaceID: string,
  ): Observable<IListFriendSpacesResponse> {
    return this.sneatApiService.get(
      listFriendSpacesEndpoint,
      new HttpParams({ fromObject: { spaceID } }),
    );
  }

  public removeFriendship(request: IRemoveFriendshipRequest): Observable<void> {
    return this.sneatApiService.post(removeFriendshipEndpoint, request);
  }
}
