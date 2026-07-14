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
  IonBackButton,
  IonButton,
  IonButtons,
  IonContent,
  IonHeader,
  IonItem,
  IonLabel,
  IonList,
  IonNote,
  IonRadio,
  IonRadioGroup,
  IonSpinner,
  IonTitle,
  IonToolbar,
} from '@ionic/angular/standalone';
import { ISpaceContext } from '@sneat/space-models';
import { SpaceNavService } from '@sneat/space-services';
import { spacePageUrl } from '@sneat/space-components';
import {
  AssetusVisibility,
  DEFAULT_LISTING_VISIBILITY,
  LISTING_TYPES,
  listingTypeLabel,
  ListingType,
  ListingVisibility,
  YARDIUS_LISTING_SERVICE,
} from '@sneat/extension-yardius-contract';
import {
  ceilingError,
  isAssetusVisibility,
  IListingVisibilityOption,
  listingVisibilityOptions,
  spaceContextFromRoute,
} from './listing-ui';

// Publish-from-asset screen (route: `publish-listing?assetID=…&assetVisibility=…`
// under the space route). Publishes an Assetus asset as a Listing.
//
// Flow (yardius/yardius-mvp#ac:publish-borrow-listing):
//   entry:  the Assetus asset details page ("Lend / give away") links here with
//           the asset's ID and its Assetus visibility as query params. Cold
//           deep-link safe: both come from the URL, not router state.
//   exits:  Publish → the new Listing's details page (replaceUrl, so Back does
//           not reopen the filled form) — REQ create → details redirect;
//           back → the asset (defaultHref falls back to the space's listings).
//
// The visibility picker enforces the asset-visibility → listing-visibility
// CEILING (REQ listing-visibility-ceiling): options above the ceiling are
// disabled and, if somehow chosen, an actionable error tells the user to raise
// the asset's visibility in Assetus first. The backend re-enforces the ceiling.
@Component({
  selector: 'yardius-publish-listing-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    CommonModule,
    IonBackButton,
    IonButton,
    IonButtons,
    IonContent,
    IonHeader,
    IonItem,
    IonLabel,
    IonList,
    IonNote,
    IonRadio,
    IonRadioGroup,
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
        <ion-title>Publish listing</ion-title>
      </ion-toolbar>
    </ion-header>
    <ion-content class="ion-padding">
      @if (!$assetID()) {
        <ion-item color="danger">
          <ion-label class="ion-text-wrap">
            No asset to publish — open this page from an asset in Assetus.
          </ion-label>
        </ion-item>
      } @else {
        @if ($error(); as error) {
          <ion-item color="danger">
            <ion-label class="ion-text-wrap">{{ error }}</ion-label>
          </ion-item>
        }

        <ion-list>
          <ion-item lines="none">
            <ion-label><h2>Listing type</h2></ion-label>
          </ion-item>
          <ion-radio-group
            [value]="$type()"
            (ionChange)="$type.set($event.detail.value)"
          >
            @for (type of types; track type) {
              <ion-item>
                <ion-radio [value]="type" justify="start" labelPlacement="end">
                  {{ typeLabel(type) }}
                </ion-radio>
              </ion-item>
            }
          </ion-radio-group>
        </ion-list>

        <ion-list>
          <ion-item lines="none">
            <ion-label><h2>Who can see this listing</h2></ion-label>
          </ion-item>
          <ion-radio-group
            [value]="$visibility()"
            (ionChange)="$visibility.set($event.detail.value)"
          >
            @for (option of $visibilityOptions(); track option.value) {
              <ion-item>
                <ion-radio
                  [value]="option.value"
                  [disabled]="!option.allowed"
                  justify="start"
                  labelPlacement="end"
                >
                  {{ option.label }}
                  @if (!option.allowed) {
                    (needs higher asset visibility)
                  }
                </ion-radio>
              </ion-item>
            }
          </ion-radio-group>
        </ion-list>

        @if ($ceilingError(); as ceiling) {
          <ion-item color="warning">
            <ion-label class="ion-text-wrap">{{ ceiling }}</ion-label>
          </ion-item>
        }

        <ion-note>
          The item stays in Assetus — publishing only opens a listing that
          references it.
        </ion-note>

        <ion-button
          expand="block"
          [disabled]="!canPublish()"
          (click)="publish()"
        >
          @if ($publishing()) {
            <ion-spinner name="dots" slot="start" />
            Publishing…
          } @else {
            Publish listing
          }
        </ion-button>
      }
    </ion-content>
  `,
})
export class YardiusPublishListingPageComponent implements OnInit {
  private readonly route = inject(ActivatedRoute);
  private readonly listingService = inject(YARDIUS_LISTING_SERVICE);
  private readonly spaceNavService = inject(SpaceNavService);

  protected readonly types = LISTING_TYPES;

  protected readonly $assetID = signal('');
  protected readonly $assetVisibility = signal<AssetusVisibility | undefined>(
    undefined,
  );
  protected readonly $type = signal<ListingType>('borrow');
  protected readonly $visibility = signal<ListingVisibility>(
    DEFAULT_LISTING_VISIBILITY,
  );
  protected readonly $publishing = signal(false);
  protected readonly $error = signal('');

  protected space?: ISpaceContext;

  protected readonly $visibilityOptions = computed<
    readonly IListingVisibilityOption[]
  >(() => listingVisibilityOptions(this.$assetVisibility()));

  protected readonly $ceilingError = computed(() =>
    ceilingError(this.$assetVisibility(), this.$visibility()),
  );

  protected get listingsHref(): string {
    return spacePageUrl(this.space, 'our-listings') || '/';
  }

  protected typeLabel(type: ListingType): string {
    return listingTypeLabel(type);
  }

  protected canPublish(): boolean {
    return (
      !!this.$assetID() && !this.$publishing() && !this.$ceilingError()
    );
  }

  ngOnInit(): void {
    this.space = spaceContextFromRoute(this.route);
    const queryParams = this.route.snapshot.queryParamMap;
    this.$assetID.set(queryParams.get('assetID') || '');
    const assetVisibility = queryParams.get('assetVisibility');
    if (isAssetusVisibility(assetVisibility)) {
      this.$assetVisibility.set(assetVisibility);
      // Default to the highest visibility the ceiling still permits, capped at
      // the app default ('members').
      const options = listingVisibilityOptions(assetVisibility).filter(
        (o) => o.allowed,
      );
      if (!options.some((o) => o.value === this.$visibility())) {
        this.$visibility.set(options[0]?.value ?? 'private');
      }
    }
    if (!this.space) {
      this.$error.set('No space in URL — open this page from a space.');
    }
  }

  protected publish(): void {
    const space = this.space;
    const assetID = this.$assetID();
    if (!space || !assetID || !this.canPublish()) {
      return;
    }
    this.$publishing.set(true);
    this.$error.set('');
    this.listingService
      .publishListing({
        spaceID: space.id,
        assetID,
        type: this.$type(),
        visibility: this.$visibility(),
      })
      .subscribe({
        next: (response) => {
          // Success → the new Listing's details page. replaceUrl: Back must not
          // reopen the filled publish form (REQ create → details redirect).
          this.spaceNavService
            .navigateForwardToSpacePage(space, `listing/${response.id}`, {
              replaceUrl: true,
              state: { listing: { id: response.id, ...response.listing } },
            })
            .catch(() => void 0);
        },
        error: () => {
          this.$publishing.set(false);
          this.$error.set(
            'Failed to publish the listing. The chosen visibility may exceed the asset’s visibility — raise it in Assetus first, or pick a lower listing visibility.',
          );
        },
      });
  }
}
