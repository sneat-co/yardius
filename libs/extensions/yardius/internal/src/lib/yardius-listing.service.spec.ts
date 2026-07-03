import { HttpParams } from '@angular/common/http';
import { Injector, runInInjectionContext } from '@angular/core';
import { of } from 'rxjs';
import { SneatApiService } from '@sneat/api';
import {
  approveRequestEndpoint,
  cancelListingEndpoint,
  claimListingEndpoint,
  confirmHandoverEndpoint,
  confirmReturnEndpoint,
  declineRequestEndpoint,
  getListingEndpoint,
  getMyRequestsEndpoint,
  getOurListingsEndpoint,
  publishListingEndpoint,
  requestToBorrowEndpoint,
  withdrawRequestEndpoint,
  YardiusListingService,
} from './yardius-listing.service';

describe('YardiusListingService', () => {
  let api: { post: ReturnType<typeof vi.fn>; get: ReturnType<typeof vi.fn> };
  let service: YardiusListingService;

  beforeEach(() => {
    api = { post: vi.fn(() => of({})), get: vi.fn(() => of({})) };
    const injector = Injector.create({
      providers: [{ provide: SneatApiService, useValue: api }],
    });
    service = runInInjectionContext(
      injector,
      () => new YardiusListingService(),
    );
  });

  it('publishListing POSTs to the publish endpoint', () => {
    const request = {
      spaceID: 's1',
      assetID: 'a1',
      type: 'borrow' as const,
      visibility: 'members' as const,
    };
    service.publishListing(request).subscribe();
    expect(api.post).toHaveBeenCalledWith(publishListingEndpoint, request);
  });

  it('cancelListing POSTs to the cancel endpoint', () => {
    const request = { spaceID: 's1', listingID: 'l1' };
    service.cancelListing(request).subscribe();
    expect(api.post).toHaveBeenCalledWith(cancelListingEndpoint, request);
  });

  it('approve/decline POST the request-action to their endpoints', () => {
    const request = { spaceID: 's1', listingID: 'l1', requestID: 'r1' };
    service.approveRequest(request).subscribe();
    expect(api.post).toHaveBeenCalledWith(approveRequestEndpoint, request);
    service.declineRequest(request).subscribe();
    expect(api.post).toHaveBeenCalledWith(declineRequestEndpoint, request);
  });

  it('confirmHandover / confirmReturn POST to their endpoints', () => {
    const request = { spaceID: 's1', listingID: 'l1' };
    service.confirmHandover(request).subscribe();
    expect(api.post).toHaveBeenCalledWith(confirmHandoverEndpoint, request);
    service.confirmReturn(request).subscribe();
    expect(api.post).toHaveBeenCalledWith(confirmReturnEndpoint, request);
  });

  it('getOurListings GETs with the spaceID param and unwraps listings', () => {
    api.get = vi.fn(() => of({ listings: [{ id: 'l1' }] }));
    const injector = Injector.create({
      providers: [{ provide: SneatApiService, useValue: api }],
    });
    service = runInInjectionContext(
      injector,
      () => new YardiusListingService(),
    );
    let result: readonly { id: string }[] | undefined;
    service.getOurListings('s1').subscribe((r) => (result = r as never));
    expect(api.get).toHaveBeenCalledWith(
      getOurListingsEndpoint,
      expect.anything(),
    );
    const params = api.get.mock.calls[0][1] as HttpParams;
    expect(params.get('spaceID')).toBe('s1');
    expect(result).toEqual([{ id: 'l1' }]);
  });

  it('getListing GETs with spaceID + listingID params', () => {
    service.getListing('s1', 'l1').subscribe();
    expect(api.get).toHaveBeenCalledWith(
      getListingEndpoint,
      expect.anything(),
    );
    const params = api.get.mock.calls[0][1] as HttpParams;
    expect(params.get('spaceID')).toBe('s1');
    expect(params.get('listingID')).toBe('l1');
  });

  it('requestToBorrow / withdrawRequest POST to their endpoints', () => {
    const request = { spaceID: 's1', ownerSpaceID: 's2', listingID: 'l1' };
    service.requestToBorrow(request).subscribe();
    expect(api.post).toHaveBeenCalledWith(requestToBorrowEndpoint, request);
    const withdraw = { ...request, requestID: 'r1' };
    service.withdrawRequest(withdraw).subscribe();
    expect(api.post).toHaveBeenCalledWith(withdrawRequestEndpoint, withdraw);
  });

  it('claimListing POSTs to the claim endpoint', () => {
    const request = { spaceID: 's1', ownerSpaceID: 's2', listingID: 'l1' };
    service.claimListing(request).subscribe();
    expect(api.post).toHaveBeenCalledWith(claimListingEndpoint, request);
  });

  it('getMyRequests GETs the my-requests endpoint', () => {
    service.getMyRequests().subscribe();
    expect(api.get).toHaveBeenCalledWith(getMyRequestsEndpoint);
  });
});
