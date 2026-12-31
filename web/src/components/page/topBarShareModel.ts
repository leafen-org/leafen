import { personDistinction } from "@/lib/peopleDirectory";
import { personTextHolds } from "@/lib/peopleSearchAnswer";
import { i18next } from "@/i18n";
import { isClosedName, plainTitleOf, titleWithClosedMentions } from "@/lib/closedMentions";
import type { TextSpan } from "@/lib/types";
import type { Page } from "@/types";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import type { TFunction } from "i18next";
import { serverBeforePlatform } from "@/lib/earlierServer";
import { inviteMail, inviteMailTime } from "@/lib/inviteMail";
import { listNames } from "@/lib/listNames";
import {
  publicMutationPrincipalTypes,
  publicMutationStrings,
  type PublicMutationPermission,
  type PublicMutationPrincipalOption,
  type PublicMutationPrincipalType,
  type PublicMutationState,
} from "@/publicMutationWire.generated";
import { outOfTrashIn, pageMapOf } from "@/lib/pageIndex";
import { pageHref } from "@/lib/navigation";
import { pagesAddress } from "@/lib/pagesAddressSpace.mjs";
import { serverUrl } from "@/lib/serverOrigin";
import { pagePathPlaceHref } from "@/lib/pagePathPieces";
import { parentChain } from "@/lib/parentChain";
import { endsValue, valuesSoFar } from "../../../../shared-web/src/typedValues";
/** Sharing needs a page's identity and presentation, including row pages
 * whose editor projection does not carry generic page content/cursors. */
export type SharePage = { id: string; workspaceId: string; title: string; parentId?: string | null; inTrash?: boolean; kind?: "page" | "database";
  /** A database that is a view block's page, "제목 없음" while untitled (untitledPageDisplayTitle). */
  viewBlock?: boolean;
  /** Its title's spans: a plain title says its mentions by them, and a screen draws its custom emoji (TitleWithCustomEmoji). */
  titleSpans?: readonly TextSpan[];
  /** The page's own icon, shown where it gives sharing to the pages under it. */
  icon?: string; iconType?: Page["iconType"]; hasContent?: boolean;
  /** What its share window is named by: a database opened alone, which the window shares on its own, its own name. */
  shareTitle?: string;
  /** What a site of it is first addressed by, when not its own ID: a database published alone, its own. */
  siteAddressId?: string;
  /** Its title is only the name its linked database was made with, "〈원본〉 보기", which names the database it shows. */
  madeTitle?: boolean };

/**
 * The page at the top of the pages above a page, as far as the reader's pages
 * reach it: none for a page at the top, or one whose top they don't see. The
 * walk goes to the top however deep, and a chain that comes back on itself
 * ends where it would climb a page a second time (lib/parentChain.ts).
 */
export function topOfPagesAbove(page: SharePage, pages: readonly SharePage[]): SharePage | null {
  const byId = pageMapOf(pages);
  const climb = parentChain(page.id);
  let top: SharePage | null = null;
  for (let at = page; at.parentId && climb(at.parentId); ) {
    const above = byId.get(at.parentId);
    if (!above) return null;
    top = above;
    at = above;
  }
  return top;
}

/** The address of a page's web link, "" where it has none that opens it. */
export function webLinkHref(state: PublicMutationState | null) {
  const link = state?.shareLink;
  if (!state?.webSharingEnabled || !link?.enabled || !link.token) return "";
  return serverUrl(pagesAddress(`/share/${encodeURIComponent(link.token)}`));
}

/** How a change the share window sent ended: done, refused and read back, or neither. */
export type ShareMutationOutcome = "succeeded" | "recovered" | "failed";

/**
 * Whether a change the share window sent took, which decides whether what
 * was typed for it is put away: only when it was done. A refusal read back
 * ("recovered" — an address another site has or the site can't have, the
 * sharing changed elsewhere) left the site as it was, and one the server
 * never answered ("failed") isn't known to have taken; either keeps the
 * field open with what was typed and why under it, to fix and send again.
 */
export function shareChangeTook(outcome: ShareMutationOutcome) {
  return outcome === "succeeded";
}

/** The web link's expiry choices: none, or an hour, a day or a week from now. */
export type ExpiryChoice = "never" | "1h" | "1d" | "7d";
export type SelectedPrincipal = {
  label: string;
  principalType: PublicMutationPrincipalType;
  principalId: string;
  /** A guest of the workspace, whom sharing invites as an address does. */
  guest?: boolean;
  /** One of the workspace's restricted members. */
  restricted?: boolean;
};

export const expiryChoices: ExpiryChoice[] = ["never", "1h", "1d", "7d"];

/**
 * The property "새 규칙 추가" starts on: the only one it offers, chosen with
 * "규칙 생성하기" ready, and none while it offers more.
 */
export function soleRuleProperty<T>(properties: readonly T[]): T | null {
  return properties.length === 1 ? properties[0] : null;
}

/**
 * A share as its row names it. A group the workspace doesn't have any more —
 * deleted, or a company group none of its people are in now — comes with its
 * ID for a name, and says so instead; the share stays to be taken back.
 */
export function namedShare(permission: PublicMutationPermission, t: (key: string) => string): PublicMutationPermission {
  const gone = permission.principalType === publicMutationPrincipalTypes.group && permission.principalLabel === permission.principalId;
  return gone ? { ...permission, principalLabel: t("topBar:groupGone") } : permission;
}

/** Whether a share is an invitation nobody has come in by: its address names no account the page is open to. */
export function invitationWaits(permission: PublicMutationPermission) {
  return permission.principalType === publicMutationPrincipalTypes.email && !permission.principalUserId;
}

/**
 * A page's shares as its window lists them, a line a person. An invitation
 * waiting at an address opens to no one until the address is proven or its
 * link is come in by, so someone shared with by their account who only says
 * the address is theirs stood in two lines, neither saying which to take away.
 * Their line has the invitation's link to copy, and taking it off takes the
 * invitation away with it (the server's share_person_taken_off.go).
 */
export function sharesByPerson(permissions: readonly PublicMutationPermission[]): PublicMutationPermission[] {
  const at = (address: string) => address.trim().toLocaleLowerCase();
  const waiting = new Map(permissions.filter(invitationWaits).map(permission => [at(permission.principalId), permission]));
  if (!waiting.size) return [...permissions];
  const said = new Set<PublicMutationPermission>();
  const people = permissions.map(permission => {
    const invitation = permission.principalType === publicMutationPrincipalTypes.user && permission.principalEmail
      ? waiting.get(at(permission.principalEmail)) : undefined;
    if (!invitation) return permission;
    said.add(invitation);
    return { ...permission, signupToken: invitation.signupToken };
  });
  return people.filter(permission => !said.has(permission));
}

/** The line under a name in the share window: their address. A
 * person without one has just their name; anything else says what it is. */
export function sharePrincipalNote(principal: { principalType: string; label: string; email: string; principalId?: string | null }, t: (key: string) => string) {
  if (principal.email && principal.email !== principal.label) return principal.email;
  if (principal.principalType !== publicMutationPrincipalTypes.user) return t(`topBar:${principal.principalType}`);
  // A person with no email shown is told apart from another of the same name (personDistinction).
  return principal.principalId ? personDistinction(principal.principalId) ?? "" : "";
}

/** A page's title as plain text (plainTitleOf), or untitled — an untitled
 * database by the name its own page gives it, "새 데이터베이스". */
export function pageTitle(page: SharePage, untitled: string) {
  return plainTitleOf(page) || (page.kind === "database" ? untitledPageDisplayTitle(page) : untitled);
}

/**
 * What an untitled page's site heads its link previews with, and the link
 * title field's placeholder: Leafen's own line, in every language, from the
 * contract the server's head reads too (publicMutationStrings).
 */
export const SITE_UNTITLED_HEAD_TITLE: string = publicMutationStrings.untitledHeadTitle;

/**
 * The title a page's site heads its link previews with until it is given a
 * link title (public_link_preview.go publicHeadTitleOrProduct): "〈title〉 |
 * Leafen". An untitled page has none of its own: its field starts empty
 * over SITE_UNTITLED_HEAD_TITLE, which its head says.
 */
export function siteHeadTitle(page: SharePage) {
  const title = plainTitleOf(page);
  return title ? `${title} | Leafen` : "";
}

/** The page a page's sharing comes from, or left, by its title or else by
 * what an untitled one of its kind is called — a database item's, its
 * database. One closed to the reader, who was shared a page under it alone,
 * is said to be so in its name's place. */
export function shareParentTitle(parent: { title: string; database?: boolean }) {
  if (isClosedName(parent.title)) return String(i18next.t("appShell:route.noAccess"));
  return titleWithClosedMentions(parent.title) || untitledPageDisplayTitle(parent.database ? "database" : "page");
}

/** A page's teamspace by its name, or as a teamspace where the reader, shared one of its pages alone, isn't told of it. */
export function shareTeamspaceName(name: string) {
  return isClosedName(name) ? String(i18next.t("library:sources.teamspace")) : name;
}

/**
 * Where the page a page's sharing comes from, or left, opens from its band:
 * the page above, or a database item's database whole, as the database's
 * piece of its path opens it (pagePathPlaceHref) — an inline one alone, a
 * full-page one its page, at the view this person (`userId`) last chose
 * there, not the page holding it.
 */
export function shareParentHref(parent: { parentId: string; parentDatabase?: boolean; parentBlockId?: string; parentViewId?: string }, userId: string | undefined) {
  if (!parent.parentDatabase) return pageHref(parent.parentId);
  return pagePathPlaceHref({ kind: "database", id: parent.parentBlockId || parent.parentId, pageId: parent.parentId,
    blockId: parent.parentBlockId, viewId: parent.parentViewId, title: "" }, userId);
}

/**
 * Where an unlinked page's "기본값 보기" and the name in its band go: the
 * page above (shareParentHref), or, for a page at its teamspace's top, the
 * teamspace's members in its settings.
 */
export function shareUnlinkDefaultsHref(unlink: { parentId: string; parentDatabase?: boolean; parentBlockId?: string; parentViewId?: string; teamspace?: boolean }, userId: string | undefined) {
  if (!unlink.teamspace) return shareParentHref(unlink, userId);
  const url = new URL(window.location.href);
  url.searchParams.set("teamspace-settings", unlink.parentId);
  url.searchParams.set("teamspace-tab", "members");
  return `${url.pathname}${url.search}${url.hash}`;
}

/** A new site's address: the title's letters and the page's id, so two pages never ask for
 * the same one (a title of Korean and "page" alone made "page" twice). A
 * page named only by the name its linked database was made with takes an
 * untitled page's words: its visitor may not open that database, and the
 * site names it to them by none of its name (public_content_made_names.go). */
export function defaultSiteSlug(page: SharePage, untitled: string) {
  const idPart = (page.siteAddressId ?? page.id).toLowerCase().replace(/[^a-z0-9]/g, "").slice(0, 16) || "home";
  const named = page.madeTitle ? { ...page, title: "", titleSpans: undefined } : page;
  const titleSlug = siteSlugWords(pageTitle(named, untitled), 60 - idPart.length - 1);
  return `${titleSlug || "page"}-${idPart}`;
}

// Latin letters that carry no accent apart from their base letter, written
// as their base letters, as a letter with an accent is ("đường" "duong").
const SITE_SLUG_LETTERS: Readonly<Record<string, string>> = {
  "ß": "ss", "đ": "d", "ð": "d", "ı": "i", "ø": "o", "æ": "ae", "œ": "oe", "ł": "l", "þ": "th", "ħ": "h", "ŧ": "t",
};

/** A title's words as a new site's address takes them: small letters and digits, a "-"
 * between, the letters it can't take left out, at most `limit` letters (the server's rule, public_visibility.go).
 * A letter with an accent keeps its base letter in the word ("Bến" "ben",
 * "São" "sao"); its accent, split off, no longer splits the word in two
 * (2026-12-03: "Bến Gió Labs" made "be-n-gio-labs"). */
function siteSlugWords(value: string, limit: number) {
  return value
    .normalize("NFKD")
    .replace(/\p{M}+/gu, "")
    .toLowerCase()
    .replace(/[ßđðıøæœłþħŧ]/g, (letter) => SITE_SLUG_LETTERS[letter] ?? letter)
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, limit)
    .replace(/-+$/g, "");
}

/** An address someone typed, as it is asked for: its letters small, a "-" for its spaces and "_" ("AB07 Slug" →
 * "ab07-slug"). A letter an address can't take, or one past its 60, stays in it, and the server refuses it and says what an
 * address takes (public_visibility.go): left out here, "s303 새 길" was saved as "s303" with nothing said. */
export function typedSiteSlug(value: string) {
  return value.normalize("NFKC").toLowerCase().replace(/[\s_-]+/gu, "-").replace(/^-+|-+$/g, "");
}

export function expiryAt(choice: ExpiryChoice, now = Date.now()) {
  if (choice === "never") return "";
  const hours = choice === "1h" ? 1 : choice === "1d" ? 24 : 7 * 24;
  return new Date(now + hours * 60 * 60 * 1000).toISOString();
}

/** When a link that is to stop on a day picked on the calendar stops: as the day begins. Null for a day that has begun,
 * today's: the link would be closed from the press on, with nothing said of it. */
export function expiryOnDay({ year, month, day }: { year: number; month: number; day: number }, now = Date.now()) {
  const at = new Date(year, month - 1, day);
  return at.getTime() > now ? at.toISOString() : null;
}

/** The end a link keeps as it is turned on again: none once that has gone by, or the link would open the page to no one. */
export function expiryYetToCome(expiresAt: string | undefined, now = Date.now()) {
  return expiresAt && Date.parse(expiresAt) > now ? expiresAt : "";
}

/** People and groups to invite: by name or email, not already shared with,
 * and never the people named in `excludedUserIds` (the person sharing), with
 * `leadUserId` first when offered; `found` tells one the server found by these words. */
export function matchingPrincipalOptions(
  options: PublicMutationPrincipalOption[],
  permissions: Array<{ principalType: PublicMutationPrincipalType; principalId: string; principalUserId?: string }>,
  query: string,
  excludedUserIds: string[] = [],
  leadUserId = "",
  found: (option: PublicMutationPrincipalOption) => boolean = () => false,
) {
  const normalized = query.trim().toLocaleLowerCase();
  const leads = (option: PublicMutationPrincipalOption) => option.principalType === publicMutationPrincipalTypes.user && option.principalId === leadUserId;
  // Someone from the person's other workspaces is found by name, never suggested (workspace_principal_directory.go).
  return [...options.filter(leads), ...options.filter(option => !leads(option))].filter((option) => (
    (!normalized ? !option.colleague : personTextHolds(`${option.label} ${option.email}`, normalized) || found(option))
    && !(option.principalType === publicMutationPrincipalTypes.user && excludedUserIds.includes(option.principalId))
    && !permissions.some((permission) => (
      permission.principalType === option.principalType && permission.principalId === option.principalId
      // A guest who came in by an address this page is shared with has it already; one who only says the address is
      // theirs doesn't, and is picked by their account instead.
      || permission.principalType === publicMutationPrincipalTypes.email && (option.principalType === publicMutationPrincipalTypes.user
        ? permission.principalUserId === option.principalId
        : Boolean(option.email) && permission.principalId.trim().toLocaleLowerCase() === option.email.toLocaleLowerCase())
    ))
  )).slice(0, 8);
}

/** The field's test of an address: a name, one @ and a dotted
 * domain. "guest-a3" and "guest-a3@ex" invite no one. */
export function isInviteAddress(text: string) {
  return /^[^\s@]+@[^\s@.]+(\.[^\s@.]+)+$/u.test(text) && !endsValue(text);
}

/** The domains an address is most often in, offered after a name. */
export const INVITE_DOMAINS = ["gmail.com", "yahoo.com", "outlook.com"];

/** Words that match no one offer addresses to choose: common domains until a domain is begun, then what was typed.
 * Without domains to guess (a phone's invite screen) it is what was typed
 * alone. */
export function inviteAddressOptions(draft: string, domains: string[]): PublicMutationPrincipalOption[] {
  const typed = draft.trim();
  if (!typed) return [];
  const name = typed.endsWith("@") ? typed.slice(0, -1) : typed;
  return (name.includes("@") || !domains.length ? [typed] : domains.map(domain => `${name}@${domain}`)).map(address => ({
    principalType: publicMutationPrincipalTypes.email, principalId: address, label: address, email: "",
  }));
}

/** A comma, whichever keyboard's, finishes what came before it: addresses become chips, the rest is
 * named as not an address. What follows the last comma is still being typed. */
export function finishInviteDraft(draft: string) {
  if (!endsValue(draft)) return { typing: draft, addresses: [], invalid: [], finished: false };
  const { ended, typing } = valuesSoFar(draft);
  return { typing, addresses: ended.filter(isInviteAddress), invalid: ended.filter(part => !isInviteAddress(part)), finished: true };
}

/** Whether a share names the person reading: by account, or by the address they were invited at. */
export function shareIsYou(
  share: { principalType: string; principalId: string },
  user: { id: string; email?: string | null },
) {
  return share.principalType === publicMutationPrincipalTypes.user ? share.principalId === user.id
    : share.principalType === publicMutationPrincipalTypes.email && share.principalId.toLowerCase() === user.email?.toLowerCase();
}

export function principalForInvite(
  draft: string,
  selected: SelectedPrincipal | null,
) {
  const label = draft.trim().replace(/\s+/g, " ");
  if (selected && selected.label.toLocaleLowerCase() === label.toLocaleLowerCase()) return selected;
  return {
    label,
    principalType: publicMutationPrincipalTypes.email,
    principalId: label,
  } satisfies SelectedPrincipal;
}

/**
 * An address typed in the share field names the person the window offers
 * under it, a member or a guest, as choosing their row does — "공유하기"
 * with a known person's whole address typed shares with them, not
 * with the address.
 * An address no one offered is invited as an address.
 */
export function principalForTypedAddress(address: string, options: readonly PublicMutationPrincipalOption[]): SelectedPrincipal {
  const typed = address.trim().toLocaleLowerCase();
  const known = options.find(option => option.principalType === publicMutationPrincipalTypes.user
    && option.email.trim().toLocaleLowerCase() === typed);
  return known ? { label: known.label, principalType: known.principalType, principalId: known.principalId, guest: known.guest, restricted: known.restricted }
    : principalForInvite(address, null);
}

/**
 * Whom an address typed or pasted is for as it is shared with: the person
 * offered with it, else the one the server finds at it (`find`), as the
 * drive's share field settles an address. An address nobody proved names no
 * account to the server, so a page shared with it opened to no one, its
 * person signed in under that very address. Where the server finds no one, or
 * can't say, the address is invited.
 */
export async function principalAtAddress(
  address: string, offered: readonly PublicMutationPrincipalOption[], find: (address: string) => Promise<readonly PublicMutationPrincipalOption[]>,
): Promise<SelectedPrincipal> {
  const known = principalForTypedAddress(address, offered);
  // A server of an earlier release looks for no one by name.
  if (known.principalType === publicMutationPrincipalTypes.user || serverBeforePlatform()) return known;
  return find(address.trim()).then(found => principalForTypedAddress(address, found), () => known);
}

/**
 * What sharing says once it is done:
 * "〈이름〉님에게 초대 보냄" when everyone shared with is an address or a guest,
 * else "〈이름〉님과 공유" — with more than one, the first and how many
 * others, "〈이름〉님 외 2명에게 초대 보냄". Where an address's invitation mail went without
 * its link, or didn't go — no mail from this server, its turn still to come
 * or held back by the limits (lib/inviteMail.ts) — a line under it says so and where the link
 * is: its row's "초대 링크 복사", as the row itself says; its "초대했습니다"
 * names them in a list form (listNames).
 */
export function shareDoneNotice(shared: readonly SelectedPrincipal[], state: PublicMutationState | null, t: TFunction):
  { message: string; detail?: string } {
  const labels = shared.map(principal => principal.label), name = labels[0] ?? "", others = labels.length - 1;
  const invited = shared.every(principal => principal.principalType === publicMutationPrincipalTypes.email || principal.guest);
  const invitations = shared.flatMap(principal => state?.permissions.filter(permission => permission.signupToken
    && permission.principalType === principal.principalType
    && permission.principalId.toLocaleLowerCase() === principal.principalId.toLocaleLowerCase()) ?? []);
  const fates = invitations.map(permission => inviteMail(Boolean(state?.emailSends), permission.inviteMail ?? ""));
  // The one that most needs the link handed on is said.
  const mail = (["notSent", "limited", "failed", "waiting", "sentWithoutLink"] as const).find(fate => fates.includes(fate)) ?? "sent";
  if (mail !== "sent" && mail !== "sentWithoutLink") return { message: t("topBar:toast.invitedNoMail", { name: listNames(labels, t) }),
    detail: mail === "notSent" ? t("topBar:toast.invitedNoMailDetail")
      : mail === "waiting" ? t("topBar:toast.inviteMailLaterDetail",
        { ...inviteMailTime(Math.max(...invitations.map(permission => permission.mailWaitsUntil ?? 0))) })
      : mail === "limited" ? t("topBar:toast.inviteMailLimitedDetail") : t("topBar:toast.inviteMailFailedDetail") };
  const message = others > 0
    ? t(invited ? "topBar:toast.inviteSentToMore" : "topBar:toast.sharedWithMore", { name, count: others })
    : t(invited ? "topBar:toast.inviteSentTo" : "topBar:toast.sharedWith", { name });
  return mail === "sentWithoutLink" ? { message, detail: t("topBar:toast.inviteMailNoLinkDetail") } : { message };
}

export function siteNavigationCandidates(root: SharePage, pages: SharePage[], bound: number) {
  const pagesById = pageMapOf(pages), outOfTrash = outOfTrashIn(pages);
  return pages.filter((candidate) => {
    // The site's first page is its title, not a shortcut;
    // none in the trash or under a page in it (outOfTrashIn).
    if (candidate.id === root.id || candidate.workspaceId !== root.workspaceId || !outOfTrash(candidate)) return false;
    let current: SharePage | undefined = candidate;
    const visited = new Set<string>();
    while (current && !visited.has(current.id)) {
      if (current.id === root.id) return true;
      visited.add(current.id);
      current = current.parentId ? pagesById.get(current.parentId) : undefined;
    }
    return false;
  }).slice(0, bound);
}
