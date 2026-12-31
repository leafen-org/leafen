import { personValue, storePersonValue } from "@/lib/browserStorage";
import type { PeopleSearch } from "@/components/people/PeopleSearchFailed";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { Fragment, useEffect, useRef, useState, type ReactNode, type RefObject } from "react";
import { Trans, useTranslation } from "react-i18next";
import { ChevronLeft, InfoIcon, LinkIcon, Settings, X } from "@/icons/leafen";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { publicMutationPrincipalTypes, publicMutationRoles, type PublicMutationInheritedPerson, type PublicMutationOtherAccess, type PublicMutationPageAgents, type PublicMutationPermission,
  type PublicMutationPrincipalOption, type PublicMutationRole, type PublicMutationState } from "@/publicMutationWire.generated";
import { ShareAdvancedCount, TopBarShareAdvanced } from "./TopBarShareAdvanced";
import { TopBarShareGuestLinks } from "./TopBarShareGuestLinks";
import type { PageRulesAccess } from "./TopBarSharePageRules";
import type { WebLinkRole } from "./TopBarShareWebRole";
import { TopBarShareGeneralAccess, type GeneralAccessChange } from "./TopBarShareGeneralAccess";
import { TopBarShareInheritedGroups, TopBarShareInheritedRole, TopBarShareUnlinkBanner, type SharedAboveChanges } from "./TopBarShareInherited";
import { TopBarShareInviteField, type ShareAlreadyShared } from "./TopBarShareInviteField";
import { TopBarShareTeamspace, type TeamspaceShareGroup } from "./TopBarShareTeamspace";
import { DATABASE_SHARE_ROLES, sharePermissionLabel, shareRoleRank, TopBarSharePermissionPicker, type ShareRoleChoice } from "./TopBarSharePermissionPicker";
import { ShareRowTip, useShareRoleTip } from "./ShareRowTip";
import { SharePersonMark } from "./SharePersonMark";
import { SharePhoneInvite, SharePhonePerson, SharePhonePersonText, SharePhoneSearch, sharePhoneStyles as phoneCss } from "./TopBarSharePhone";
import { PhoneSheetGroup, PhoneSheetRow } from "@/components/shell/PhoneSheet";
import { invitationWaits, shareIsYou, shareParentHref, shareParentTitle, namedShare, sharePrincipalNote, sharesByPerson, shareTeamspaceName, shareUnlinkDefaultsHref, type SelectedPrincipal } from "./topBarShareModel";
import { styles } from "./topBarStyles";
import { serverUrl } from "@/lib/serverOrigin";
import { inviteMail, inviteMailTime } from "@/lib/inviteMail";
import { isClosedName } from "@/lib/closedMentions";
import access from "./TopBarShareAccess.module.css";
import headCss from "./TopBarShareHead.module.css";
import inherited from "./TopBarShareInherited.module.css";
import { useCopyNotice } from "@/lib/copyNotice";
import { ShareErrorLine } from "./ShareErrorLine";
import { ShareHelp } from "./TopBarShareHead";
import { MenuPartTitle } from "../MenuPartTitle";
import { SelfMark } from "@/components/people/SelfMark";
import { nameInitial } from "@/lib/nameInitial";
import { ownWords } from "@/lib/textDirection";
import { sharesThroughDevice } from "./shareThroughDevice";
import { pagesPagePath } from "@/lib/pagesAddressSpace.mjs";
import { guestsOffIn, outsideEmailOffIn, publishingOffIn, webLinkMade } from "@/lib/pageTurnedOff";
import { TurnedOffNote } from "./TurnedOffNote";

/**
 * Sharing presentation has no transport or authority of its own. The people and
 * agents who have the page come first, then who its link opens it to, with the
 * link's copy, then what is seldom needed.
 */
export function TopBarShareAccessPanel({ state, currentUser, disabled, busy, visible, focusRequest, inputRef, dialogRef, draft, onDraft, addressRows, invalidInvites,
  chips, onRemoveChip, candidates, onToggle, alreadyShared, inviting, onBack, onOpenInvite, role, onRole, onInvite, peopleSearch, searchingPeople,
  onPermission, onPermissionPages, onInheritedPages, onWorkspacePages, onRemove,
  message, onMessage, onGeneralAccess, writeNote, onWorkspaceRole, onHideFromSearch, onWebRole, expiresAt, onExpiry, advanced, onAdvanced, loadAgents,
  database, onAgentGrantScope, pageRules, propertyRules, onCopy, editRequest, pageTitle, subjectTitle, privateTop, onPrivateOwnerRole,
  onInheritedChange, onParentDefaults, onRelink, onTeamspaceRole, pageIcon, addressHint, onLeave,
  loadInheritedPeople, policyRefused = false, loading = false, inTrash = false, pageRowsFixed = false, held = "" }: {
  /** What holds the page for now, closing its sharing to its owner too; empty if nothing. */
  held?: string;
  /** A database's own window: what its page gives its people, teamspace and owner is changed in the page's window only. */
  pageRowsFixed?: boolean;
  /** The page's sharing is still being read: the rows it will show keep their place (2026-11-06: on a slow network they came in later and pushed "고급" and the copy link down under the pointer). */
  loading?: boolean;
  /** A share the note's rule refused: the note itself says so, in red. */
  policyRefused?: boolean;
  /** The page is in the trash, or under a page in it: its sharing reads as it is until it is restored. */
  inTrash?: boolean;
  state: PublicMutationState | null; currentUser: { id: string; email?: string | null; name?: string }; disabled: boolean; busy: boolean; visible: boolean; focusRequest: number;
  inputRef: RefObject<HTMLInputElement | null>; dialogRef: RefObject<HTMLDivElement | null>;
  draft: string; onDraft(next: string, composing: boolean): void; chips: SelectedPrincipal[]; onRemoveChip(chip: SelectedPrincipal): void;
  candidates: PublicMutationPrincipalOption[]; onToggle(option: PublicMutationPrincipalOption): void;
  addressRows: boolean; invalidInvites: string[];
  alreadyShared: ShareAlreadyShared[]; inviting: boolean; onBack(): void; onOpenInvite(): void;
  role: PublicMutationRole; onRole(next: PublicMutationRole): void; onInvite(): void;
  /** The search past the people read, and whether its answer is still to come (usePrincipalSearch). */
  peopleSearch: PeopleSearch; searchingPeople: boolean;
  onPermission(permission: PublicMutationPermission, role: PublicMutationRole): void;
  /** A database's share letting its people make pages in it, or no longer: its own, someone's from a page above, or everyone's in the workspace. */
  onPermissionPages(permission: PublicMutationPermission, makes: boolean): void;
  onInheritedPages(person: PublicMutationInheritedPerson, makes: boolean): void; onWorkspacePages(makes: boolean): void;
  onRemove(permission: PublicMutationPermission): void;
  message: string; onMessage(next: string): void;
  onGeneralAccess(change: GeneralAccessChange): Promise<boolean>;
  /** Words of the last change made on a row ("general" or "permission:<id>"), said under that row. */
  writeNote?: { at: string; text: string }; onWorkspaceRole(role: PublicMutationRole): void; onHideFromSearch(hide: boolean): void; expiresAt: string; onExpiry(expiresAt: string): void;
  onWebRole(role: WebLinkRole): void;
  /** "고급" is a screen of its own; its apps are read as it opens. */
  advanced: boolean; onAdvanced(next: boolean): void; loadAgents(signal: AbortSignal): Promise<PublicMutationPageAgents>; database: boolean;
  onAgentGrantScope(scope: "full_access" | "access"): void; pageRules: PageRulesAccess;
  /** The organization module's "속성 사용 권한" in "고급", where it is attached. */
  propertyRules: ReactNode;
  onCopy(): void;
  /** Asking for edit access, where someone who may only read or comment can ask. */
  editRequest: ReactNode;
  /** The page's title, which its people's menus name; sharing inherited from the pages above, and a page unlinked from it. */
  pageTitle: string;
  /** A database opened on its own, whose window this is: its own shares are had by it, which their menus name. */
  subjectTitle?: string;
  /** Said under "링크 복사" where the address opens on this computer alone (LocalAddressHint). */
  addressHint: ReactNode;
  /** The window closes, for a setting opened from it. */
  onLeave(): void;
  /** The title of the page at the top of the pages above it, where the reader sees one: a private page's owner has their access by it. */
  privateTop?: string;
  /** A private page's owner's role here, or none (null), changed as anyone's from a page above. */
  onPrivateOwnerRole(role: PublicMutationRole | null): void;
  onInheritedChange(person: PublicMutationInheritedPerson, role: PublicMutationRole | null, teamspace?: boolean): void;
  /** Opens where an unlinked page's defaults are (shareUnlinkDefaultsHref). */
  onParentDefaults(href: string): void; onRelink(): void;
  /** A teamspace page's owners' or members' role there. */
  onTeamspaceRole(group: TeamspaceShareGroup, role: ShareRoleChoice): void;
  /** A page above's own icon, where the window knows the page. */
  pageIcon(pageId: string): ReactNode;
  /** Everyone a page above gives this page, every window of them. */
  loadInheritedPeople(pageAboveId: string): Promise<PublicMutationInheritedPerson[]>;
}) {
  const { t } = useTranslation("topBar");
  const roleTip = useShareRoleTip();
  // An address no account has yet: where the server sends no mail, a manager
  // copies its sign-up link to hand on.
  // The row's words stay while a toast says it was copied, as the share menu's "링크 복사".
  const notice = useCopyNotice();
  function copyInviteLink(permission: PublicMutationPermission) {
    if (!state || !permission.signupToken) return;
    void notice(serverUrl(`${pagesPagePath(encodeURIComponent(state.pageId))}#invitation=${encodeURIComponent(permission.signupToken)}`), t("copiedLink"));
  }
  const { phone } = useSidebarLayout(true);
  const advancedButton = useRef<HTMLButtonElement>(null), wasAdvanced = useRef(false);
  // Back from "고급", focus returns to it. Going there, the button goes with
  // the screen and takes the focus with it (data-focus-leaves; TopBarShareAdvanced).
  useEffect(() => { if (wasAdvanced.current && !advanced) advancedButton.current?.focus(); wasAdvanced.current = advanced; }, [advanced]);
  // "고급" opened from the invite step's guest link row starts on a new link's choices.
  const [guestLinkFirst, setGuestLinkFirst] = useState(false);
  useEffect(() => { if (!advanced) setGuestLinkFirst(false); }, [advanced]);
  // Someone without full access reads who has the page: the same window with the roles as words, nothing to invite
  // with, and "편집 권한 요청" where they may only read or comment.
  const manages = state?.canManage !== false;
  // A page in the trash, or under a page in it, keeps its sharing as it is
  // until it is restored: the window reads it — the field and "공유하기"
  // greyed, every role as words — while "고급" and "링크 복사" stay; the server refuses its changes too.
  const shares = manages && !inTrash;
  // A database opened on its own shows its page's rows as they are: a change there would be the page's, not the
  // database's. One of the page's people is given more there all the same, by a share of the database's own (widensOnly).
  // A database's shares, its own or a full-page one's as its page, have its roles, content edit among them.
  const pageShares = shares && !pageRowsFixed, ownRoles = state?.contentEdit ? DATABASE_SHARE_ROLES : undefined;
  // One kept for a connection before a page was shared with one as its menu does opens nothing: its row says so and only takes it off.
  const opensNothing = (permission: PublicMutationPermission) => permission.principalType === publicMutationPrincipalTypes.integration;
  const rolesOf = (permission: PublicMutationPermission) => opensNothing(permission) ? [permission.role] : ownRoles;
  // A guest or a restricted member without full access reads only their own
  // line of the people, whether they read, comment or edit (the server sends
  // no other); how the page is open and "고급" stay, as words.
  const ownLineOnly = state?.ownLineOnly === true;
  // A restricted member's window: the field and
  // "공유하기" greyed, "제한됨" on their own line, no band asking for edit access.
  const restrictedReader = ownLineOnly && state?.viewerGuest !== true;
  // A member who may only read or comment has the same window as one who edits, the field greyed.
  const memberReader = state?.viewerGuest !== true
    && (state?.viewerRole === publicMutationRoles.view || state?.viewerRole === publicMutationRoles.comment);
  // A guest with full access shares with people; the rest stays as words.
  const guestManager = manages && state?.viewerGuest === true;
  // The invite step's row for one with no address: "고급" opens on a new guest invite link's choices.
  const guestLink = shares && state && !guestManager && state.guestsAllowed !== false
    ? () => { setGuestLinkFirst(true); onBack(); onAdvanced(true); } : undefined;
  const readStrip = state && !manages && editRequest && (state.viewerRole === publicMutationRoles.view || state.viewerRole === publicMutationRoles.comment)
    ? <div className={access.readStrip} data-share-read-strip>
      <span>{t(state.viewerRole === publicMutationRoles.comment ? "readOnlyStripComment" : "readOnlyStrip")}</span>{editRequest}</div> : null;
  if (advanced && !inviting) return <TopBarShareAdvanced state={state} loadAgents={loadAgents} database={database} disabled={disabled || !manages}
    pageRules={pageRules} propertyRules={propertyRules} guestLinks={shares && state && !guestManager
      ? <TopBarShareGuestLinks workspaceId={state.workspaceId} pageId={state.pageId} disabled={disabled}
        guestsOff={guestsOffIn(state)} startMaking={guestLinkFirst} onLeave={onLeave} /> :
      null}
      onAgentGrantScope={onAgentGrantScope} onBack={() => onAdvanced(false)} />;
  // What security settings keep off, and whose switch it is: people from outside, over the people; the web, under general access.
  const outsideOff = guestsOffIn(state) ?? outsideEmailOffIn(state), publishingOff = publishingOffIn(state);
  const invitesOff = shares && outsideOff ? <TurnedOffNote what={state?.guestsAllowed === false ? "guests" : "external_email"} off={outsideOff} onOpen={onLeave}
    className={`${styles.shareSecurityNote} ${policyRefused ? styles.shareSecurityNoteRefused : ""}`}
    role={policyRefused ? "alert" : undefined} data-share-invites-limited="" /> : null;
  const publishingNote = shares && publishingOff ? <TurnedOffNote what="publishing" off={publishingOff} onOpen={onLeave}
    shut={state?.site?.published ? t("webShutSite") : ""} className={styles.shareSecurityNote} data-share-publishing-off="" /> : null;
  const owner = state?.accessOwner;
  const teamspace = state?.teamspace ?? null;
  // The full access row is the one line of the person it names: a share of their own beside it is not drawn again
  // (2026-12-02: a new owner read "full access" and "can edit" for themselves), and with no one holding the page by
  // their role — a teamspace's page its workspace's owner can't open — there is no such row (publicMutationFullAccessHolder).
  // Nor where the page's row names them already, as a database's window does a private page's owner (databasePageShareGroup).
  const holderShown = Boolean(state && !ownLineOnly && owner?.principalId
    && !state.inheritedGroups?.some(group => group.people.some(person => (person.userId || person.principalId) === owner.principalId)));
  const people = sharesByPerson(state?.permissions ?? []).map(item => namedShare(item, t)).filter(item => !holderShown
    || (item.principalUserId || (item.principalType === "user" ? item.principalId : "")) !== owner?.principalId);
  // Their own line first.
  const ownFirst = { mine: people.filter(item => shareIsYou(item, currentUser)), others: people.filter(item => !shareIsYou(item, currentUser)) };
  // Their own line even where only a group gives them the page — its
  // teamspace, everyone in the workspace, a page above — with the role they
  // hold here as words; its tip says
  // only that they have access (seen once). None where a line of the window
  // is already theirs: a share of their own, or the owner's row.
  const viewerRole = state && !ownFirst.mine.length && !owner?.isCurrent && state.viewerRole ? state.viewerRole : null;
  const viewerName = currentUser.name || currentUser.email || "";
  // Everyone in the workspace making pages, so does a member with no line of their own.
  const viewerPages = { makes: state?.workspacePermission?.createPages === true && state.viewerGuest !== true };
  // Where they share the page, its menu opens:
  // headed by that group, the roles below theirs and "제거" greyed — there is no share of theirs to lower or
  // take away — and a line that choosing a role here sets one of their own over what they have from above.
  const viewerPicker = (person?: ReactNode) => viewerRole ? <TopBarSharePermissionPicker more={Boolean(person)} person={person}
    value={viewerRole} roles={ownRoles} pages={viewerPages} minimumRole={viewerRole} removeDisabled disabled={disabled} readOnly={!shares} note={t("teamspaceRoleNote")}
    current={state?.viewerAccess ? groupAccess(state.viewerAccess) : undefined}
    onChange={() => undefined} onRemove={() => undefined} /> : null;
  const viewerText = <SharePhonePersonText name={viewerName} you guest={<SharePersonMark guest={state?.viewerGuest} />}
    role={viewerRole ? sharePermissionLabel(viewerRole, t, viewerPages.makes) : ""} />;
  // Every person's menu heads with where their role comes from. The full access row's is held — a private page's
  // owner's on their page, else the workspace owner's on every page — which
  // no choice here changes: their menu shows it, greyed. The workspace
  // owner's is named by its "Owners of <workspace>"
  // row, in "via …" words.
  // A database opened on its own heads its own shares' menus with its name,
  // not its page's.
  const pageAccess = <Trans t={t} i18nKey="topBar:pageAccessVia" values={{ title: subjectTitle || pageTitle }} components={{ b: <strong /> }} />;
  const ownerAccess = <Trans t={t} i18nKey="topBar:ownerAccessVia" values={{ name: state?.workspaceName ?? "" }} components={{ b: <strong /> }} />;
  // A group's: everyone at the workspace, a teamspace, or a page above, in "via …" words for each.
  // One closed to the reader is said as such, a teamspace as a teamspace.
  const groupAccess = (other: PublicMutationOtherAccess) => other.source === "page" || (other.source === "teamspace" && isClosedName(other.label))
    ? <Trans t={t} i18nKey="topBar:pageAccessVia" values={{ title: other.source === "page" ? shareParentTitle({ title: other.label, database: other.database })
      : shareTeamspaceName(other.label) }} components={{ b: <strong /> }} />
    : <Trans t={t} i18nKey={other.source === "workspace" ? "topBar:everyoneAccessVia" : "topBar:teamspaceAccessVia"} values={{ name: other.label }}
      components={{ b: <strong /> }} />;
  // A share's menu names the group the person has the page by where it gives as much as the share does; else the page's own share. The role it heads with is what they have.
  // Its people making pages in the database: a switch where shares of it are changed here and say so (contentEdit,
  // the server's word for a database with items of its own), else as its words read.
  const everyoneMakes = state?.workspacePermission?.createPages === true;
  const pagesOf = (permission: PublicMutationPermission) => ({ makes: permission.createPages === true, given: everyoneMakes && !permission.guest,
    onChange: state?.contentEdit && !pageRuleSaid(permission, t) && !opensNothing(permission) ? (makes: boolean) => onPermissionPages(permission, makes) : undefined });
  const heldBy = (permission: PublicMutationPermission) => {
    const other = permission.otherAccess;
    // One that lets its person make pages gives more than the same role without: it is the share's own to name.
    const ownPages = permission.createPages === true && other?.role === permission.role && !(other.source === "workspace" && everyoneMakes);
    return other && !ownPages && shareRoleRank(other.role) >= shareRoleRank(permission.role)
      ? { current: groupAccess(other), currentRole: other.role } : { current: pageAccess };
  };
  // A private page's owner has it by the private page at the top, which their menu names, as the page above is named
  // for a page under a private page ("〈top〉 사용자 사용 권한"): named for the page itself, the row of the page's
  // own maker on a page under someone's private page read as a grant made here. Their role changes and comes off as
  // anyone's from a page above, under the line that changing it sets aside what the page above gives where the page follows it.
  // The workspace owner's full access on a teamspace's pages stays held: no choice here changes it.
  const privateOwner = owner?.privatePage === true;
  const holderTop = privateOwner && privateTop ? privateTop : pageTitle;
  const holderAccess = privateOwner
    ? <Trans t={t} i18nKey="topBar:pageAccessVia" values={{ title: holderTop }} components={{ b: <strong /> }} /> : ownerAccess;
  const holderRole = owner?.role ?? publicMutationRoles.fullAccess;
  const ownerPicker = (person?: ReactNode) => <TopBarSharePermissionPicker more={Boolean(person)} person={person} value={holderRole} roles={ownRoles}
    disabled={disabled} readOnly={!pageShares} held={!privateOwner} current={holderAccess}
    note={privateOwner && holderTop !== pageTitle && !state?.shareUnlink ? t("teamspaceRoleNote") : undefined}
    onChange={role => { if (privateOwner && role !== "none") onPrivateOwnerRole(role); }}
    onRemove={privateOwner ? () => onPrivateOwnerRole(null) : undefined} />;
  // A linked page that gives someone a role of its own over one from above
  // says it differs from its parent, the
  // parent's name opening it; a database's in its own words.
  const differsNote = state?.shareDiffers && !state.shareUnlink ? <div className={inherited.banner} role="note" data-share-differs>
    <span><Trans t={t} i18nKey={database ? "topBar:differsFromDatabase" : "topBar:differsFrom"} values={{ title: shareParentTitle({ title: state.shareDiffers.parentTitle, database: state.shareDiffers.parentDatabase }) }}
      components={{ page: <a className={inherited.bannerLink} href={shareParentHref(state.shareDiffers, currentUser.id)} /> }} /></span></div> : null;
  // What may be changed of someone the page has from above, in their row and where the invite field finds them.
  const aboveChanges: SharedAboveChanges = { disabled, readOnly: !shares || guestManager, widensOnly: pageRowsFixed, teamspaceMemberRole: state?.teamspace?.role,
    roles: ownRoles, onChange: onInheritedChange, onPages: state?.contentEdit ? onInheritedPages : undefined };
  // An unlinked page's name in its band and "기본값 보기" go where its parent's opens (shareUnlinkDefaultsHref).
  const unlinkHref = state?.shareUnlink ? shareUnlinkDefaultsHref(state.shareUnlink, currentUser.id) : "";
  // A phone's: the field opens
  // the invite screen over it; each person's role is under their name and
  // their "⋯" opens "사용 권한 변경"; a line, then the rest.
  if (phone) {
    const face = (userId: string | undefined, name: string, principalType = "user") => principalType === "user"
      ? <PersonAvatar className={phoneCss.avatar} userId={userId} name={name} size={40} />
      : <span className={`${phoneCss.avatar} ${styles.shareAvatar}`}>{nameInitial(name)}</span>;
    const ownerText = <SharePhonePersonText name={owner?.label ?? ""} you={Boolean(owner?.isCurrent)} role={sharePermissionLabel(holderRole, t)} />;
    const phonePermission = (permission: PublicMutationPermission) => {
        const ruled = pageRuleSaid(permission, t);
        const you = shareIsYou(permission, currentUser);
        const guest = <SharePersonMark guest={permission.guest} restricted={permission.restricted} />;
        const text = <SharePhonePersonText name={permission.principalLabel} you={you} guest={guest}
          role={ruled || (opensNothing(permission) ? t("integration") : sharePermissionLabel(permission.role, t, permission.createPages))} />;
        return <SharePhonePerson key={permission.id} face={face(permission.principalUserId || permission.principalId, permission.principalLabel, permission.principalUserId ? "user" : permission.principalType)}
          data={{ "data-share-permission-row": permission.principalType }}>
          {text}
          {/* A page-level rule's share changes with its rule. */}
          <TopBarSharePermissionPicker more value={permission.role} disabled={disabled || Boolean(ruled)} readOnly={!shares} {...heldBy(permission)} roles={rolesOf(permission)}
            pages={pagesOf(permission)} minimumRole={keptRole(permission)}
            person={<>{face(permission.principalUserId || permission.principalId, permission.principalLabel, permission.principalUserId ? "user" : permission.principalType)}{text}</>}
            onChange={next => { if (next !== "none") onPermission(permission, next); }} onRemove={ruled ? undefined : () => onRemove(permission)}
            extra={permission.signupToken ? <PhoneSheetGroup>
              <PhoneSheetRow icon={<LinkIcon size="small" />} label={t("copyInviteLink")} more={false}
                data={{ "data-share-invite-copy": "" }} onPress={() => void copyInviteLink(permission)} />
            </PhoneSheetGroup> : undefined} />
        </SharePhonePerson>;
    };
    const phoneRow = (permission: PublicMutationPermission) => {
      const said = writeNote?.at === `permission:${permission.id}` ? writeNote.text : "";
      return <Fragment key={permission.id}>{phonePermission(permission)}
        <ShareErrorLine text={said} className={styles.shareError} data-share-row-note /></Fragment>;
    };
    return <div className={styles.sharePanel} data-share-panel="share">
      <MenuPartTitle name="people" className={phoneCss.partTitle} />
      {manages ? <SharePhoneSearch disabled={disabled || !shares} onOpen={onOpenInvite} /> : null}
      {inviting ? <SharePhoneInvite query={draft} onQuery={onDraft} chips={chips} onRemoveChip={onRemoveChip} candidates={candidates} onToggle={onToggle}
        addressRows={addressRows} invalidInvites={invalidInvites} alreadyShared={alreadyShared} onGuestLink={searchingPeople ? undefined : guestLink}
        role={role} roles={ownRoles} onRole={onRole} disabled={disabled} busy={busy} peopleSearch={peopleSearch}
        selfId={currentUser.id} onSubmit={onInvite} onCancel={onBack} /> : null}
      {invitesOff}
      {readStrip}
      {state?.shareUnlink ? <TopBarShareUnlinkBanner key={state.pageId} unlink={state.shareUnlink} database={database} href={unlinkHref}
        disabled={disabled || !shares} onDefaults={() => onParentDefaults(unlinkHref)} onRestore={onRelink} /> : null}
      {differsNote}
      {ownFirst.mine.map(phoneRow)}
      {viewerRole ? <SharePhonePerson face={face(currentUser.id, viewerName)} data={{ "data-share-viewer-row": "" }}>{viewerText}
        {viewerPicker(<>{face(currentUser.id, viewerName)}{viewerText}</>)}</SharePhonePerson> : null}
      {!state && loading ? <SharePhonePerson face={<span className={phoneCss.avatar} />} data={{ "data-share-loading": "" }}><span /></SharePhonePerson> : null}
      {holderShown ? <SharePhonePerson face={face(owner?.principalId, owner?.label ?? "")} data={{ "data-share-access-owner": "" }}>
        {ownerText}
        {ownerPicker(<>{face(owner?.principalId, owner?.label ?? "")}{ownerText}</>)}
      </SharePhonePerson> : null}
      {ownFirst.others.map(phoneRow)}
      <TopBarShareInheritedGroups groups={state?.inheritedGroups ?? []} {...aboveChanges} pageIcon={pageIcon} teamspaceIcon={state?.teamspace?.icon} loadPeople={loadInheritedPeople} />
      {teamspace && !ownLineOnly ? <TopBarShareTeamspace teamspace={teamspace} roles={ownRoles} disabled={disabled} readOnly={!pageShares} linked={!state?.shareUnlink} onChange={onTeamspaceRole} /> : null}
      {manages && !ownLineOnly ? <AgentAccessCard userId={currentUser.id} database={database} phone /> : null}
      <div className={phoneCss.foot}>
        <MenuPartTitle name="link" className={phoneCss.partTitle} />
        {!state && loading ? <div aria-hidden="true" data-share-loading><div className={phoneCss.general} /></div> : null}
        {state ? <TopBarShareGeneralAccess state={state} roles={ownRoles} disabled={disabled} readOnly={!shares || guestManager}
          onAccess={onGeneralAccess} note={writeNote?.at === "general" ? writeNote.text : ""} onRole={onWorkspaceRole} onPages={state.contentEdit ? onWorkspacePages : undefined}
          onHideFromSearch={onHideFromSearch} onWebRole={onWebRole}
          expiresAt={expiresAt} onExpiry={onExpiry} /> : null}
        {publishingNote}
        <button type="button" className={phoneCss.copy} data-menu-item data-share-copy-link onClick={onCopy}>{t(sharesThroughDevice() ? "shareLink" : "copyLink")}</button>
        {/* What a web link or a site lets anyone see, under "링크 복사" ("링크 공유" on a phone, shareThroughDevice.ts) on a touch screen. */}
        {webLinkMade(state) || state?.published ? <p className={phoneCss.webNote} data-share-web-note={publishingOff ? "shut" : "open"}>
          <InfoIcon size="small" aria-hidden="true" /><span>{t(publishingOff ? "webShutPage" : "webLinkNote")}</span></p> : null}
        {addressHint}
        <button ref={advancedButton} type="button" className={phoneCss.advanced} data-share-advanced-open data-focus-leaves onClick={() => onAdvanced(true)}>
          <Settings size="regular" aria-hidden="true" /> {t("advanced")}
          <ShareAdvancedCount state={state} />
        </button>
      </div>
    </div>;
  }
  // A page-level rule's share changes with its rule.
  const permissionPicker = (permission: PublicMutationPermission) => pageRuleSaid(permission, t)
    ? <span className={styles.sharePermission} data-share-rule-role>{sharePermissionLabel(permission.role, t, permission.createPages)}</span>
    : <TopBarSharePermissionPicker value={permission.role} disabled={disabled} readOnly={!shares} {...heldBy(permission)} roles={rolesOf(permission)} pages={pagesOf(permission)}
      minimumRole={keptRole(permission)}
      onChange={next => { if (next !== "none") onPermission(permission, next); }} onRemove={() => onRemove(permission)} />;
  // Who has it already keeps their role's menu while searching.
  const alreadySharedRole = (row: ShareAlreadyShared) => {
    if (row.above) return <TopBarShareInheritedRole {...row.above} {...aboveChanges} />;
    if (row.key === `owner:${owner?.principalId}`) return ownerPicker();
    const permission = state?.permissions.find(item => item.id === row.key);
    return permission ? permissionPicker(permission) : null;
  };
  const permissionRow = (permission: PublicMutationPermission) => { const invited = Boolean(permission.signupToken) && invitationWaits(permission);
    const rule = pageRuleSaid(permission, t), note = rule ? rule
        // Mail not sent — none from this server, its turn still to come, held back by the limits or failed — or sent from a
        // server with no public address and so without its link: the link is here (lib/inviteMail.ts).
        : invited && inviteMail(Boolean(state?.emailSends), permission.inviteMail ?? "") === "waiting"
          ? t("emailLater", { ...inviteMailTime(permission.mailWaitsUntil ?? 0) })
        : invited && ["notSent", "limited", "failed"].includes(inviteMail(Boolean(state?.emailSends), permission.inviteMail ?? "")) ? t("emailNotSent")
        : invited && inviteMail(Boolean(state?.emailSends), permission.inviteMail ?? "") === "sentWithoutLink" ? t("emailNoLink")
        : sharePrincipalNote({ principalType: permission.principalType, label: permission.principalLabel, email: permission.principalEmail, principalId: permission.principalId }, t);
      const said = writeNote?.at === `permission:${permission.id}` ? writeNote.text : "";
      return <Fragment key={permission.id}><div className={styles.shareRow} data-share-row
        data-share-permission-row={permission.principalType}>
        {/* An address someone joined by is that person, with their face. */}
        {permission.principalType === "user" || permission.principalUserId
          ? <PersonAvatar className={styles.shareAvatar} userId={permission.principalUserId || permission.principalId} name={permission.principalLabel} size={32} />
          : <span className={styles.shareAvatar}>{nameInitial(permission.principalLabel)}</span>}
        {/* An invitation nobody has come in by opens to no one yet, an account that says the address is its own neither. */}
        <ShareRowTip className={styles.shareText} text={invited ? t("invitationWaits", { address: permission.principalLabel })
          : opensNothing(permission) ? note : roleTip(permission.principalLabel, permission.role)}>
          <span className={inherited.name}><span {...ownWords()} data-own-tip="">{permission.principalLabel}{shareIsYou(permission, currentUser)
            ? <SelfMark className={styles.shareYou} text={t("youMark")} /> : null}</span>
            <SharePersonMark guest={permission.guest} restricted={permission.restricted} /></span>
          {note || permission.signupToken ? <span {...(note === permission.principalEmail ? ownWords("ltr") : undefined)}>{note}
            {/* Where the server sends no mail, the link to hand on; under the address so the row stays face, name and role. */}
            {permission.signupToken ? <>{note ? " · " : null}<button type="button" className={access.inviteLinkCopy} data-share-invite-copy onClick={() => void copyInviteLink(permission)}>
              {t("copyInviteLink")}
            </button></> : null}</span> : null}</ShareRowTip>
        {permissionPicker(permission)}
      </div><ShareErrorLine text={said} className={styles.shareError} data-share-row-note /></Fragment>;
  };
  return <div className={styles.sharePanel} data-share-panel="share" data-share-inviting={inviting ? "true" : undefined}>
    {inviting ? <div className={access.stepHeader} data-share-invite-step>
      <button type="button" aria-label={t("backToSharing")} onClick={onBack}><ChevronLeft size="regular" aria-hidden="true" /></button>
      <span>{t("inviteStep")}</span>
    </div> : <MenuPartTitle name="people" className={headCss.partTitle} />}
    {/* One who can edit but not share, a member who may only read or comment (the band asking for edit
        access under it), and a restricted member see the field greyed, its tip saying sharing takes full
        access and to ask for it, the window's way to more access (lockedReason); its owner sees it so too while the page is held, its tip what holds it. */}
    {manages || (held && state?.viewerRole === publicMutationRoles.fullAccess) || state?.viewerRole === publicMutationRoles.edit || restrictedReader || memberReader ?
      <TopBarShareInviteField inputRef={inputRef} dialogRef={dialogRef} query={draft} onQuery={onDraft} chips={chips}
        onRemoveChip={onRemoveChip}
      candidates={candidates} onToggle={onToggle} addressRows={addressRows} invalidInvites={invalidInvites} alreadyShared={alreadyShared} alreadySharedRole={alreadySharedRole} inviting={inviting}
      disabled={disabled || !shares} visible={visible} focusRequest={focusRequest} role={role} roles={ownRoles} onRole={onRole} onSubmit={onInvite} onOpen={onOpenInvite}
      message={message} onMessage={onMessage} lockedReason={manages ? undefined : held || t("inviteNeedsFullAccess")}
      peopleSearch={peopleSearch}
      onGuestLink={searchingPeople ? undefined : guestLink} /> : null}
    {invitesOff}
    {!inviting ? <>
      {readStrip}
      {state?.shareUnlink ? <TopBarShareUnlinkBanner key={state.pageId} unlink={state.shareUnlink} database={database} href={unlinkHref}
        disabled={disabled || !shares} onDefaults={() => onParentDefaults(unlinkHref)} onRestore={onRelink} /> : null}
      {differsNote}
      {ownFirst.mine.map(permissionRow)}
      {viewerRole ? <div className={styles.shareRow} data-share-row data-share-viewer-row>
        <PersonAvatar className={styles.shareAvatar} userId={currentUser.id} name={viewerName} size={32} />
        <ShareRowTip className={styles.shareText} text={t("rowTipHasAccess", { name: viewerName })}>
          <span className={inherited.name}><span {...ownWords()} data-own-tip="">{viewerName}<SelfMark className={styles.shareYou} text={t("youMark")} /></span>
            <SharePersonMark guest={state?.viewerGuest} /></span>
          {currentUser.email ? <span {...ownWords("ltr")}>{currentUser.email}</span> : null}</ShareRowTip>
        {viewerPicker()}
      </div> : null}
      {!state && loading ? <div className={styles.shareRow} aria-hidden="true" data-share-loading /> : null}
      {holderShown ? <div className={styles.shareRow} data-share-row data-share-access-owner>
        <PersonAvatar className={styles.shareAvatar} userId={owner?.principalId} name={owner?.label} size={32} />
        <ShareRowTip className={styles.shareText} text={roleTip(owner?.label ?? "", holderRole)}>
          <span data-share-access-owner-name {...ownWords()} data-own-tip="">{owner?.label}{owner?.isCurrent ? <SelfMark className={styles.shareYou} text={t("youMark")} /> : null}</span>
          {owner?.email ? <span {...ownWords("ltr")}>{owner.email}</span> : null}</ShareRowTip>
        {ownerPicker()}
      </div> : null}
      {ownFirst.others.map(permissionRow)}
      <TopBarShareInheritedGroups groups={state?.inheritedGroups ?? []} {...aboveChanges} pageIcon={pageIcon} teamspaceIcon={state?.teamspace?.icon} loadPeople={loadInheritedPeople} />
      {teamspace && !ownLineOnly ? <TopBarShareTeamspace teamspace={teamspace} roles={ownRoles} disabled={disabled} readOnly={!pageShares} linked={!state?.shareUnlink} onChange={onTeamspaceRole} /> : null}
      {manages && !ownLineOnly ? <AgentAccessCard userId={currentUser.id} database={database} /> : null}
      <div className={headCss.part}><MenuPartTitle name="link" className={headCss.partTitle} /></div>
      {!state && loading ? <div aria-hidden="true" data-share-loading><div className={access.generalRow} /></div> : null}
      {state ? <TopBarShareGeneralAccess state={state} roles={ownRoles} disabled={disabled} readOnly={!shares || guestManager}
        onAccess={onGeneralAccess} note={writeNote?.at === "general" ? writeNote.text : ""} onRole={onWorkspaceRole} onPages={state.contentEdit ? onWorkspacePages : undefined}
        onHideFromSearch={onHideFromSearch} onWebRole={onWebRole}
        expiresAt={expiresAt} onExpiry={onExpiry} /> : null}
      {publishingNote}
      <div className={headCss.linkActions}>
        <button type="button" className={access.copyButton} data-menu-item data-share-copy-link onClick={onCopy}>
          <LinkIcon size="tiny" aria-hidden="true" /> {t("copyLink")}
        </button>
      </div>
      {addressHint}
      <div className={access.foot}>
        <button ref={advancedButton} type="button" className={access.footButton} data-share-advanced-open data-focus-leaves onClick={() => onAdvanced(true)}>
          <Settings size="regular" aria-hidden="true" /> {t("advanced")}
          <ShareAdvancedCount state={state} />
        </button>
        <ShareHelp />
      </div>
    </> : null}
  </div>;
}

/** The line under a share a page-level rule gave: by which property, or by one its reader doesn't see. */
function pageRuleSaid(permission: PublicMutationPermission, t: ReturnType<typeof useTranslation>["t"]): string {
  if (!permission.rule && !permission.ruleCreator && !permission.ruleClosed) return "";
  return t("topBar:viaPageRule", { property: permission.rule || t(permission.ruleClosed ? "topBar:ruleClosed" : "topBar:ruleCreator") });
}

/**
 * The least role a person's menu offers on their share here: what their
 * teamspace or everyone in the workspace gives them on the page anyway
 * (otherAccess) — a share only widens what they have, so a lower one would
 * change nothing. The maker's own row too, "제거" left as it
 * is. A share on a page above is not counted here.
 */
function keptRole(permission: PublicMutationPermission): PublicMutationRole | undefined {
  const other = permission.otherAccess;
  return other && other.source !== "page" ? other.role : undefined;
}

const AGENT_CARD_DISMISSED = "share-agent-access-card-dismissed";

/**
 * Says where agents' access is set — a database's where its page rules are too; put away, it stays away for that person.
 */
function AgentAccessCard({ userId, database, phone = false }: { userId: string; database: boolean; phone?: boolean }) {
  const { t } = useTranslation("topBar");
  const [dismissed, setDismissed] = useState(() => personValue(AGENT_CARD_DISMISSED, { userId }) === "1");
  if (dismissed) return null;
  return <div className={access.agentCard} data-share-agent-card data-phone={phone ? "true" : undefined}>
    <span>{t(database ? "agentAccessCardDatabase" : "agentAccessCard")}</span>
    <button type="button" aria-label={t("agentAccessCardDismiss")} data-share-agent-card-dismiss
      onClick={() => { storePersonValue(AGENT_CARD_DISMISSED, "1", { userId }); setDismissed(true); }}>
      <X size="tiny" aria-hidden="true" />
    </button>
  </div>;
}
