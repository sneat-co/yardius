import { CommonModule } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { ActivatedRoute } from '@angular/router';
import {
  AlertController,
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
import { spacePageUrl } from '@sneat/space-components';
import { ISpaceContext } from '@sneat/space-models';
import {
  IListingActionRequest,
  IListingDto,
  IListingRequestActionRequest,
  IListingRequestDto,
  listingStateLabel,
  listingTypeLabel,
  listingVisibilityLabel,
  YARDIUS_LISTING_SERVICE,
} from '@sneat/extension-yardius-contract';
import {
  ownerListingActions,
  OwnerListingAction,
  pendingRequests,
  requesterLabel,
  requesterSpaceLabel,
  spaceContextFromRoute,
} from './listing-ui';

// Listing details screen (route: `listing/:id` under the space route).
//
// Flow (yardius/yardius-mvp#ac:publish-borrow-listing):
//   entry:  the publish form redirects here after a successful publish
//           (replaceUrl); the "our listings" list links here; a shared/deep
//           link lands here cold. Cold-deep-link safe: the listing is re-loaded
//           from the `:id` route param (router state is only a fast-path hint).
//   exits:  owner actions (approve/decline/handover/return/cancel) stay here and
//           refresh; back → the space's `our-listings`.
//
// For the owner this shows the listing state, each pending request (requester
// name + Space), and the owner action buttons wired against the listing service
// (REQ borrow-lifecycle / giveaway-lifecycle / owner-cancel). Task 12 exercises
// these against the live backend.
@Component({
  selector: 'yardius-listing-details-page',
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
          <ion-back-button [defaultHref]="listingsHref" />
        </ion-buttons>
        <ion-title>Listing</ion-title>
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
          <ion-label>Loading listing…</ion-label>
        </ion-item>
      } @else if ($listing(); as listing) {
        <ion-list>
          <ion-item>
            <ion-label>
              <h2>{{ typeLabel(listing) }}</h2>
              <p>Asset: <code>{{ listing.assetID }}</code></p>
              <p>Visibility: {{ visibilityLabel(listing) }}</p>
            </ion-label>
            <ion-badge slot="end" [color]="stateColor(listing)">
              {{ stateLabel(listing) }}
            </ion-badge>
          </ion-item>
        </ion-list>

        <ion-list>
          <ion-list-header>
            <ion-label>Pending requests</ion-label>
          </ion-list-header>
          @if (!$pending().length) {
            <ion-item>
              <ion-label class="ion-text-wrap">
                <ion-note>No pending requests.</ion-note>
              </ion-label>
            </ion-item>
          } @else {
            @for (request of $pending(); track request.id) {
              <ion-item>
                <ion-label class="ion-text-wrap">
                  <h3>{{ requester(request) }}</h3>
                  <p>{{ requesterSpace(request) }}</p>
                </ion-label>
                <ion-button
                  slot="end"
                  size="small"
                  [disabled]="!!$busy()"
                  (click)="approve(request)"
                >
                  Approve
                </ion-button>
                <ion-button
                  slot="end"
                  size="small"
                  fill="outline"
                  color="medium"
                  [disabled]="!!$busy()"
                  (click)="decline(request)"
                >
                  Decline
                </ion-button>
              </ion-item>
            }
          }
        </ion-list>

        @if ($ownerActions().length) {
          <ion-list>
            <ion-list-header>
              <ion-label>Owner actions</ion-label>
            </ion-list-header>
            <ion-item lines="none">
              @if (hasAction('handover')) {
                <ion-button
                  [disabled]="!!$busy()"
                  (click)="confirmHandover()"
                >
                  Confirm handover
                </ion-button>
              }
              @if (hasAction('return')) {
                <ion-button [disabled]="!!$busy()" (click)="confirmReturn()">
                  Confirm return
                </ion-button>
              }
              @if (hasAction('cancel')) {
                <ion-button
                  fill="outline"
                  color="danger"
                  [disabled]="!!$busy()"
                  (click)="confirmCancel()"
                >
                  Cancel listing
                </ion-button>
              }
            </ion-item>
          </ion-list>
        }

        @if ($busy()) {
          <ion-item lines="none">
            <ion-spinner name="dots" slot="start" />
            <ion-label>Working…</ion-label>
          </ion-item>
        }
      } @else {
        <ion-item>
          <ion-label class="ion-text-wrap">
            This listing is not available. It may be closed or not visible to
            you.
          </ion-label>
        </ion-item>
      }
    </ion-content>
  `,
})
export class YardiusListingDetailsPageComponent implements OnInit {
  private readonly route = inject(ActivatedRoute);
  private readonly listingService = inject(YARDIUS_LISTING_SERVICE);
  private readonly alertController = inject(AlertController);

  protected readonly $loading = signal(true);
  protected readonly $listing = signal<IListingDto | undefined>(undefined);
  protected readonly $requests = signal<readonly IListingRequestDto[]>([]);
  protected readonly $error = signal('');
  /** Non-empty while an owner action is in flight (blocks double-submit). */
  protected readonly $busy = signal('');

  protected space?: ISpaceContext;
  protected listingID = '';

  protected readonly $pending = computed(() => pendingRequests(this.$requests()));

  protected readonly $ownerActions = computed<readonly OwnerListingAction[]>(
    () => {
      const listing = this.$listing();
      return listing ? ownerListingActions(listing) : [];
    },
  );

  protected get listingsHref(): string {
    return spacePageUrl(this.space, 'our-listings') || '/';
  }

  ngOnInit(): void {
    this.space = spaceContextFromRoute(this.route);
    this.listingID = this.route.snapshot.paramMap.get('id') || '';
    this.load();
  }

  protected typeLabel(listing: IListingDto): string {
    return listingTypeLabel(listing.type);
  }

  protected stateLabel(listing: IListingDto): string {
    return listingStateLabel(listing.state);
  }

  protected visibilityLabel(listing: IListingDto): string {
    return listingVisibilityLabel(listing.visibility);
  }

  protected stateColor(listing: IListingDto): string {
    return listing.state === 'closed' ? 'medium' : 'success';
  }

  protected requester(request: IListingRequestDto): string {
    return requesterLabel(request);
  }

  protected requesterSpace(request: IListingRequestDto): string {
    return requesterSpaceLabel(request);
  }

  protected hasAction(action: OwnerListingAction): boolean {
    return this.$ownerActions().includes(action);
  }

  protected load(): void {
    const space = this.space;
    if (!space || !this.listingID) {
      this.$loading.set(false);
      this.$error.set('No listing in URL — open this page from a listing.');
      return;
    }
    this.$loading.set(true);
    this.$error.set('');
    this.listingService.getListing(space.id, this.listingID).subscribe({
      next: (result) => {
        this.$listing.set(result.listing);
        this.$requests.set(result.requests ?? []);
        this.$loading.set(false);
      },
      error: () => {
        this.$error.set('Failed to load the listing.');
        this.$loading.set(false);
      },
    });
  }

  private get actionRequest(): IListingActionRequest | undefined {
    return this.space
      ? { spaceID: this.space.id, listingID: this.listingID }
      : undefined;
  }

  protected approve(request: IListingRequestDto): void {
    const base = this.actionRequest;
    if (!base || this.$busy()) {
      return;
    }
    const req: IListingRequestActionRequest = {
      ...base,
      requestID: request.id,
    };
    this.$busy.set(request.id);
    this.$error.set('');
    this.listingService.approveRequest(req).subscribe({
      next: () => this.reloadAfterAction(),
      error: () => this.failAction('Failed to approve the request.'),
    });
  }

  protected decline(request: IListingRequestDto): void {
    const base = this.actionRequest;
    if (!base || this.$busy()) {
      return;
    }
    const req: IListingRequestActionRequest = {
      ...base,
      requestID: request.id,
    };
    this.$busy.set(request.id);
    this.$error.set('');
    this.listingService.declineRequest(req).subscribe({
      next: () => this.reloadAfterAction(),
      error: () => this.failAction('Failed to decline the request.'),
    });
  }

  protected confirmHandover(): void {
    const base = this.actionRequest;
    if (!base || this.$busy()) {
      return;
    }
    this.$busy.set('handover');
    this.$error.set('');
    this.listingService.confirmHandover(base).subscribe({
      next: () => this.reloadAfterAction(),
      error: () => this.failAction('Failed to confirm handover.'),
    });
  }

  protected confirmReturn(): void {
    const base = this.actionRequest;
    if (!base || this.$busy()) {
      return;
    }
    this.$busy.set('return');
    this.$error.set('');
    this.listingService.confirmReturn(base).subscribe({
      next: () => this.reloadAfterAction(),
      error: () => this.failAction('Failed to confirm return.'),
    });
  }

  protected async confirmCancel(): Promise<void> {
    const base = this.actionRequest;
    if (!base || this.$busy()) {
      return;
    }
    const alert = await this.alertController.create({
      header: 'Cancel listing?',
      message:
        'Cancelling closes this listing and declines any pending requests. This cannot be undone.',
      buttons: [
        { text: 'Keep listing', role: 'cancel' },
        {
          text: 'Cancel listing',
          role: 'destructive',
          handler: () => this.cancel(base),
        },
      ],
    });
    await alert.present();
  }

  private cancel(base: IListingActionRequest): void {
    this.$busy.set('cancel');
    this.$error.set('');
    this.listingService.cancelListing(base).subscribe({
      next: () => this.reloadAfterAction(),
      error: () => this.failAction('Failed to cancel the listing.'),
    });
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
