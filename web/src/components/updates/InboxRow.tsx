import { personDistinction } from "@/lib/peopleDirectory";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { CheckIcon } from "@/icons/leafen";
import { useRef, useState, type ReactNode } from "react";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { useTranslation } from "react-i18next";
import type { CommentActorProfile } from "@/commentWire.generated";
import {
  AlarmIcon, ArchiveIcon, Bell, CommentIcon, FileText, FlagIcon, LightningIcon, MarkReadIcon, MarkUnreadIcon, ServerAppsIcon, UnarchiveIcon,
  VerifiedIcon,
} from "@/icons/leafen";
import { deadlineNoticeIdOf } from "@/lib/deadlines";
import { listedPageNameKind } from "@/lib/pageTitle";
import { usePageNames } from "@/lib/pageNames";
import { activeDateLocale } from "@/lib/i18n";
import { sanitizeTextSpans } from "@/lib/textOperations";
import { WayTrans } from "@/lib/WayTrans";
import type { TextSpan } from "@/lib/types";
import { closedMentionLabel, isClosedMentionText, lineWithClosedMentions, mentionWordsAsRead } from "@/lib/closedMentions";
import { dateMentionDisplayText } from "../editor/dateMentions";
import { RichTextCellText } from "../database/RichTextCellText";
import { noticeConnectionAuthor } from "../comments/commentModel";
import { SuggestionSummary } from "../comments/SuggestionSummary";
import { suggestionFacts } from "../comments/suggestionModel";
import { PropertyTypeIcon } from "../database/PropertyTypeIcon";
import { listedPageIcon, PageIconGlyph, WorkspaceIconGlyph, workspaceIconKind } from "../page/PageIcon";
import { noticeSaidLine, noticeSaidTitle } from "./noticeSaid";
import type { useAccessRequestDecisions } from "./useAccessRequestDecisions";
import { InboxAccessRequest } from "./InboxAccessRequest";
import { InboxGuestAsk } from "./InboxGuestAsk";
import { InboxPermissionChange } from "./InboxPermissionChange";
import { InboxPropertyChanges } from "./InboxPropertyChanges";
import { permissionLineContext } from "./permissionLine";
import type { useDeadlineAcknowledgements } from "./useDeadlineAcknowledgements";
import type { useGuestAsks } from "./useGuestAsks";
import { InboxTeamspaceJoin } from "./InboxTeamspaceJoin";
import type { useTeamspaceJoinAnswers } from "./useTeamspaceJoinAnswers";
import {
  accessRequestIdOf, guestAskIdOf, teamspaceJoinRequestIdOf, inboxAge, inboxSentenceKey, isAppNotice, isGuestRequestNotice, isPagelessNotice, isPersonPropertyNotice, isWorkspaceNotice,
  permissionChangeOf,
  type NotificationActivity,
  organizationRoleOf,
} from "./updatesPanelModel";
import styles from "../UpdatesPanelFeed.module.css";
import noticeStyles from "./InboxNotice.module.css";
import markStyles from "./InboxPageMark.module.css";
import { useInboxRowGestures } from "./useInboxRowGestures";
import { InboxRowCard } from "./InboxRowCard";
import touchStyles from "./InboxRowTouch.module.css";
import { noted } from "@/lib/sentenceGap";
import { keysFocusHolder } from "@/lib/lastPress";
import { nameInitial } from "@/lib/nameInitial";
import { koreanActorSubject } from "@/lib/koreanParticles";
import { ownWords } from "@/lib/textDirection";

// A row the keys' focus is in shows its buttons (data-keys-within).
keysFocusHolder(styles.row);

type AccessRequests = ReturnType<typeof useAccessRequestDecisions>;
type DeadlineAcknowledgements = ReturnType<typeof useDeadlineAcknowledgements>;

/** A page or database mention the reader can't open, which the server sends in marks (closedMentions.ts). */
function closedMention(span: TextSpan) {
  return (span.mention === "page" || span.mention === "database") && isClosedMentionText(span.text);
}

/**
 * A span's words in a line: a date as it says now rather than when it was written, a closed mention "사용 권한 없음",
 * one nothing answers to "찾을 수 없음".
 */
function spanWords(span: TextSpan) {
  if (closedMention(span)) return closedMentionLabel(span.text);
  if (span.mention === "page" || span.mention === "database") return mentionWordsAsRead(span.text);
  return span.mention === "date" && span.date
    ? dateMentionDisplayText(span.date, span.text, undefined, span.dateEnd, span.dateFormat, span.dateTimeFormat, span.dateTimeZone) : span.text;
}

/**
 * A span in a line: a mention the reader can't open by the crossed-out eye and "사용 권한 없음", as the inbox
 * draws it in a comment's or a page's line; any other span by its words.
 */
function spanNode(span: TextSpan, index: number) {
  return closedMention(span) ? <RichTextCellText key={index} spans={[span]} linksAsText /> : spanWords(span);
}

/** A mention's or a comment's plain line, with any date in it as it says now rather than when it was written. */
function lineAsItStands(notification: NotificationActivity["notification"]) {
  return (sanitizeTextSpans(notification.previewSpans) ?? []).map(spanWords).join("").trim();
}

/** A line naming a page closed to the reader, drawn span by span; null for any other. */
function closedMentionLineNodes(notification: NotificationActivity["notification"]) {
  const spans = sanitizeTextSpans(notification.previewSpans) ?? [];
  return spans.some(closedMention) ? spans.map(spanNode) : null;
}

/**
 * A comment's line with the reader's own mention in yellow, its "@" fainter;
 * other mentions read as the line does. Null when the line names no reader.
 */
function commentLineWithReader(notification: NotificationActivity["notification"], readerId: string | undefined) {
  const spans = sanitizeTextSpans(notification.previewSpans) ?? [];
  if (!readerId || !spans.some((span) => span.mention === "person" && span.userId === readerId)) return null;
  return spans.map((span, index) => {
    if (span.mention === "person" && span.userId === readerId) {
      const name = span.text.replace(/^@/, "");
      return <bdi key={index} className={styles.readerMention} data-inbox-reader-mention><span>@</span>{name}</bdi>;
    }
    return spanNode(span, index);
  });
}

/**
 * A person property's line: the
 * property kind's icon 6px before its name, then the people it names as they
 * stand now, each "@" fainter. Null for a line without its spans.
 */
function personPropertyLineNodes(notification: NotificationActivity["notification"]) {
  const [name, ...people] = sanitizeTextSpans(notification.previewSpans) ?? [];
  if (!name || name.mention || !people.length) return null;
  return (
    <>
      <span className={styles.propertyName}><PropertyTypeIcon type="person" />{name.text.trimEnd()}</span>{" "}
      {people.map((span, index) => span.mention === "person"
        ? <bdi key={index} className={styles.lineMention}><span>@</span>{span.text.replace(/^@/, "")}</bdi>
        : spanNode(span, index))}
    </>
  );
}

/**
 * The page a sentence names: its icon, then its title. An app's name goes without one; the row leads with the app's
 * mark. A workspace goes with its own mark, its letter on a tint without an icon, as a page with its icon.
 * The icon is a picture, not words: a workspace's letter is drawn (data-workspace-letter) and the box is hidden from
 * screen readers; an emoji, which is words, is parted from the title by a space of no width. So the sentence reads,
 * copies and is spoken with the name alone (2026-12-02: "TTaioba Parceiros", "📋Betriebsprotokoll").
 */
function PageMark({ activity, workspaceId, workspaceIcon, closed, children }: {
  activity: NotificationActivity; workspaceId: string; workspaceIcon?: string; closed?: boolean; children?: ReactNode;
}) {
  const letter = workspaceIconKind(workspaceIcon) === "letter";
  // A database the notice names, which the reader's list holds no page for (one shared on its own), draws as a mention
  // of it does: its own icon, else a database's table (notification_lines_now.go) — never a page's. A page the list
  // doesn't hold, as a database's item, draws the icon its head shows. One closed to the reader since shows nothing of
  // it: a plain page.
  const { itemIcon, itemIconType, pageKind } = activity.notification;
  const page = closed ? undefined : activity.page || !itemIconType ? activity.page
    : listedPageIcon(undefined, { icon: itemIcon ?? "", iconType: itemIconType, pageKind }, workspaceId);
  // A guest's request names its page by title alone, the notice being the workspace's (isGuestRequestNotice).
  const guestRequest = isGuestRequestNotice(activity.notification);
  // An emoji icon is a record icon's, its share of the 14px box the drawn icons fill (typography.css), the box keeping
  // its gap before the title as an icon does.
  const icon = page ? <span className={markStyles.pageMarkIcon} aria-hidden="true"><PageIconGlyph page={page} size={14} emojiBox={14} /></span>
    : guestRequest ? <FileText size="tiny" aria-hidden="true" />
    : isWorkspaceNotice(activity.notification) ? <span className={markStyles.pageMarkIcon} aria-hidden="true"
      data-workspace-letter={letter ? nameInitial(activity.notification.title, { asWritten: true }) : undefined}>
      {letter ? null : <WorkspaceIconGlyph icon={workspaceIcon} size={14} emojiBox={14} fallback="" />}</span>
    : isPagelessNotice(activity.notification) ? null
      : <FileText size="tiny" aria-hidden="true" />;
  const emoji = page ? page.iconType === "emoji" && Boolean(page.icon)
    : !guestRequest && isWorkspaceNotice(activity.notification) && workspaceIconKind(workspaceIcon) === "emoji";
  return (
    <span className={markStyles.pageMark}>
      {icon}{emoji ? <span className={markStyles.pageMarkGap}>{" "}</span> : null}
      <span className={markStyles.pageMarkTitle}>{children}</span>
    </span>
  );
}

function ageLabel(at: number, now: number, t: (key: string, options?: Record<string, unknown>) => string) {
  const age = inboxAge(at, now);
  if (age.unit === "now") return t("inbox.time.now");
  if (age.unit !== "date") return t(`inbox.time.${age.unit}`, { count: age.count });
  const date = new Date(at);
  return date.toLocaleDateString(activeDateLocale(), {
    month: "short", day: "numeric",
    ...(date.getFullYear() === new Date(now).getFullYear() ? {} : { year: "numeric" }),
  });
}

/**
 * One notification: the
 * person's picture, a sentence naming them and the page, how long ago and a
 * blue dot while unread, the comment or message below in gray. On hover a
 * small group of buttons sits at its top right, on a touch screen wider than
 * a phone's under its words; a swipe left archives and a long press opens
 * its card (useInboxRowGestures, InboxRowCard).
 */
export function InboxRow({
  activity, profiles, now, archived, requests, deadlines, guestAsks, joins, readerId, readerName, workspaceId, workspaceIcon,
  pageSettingsOpen, closed, onOpen, onPageSettings, onMarkRead, onMarkUnread, onArchive, onUnarchive,
}: {
  activity: NotificationActivity;
  /**
   * Its page closed to the reader while the inbox stayed open (keepClosedLines): it names no page, "사용 권한 없음"
   * in its place, says nothing more under it, and opens nothing — until the inbox is read anew, which lists it no more.
   */
  closed?: boolean;
  profiles: Record<string, CommentActorProfile>;
  now: number;
  /** Who reads the inbox: a comment's mention of them is marked. */
  readerId?: string;
  /** Their name, which a notice of a share of theirs lowered or taken away shows. */
  readerName?: string;
  /** The inbox's workspace, whose pages' own icons are its custom emoji. */
  workspaceId: string;
  /** Its icon, which a notice about the workspace shows. */
  workspaceIcon?: string;
  archived: boolean;
  requests: AccessRequests;
  deadlines: DeadlineAcknowledgements;
  guestAsks: ReturnType<typeof useGuestAsks>;
  /** The requests to join a teamspace the reader answers. */
  joins: ReturnType<typeof useTeamspaceJoinAnswers>;
  onOpen: () => void;
  /** Its bell's menu is open: its buttons stay up, the menu under its bell, though the pointer goes down into it. */
  pageSettingsOpen?: boolean;
  onPageSettings: (anchor: HTMLElement) => void;
  onMarkRead: () => void;
  onMarkUnread: () => void;
  onArchive: () => void;
  onUnarchive: () => void;
}) {
  const pageNames = usePageNames();
  const { t } = useTranslation(["updatesPanel", "databaseView"]);
  const { notification, page } = activity;
  const unread = !notification.readAt;
  const row = useRef<HTMLLIElement>(null);
  const { phone } = useSidebarLayout(true);
  // The row a long press opened its card under.
  const [cardAt, setCardAt] = useState<HTMLElement | null>(null);
  const toggleRead = unread ? onMarkRead : onMarkUnread;
  const gestures = useInboxRowGestures({ actions: true, onLongSwipe: archived ? onUnarchive : onArchive, onLongPress: () => setCardAt(row.current) });
  const swiped = (action: () => void) => () => { gestures.close(); action(); };
  // A connection's comment's notice names the connection as the comment does, with no person card.
  const connection = noticeConnectionAuthor(notification.actorConnection);
  const profile = notification.actorId && !connection ? profiles[notification.actorId] : undefined;
  // In a sentence another of the same name is told apart in brackets (personDistinction).
  const distinction = profile && notification.actorId ? personDistinction(notification.actorId) : null;
  const name = connection ? connection.name
    : profile?.displayName ? (distinction ? noted(profile.displayName, distinction) : profile.displayName) : t("inbox.someone");
  const subject = koreanActorSubject(connection || profile?.displayName ? "person" : "unnamed");
  const sentence = inboxSentenceKey(notification);
  // A notice about a database item names the item (notification_item_now.go), a
  // deadline its item though the item is gone: never the page holding its database.
  const named = notification.itemId || sentence !== "deadline" ? page : undefined;
  // A page it knows is named as it is now, an untitled one by its kind as
  // everywhere else; one it doesn't by the title the server read for it.
  // Its mentions as a plain title says them, by the title's spans the server
  // read for its reader: "@〈name〉", one closed to them "@찾을 수 없음" (closedMentions.ts).
  // A guest's request for a page closed to its reader names none: the server keeps its title for those who may open
  // it alone, a closed mark for the rest (access_request_guest_notices.go).
  // One of Leafen's own says itself in the screen's language, whichever it came in (noticeSaid.ts).
  const ownTitle = noticeSaidTitle(notification.said) || notification.title;
  const title = closed || (sentence === "guestRequest" && isClosedMentionText(notification.title)) ? closedMentionLabel()
    : pageNames.listed(named, ownTitle, notification.titleSpans, listedPageNameKind(notification));
  // Leafen's own notice about a page or the workspace — a Notion move's stages and end — reads its own title, and a page
  // it opens goes under it (2026-11-16: only the page's title showed, and nobody could tell what had ended; one about
  // the workspace took its mark's letter from the notice's words). One about an app or the agents names it as before.
  const noticeTitle = sentence === "system" && (!isPagelessNotice(notification) || isWorkspaceNotice(notification))
    ? ownTitle.trim() : "";
  const label = noticeTitle || title;
  const requestId = accessRequestIdOf(notification);
  const guestAskId = guestAskIdOf(notification), joinId = teamspaceJoinRequestIdOf(notification);
  const permission = permissionChangeOf(notification);
  const noticeId = deadlineNoticeIdOf(notification.activityKey);
  // A request names no role unless it asks to edit; a guest's names who it asks for.
  const preview = sentence === "accessRequest"
    ? notification.preview === "edit" ? t("rows.requestedEditAccess") : ""
    : sentence === "guestRequest" ? t("rows.requestedGuestAccess", { name: notification.preview })
    // The server's new address: what of the person's keeps the old one.
    : sentence === "addressChanged"
      // One the old address no longer reaches ("cut") carries no login over.
      ? t(notification.preview.split(",").includes("cut") ? "rows.addressFixesCut" : "rows.addressFixes",
        { list: notification.preview.split(",").filter((fix) => fix && fix !== "cut").map((fix) => t(`addressFixes.${fix}`, { defaultValue: fix })).join(" · ") })
    // A new address the old doesn't reach, to an administrator: what the old one cut off and the way back.
    : sentence === "quickAddressChanged" ? t("rows.quickAddressCut")
    : sentence === "addressCut" ? t("rows.addressCut")
    // What a replica was found to lack, sent again or not to be had.
    : sentence === "replicaRefilled" || sentence === "replicaLost" || sentence === "standbyHeld" || sentence === "takeoverWithout" || sentence === "takeoverUntold" || sentence === "takeoverChangesLeft" || sentence === "accountsUnplaced" ? t(`rows.${sentence}`)
    : sentence === "startAddressUnreached" ? t(notification.preview === "railway" ? "rows.startAddressUnreachedRailway" : "rows.startAddressUnreached")
    : sentence === "wikiExpired" || sentence === "pageEdit" || sentence === "propertyEdit" ? ""
    // The apps that take most of a disk almost full, as the server names them for its reader, and after a line break
    // how much files deleted forever hold that an administrator can erase.
    : (sentence === "serverDisk" || sentence === "serverFilesDisk") && notification.preview
      ? notification.preview.split("\n").map((said, part) => said && t(part ? "rows.deletedInDrive" : "rows.largestApps", { list: said, size: said })).filter(Boolean).join(" · ")
    // How many webhook calls a stopped app never ran.
    : sentence === "appCallsLost" ? t("rows.appCallsLost", { count: Number(notification.preview) })
    // How much an app had planned wasn't run after a restore, or waits for the administrator's word.
    : sentence === "appLaterMissed" ? t("rows.appLaterMissed", { count: Number(notification.preview) })
    : sentence === "appLaterHeld" ? t("rows.appLaterHeld", { count: Number(notification.preview) })
    // How many mails the apps' day had no room for.
    : sentence === "appMailLow" || sentence === "appsMailLow" ? notification.preview ? t("rows.appMailsLeft", { count: Number(notification.preview) }) : ""
    // Which other app a notice about an app's use of one is about.
    : sentence.startsWith("appLink") || sentence === "appManageLinks" ? t("rows.otherApp", { name: notification.preview })
    // What went with an address an app its reader manages connected to, and what no one managing one means.
    : sentence === "appManageAddress" ? notification.preview ? t("rows.appManageDropped") : ""
    : sentence === "appManageNobody" ? t("rows.appManageNobody")
    // A stopped automation's line says why, as its list does.
    : sentence === "automationPaused" ? t(`databaseView:automationPausedReason.${notification.preview}`, { defaultValue: t("databaseView:automationPausedReason.unknown") })
    : noticeSaidLine(notification.said) || lineAsItStands(notification) || lineWithClosedMentions(notification.preview);
  // An automation's message names people, pages and dates as mentions,
  // and a reminder's line its date as the page does now.
  const previewSpans = (sentence === "automation" || sentence === "reminder") && lineAsItStands(notification)
    ? sanitizeTextSpans(notification.previewSpans) : undefined;
  // A comment's line marks the reader's own mention; a mention in a page's text reads plain.
  const readerLine = sentence === "comment" ? commentLineWithReader(notification, readerId) : null;
  // A suggested edit's line says what it suggests as its card does, settled or not.
  const suggested = sentence === "suggestion" ? suggestionFacts({ body: { suggestion: notification.suggestion }, parentId: "" }) : null;
  const propertyLine = isPersonPropertyNotice(notification) ? personPropertyLineNodes(notification) : null;
  // A line naming a page closed to the reader draws its mention.
  const closedLine = preview && preview === lineAsItStands(notification) ? closedMentionLineNodes(notification) : null;
  // Someone's words — a comment's or a message's line — read their own way
  // under a right-to-left screen, as the comment itself does (ownWords); the
  // app's own lines (a request's role, an address's fixes) read the screen's.
  const theirWords = ownWords();
  const appLine = sentence === "accessRequest" || sentence === "guestRequest" || sentence === "addressChanged" || sentence === "quickAddressChanged"
    || sentence === "addressCut" || sentence === "startAddressUnreached" || sentence === "automationPaused" || Boolean(notification.said?.line);
  // It says who sent it, the automation or the button by name, and while its
  // message names the page it ran for, "1개 보기" opens that page.
  // One left unnamed reads as its maker's, whom the server names as its actor.
  const sender = notification.title.trim() || (profile?.displayName ? t("inbox.automationOf", { name }) : t("inbox.automationSender"));
  const viewsRunPage = sentence === "automation" && Boolean(notification.pageId) && Boolean(previewSpans?.some((span) => span.mention === "page" && span.pageId === notification.pageId));
  // Its message names the database item it ran for on a line under it, which the row opens, unless the message
  // names it already, so many rows' notices don't read the same (automationNoticeItemsNow).
  const runItem = sentence === "automation" && notification.itemId && !viewsRunPage
    ? pageNames.listed(named, notification.itemTitle ?? "", undefined, listedPageNameKind(notification)) : "";
  // A reminder leads with its alarm clock, though it names who set it.
  const automation = sentence === "automation" || sentence === "automationPaused";
  const lead = automation ? <LightningIcon size="regular" aria-hidden="true" />
    : sentence === "reminder" ? <AlarmIcon size="regular" aria-hidden="true" />
    : connection ? <PersonAvatar userId={null} avatar={null} name={connection.face} size={24} bot />
    : profile
    ? <PersonAvatar userId={notification.actorId} avatar={profile.avatar} name={name} size={24} />
    : sentence === "wikiExpired" ? <VerifiedIcon size="regular" aria-hidden="true" />
          : sentence === "deadline" ? <FlagIcon size="regular" className={styles.deadlineMark} aria-hidden="true" />
          : isAppNotice(notification) ? <ServerAppsIcon size="regular" aria-hidden="true" />
            : <Bell size="regular" aria-hidden="true" />;

  return (
    <li ref={row} className={`${styles.row} ${touchStyles.row}`} data-inbox-row={notification.id} data-unread={unread ? "true" : undefined}
      data-inbox-closed={closed ? "true" : undefined}
      data-menu-open={pageSettingsOpen ? "true" : undefined}
      data-sentence={sentence === "automation" ? sentence : undefined} {...gestures.handlers}>
      <div className={touchStyles.slide} data-dragging={gestures.dragging ? "true" : undefined} {...gestures.slideHandlers}
        style={gestures.offset ? { transform: `translateX(${gestures.offset}px)` } : undefined}>
      <button type="button" className={`${styles.rowMain} ${touchStyles.main}`} onClick={onOpen}>
        {/* The sender's picture shows their card on hover; the name doesn't. */}
        <span className={styles.lead} data-person={profile ? "true" : undefined} data-person-card={profile ? notification.actorId : undefined}
          data-inbox-lead={sentence === "reminder" ? sentence : undefined} aria-hidden="true">{lead}</span>
        <span className={styles.body} data-inbox-body>
          <span className={styles.line}>
            <span className={styles.sentence} data-inbox-words>
              {noticeTitle || (
                <WayTrans t={t} i18nKey={`inbox.sentences.${sentence}`} values={{ name, subject, title: automation ? sender : title,
                  role: sentence === "organizationRoleGiven" ? t(`inbox.organizationRoles.${organizationRoleOf(notification)}`) : undefined }}
                  count={sentence === "propertyEdit" ? notification.changes?.length : undefined}
                  context={sentence === "permission" ? permissionLineContext(notification.actorId, readerId) : undefined}
                  components={{ name: <span className={styles.name} />,
                    page: <PageMark activity={{ ...activity, page: named }} workspaceId={workspaceId} workspaceIcon={workspaceIcon} closed={closed} /> }} />
              )}
            </span>
            <span className={styles.trail} data-inbox-trail>
              <span className={styles.time} data-inbox-time>{ageLabel(activity.at, now, t)}</span>
              {unread ? <span className={styles.unreadDot} role="img" aria-label={t("rows.unreadDot")} data-inbox-dot /> : null}
            </span>
          </span>
          {/* A line closed to the reader says nothing more of its page. */}
          {closed ? null : <>
          {/* A stopped automation's notice names the database's page under it, which it opens. */}
          {(noticeTitle || sentence === "automationPaused") && named ? (
            <span className={noticeStyles.page} data-inbox-notice-page>
              <PageMark activity={{ ...activity, page: named }} workspaceId={workspaceId} workspaceIcon={workspaceIcon}>{title}</PageMark>
            </span>
          ) : null}
          {permission ? <InboxPermissionChange reader={readerName ?? ""} from={permission.from} to={permission.to} />
            : sentence === "propertyEdit" && notification.changes ? <InboxPropertyChanges changes={notification.changes} />
            : suggested ? <span className={styles.preview} data-inbox-preview="" data-inbox-suggestion><SuggestionSummary facts={suggested} inline /></span>
            : previewSpans?.length ? <span className={styles.preview} data-inbox-preview="" data-inbox-preview-mentions {...theirWords}><RichTextCellText spans={previewSpans} linksAsText /></span>
            : readerLine ? <span className={styles.preview} data-inbox-preview="" {...theirWords}>{readerLine}</span>
            : propertyLine ? <span className={styles.preview} data-inbox-preview="" data-inbox-property-line>{propertyLine}</span>
            : closedLine ? <span className={styles.preview} data-inbox-preview="" {...theirWords}>{closedLine}</span>
            // The inviter's message, and what someone asking to join a teamspace said, read as their words, in quotes.
            : preview && (sentence === "invite" || joinId)
              ? <q className={`${styles.preview} ${noticeStyles.inviteMessage}`} data-inbox-preview="" data-inbox-invite-message {...theirWords}>{preview}</q>
            : preview ? <span className={styles.preview} data-inbox-preview="" {...(appLine ? {} : theirWords)}>{preview}</span>
            // A reminder's or a mention's line emptied since — the server sends
            // the line as it stands — reads "비어 있음".
            : (sentence === "reminder" || sentence === "mention") && Array.isArray(notification.previewSpans) && !lineAsItStands(notification)
              ? <span className={styles.preview} data-inbox-preview="" data-inbox-empty-line>{t("rows.emptyLine")}</span> : null}
          {runItem ? (
            <span className={noticeStyles.page} data-inbox-run-item>
              <PageMark activity={{ ...activity, page: named }} workspaceId={workspaceId} workspaceIcon={workspaceIcon}>{runItem}</PageMark>
            </span>
          ) : null}
          {/* A line standing for comments on two discussions or more says how many (notification_inbox_groups.go). */}
          {(notification.discussions ?? 0) >= 2 ? <span className={styles.discussionCount} data-inbox-discussions>
            <CommentIcon size="small" aria-hidden="true" />{t("rows.discussions", { count: notification.discussions })}</span> : null}
          {/* A notice of a discussion resolved since says so under it. */}
          {notification.resolved ? <span className={styles.resolved} data-inbox-resolved>
            <CheckIcon size="small" aria-hidden="true" />{t("rows.resolved")}</span> : null}
          </>}
        </span>
      </button>
      {viewsRunPage && !closed ? (
        <div className={styles.viewPagesActions} data-inbox-view-pages>
          <button type="button" className={`${styles.requestAction} ${styles.viewPages}`} onClick={onOpen}>{t("rows.viewPages", { count: 1 })}</button>
        </div>
      ) : null}
      {closed ? null : requestId ? (
        <InboxAccessRequest requestId={requestId} requests={requests} readerId={readerId} unread={unread}
          onMarkRead={onMarkRead} onArchive={archived ? undefined : onArchive} onViewAll={onOpen} />
      ) : guestAskId ? (
        <InboxGuestAsk askId={guestAskId} asks={guestAsks} readerId={readerId} unread={unread} onMarkRead={onMarkRead} />
      ) : joinId ? (
        <InboxTeamspaceJoin requestId={joinId} joins={joins} readerId={readerId} unread={unread} onMarkRead={onMarkRead} />
      ) : noticeId && deadlines.acknowledged[noticeId] ? (
        <div className={styles.requestState} role="status" data-deadline-acknowledged>{t("rows.deadlineAcknowledged")}</div>
      ) : noticeId && deadlines.acknowledged[noticeId] === false ? (
        <div className={styles.requestActions} data-deadline-actions>
          <button type="button" className={styles.requestAction} data-primary="true" disabled={Boolean(deadlines.busy)}
            onClick={() => void deadlines.acknowledge(noticeId).then((done) => { if (done && unread) onMarkRead(); })}>
            {t("rows.acknowledge")}
          </button>
          {deadlines.failed === noticeId ? <span className={styles.requestActionNote} role="alert" data-error>{t("rows.acknowledgeFailed")}</span> : null}
        </div>
      ) : null}
      {phone ? null : <div className={styles.tools} role="group" aria-label={label} data-inbox-row-tools>
        {archived ? (
          <button type="button" className={styles.tool} aria-label={t("inbox.unarchive")} title={t("inbox.unarchive")}
            data-inbox-unarchive onClick={onUnarchive}>
            <UnarchiveIcon size="small" aria-hidden="true" />
          </button>
        ) : (
          <>
            {notification.pageId && !isPagelessNotice(notification) ? (
              <button type="button" className={styles.tool} aria-label={t("inbox.pageSettings")} title={t("inbox.pageSettings")}
                aria-haspopup="menu" aria-expanded={Boolean(pageSettingsOpen)} data-inbox-page-settings onClick={(event) => onPageSettings(event.currentTarget)}>
                <Bell size="small" aria-hidden="true" />
              </button>
            ) : null}
            <button type="button" className={styles.tool} aria-label={t(unread ? "inbox.markRead" : "inbox.markUnread")}
              title={t(unread ? "inbox.markRead" : "inbox.markUnread")} data-inbox-toggle-read
              onClick={unread ? onMarkRead : onMarkUnread}>
              {unread ? <MarkReadIcon size="small" aria-hidden="true" /> : <MarkUnreadIcon size="small" aria-hidden="true" />}
            </button>
            <button type="button" className={styles.tool} aria-label={t("inbox.archive")} title={t("inbox.archive")}
              data-inbox-archive onClick={onArchive}>
              <ArchiveIcon size="small" aria-hidden="true" />
            </button>
          </>
        )}
      </div>}
      </div>
      {gestures.drawn ? (
        <div className={touchStyles.swipeGround}>
          <button type="button" className={touchStyles.swipeAction} data-inbox-swipe-action onClick={swiped(archived ? onUnarchive : onArchive)}>
            {archived ? <UnarchiveIcon size="regular" aria-hidden="true" /> : <ArchiveIcon size="regular" aria-hidden="true" />}
            <span>{t(archived ? "inbox.unarchive" : "inbox.touchArchive")}</span>
          </button>
        </div>
      ) : null}
      {cardAt ? (
        <InboxRowCard row={cardAt} label={label} unread={unread} archived={archived} onToggleRead={toggleRead}
          onArchive={onArchive} onUnarchive={onUnarchive} onClose={() => setCardAt(null)} />
      ) : null}
    </li>
  );
}
