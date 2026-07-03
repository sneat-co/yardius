import { HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { SneatApiService } from '@sneat/api';
import {
  IApproveRequestResponse,
  IGetListingResult,
  IGetListingsResponse,
  IGetMyRequestsResponse,
  IListingActionRequest,
  IListingActionResponse,
  IListingDto,
  IListingRequestActionRequest,
  IPublishListingRequest,
  IRequestToBorrowRequest,
  IWithdrawRequestRequest,
  IYardiusListingService,
} from '@sneat/extension-yardius-contract';

// Endpoints of the yardius backend listing operations
// (github.com/sneat-co/yardius/backend/facade4yardius, *_listing.go,
// *_request.go, confirm_*.go). The HTTP mount of the yardius Go module follows
// the standard `<module>/<operation>` convention (same as friendship_*.go).
export const publishListingEndpoint = 'yardius/publish_listing';
export const cancelListingEndpoint = 'yardius/cancel_listing';
export const requestToBorrowEndpoint = 'yardius/request_to_borrow';
export const claimListingEndpoint = 'yardius/claim_listing';
export const withdrawRequestEndpoint = 'yardius/withdraw_request';
export const approveRequestEndpoint = 'yardius/approve_request';
export const declineRequestEndpoint = 'yardius/decline_request';
export const confirmHandoverEndpoint = 'yardius/confirm_handover';
export const confirmReturnEndpoint = 'yardius/confirm_return';
export const getAvailableListingsEndpoint = 'yardius/get_available_listings';
export const getOurListingsEndpoint = 'yardius/get_our_listings';
export const getListingEndpoint = 'yardius/get_listing';
export const getMyRequestsEndpoint = 'yardius/get_my_requests';

/**
 * Concrete {@link IYardiusListingService} bound to
 * `YARDIUS_LISTING_SERVICE` by `provideYardiusInternal()`. Consumers must
 * inject the contract token, never this class.
 *
 * Mirrors `YardiusFriendshipService`: every method is a thin POST/GET over the
 * yardius Go facades. The owner-side actions (publish/cancel/approve/decline/
 * handover/return) are wired here against the contract; some of their live
 * backends land in sibling tasks and are exercised end-to-end by Task 12.
 *
 * The viewer-side actions (requestToBorrow/claimListing/withdrawRequest) have
 * live Go facades (facade4yardius.RequestToBorrow/ClaimListing/WithdrawRequest)
 * as of Task 12. `getMyRequests` does not yet — see its contract doc comment.
 */
@Injectable()
export class YardiusListingService implements IYardiusListingService {
  private readonly sneatApiService = inject(SneatApiService);

  public publishListing(
    request: IPublishListingRequest,
  ): Observable<IListingActionResponse> {
    return this.sneatApiService.post(publishListingEndpoint, request);
  }

  public cancelListing(
    request: IListingActionRequest,
  ): Observable<IListingActionResponse> {
    return this.sneatApiService.post(cancelListingEndpoint, request);
  }

  public requestToBorrow(
    request: IRequestToBorrowRequest,
  ): Observable<IListingActionResponse> {
    return this.sneatApiService.post(requestToBorrowEndpoint, request);
  }

  public claimListing(
    request: IRequestToBorrowRequest,
  ): Observable<IListingActionResponse> {
    return this.sneatApiService.post(claimListingEndpoint, request);
  }

  public withdrawRequest(
    request: IWithdrawRequestRequest,
  ): Observable<IListingActionResponse> {
    return this.sneatApiService.post(withdrawRequestEndpoint, request);
  }

  public approveRequest(
    request: IListingRequestActionRequest,
  ): Observable<IApproveRequestResponse> {
    return this.sneatApiService.post(approveRequestEndpoint, request);
  }

  public declineRequest(
    request: IListingRequestActionRequest,
  ): Observable<IListingActionResponse> {
    return this.sneatApiService.post(declineRequestEndpoint, request);
  }

  public confirmHandover(
    request: IListingActionRequest,
  ): Observable<IListingActionResponse> {
    return this.sneatApiService.post(confirmHandoverEndpoint, request);
  }

  public confirmReturn(
    request: IListingActionRequest,
  ): Observable<IListingActionResponse> {
    return this.sneatApiService.post(confirmReturnEndpoint, request);
  }

  public getAvailableListings(): Observable<IGetListingsResponse> {
    return this.sneatApiService.get(getAvailableListingsEndpoint);
  }

  public getOurListings(spaceID: string): Observable<readonly IListingDto[]> {
    return this.sneatApiService
      .get<{ listings?: readonly IListingDto[] }>(
        getOurListingsEndpoint,
        new HttpParams({ fromObject: { spaceID } }),
      )
      .pipe(map((response) => response.listings ?? []));
  }

  public getListing(
    spaceID: string,
    listingID: string,
  ): Observable<IGetListingResult> {
    return this.sneatApiService.get(
      getListingEndpoint,
      new HttpParams({ fromObject: { spaceID, listingID } }),
    );
  }

  public getMyRequests(): Observable<IGetMyRequestsResponse> {
    return this.sneatApiService.get(getMyRequestsEndpoint);
  }
}
