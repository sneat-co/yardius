import { CommonModule, DOCUMENT } from '@angular/common';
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
  IonButton,
  IonButtons,
  IonContent,
  IonHeader,
  IonIcon,
  IonItem,
  IonLabel,
  IonNote,
  IonSpinner,
  IonTitle,
  IonToolbar,
} from '@ionic/angular/standalone';
import { spacePageUrl } from '@sneat/space-components';
import { ISpaceContext } from '@sneat/space-models';
import { SpaceNavService } from '@sneat/space-services';
import { YARDIUS_FRIENDSHIP_SERVICE } from '@sneat/extension-yardius-contract';
import { friendshipInviteLink, spaceContextFromRoute } from './friendship-ui';

// Create-friendship-invite screen (route: `new-friend-invite` under the
// space route): creates the invite and shows the shareable link view.
//
// Flow (yardius/yardius-mvp#ac:befriend-two-spaces):
//   entry:  the friends list's "Invite" button.
//   exits:  "Done" (after the link is created) → back to `friends`;
//           back button → back to `friends`.
// The "created entity" here IS the shareable link, so the link view on this
// screen plays the role of the post-create details view.
@Component({
  selector: 'yardius-new-friend-invite-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    CommonModule,
    IonBackButton,
    IonButton,
    IonButtons,
    IonContent,
    IonHeader,
    IonIcon,
    IonItem,
    IonLabel,
    IonNote,
    IonSpinner,
    IonTitle,
    IonToolbar,
  ],
  template: `
    <ion-header>
      <ion-toolbar>
        <ion-buttons slot="start">
          <ion-back-button [defaultHref]="friendsHref" />
        </ion-buttons>
        <ion-title>Invite a friend space</ion-title>
      </ion-toolbar>
    </ion-header>
    <ion-content class="ion-padding">
      @if ($error(); as error) {
        <ion-item color="danger">
          <ion-label>{{ error }}</ion-label>
        </ion-item>
      }
      @if (!$link()) {
        <p>
          Create a one-time invite link and share it with another family. When
          one of their adults accepts it, your two spaces become friends —
          <strong>nobody joins anybody's space</strong>.
        </p>
        <ion-button
          expand="block"
          [disabled]="$creating()"
          (click)="createInvite()"
        >
          @if ($creating()) {
            <ion-spinner name="dots" slot="start" />
            Creating link…
          } @else {
            Create invite link
          }
        </ion-button>
      } @else {
        <ion-item>
          <ion-label class="ion-text-wrap">
            <h2>Share this link with the other family</h2>
            <p data-testid="invite-link">{{ $link() }}</p>
          </ion-label>
        </ion-item>
        <ion-note>
          The link is single-use: it expires as soon as one family accepts it.
        </ion-note>
        <ion-button expand="block" fill="outline" (click)="copyLink()">
          <ion-icon slot="start" name="copy-outline" />
          {{ $copied() ? 'Copied!' : 'Copy link' }}
        </ion-button>
        <ion-button expand="block" (click)="done()">Done</ion-button>
      }
    </ion-content>
  `,
})
export class YardiusNewFriendInvitePageComponent implements OnInit {
  private readonly route = inject(ActivatedRoute);
  private readonly document = inject(DOCUMENT);
  private readonly friendshipService = inject(YARDIUS_FRIENDSHIP_SERVICE);
  private readonly spaceNavService = inject(SpaceNavService);

  protected readonly $creating = signal(false);
  protected readonly $link = signal('');
  protected readonly $copied = signal(false);
  protected readonly $error = signal('');

  protected space?: ISpaceContext;

  // Back target when there is no navigation history (cold deep link).
  protected get friendsHref(): string {
    return spacePageUrl(this.space, 'friends') || '/';
  }

  ngOnInit(): void {
    this.space = spaceContextFromRoute(this.route);
    if (!this.space) {
      this.$error.set('No space in URL — open this page from a space.');
    }
  }

  protected createInvite(): void {
    const space = this.space;
    if (!space || this.$creating()) {
      return;
    }
    this.$creating.set(true);
    this.$error.set('');
    this.friendshipService
      .createFriendshipInvite({ spaceID: space.id })
      .subscribe({
        next: (response) => {
          const origin = this.document.location?.origin || '';
          this.$link.set(friendshipInviteLink(origin, response.id, response.pin));
          this.$creating.set(false);
        },
        error: () => {
          this.$error.set(
            'Failed to create the invite link. Only adult members of the space can invite friend spaces.',
          );
          this.$creating.set(false);
        },
      });
  }

  protected copyLink(): void {
    const link = this.$link();
    if (!link) {
      return;
    }
    const clipboard = this.document.defaultView?.navigator?.clipboard;
    clipboard
      ?.writeText(link)
      .then(() => this.$copied.set(true))
      .catch(() => this.$error.set('Failed to copy — copy the link manually.'));
  }

  protected done(): void {
    const space = this.space;
    if (space) {
      this.spaceNavService
        .navigateBackToSpacePage(space, 'friends')
        .catch(() => void 0);
    }
  }
}
