import { CommonModule } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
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
import { SneatUserService } from '@sneat/auth-core';
import { SpaceNavService } from '@sneat/space-services';
import { YARDIUS_FRIENDSHIP_SERVICE } from '@sneat/extension-yardius-contract';
import { familySpaceOptions, IFamilySpaceOption } from './friendship-ui';

// Accept screen of a friendship invite (app-root route: `befriend?id=…&pin=…`).
//
// Flow (yardius/yardius-mvp#ac:befriend-two-spaces):
//   entry:  a shared invite link opened by an adult of another family — always
//           a cold deep link, so EVERYTHING is derived from the URL's query
//           params (no router state).
//   exits:  Confirm → the chosen space's `friends` list (replaceUrl, so Back
//           does not reopen the consumed one-time invite);
//           Cancel/back → app home.
//
// Accepting is NON-JOINING: it only connects the two spaces; the accepting
// user does not join the inviting space and vice versa.
@Component({
  selector: 'yardius-befriend-page',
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
          <ion-back-button defaultHref="/" />
        </ion-buttons>
        <ion-title>Friendship invite</ion-title>
      </ion-toolbar>
    </ion-header>
    <ion-content class="ion-padding">
      @if (!$inviteID() || !$pin()) {
        <ion-item color="danger">
          <ion-label class="ion-text-wrap">
            This friendship invite link is incomplete — ask the inviting family
            to share the full link.
          </ion-label>
        </ion-item>
      } @else {
        <p>
          Another family invited one of your family spaces to become friends
          (invite <code>{{ $inviteID() }}</code
          >). Becoming friends only connects the two spaces —
          <strong>you will NOT join their space</strong> and nobody from their
          family joins yours.
        </p>

        @if ($error(); as error) {
          <ion-item color="danger">
            <ion-label class="ion-text-wrap">{{ error }}</ion-label>
          </ion-item>
        }

        @if (!$spaceOptions().length) {
          <ion-item>
            <ion-label class="ion-text-wrap">
              You have no family space to accept this invite with. Create your
              family space first, then open the link again.
            </ion-label>
          </ion-item>
        } @else {
          <ion-list>
            <ion-radio-group
              [value]="$toSpaceID()"
              (ionChange)="$toSpaceID.set($event.detail.value)"
            >
              @for (option of $spaceOptions(); track option.id) {
                <ion-item>
                  <ion-radio
                    [value]="option.id"
                    [disabled]="!option.isAdult"
                    justify="start"
                    labelPlacement="end"
                  >
                    {{ option.title }}
                    @if (!option.isAdult) {
                      (adults only)
                    }
                  </ion-radio>
                </ion-item>
              }
            </ion-radio-group>
          </ion-list>
          <ion-note>
            Pick which of your family spaces accepts the friendship.
          </ion-note>
          <ion-button
            expand="block"
            [disabled]="!$toSpaceID() || $accepting()"
            (click)="accept()"
          >
            @if ($accepting()) {
              <ion-spinner name="dots" slot="start" />
              Accepting…
            } @else {
              Accept friendship
            }
          </ion-button>
        }
      }
    </ion-content>
  `,
})
export class YardiusBefriendPageComponent implements OnInit {
  private readonly route = inject(ActivatedRoute);
  private readonly userService = inject(SneatUserService);
  private readonly friendshipService = inject(YARDIUS_FRIENDSHIP_SERVICE);
  private readonly spaceNavService = inject(SpaceNavService);

  protected readonly $inviteID = signal('');
  protected readonly $pin = signal('');
  protected readonly $spaceOptions = signal<readonly IFamilySpaceOption[]>([]);
  protected readonly $toSpaceID = signal('');
  protected readonly $accepting = signal(false);
  protected readonly $error = signal('');

  constructor() {
    this.userService.userState
      .pipe(takeUntilDestroyed())
      .subscribe((userState) => {
        const options = familySpaceOptions(userState.record);
        this.$spaceOptions.set(options);
        // Pre-select when there is exactly one eligible family space.
        const adultOptions = options.filter((o) => o.isAdult);
        if (!this.$toSpaceID() && adultOptions.length === 1) {
          this.$toSpaceID.set(adultOptions[0].id);
        }
      });
  }

  ngOnInit(): void {
    // Cold-deep-link safe: the one-time link carries id & pin as query params.
    const queryParams = this.route.snapshot.queryParamMap;
    this.$inviteID.set(queryParams.get('id') || '');
    this.$pin.set(queryParams.get('pin') || '');
  }

  protected accept(): void {
    const toSpaceID = this.$toSpaceID();
    if (!toSpaceID || this.$accepting()) {
      return;
    }
    this.$accepting.set(true);
    this.$error.set('');
    this.friendshipService
      .acceptFriendshipInvite({
        inviteID: this.$inviteID(),
        pin: this.$pin(),
        toSpaceID,
      })
      .subscribe({
        next: (response) => {
          // Success → the accepting space's friends list, where the new
          // friendship is visible. replaceUrl: Back must not reopen the
          // consumed one-time invite screen.
          this.spaceNavService
            .navigateForwardToSpacePage(
              { id: response.toSpaceID, type: 'family' },
              'friends',
              { replaceUrl: true },
            )
            .catch(() => void 0);
        },
        error: () => {
          this.$accepting.set(false);
          this.$error.set(
            'Failed to accept the invite. The link may have expired or been used already, or you are not an adult member of the selected space.',
          );
        },
      });
  }
}
