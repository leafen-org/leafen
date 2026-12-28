import { api } from "@/api";
import { addLookedUpPeople, directoryPeopleCount } from "@/lib/peopleDirectory";
import { setWorkspaceWorkdayCalendar } from "@/components/database/formulaWorkdays";
import { withItsPictures } from "@/lib/outsidePictures";
import type { PublicCardsRead } from "@/lib/publicCardPageContent";
import { createPublicContentFollowing, type PublicContentFollowing, type PublicContentFollowSource } from "@/lib/publicContentFollow";
import { takePublicFirstRead } from "@/lib/publicFirstRead";
import {
  publicContentActions,
  publicContentSourceKinds,
  type PublicContentSearchRequest,
  type PublicContentSnapshotRequest,
  type PublicContentSnapshotResult,
} from "@/publicContentWire.generated";

type RequestOptions = { signal?: AbortSignal };
type SnapshotWindow = Omit<
  PublicContentSnapshotRequest,
  "action" | "sourceKind" | "token" | "siteSlug"
>;
type SiteSearchWindow = Omit<PublicContentSearchRequest, "action" | "siteSlug">;

/**
 * A published read with the people its rows name known by name and picture:
 * a visitor's app reads no list of people, so a person property, who made or
 * last edited a page and who verified it read "알 수 없는 사용자" (2026-11-29).
 */
async function withItsPeople(read: Promise<PublicContentSnapshotResult>) {
  const snapshot = await withItsPictures(read);
  // Its formulas count working days on its workspace's calendar, as the server does (formulaWorkdays.ts).
  if (snapshot.workdayCalendar !== undefined) setWorkspaceWorkdayCalendar(snapshot.workdayCalendar);
  const people = snapshot.people ?? [];
  if (people.length) {
    addLookedUpPeople(directoryPeopleCount() + people.length, people.map((person) => ({
      userId: person.userId, displayName: person.displayName, avatar: person.avatar, bot: person.app === true,
    })));
  }
  return snapshot;
}

/** The changes of a source's pages as they are made, with the people and pictures they name known as a read's are. */
function followingOf(source: PublicContentFollowSource): PublicContentFollowing {
  const following = createPublicContentFollowing(source);
  return {
    ...following,
    follow: (pageId, marks, hear) => following.follow(pageId, marks, (change) => {
      if (!change.read) hear(change);
      else void withItsPeople(Promise.resolve(change.read)).then((read) => hear({ ...change, read }));
    }),
  };
}

export function createSharedPageContentService(token: string) {
  const cards: PublicCardsRead = (pageIds, body) => withItsPictures(api.publicContentCards({
    action: publicContentActions.cards, sourceKind: publicContentSourceKinds.share, token, pageIds, body,
  }));
  return {
    cards,
    ...followingOf({ sourceKind: publicContentSourceKinds.share, token }),
    check: (pageId: string, options: RequestOptions = {}) => (
      api.checkPublicContent({ action: publicContentActions.check, sourceKind: publicContentSourceKinds.share, token, pageId }, options)
    ),
    discussions: (pageId: string, cursor = "", options: RequestOptions = {}) => (
      withItsPictures(api.publicContentDiscussions({
        action: publicContentActions.discussions, sourceKind: publicContentSourceKinds.share, token, pageId,
        ...(cursor ? { cursor } : {}),
      }, options))
    ),
    // The first read of the whole source, asked for as the page loaded (publicFirstRead.ts), is taken once.
    snapshot: (input: SnapshotWindow = {}, options: RequestOptions = {}) => withItsPeople(
      (Object.keys(input).length ? null : takePublicFirstRead({ share: token })) ?? api.publicContentSnapshot({
        action: publicContentActions.snapshot,
        sourceKind: publicContentSourceKinds.share,
        token,
        ...input,
      }, options)
    ),
  };
}

/** A view link's page, as a view link shows it: its one page. */
/** A view link's pages; secret is what it opens with, when made with one. */
export function createViewLinkContentService(token: string, secret = "") {
  return {
    ...followingOf({ sourceKind: publicContentSourceKinds.view, token, ...(secret ? { secret } : {}) }),
    check: (pageId: string, options: RequestOptions = {}) => (
      api.checkPublicContent({ action: publicContentActions.check, sourceKind: publicContentSourceKinds.view, token, pageId },
        { ...options, viewSecret: secret })
    ),
    snapshot: (input: SnapshotWindow = {}, options: RequestOptions = {}) => withItsPeople(
      api.publicContentSnapshot({
        action: publicContentActions.snapshot,
        sourceKind: publicContentSourceKinds.view,
        token,
        ...input,
      }, { ...options, viewSecret: secret })
    ),
  };
}

export function createPublicSiteContentService(siteSlug?: string) {
  const siteRoute = siteSlug ? { siteSlug } : {};
  const cards: PublicCardsRead = (pageIds, body) => withItsPictures(api.publicContentCards({
    action: publicContentActions.cards, sourceKind: publicContentSourceKinds.site, ...siteRoute, pageIds, body,
  }));
  return {
    cards,
    ...followingOf({ sourceKind: publicContentSourceKinds.site, ...siteRoute }),
    check: (pageId: string, options: RequestOptions = {}) => (
      api.checkPublicContent({ action: publicContentActions.check, sourceKind: publicContentSourceKinds.site, ...siteRoute, pageId }, options)
    ),
    snapshot: (input: SnapshotWindow = {}, options: RequestOptions = {}) => withItsPeople(
      (siteSlug && !Object.keys(input).length ? takePublicFirstRead({ site: siteSlug }) : null) ?? api.publicContentSnapshot({
        action: publicContentActions.snapshot,
        sourceKind: publicContentSourceKinds.site,
        ...siteRoute,
        ...input,
      }, options)
    ),
    search: (input: SiteSearchWindow, options: RequestOptions = {}) => (
      withItsPictures(api.searchPublicSiteContent({
        action: publicContentActions.searchSite,
        ...siteRoute,
        ...input,
      }, options))
    ),
  };
}
