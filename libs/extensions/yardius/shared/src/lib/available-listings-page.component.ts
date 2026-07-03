import { CommonModule } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { ActivatedRoute } from '@angular/router';
import { forkJoin } from 'rxjs';
import {
  IonBackButton,
  IonBadge,
  IonButton,
  IonButtons,
  IonContent,
  IonHeader,
  IonItem,
  IonLabel,
  IonList,
  IonListHeader,
  IonNote,
  IonSpinner,
  IonTitle,
  IonToolbar,
} from '@ionic/angular/standalone';
import { ISpaceContext } from '@sneat/space-models';
import {
  IAvailableListingDto,
  IMyRequestDto,
  listingStateLabel,
  listingTypeLabel,
  YARDIUS_LISTING_SERVICE,
} from '@sneat/extension-yardius-contract';
import {
  groupAvailableListingsBySpace,
  IAvailableListingGroup,
  indexPendingMyRequests,
  myRequestKey,
  spaceContextFromRoute,
  viewerListingAction,
  viewerListingActionLabel,
  ViewerListingAction,
} from './viewer-listing-ui';

// "Available from your friends and spaces" screen (route: `available-listings`
// under the space route) — the viewer-side discovery + request/claim screen
// (yardius/yardius-mvp#ac:borrow-full-loop, frontend half).
//
// Flow:
//   entry:  the host app's space page links here ("Available listings"),
//           the same way it links to `our-listings`/`friends`.
//   exits:  Request to borrow / Claim / Withdraw all stay here and refresh
//           (no navigation — the action is the point of this screen);
//           back → the space page.
//
// The acting Space (the requester/claimant `spaceID` every action needs) is
// the CURRENT route's Space — same convention as every other space-scoped
// screen in this lib. `getAvailableListings()` itself is not Space-scoped
// (it returns everything visible to the caller across every member Space and
// friend edge), so the listing set is identical regardless of which of the
// viewer's own Spaces the page was opened from; only the acting Space for
// Request/Claim/Withdraw changes.
@Component({
  selector: 'yardius-available-listings-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    CommonModule,
    IonBackButton,
    IonBadge,
    IonButton,
    IonButtons,
    IonContent,
    IonHeader,
    IonItem,
    IonLabel,
    IonList,
    IonListHeader,
    IonNote,
    IonSpinner,
    IonTitle,
    IonToolbar,
  ],
  template: `
    <ion-header>
      <ion-toolbar>
        <ion-buttons slot="start">
          <ion-back-button defaultHref="/" />
        </ion-buttons>
        <ion-title>Available listings</ion-title>
      </ion-toolbar>
    </ion-header>
    <ion-content>
      @if ($error(); as error) {
        <ion-item color="danger">
          <ion-label class="ion-text-wrap">{{ error }}</ion-label>
        </ion-item>
      }
      @if ($loading()) {
        <ion-item>
          <ion-spinner name="dots" />
          <ion-label>Loading available listings…</ion-label>
        </ion-item>
      } @else if (!$groups().length) {
        <ion-item>
          <ion-label class="ion-text-wrap">
            <p>Nothing available right now.</p>
            <p>
              Nothing is open to borrow or claim yet — check back once your
              friend spaces publish a listing.
            </p>
          </ion-label>
        </ion-item>
      } @else {
        @for (group of $groups(); track group.spaceID) {
          <ion-list>
            <ion-list-header>
              <ion-label>{{ group.spaceTitle }}</ion-label>
              <ion-note>{{ group.source === 'friend' ? 'Friend' : 'Your space' }}</ion-note>
            </ion-list-header>
            @for (listing of group.listings; track listing.listingID) {
              <ion-item>
                <ion-label>
                  <h2>{{ typeLabel(listing) }}</h2>
                  <p>Asset: <code>{{ listing.assetID }}</code></p>
                </ion-label>
                <ion-badge slot="end" color="medium">{{ stateLabel(listing) }}</ion-badge>
                @if (action(listing); as act) {
                  <ion-button
                    slot="end"
                    size="small"
                    [fill]="act === 'withdraw' ? 'outline' : 'solid'"
                    [color]="act === 'withdraw' ? 'medium' : 'primary'"
                    [disabled]="!!$busy()"
                    (click)="onAction(listing, act)"
                  >
                    @if ($busy() === key(listing)) {
                      <ion-spinner name="dots" />
                    } @else {
                      {{ actionLabel(act) }}
                    }
                  </ion-button>
                }
              </ion-item>
            }
          </ion-list>
        }
      }
    </ion-content>
  `,
})
export class YardiusAvailableListingsPageComponent implements OnInit {
  private readonly route = inject(ActivatedRoute);
  private readonly listingService = inject(YARDIUS_LISTING_SERVICE);

  protected readonly $loading = signal(true);
  protected readonly $groups = signal<readonly IAvailableListingGroup[]>([]);
  protected readonly $myPending = signal<ReadonlyMap<string, IMyRequestDto>>(
    new Map(),
  );
  protected readonly $error = signal('');
  /** The listing key (`ownerSpaceID:listingID`) with an action in flight — blocks double-submit. */
  protected readonly $busy = signal('');

  protected space?: ISpaceContext;

  ngOnInit(): void {
    this.space = spaceContextFromRoute(this.route);
    this.load();
  }

  protected typeLabel(listing: IAvailableListingDto): string {
    return listingTypeLabel(listing.type);
  }

  protected stateLabel(listing: IAvailableListingDto): string {
    return listingStateLabel(listing.state);
  }

  protected key(listing: IAvailableListingDto): string {
    return myRequestKey(listing.spaceID, listing.listingID);
  }

  protected action(
    listing: IAvailableListingDto,
  ): ViewerListingAction | undefined {
    return viewerListingAction(listing, this.$myPending().get(this.key(listing)));
  }

  protected actionLabel(action: ViewerListingAction): string {
    return viewerListingActionLabel(action);
  }

  protected load(): void {
    const space = this.space;
    if (!space) {
      this.$loading.set(false);
      this.$error.set('No space in URL — open this page from a space.');
      return;
    }
    this.$loading.set(true);
    this.$error.set('');
    forkJoin({
      available: this.listingService.getAvailableListings(),
      mine: this.listingService.getMyRequests(),
    }).subscribe({
      next: ({ available, mine }) => {
        this.$groups.set(groupAvailableListingsBySpace(available.listings));
        this.$myPending.set(indexPendingMyRequests(mine.requests));
        this.$loading.set(false);
      },
      error: () => {
        this.$error.set('Failed to load available listings.');
        this.$loading.set(false);
      },
    });
  }

  protected onAction(
    listing: IAvailableListingDto,
    action: ViewerListingAction,
  ): void {
    const space = this.space;
    if (!space || this.$busy()) {
      return;
    }
    const key = this.key(listing);
    this.$busy.set(key);
    this.$error.set('');
    switch (action) {
      case 'request':
        this.listingService
          .requestToBorrow({
            spaceID: space.id,
            ownerSpaceID: listing.spaceID,
            listingID: listing.listingID,
          })
          .subscribe({
            next: () => this.reloadAfterAction(),
            error: () => this.failAction('Failed to request this listing.'),
          });
        return;
      case 'claim':
        this.listingService
          .claimListing({
            spaceID: space.id,
            ownerSpaceID: listing.spaceID,
            listingID: listing.listingID,
          })
          .subscribe({
            next: () => this.reloadAfterAction(),
            error: () => this.failAction('Failed to claim this listing.'),
          });
        return;
      case 'withdraw': {
        const myRequest = this.$myPending().get(key);
        if (!myRequest) {
          this.failAction('Failed to withdraw — your request was not found.');
          return;
        }
        this.listingService
          .withdrawRequest({
            spaceID: space.id,
            ownerSpaceID: listing.spaceID,
            listingID: listing.listingID,
            requestID: myRequest.id,
          })
          .subscribe({
            next: () => this.reloadAfterAction(),
            error: () => this.failAction('Failed to withdraw your request.'),
          });
        return;
      }
    }
  }

  private reloadAfterAction(): void {
    this.$busy.set('');
    this.load();
  }

  private failAction(message: string): void {
    this.$busy.set('');
    this.$error.set(message);
  }
}
