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
  AlertController,
  IonBackButton,
  IonButton,
  IonButtons,
  IonContent,
  IonHeader,
  IonIcon,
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
  IFriendSpace,
  YARDIUS_FRIENDSHIP_SERVICE,
} from '@sneat/extension-yardius-contract';
import { friendSpaceLabel, spaceContextFromRoute } from './friendship-ui';

// Friends list screen of a space (route: `friends` under the space route).
//
// Flow (yardius/yardius-mvp#ac:befriend-two-spaces):
//   entry:  the host app's space page links here ("Friends"); the accept
//           screen redirects here after a successful accept.
//   exits:  "Invite a friend space" → `new-friend-invite`;
//           remove (with confirm) stays here and refreshes the list;
//           back → the space page.
@Component({
  selector: 'yardius-friends-page',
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
        <ion-title>Friend spaces</ion-title>
        <ion-buttons slot="end">
          <ion-button color="primary" (click)="goNewFriendInvite()">
            <ion-icon slot="start" name="person-add-outline" />
            Invite
          </ion-button>
        </ion-buttons>
      </ion-toolbar>
    </ion-header>
    <ion-content>
      @if ($error(); as error) {
        <ion-item color="danger">
          <ion-label>{{ error }}</ion-label>
        </ion-item>
      }
      @if ($loading()) {
        <ion-item>
          <ion-spinner name="dots" />
          <ion-label>Loading friend spaces…</ion-label>
        </ion-item>
      } @else if (!$friends().length) {
        <ion-item>
          <ion-label>
            <p>No friend spaces yet.</p>
            <p>
              Share an invite link so a befriended family can connect their
              space to yours — nobody joins anybody's space.
            </p>
          </ion-label>
          <ion-button slot="end" (click)="goNewFriendInvite()">
            Invite a friend space
          </ion-button>
        </ion-item>
      } @else {
        <ion-list>
          @for (friend of $friends(); track friend.id) {
            <ion-item>
              <ion-label>
                <h2>{{ label(friend) }}</h2>
                <p>{{ friend.roles.join(', ') }}</p>
              </ion-label>
              <ion-button
                slot="end"
                fill="clear"
                color="danger"
                [disabled]="$removing() === friend.id"
                (click)="confirmRemove(friend)"
              >
                @if ($removing() === friend.id) {
                  <ion-spinner name="dots" />
                } @else {
                  <ion-icon slot="icon-only" name="trash-outline" />
                }
              </ion-button>
            </ion-item>
          }
        </ion-list>
      }
    </ion-content>
  `,
})
export class YardiusFriendsPageComponent implements OnInit {
  private readonly route = inject(ActivatedRoute);
  private readonly friendshipService = inject(YARDIUS_FRIENDSHIP_SERVICE);
  private readonly spaceNavService = inject(SpaceNavService);
  private readonly alertController = inject(AlertController);

  protected readonly $loading = signal(true);
  protected readonly $friends = signal<readonly IFriendSpace[]>([]);
  protected readonly $error = signal('');
  protected readonly $removing = signal(''); // friend space ID being removed

  protected space?: ISpaceContext;

  ngOnInit(): void {
    this.space = spaceContextFromRoute(this.route);
    this.loadFriends();
  }

  protected label(friend: IFriendSpace): string {
    return friendSpaceLabel(friend);
  }

  protected loadFriends(): void {
    const space = this.space;
    if (!space) {
      this.$loading.set(false);
      this.$error.set('No space in URL — open this page from a space.');
      return;
    }
    this.$loading.set(true);
    this.$error.set('');
    this.friendshipService.listFriendSpaces(space.id).subscribe({
      next: (response) => {
        this.$friends.set(response.friendSpaces || []);
        this.$loading.set(false);
      },
      error: () => {
        this.$error.set('Failed to load friend spaces.');
        this.$loading.set(false);
      },
    });
  }

  protected goNewFriendInvite(): void {
    const space = this.space;
    if (space) {
      this.spaceNavService
        .navigateForwardToSpacePage(space, 'new-friend-invite')
        .catch(() => void 0);
    }
  }

  protected async confirmRemove(friend: IFriendSpace): Promise<void> {
    const alert = await this.alertController.create({
      header: 'Remove friendship?',
      message: `Unfriend "${friendSpaceLabel(friend)}"? This removes the connection for both spaces.`,
      buttons: [
        { text: 'Cancel', role: 'cancel' },
        {
          text: 'Remove',
          role: 'destructive',
          handler: () => this.remove(friend),
        },
      ],
    });
    await alert.present();
  }

  private remove(friend: IFriendSpace): void {
    const space = this.space;
    if (!space) {
      return;
    }
    this.$removing.set(friend.id);
    this.$error.set('');
    this.friendshipService
      .removeFriendship({ spaceID: space.id, friendSpaceID: friend.id })
      .subscribe({
        next: () => {
          this.$removing.set('');
          this.loadFriends();
        },
        error: () => {
          this.$removing.set('');
          this.$error.set(
            `Failed to remove the friendship with "${friendSpaceLabel(friend)}".`,
          );
        },
      });
  }
}
