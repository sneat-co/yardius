import { CommonModule } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { ActivatedRoute } from '@angular/router';
import {
  IonBackButton,
  IonBadge,
  IonButtons,
  IonContent,
  IonHeader,
  IonItem,
  IonLabel,
  IonList,
  IonSpinner,
  IonTitle,
  IonToolbar,
} from '@ionic/angular/standalone';
import { ISpaceContext } from '@sneat/space-models';
import { SpaceNavService } from '@sneat/space-services';
import {
  IListingDto,
  listingStateLabel,
  listingTypeLabel,
  YARDIUS_LISTING_SERVICE,
} from '@sneat/extension-yardius-contract';
import { spaceContextFromRoute } from './listing-ui';

// "Our listings" screen (route: `our-listings` under the space route): the
// owning Space's own listings with their state, each linking into its details.
//
// Flow (yardius/yardius-mvp#ac:publish-borrow-listing):
//   entry:  the host app's space page links here ("Our listings"); the publish
//           form's created-listing details redirect sits one level deeper.
//   exits:  tap a listing → its `listing/:id` details;
//           back → the space page.
@Component({
  selector: 'yardius-our-listings-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    CommonModule,
    IonBackButton,
    IonBadge,
    IonButtons,
    IonContent,
    IonHeader,
    IonItem,
    IonLabel,
    IonList,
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
        <ion-title>Our listings</ion-title>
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
          <ion-label>Loading listings…</ion-label>
        </ion-item>
      } @else if (!$listings().length) {
        <ion-item>
          <ion-label class="ion-text-wrap">
            <p>No listings yet.</p>
            <p>
              Open an asset in Assetus and publish it to lend or give it away.
            </p>
          </ion-label>
        </ion-item>
      } @else {
        <ion-list>
          @for (listing of $listings(); track listing.id) {
            <ion-item button (click)="openListing(listing)">
              <ion-label>
                <h2>{{ typeLabel(listing) }}</h2>
                <p>Asset: <code>{{ listing.assetID }}</code></p>
              </ion-label>
              <ion-badge slot="end" [color]="stateColor(listing)">
                {{ stateLabel(listing) }}
              </ion-badge>
            </ion-item>
          }
        </ion-list>
      }
    </ion-content>
  `,
})
export class YardiusOurListingsPageComponent implements OnInit {
  private readonly route = inject(ActivatedRoute);
  private readonly listingService = inject(YARDIUS_LISTING_SERVICE);
  private readonly spaceNavService = inject(SpaceNavService);

  protected readonly $loading = signal(true);
  protected readonly $listings = signal<readonly IListingDto[]>([]);
  protected readonly $error = signal('');

  protected space?: ISpaceContext;

  ngOnInit(): void {
    this.space = spaceContextFromRoute(this.route);
    this.load();
  }

  protected typeLabel(listing: IListingDto): string {
    return listingTypeLabel(listing.type);
  }

  protected stateLabel(listing: IListingDto): string {
    return listingStateLabel(listing.state);
  }

  protected stateColor(listing: IListingDto): string {
    return listing.state === 'closed' ? 'medium' : 'success';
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
    this.listingService.getOurListings(space.id).subscribe({
      next: (listings) => {
        this.$listings.set(listings);
        this.$loading.set(false);
      },
      error: () => {
        this.$error.set('Failed to load listings.');
        this.$loading.set(false);
      },
    });
  }

  protected openListing(listing: IListingDto): void {
    const space = this.space;
    if (space) {
      this.spaceNavService
        .navigateForwardToSpacePage(space, `listing/${listing.id}`, {
          state: { listing },
        })
        .catch(() => void 0);
    }
  }
}
