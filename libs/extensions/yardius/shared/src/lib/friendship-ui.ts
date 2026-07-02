import { ActivatedRoute } from '@angular/router';
import { IUserRecord } from '@sneat/auth-models';
import { ISpaceContext } from '@sneat/space-models';
import { friendshipInvitePath, IFriendSpace } from '@sneat/extension-yardius-contract';

// Pure view helpers of the friendship screens — kept template-free so they
// are cheaply unit-testable with the lib's bare vitest setup.

/** Display label of a friend space: its title when published, else its ID. */
export function friendSpaceLabel(friend: IFriendSpace): string {
  return friend.title?.trim() || friend.id;
}

/** One selectable option of the accept screen's family-space picker. */
export interface IFamilySpaceOption {
  readonly id: string;
  readonly title: string;
  /** Only adult members may accept a friendship — non-adult options are disabled. */
  readonly isAdult: boolean;
}

/**
 * The current user's family spaces, as options for the accept screen's
 * "accept as" picker (sorted by title for stable rendering).
 */
export function familySpaceOptions(
  user?: IUserRecord | null,
): readonly IFamilySpaceOption[] {
  const spaces = user?.spaces || {};
  return Object.entries(spaces)
    .filter(([, brief]) => brief.type === 'family')
    .map(([id, brief]) => ({
      id,
      title: brief.title?.trim() || 'Family',
      isAdult: brief.roles?.includes('adult') ?? false,
    }))
    .sort((a, b) => a.title.localeCompare(b.title) || a.id.localeCompare(b.id));
}

/** The full shareable URL of a friendship invite. */
export function friendshipInviteLink(
  origin: string,
  inviteID: string,
  pin: string,
): string {
  return `${origin.replace(/\/+$/, '')}/${friendshipInvitePath(inviteID, pin)}`;
}

/**
 * Resolves the space context from the URL (yardius friendship pages are
 * mounted under the standard space route `space/:spaceType/:spaceID/...`).
 * Walks up the route tree so the pages work both as direct children of the
 * space route and as deeper descendants. URL-derived only — safe across cold
 * deep links and refreshes (no reliance on router state).
 */
export function spaceContextFromRoute(
  route: ActivatedRoute | null,
): ISpaceContext | undefined {
  for (let r = route; r; r = r.parent) {
    const spaceID = r.snapshot.paramMap.get('spaceID');
    if (spaceID) {
      const spaceType = r.snapshot.paramMap.get('spaceType');
      return spaceType
        ? { id: spaceID, type: spaceType as ISpaceContext['type'] }
        : { id: spaceID };
    }
  }
  return undefined;
}
