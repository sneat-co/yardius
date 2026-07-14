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
  IMyRequestDto,
  listingRequestStatusLabel,
  listingTypeLabel,
  YARDIUS_LISTING_SERVICE,
} from '@sneat/extension-yardius-contract';
import {
  myRequestOwnerSpaceContext,
  spaceContextFromRoute,
} from './viewer-listing-ui';

// "My requests" screen (route: `my-requests` under the space route) — the
// viewer's own outstanding borrow requests / give-away claims, across every
// listing they've acted on (yardius/yardius-mvp#ac:borrow-full-loop, frontend
// half).
//
// Flow:
//   entry:  the host app's space page links here ("My requests"); the
//           available-listings screen's Request/Claim buttons are the OTHER
//           way a request/claim is created (this screen is read-only — it
//           does not duplicate the Withdraw action, which lives where the
//           request was made).
//   exits:  tap a row → that listing's `listing/:id` details page (Task 10's
//           route), in the OWNING Space's route since the request always
//           targets a Space other than the current one;
//           back → the space page.
@Component({
  selector: 'yardius-my-requests-page',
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
        <ion-title>My requests</ion-title>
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
          <ion-label>Loading your requests…</ion-label>
        </ion-item>
      } @else if (!$requests().length) {
        <ion-item>
          <ion-label class="ion-text-wrap">
            <p>No requests yet.</p>
            <p>
              Requests and claims you make from "Available listings" show up
              here with their status.
            </p>
          </ion-label>
        </ion-item>
      } @else {
        <ion-list>
          @for (request of $requests(); track request.id) {
            <ion-item button (click)="openListing(request)">
              <ion-label>
                <h2>{{ typeLabel(request) }}</h2>
                <p>{{ request.ownerSpaceTitle?.trim() || request.ownerSpaceID }}</p>
                <p>Asset: <code>{{ request.assetID }}</code></p>
              </ion-label>
              <ion-badge slot="end" [color]="statusColor(request)">
                {{ statusLabel(request) }}
              </ion-badge>
            </ion-item>
          }
        </ion-list>
      }
    </ion-content>
  `,
})
export class YardiusMyRequestsPageComponent implements OnInit {
  private readonly route = inject(ActivatedRoute);
  private readonly listingService = inject(YARDIUS_LISTING_SERVICE);
  private readonly spaceNavService = inject(SpaceNavService);

  protected readonly $loading = signal(true);
  protected readonly $requests = signal<readonly IMyRequestDto[]>([]);
  protected readonly $error = signal('');

  protected space?: ISpaceContext;

  ngOnInit(): void {
    this.space = spaceContextFromRoute(this.route);
    this.load();
  }

  protected typeLabel(request: IMyRequestDto): string {
    return listingTypeLabel(request.type);
  }

  protected statusLabel(request: IMyRequestDto): string {
    return listingRequestStatusLabel(request.status);
  }

  protected statusColor(request: IMyRequestDto): string {
    switch (request.status) {
      case 'pending':
        return 'warning';
      case 'approved':
        return 'success';
      default:
        return 'medium';
    }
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
    this.listingService.getMyRequests().subscribe({
      next: (response) => {
        this.$requests.set(response.requests);
        this.$loading.set(false);
      },
      error: () => {
        this.$error.set('Failed to load your requests.');
        this.$loading.set(false);
      },
    });
  }

  protected openListing(request: IMyRequestDto): void {
    this.spaceNavService
      .navigateForwardToSpacePage(
        myRequestOwnerSpaceContext(request),
        `listing/${request.listingID}`,
      )
      .catch(() => void 0);
  }
}
