import { useState, useSyncExternalStore, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import {
  ArchiveIcon, ArrowBendUpRightIcon, Bell, CheckIcon, ClipboardIcon, UpdatesClockIcon, ConnectionsIcon, Copy, Download, ExportIcon, EyeIcon,
  FullWidthIcon, LinkIcon, LockIcon, PageLayoutIcon, PhoneShareIcon, RepeatIcon, SlidersIcon, Star, StarFilled, Trash, UnlockIcon,
  UndoIcon, VersionHistoryIcon, LogOutIcon,
} from "@/icons/leafen";
import { PhoneSheet, PhoneSheetGroup, PhoneSheetRow, PhoneSheetSwitch } from "./shell/PhoneSheet";
import { PhoneSheetLines } from "./shell/PhoneSheetLines";
import type { PagePresentationChange } from "./page/pagePresentation";
import type { usePageConnections } from "./RowMenuSubmenus";
import { RowMenuPhoneConnections } from "./RowMenuPhoneConnections";
import { lockedPageRows, phoneActionsUnderLock } from "./lockedPageMenu";
import { RowMenuPhoneCustomize, type RowMenuPhoneLockForMe } from "./RowMenuPhoneCustomize";
import type { GuestSidebarRows } from "./useGuestRowMenu";
import { duplicatesToPrivate } from "@/lib/pageReaderChrome";
import { usePageExportsOff } from "@/lib/pageExportsOff";
import { followScreenKind, phoneScreen } from "@/lib/screenKind";
import { usePageMenuWaiting } from "./pageMenuWaiting";
import { pageHoldsUndo, requestPageUndo } from "./editor/pageUndo";
import { PageHeadSheetRows, usePageHeadSheetOffer } from "./page/pageHeadSheetOptions";
import styles from "./RowMenuPhoneSheet.module.css";
import { SheetGuideGroup } from "./GuideHelp";

const FONTS = ["default", "serif", "mono"] as const;

/** The style the sheet shows and changes: the fonts' tiles and 페이지 사용자 지정's rows. */
export type RowMenuPhoneStyle = {
  font?: string; smallText?: boolean; fullWidth?: boolean;
  tableOfContentsDisplay?: string; pageCommentsDisplay?: string; inlineCommentsDisplay?: string;
};

export type RowMenuPhoneActions = {
  /** What the menu is of: a page, a wiki's own page, a full-page database or a database's page. */
  kind: "page" | "wiki" | "database" | "row";
  canEdit: boolean;
  /** The page is in the trash, or under a page that is: its export, its updates and the foot alone. */
  trashed?: boolean;
  /** The page whose head's options a phone finds here instead of over its title (usePageHeadSheet). */
  headOf?: string;
  /** The page whose last step the sheet takes back and does again, while its history holds one (pageHoldsUndo). */
  undoOf?: string;
  /** Whether its contents may be copied or exported: by a guest only with full access, whatever they can edit (copiesPageContents). */
  canExport: boolean;
  /** The page whose export its organization or teamspace may keep in, which dims those rows too (usePageExportsOff). */
  exportsOf?: { id: string; workspaceId: string };
  busy: boolean;
  lockedForMe: boolean;
  style: RowMenuPhoneStyle;
  /** Changes the style; without it there are no font tiles. */
  onStyle?: (change: PagePresentationChange) => void;
  favorite?: { on: boolean; onToggle(): void };
  onShare?: () => void;
  onCopyLink(): void;
  onCopyContents?: () => void;
  onDuplicate?: () => void;
  onDuplicateWithoutContent?: () => void;
  onDuplicateToPrivate?: () => void;
  /** "옮기기": opens the move where it is, or lists its places in a half sheet. */
  move?: { onPress(): void } | { sheet(close: () => void): ReactNode };
  /** "옮기기" shown dimmed, as the desktop menu's: by the rule of every menu of the page (usePageMoveRow), or a row's own. */
  moveDisabled?: boolean;
  onTrash?: () => void;
  /** "휴지통으로 이동" shown dimmed (usePageTrashRow). */
  trashDisabled?: boolean;
  onCustomizeLayout?: () => void;
  /** A database's page whose database can't change its layout now (its lock): that row faint, 페이지 사용자 지정 beside it. */
  layoutHeld?: boolean;
  /** A database's page: changes the comments its database's layout shows, which the database's lock leaves to this reader. */
  layoutComments?: (change: PagePresentationChange) => void;
  /** Its switch; a locked page's own unlock or lock again (`forMe`) heads 페이지 사용자 지정. */
  lock?: { on: boolean; label: string; onToggle(): void; forMe?: RowMenuPhoneLockForMe };
  archive?: { label: string; onToggle(): void };
  onExport?: () => void;
  /** Undoing a wiki asks over the closed sheet (confirmWikiUndo). */
  wiki?: { label: string; onToggle(): void };
  onAnalytics?: () => void;
  onHistory?: () => void;
  onReadLog?: () => void;
  notify?: {
    /** The level now, in gray at the row's end. */
    value: string;
    current: string | null;
    choices: { value: string; label: string }[];
    disabled?: boolean;
    onChoose(value: string): void;
    onRetry?: () => void;
  };
  /** "연결 ›": no "연결 관리" on a phone; `guest` for a workspace guest's (RowMenuPhoneConnections). */
  connections?: { value: string; state: ReturnType<typeof usePageConnections>; guest?: boolean };
  offline?: { on: boolean; onToggle(): void };
  /** Who edited last, at the sheet's foot. */
  foot?: ReactNode;
};

type Opened = "customize" | "notify" | "connections" | "duplicate" | "move" | null;

/**
 * A page's "…" on a phone: the page menu's rows in the same order, in groups
 * (menuOrder's "pageSheet") — share, link, contents | favorite | the fonts as
 * three tiles | how the page looks (its head's options, usePageHeadSheet; 페이지
 * 사용자 지정, a database's page 레이아웃 사용자 지정, and both while its database is
 * locked), 실행 취소 and 다시 실행 while there is a step for them — a touch screen
 * has no ⌘Z, and its editing tools go with the keyboard —, duplicate, move | notifications ›, history, updates, read log, lock
 * | export, wiki, offline, connections › | archive, trash — and who edited it
 * last at its foot, a database's and a wiki's "데이터베이스 사용법" in a group of
 * its own under it. On a touch screen wider than a phone's a page's and a
 * database's page's "전체 너비" switch leads how it looks; a full-page database
 * has none. A row with › opens a half sheet over it. There is no "AI로 사용", "번역" or
 * "앱에서 열기" (no AI in the editor, the page's open-in-app
 * band), nor "편집 제안": a phone offers no suggesting. While the server can't be reached
 * the rows that need it are dimmed and "연결 ›" leaves (usePageMenuWaiting).
 */
export function RowMenuPhoneSheet({ actions: given, onClose }: { actions: RowMenuPhoneActions; onClose(): void }) {
  const { t } = useTranslation(["rowMenu", "topBar", "common", "editor"]);
  const [opened, setOpened] = useState<Opened>(null);
  const exportsOff = usePageExportsOff(given.exportsOf, Boolean(given.exportsOf));
  const waits = usePageMenuWaiting();
  const head = usePageHeadSheetOffer(given.trashed ? undefined : given.headOf);
  const actions = { ...phoneActionsUnderLock(given), ...(exportsOff ? { canExport: false } : {}) };
  const { kind, canEdit, busy, lockedForMe, style, onStyle } = actions, layoutHeld = kind === "row" && actions.layoutHeld;
  const ownPage = kind === "page" || kind === "row";
  const styleLocked = busy || lockedForMe;
  const press = (run: () => void) => () => { if (!busy) run(); };
  const close = () => setOpened(null);
  const move = actions.move;
  const wideTouch = !useSyncExternalStore(followScreenKind, phoneScreen, () => true);
  const undoOf = canEdit && lockedPageRows(lockedForMe).undo ? actions.undoOf : undefined;
  const step = (forward: boolean) => undoOf && pageHoldsUndo(undoOf, forward) ? (
    <PhoneSheetRow more={false} icon={<UndoIcon size="regular" style={forward ? { transform: "scaleX(-1)" } : undefined} />}
      label={t(forward ? "editor:phoneToolbar.redo" : "rowMenu:actions.undo")} onPress={() => { onClose(); requestPageUndo(undoOf, forward); }}
      data={{ [forward ? "data-page-redo-action" : "data-page-undo-action"]: "" }} />
  ) : null;
  const fullWidth = wideTouch && canEdit && ownPage && onStyle ? onStyle : undefined;

  // A page in the trash keeps its export and its updates, as the phone
  // sheet and the desktop "…" (useRowMenuGroups).
  if (actions.trashed) return (
    <PhoneSheet title={t("rowMenu:phone.title")} titleLarge onClose={onClose} data={{ "data-page-phone-actions": kind, "data-page-trashed": "" }}
      onKeyDown={(event) => { if (event.key === "Escape") { event.stopPropagation(); onClose(); } }}>
      <PhoneSheetLines menu="pageSheet" lines={[
        ["export", actions.onExport ? <PhoneSheetRow more={false} icon={<ExportIcon size="regular" />} label={t("rowMenu:actions.export")}
          disabled={!actions.canExport || waits.export} onPress={actions.onExport} /> : null],
        ["analytics", actions.onAnalytics ? <PhoneSheetRow more={false} icon={<UpdatesClockIcon size="regular" />} label={t("rowMenu:phone.updates")}
          disabled={waits.updates} onPress={actions.onAnalytics} /> : null],
      ]} />
      {actions.foot ? <PhoneSheetGroup className={styles.foot}>{actions.foot}</PhoneSheetGroup> : null}
      {kind === "database" || kind === "wiki" ? <SheetGuideGroup place="databases" /> : null}
    </PhoneSheet>
  );

  // "페이지 사용자 지정" takes the sheet's place, over the page; closed, so is the menu.
  // A database's page keeps its comments in its database's layout, every page's, which its lock leaves to change here.
  if (opened === "customize") return (
    <RowMenuPhoneCustomize kind={kind} style={style} onStyle={busy ? undefined : kind === "row" ? actions.layoutComments : onStyle} locked={lockedForMe} onClose={onClose}
      lockForMe={actions.lock?.on ? actions.lock.forMe : undefined} />
  );

  return (
    <PhoneSheet title={t("rowMenu:phone.title")} titleLarge onClose={onClose} data={{ "data-page-phone-actions": kind }}
      onKeyDown={(event) => { if (event.key === "Escape" && !opened) { event.stopPropagation(); onClose(); } }}>
      <PhoneSheetLines menu="pageSheet" lines={[
        ["fonts", ownPage && canEdit && onStyle && lockedPageRows(lockedForMe).fonts ? (
          <PhoneSheetGroup className={styles.fonts}>
            {FONTS.map((font) => (
              <button key={font} type="button" className={styles.font} data-font={font} data-active={(style.font ?? "default") === font ? "true" : undefined}
                aria-pressed={(style.font ?? "default") === font} disabled={styleLocked} onClick={() => onStyle({ font })}>
                <span className={styles.fontSample}>Ag</span>
                <span>{t(`rowMenu:fonts.${font}`)}</span>
              </button>
            ))}
          </PhoneSheetGroup>
        ) : null],
        ["favorite", actions.favorite ? (
          <PhoneSheetRow more={false} icon={actions.favorite.on ? <StarFilled size="regular" /> : <Star size="regular" />}
            label={t(actions.favorite.on ? "rowMenu:actions.removeFromFavorites" : "rowMenu:actions.addToFavorites")} onPress={press(actions.favorite.onToggle)} />
        ) : null],
        ["share", actions.onShare ? <PhoneSheetRow more={false} icon={<PhoneShareIcon size="regular" />} label={t("topBar:share")} onPress={actions.onShare} /> : null],
        ["link", <PhoneSheetRow more={false} icon={<LinkIcon size="regular" />} label={t("rowMenu:actions.copyLink")} onPress={press(actions.onCopyLink)} />],
        ["contents", ownPage && actions.onCopyContents ? (
          <PhoneSheetRow more={false} icon={<ClipboardIcon size="regular" />} label={t("rowMenu:actions.copyContents")} disabled={!actions.canExport}
            onPress={press(actions.onCopyContents)} />
        ) : null],
        ["duplicate", canEdit && actions.onDuplicate ? (
          <PhoneSheetRow more={Boolean(actions.onDuplicateWithoutContent)} icon={<Copy size="regular" />} label={t("rowMenu:actions.duplicate")}
            disabled={waits.duplicate} onPress={actions.onDuplicateWithoutContent ? () => setOpened("duplicate") : press(actions.onDuplicate)} />
        ) : null],
        ["duplicate-private", canEdit && actions.onDuplicateToPrivate ? (
          <PhoneSheetRow more={false} icon={<Copy size="regular" />} label={t("rowMenu:actions.duplicateToPrivate")} disabled={waits.duplicate}
            onPress={press(actions.onDuplicateToPrivate)} />
        ) : null],
        ["move", canEdit && move ? (
          <PhoneSheetRow more={"sheet" in move} icon={<ArrowBendUpRightIcon size="regular" />} label={t("rowMenu:actions.moveTo")}
            onPress={"sheet" in move ? () => setOpened("move") : press(move.onPress)} disabled={actions.moveDisabled} data={{ "data-page-move-action": "" }} />
        ) : null],
        ["trash", canEdit && actions.onTrash ? (
          <PhoneSheetRow more={false} danger icon={<Trash size="regular" />} label={t("rowMenu:actions.moveToTrash")} onPress={press(actions.onTrash)}
            disabled={actions.trashDisabled} data={{ "data-page-trash-action": "" }} />
        ) : null],
        ["fullWidth", fullWidth ? (
          <PhoneSheetRow more={false} icon={<FullWidthIcon size="regular" />} label={t("rowMenu:style.fullWidth")} disabled={styleLocked}
            value={<PhoneSheetSwitch on={Boolean(style.fullWidth)} />} onPress={() => fullWidth({ fullWidth: !style.fullWidth })} data={{ "data-page-full-width": "" }} />
        ) : null],
        ["head", head ? <PageHeadSheetRows pageId={given.headOf} offer={head} onClose={onClose} /> : null],
        ["layout", canEdit && (kind === "database" || kind === "row") && (actions.onCustomizeLayout || layoutHeld) ? (
          <PhoneSheetRow more={false} icon={<PageLayoutIcon size="regular" />} label={t("rowMenu:actions.customizeLayout")}
            disabled={layoutHeld || lockedForMe && kind === "database"} onPress={() => actions.onCustomizeLayout?.()} />
        ) : null],
        ["customize", canEdit && (kind === "page" || kind === "wiki" || layoutHeld) ? (
          <PhoneSheetRow more={false} icon={<SlidersIcon size="regular" />} label={t("rowMenu:phone.customize")} onPress={() => setOpened("customize")} />
        ) : null],
        ["undo", step(false)],
        ["redo", step(true)],
        ["lock", canEdit && actions.lock ? (
          <PhoneSheetRow more={false} icon={actions.lock.on ? <LockIcon size="regular" /> : <UnlockIcon size="regular" />} label={actions.lock.label}
            value={<PhoneSheetSwitch on={actions.lock.on} />} onPress={press(actions.lock.onToggle)} />
        ) : null],
        ["archive", canEdit && actions.archive ? <PhoneSheetRow more={false} icon={<ArchiveIcon size="regular" />} label={actions.archive.label}
          onPress={press(actions.archive.onToggle)} /> : null],
        ["export", actions.onExport ? <PhoneSheetRow more={false} icon={<ExportIcon size="regular" />} label={t("rowMenu:actions.export")}
          disabled={!actions.canExport || waits.export} onPress={actions.onExport} /> : null],
        ["wiki", canEdit && actions.wiki && (kind === "page" || kind === "wiki") ? (
          <PhoneSheetRow more={false} icon={<RepeatIcon size="regular" />} label={actions.wiki.label} disabled={waits.wiki} onPress={press(actions.wiki.onToggle)} />
        ) : null],
        // Its updates to whoever it is given for (opensPageUpdates: a commenter's alone in the group), its history and read log to one who edits.
        ["analytics", actions.onAnalytics ? <PhoneSheetRow more={false} icon={<UpdatesClockIcon size="regular" />} label={t("rowMenu:phone.updates")}
          disabled={waits.updates} onPress={actions.onAnalytics} /> : null],
        ["history", canEdit && actions.onHistory ? <PhoneSheetRow more={false} icon={<VersionHistoryIcon size="regular" />} label={t("rowMenu:actions.pageHistory")}
          disabled={waits.history} onPress={actions.onHistory} /> : null],
        ["read-log", canEdit && actions.onReadLog ? <PhoneSheetRow more={false} icon={<EyeIcon size="regular" />} label={t("rowMenu:actions.readLog")}
          disabled={waits.readLog} onPress={actions.onReadLog} /> : null],
        ["notify", actions.notify ? (
          <PhoneSheetRow icon={<Bell size="regular" />} label={t("rowMenu:notify.label")} data={{ "data-page-notify-level": actions.notify.current ?? "" }}
            value={actions.notify.value} disabled={busy || actions.notify.disabled || (!actions.notify.current && !actions.notify.onRetry)}
            onPress={actions.notify.current ? () => setOpened("notify") : () => actions.notify?.onRetry?.()} />
        ) : null],
        ["connections", actions.connections && canEdit && !waits.connections ? (
          <PhoneSheetRow icon={<ConnectionsIcon size="regular" />} label={t("rowMenu:actions.connections")} value={actions.connections.value}
            disabled={busy} onPress={() => setOpened("connections")} />
        ) : null],
        ["offline", actions.offline ? (
          <PhoneSheetRow more={false} icon={<Download size="regular" />} label={t("topBar:availableOffline")}
            value={<PhoneSheetSwitch on={actions.offline.on} />} onPress={actions.offline.onToggle} />
        ) : null],
      ]} />
      {actions.foot ? <PhoneSheetGroup className={styles.foot}>{actions.foot}</PhoneSheetGroup> : null}
      {kind === "database" || kind === "wiki" ? <SheetGuideGroup place="databases" /> : null}

      {opened === "duplicate" && actions.onDuplicate ? (
        <PhoneSheet size="half" title={t("rowMenu:actions.duplicate")} onClose={close} onBack={close}>
          <PhoneSheetGroup>
            <PhoneSheetRow more={false} icon={<Copy size="regular" />} label={t("rowMenu:actions.duplicateWithContent")} disabled={waits.duplicate}
              onPress={press(actions.onDuplicate)} />
            {actions.onDuplicateWithoutContent ? (
              <PhoneSheetRow more={false} icon={<Copy size="regular" />} label={t("rowMenu:actions.duplicateWithoutContent")} disabled={waits.duplicate}
                onPress={press(actions.onDuplicateWithoutContent)} />
            ) : null}
          </PhoneSheetGroup>
        </PhoneSheet>
      ) : null}
      {opened === "move" && move && "sheet" in move ? (
        // The pages' "옮기기" sheet's kind, whole with "완료" closing it all.
        <PhoneSheet title={t("rowMenu:actions.moveTo")} onClose={onClose} action={{ label: t("common:actions.done"), onPress: onClose }}>{move.sheet(close)}</PhoneSheet>
      ) : null}
      {opened === "notify" && actions.notify ? (
        <PhoneSheet size="half" title={t("rowMenu:notify.label")} onClose={close} onBack={close}>
          <PhoneSheetGroup>
            {actions.notify.choices.map((choice) => (
              <PhoneSheetRow key={choice.value} more={false} data={{ "data-page-notify-choice": choice.value }} label={choice.label}
                value={actions.notify?.current === choice.value ? <CheckIcon size="regular" /> : undefined}
                onPress={() => { actions.notify?.onChoose(choice.value); close(); }} />
            ))}
          </PhoneSheetGroup>
        </PhoneSheet>
      ) : null}
      {opened === "connections" && actions.connections ? (
        <RowMenuPhoneConnections connections={actions.connections.state} guest={actions.connections.guest} onLeave={onClose} onBack={close} />
      ) : null}
    </PhoneSheet>
  );
}

export type RowMenuPhoneSidebarActions = {
  canEdit: boolean;
  /** A guest's sheet follows their access as the desktop row menu's (RowMenuSidebarActions, useGuestRowMenu). */
  guestRows?: GuestSidebarRows;
  /** The page above isn't theirs to edit, so its copy goes to their private pages (duplicatesToPrivate). */
  aboveClosed?: boolean;
  /** "휴지통으로 이동" dimmed by the rule of every menu of the page (usePageTrashRow). */
  trashDisabled?: boolean;
  /** A member's row heading their Shared section, whose copy goes to their private pages (duplicatesToPrivate). */
  sharedHead?: boolean;
  /** "옮기기" dimmed by the rule of every menu of the page, as the desktop row menu's (usePageMoveRow). */
  moveDisabled?: boolean;
  /** Leaving the page topping what is shared with them, a guest's or a member's, beside favorite (RowMenuSidebarActions). */
  onLeave?: () => void;
  busy: boolean;
  /** Whether the page's lock stops the reader's changes: its sheet keeps no duplicate, move or wiki row and dims the trash (trashDisabled), as the desktop row menu. */
  lockedForMe?: boolean;
  /** The favorites' copy of the page, whose menu has no duplicate or trash. */
  favoritesList: boolean;
  favorite: { on: boolean; onToggle(): void };
  onCopyLink(): void;
  onDuplicate(): void;
  /** "옮기기"; none under a page locked for the reader (parentLockHolds). */
  onMove?: () => void;
  /** None at the top of a teamspace a member may not edit in (usePageTrashRow). */
  onTrash?: () => void;
  archive?: { label: string; onToggle(): void };
  wiki?: { label: string; onToggle(): void };
  foot?: ReactNode;
  /** A database's row: its sheet ends with the guide's chapter on databases (SheetGuideGroup). */
  database?: boolean;
};

/**
 * A sidebar row's "…" on a phone: the "작업"
 * sheet under "페이지", its menu's rows in the same order — link | favorite |
 * wiki | duplicate, move | archive, trash — with who edited it last at its foot, and a database's "데이터베이스
 * 사용법" under it. A page locked for the reader
 * keeps link | favorite | the trash dimmed | its foot. A guest's has no copy into another workspace
 * (pageMenuGuestRows).
 */
export function RowMenuPhoneSidebarSheet({ actions, onClose }: { actions: RowMenuPhoneSidebarActions; onClose(): void }) {
  const { t } = useTranslation(["rowMenu", "common"]);
  const { canEdit, busy, favoritesList, guestRows, aboveClosed = false, sharedHead = false, lockedForMe = false } = actions;
  const press = (run: () => void) => () => { if (!busy) run(); };
  return (
    <PhoneSheet title={t("rowMenu:phone.title")} titleLarge onClose={onClose} data={{ "data-sidebar-phone-actions": "" }}
      onKeyDown={(event) => { if (event.key === "Escape") { event.stopPropagation(); onClose(); } }}>
      <PhoneSheetLines menu="row" label={t("rowMenu:phone.page")} lines={[
        ["favorite", <PhoneSheetRow more={false} icon={actions.favorite.on ? <StarFilled size="regular" /> : <Star size="regular" />}
          label={t(actions.favorite.on ? "rowMenu:actions.removeFromFavorites" : "rowMenu:actions.addToFavorites")} onPress={press(actions.favorite.onToggle)} />],
        ["leave", actions.onLeave ? <PhoneSheetRow more={false} icon={<LogOutIcon size="regular" />} label={t("rowMenu:actions.leave")} onPress={press(actions.onLeave)} /> : null],
        ["link", <PhoneSheetRow more={false} icon={<LinkIcon size="regular" />} label={t("rowMenu:actions.copyLink")} onPress={press(actions.onCopyLink)} />],
        ["duplicate", canEdit && !favoritesList && !lockedForMe && (guestRows?.duplicate ?? true) ? (
          <PhoneSheetRow more={false} icon={<Copy size="regular" />} onPress={press(actions.onDuplicate)}
            label={t(duplicatesToPrivate(Boolean(guestRows), aboveClosed, sharedHead) ? "rowMenu:actions.duplicateToPrivate" : "rowMenu:actions.duplicate")} />
        ) : null],
        ["move", canEdit && actions.onMove && !lockedForMe ? (
          <PhoneSheetRow more={false} icon={<ArrowBendUpRightIcon size="regular" />} label={t("rowMenu:actions.moveTo")}
            disabled={actions.moveDisabled} onPress={press(actions.onMove)} />
        ) : null],
        ["archive", canEdit && actions.archive && !guestRows ? <PhoneSheetRow more={false} icon={<ArchiveIcon size="regular" />} label={actions.archive.label}
          onPress={press(actions.archive.onToggle)} /> : null],
        ["trash", canEdit && !favoritesList && actions.onTrash ? (
          <PhoneSheetRow more={false} danger icon={<Trash size="regular" />} label={t("rowMenu:actions.moveToTrash")}
            disabled={actions.trashDisabled} onPress={press(actions.onTrash)} />
        ) : null],
        ["wiki", canEdit && actions.wiki && !lockedForMe ? <PhoneSheetRow more={false} icon={<RepeatIcon size="regular" />} label={actions.wiki.label}
          onPress={press(actions.wiki.onToggle)} /> : null],
      ]} />
      {actions.foot ? <PhoneSheetGroup className={styles.foot}>{actions.foot}</PhoneSheetGroup> : null}
      {actions.database ? <SheetGuideGroup place="databases" /> : null}
    </PhoneSheet>
  );
}
