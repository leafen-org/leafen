import { useEffect, useSyncExternalStore } from "react";
import { useTranslation } from "react-i18next";
import type { Session } from "@/types";
import type { UsableAppFileOpener } from "@/appPlatformWire.generated";
import type { FileOpenerApp } from "./serviceFileOpeners";
import { AppFileOpener, type AppOpenedFile } from "./AppFileOpener";
import { useAwayPageLockedForMe } from "./appFileAwayLock";

// The file a person opened with an app. It is kept here, with the product,
// not in the file block or the page that opened it, so the window stays
// while the page's editor draws again or the person goes elsewhere — its
// changes are asked about before they go (2026-10-16: the window vanished,
// unsaved changes and all, when the person's access was lowered to reading).
type AppFileOpening = {
  session: Session; app: FileOpenerApp; opener: UsableAppFileOpener; file: AppOpenedFile;
  /** Called once the window has closed. */
  onClosed?: () => void;
  /**
   * A file opened where its page isn't open (the library): whether the
   * person may change the page, and a database item's database's page.
   */
  away?: { canEdit: boolean; containerPageId?: string };
};

let opening: AppFileOpening | null = null;
/** Whether the person can edit a page now, and whether only its lock keeps them from it. */
type EditAccess = { canEdit: boolean; locked: boolean };
// Each page's, as its view last said, or the library as it opened one of its files.
const editAccess = new Map<string, EditAccess>();
let version = 0;
const listeners = new Set<() => void>();
const publish = () => {
  version += 1;
  for (const listener of listeners) listener();
};
const subscribe = (listener: () => void) => {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
};

// A page saying when a document on it was saved here.
const savedListeners = new Set<(pageId: string) => void>();

/** A document on this page was saved from this tab: its view reads the page again. */
export function announceAppFileSaved(pageId: string) {
  for (const listener of savedListeners) listener(pageId);
}

export function useAppFileSaved(onSaved: (pageId: string) => void) {
  useEffect(() => {
    savedListeners.add(onSaved);
    return () => { savedListeners.delete(onSaved); };
  }, [onSaved]);
}

export function openAppFile(next: AppFileOpening) {
  opening = next;
  // A file opened away from its page says what its page's lock keeps, as the page's view would (useAppFileEditAccess),
  // and follows the lock from there (AwayFileLock).
  if (next.away) editAccess.set(next.file.pageId, { canEdit: next.away.canEdit && !next.file.locked, locked: Boolean(next.file.locked) });
  publish();
}

function closeAppFile() {
  const closed = opening;
  opening = null;
  publish();
  closed?.onClosed?.();
}

/**
 * A page's view saying whether the person can edit it now, and whether only
 * its lock keeps them from it, for a window open on one of its files: the one
 * rule a file's window edits by, wherever the file was opened: a page
 * opened whole (PageView), a database item's page and a page's peek
 * (RowPageBodyEditor). No page (""), it says nothing.
 */
export function useAppFileEditAccess(pageId: string, canEdit: boolean, locked = false) {
  useEffect(() => {
    if (!pageId) return;
    const now = editAccess.get(pageId);
    if (now?.canEdit === canEdit && now.locked === locked) return;
    editAccess.set(pageId, { canEdit, locked });
    if (opening?.file.pageId === pageId) publish();
  }, [pageId, canEdit, locked]);
}

/**
 * A file opened away from its page follows the page's lock as the page's
 * view would (useAwayPageLockedForMe), as it was when it opened until the
 * lock is read.
 */
function AwayFileLock({ opened }: { opened: AppFileOpening & { away: NonNullable<AppFileOpening["away"]> } }) {
  const { session, file, away } = opened;
  const read = useAwayPageLockedForMe(session, file.pageId, away.containerPageId, away.canEdit);
  const locked = away.canEdit && (read ?? Boolean(file.locked));
  useAppFileEditAccess(file.pageId, away.canEdit && !locked, locked);
  return null;
}

/** The window of the file opened, which can still edit while its page can. */
export function AppFileOpeningHost() {
  const { t } = useTranslation("common");
  useSyncExternalStore(subscribe, () => version, () => 0);
  // Signing out, the window goes with the product.
  useEffect(() => closeAppFile, []);
  if (!opening) return null;
  const place = opening.file.propertyId ? `${opening.file.propertyId}:${opening.file.fileId}` : opening.file.blockId;
  const access = editAccess.get(opening.file.pageId);
  const { away } = opening;
  return <>
    {away ? <AwayFileLock key={`${opening.file.pageId}:${place}`} opened={{ ...opening, away }} /> : null}
    <AppFileOpener key={`${place}:${opening.opener.key}`} session={opening.session} app={opening.app}
      opener={opening.opener} file={opening.file} from={away ? t("sidebar:library") : undefined} canEditNow={access?.canEdit ?? true} lockedNow={access?.locked ?? false} onClose={closeAppFile} />
  </>;
}
