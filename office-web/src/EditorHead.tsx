// An editor's head: the file's kind, its name without its ending, a star, Move,
// how the file is kept (FileStatus), Version history, Share and the account.
// Move and Share open the drive's dialogs for the file over the page
// (DriveDialog); Version history the editor's own (VersionHistory). No format
// mark: an Office file is the format here, with no other beside it. The
// office's early access is said once, by its first card (shared-web
// earlyAccess.tsx), not beside the name. The name is changed where it stands,
// and the editor's menu bar is under it. Someone who may only read or comment
// has a head for them: a shortcut of their own in place of Move, and of a
// document what the drive knows of the file and asking for access to edit where
// the history is; of a workbook or a presentation the history's clock greyed,
// saying who changed it last, as the toolbar's 'View only' asks for the access.
// The activity dashboard has no button here: it is the last line of Tools, in every editor and for every reader.
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { DriveDialog, type DriveDialogKind } from "./DriveDialog";
import { keepDriveFrame } from "./driveFrame";
import { CommentIcon, HistoryIcon, InfoIcon, MoveIcon, ShortcutIcon, StarIcon } from "@leafen/shared-web/icons";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { shownFileName } from "@leafen/shared-web/fileNames";
import { EarlyAccess } from "@leafen/shared-web/earlyAccess";
import { AccessRequest } from "./AccessRequest";
import { AccountMenu, type Leaving } from "./AccountMenu";
import { rename } from "./api";
import { entered } from "./entered";
import { FileStatus, type FileState } from "./FileStatus";
import { GoingTo, useGoing } from "./going";
import { SlideshowButton, type Started } from "./SlideshowButton";
import "./head.css";
import { t } from "./i18n";
import { homeAddress, kindInfo, type HomeKind } from "./kinds";
import { toastFor } from "./motion";
import { OutsideMark, ShareButton, useSharing } from "./ShareButton";
import { leftAsMade } from "./untouchedNew";
import { useUnsaved } from "./unsaved";
import type { SaveFailure } from "./saveFailure";
import { setStarred, type DriveFacts } from "./wopi";
import { saidOf } from "./refusals";

/** The file's kind as the head shows it: its mark, which goes to the kind's home. */
export type HeadFormat = { mark: string; kindClass: string; ext: string; home: HomeKind };

/**
 * What the clock in the head says: when the file was last changed, "Last edit was 1 hour ago", from
 * the drive's time and then each save the page makes, told again as the minutes pass.
 */
function useLastEdit(modified: string | undefined, state: FileState | null, by?: string): string | null {
  const [edited, setEdited] = useState<number | null>(null);
  const [, setNow] = useState(0);
  // The first state the page tells is the file as it opened; a change of it after is a save of the person's.
  const [opened, setOpened] = useState<FileState | null>(null);
  useEffect(() => setEdited(modified ? Date.parse(modified) : null), [modified]);
  useEffect(() => {
    if (!state) return;
    if (opened === null) setOpened(state);
    else if (state !== opened) setEdited(Date.now());
  }, [state, opened]);
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 30_000);
    return () => window.clearInterval(timer);
  }, []);
  if (edited === null || Number.isNaN(edited)) return null;
  const language = document.documentElement.lang || "en";
  const seconds = Math.max(0, (Date.now() - edited) / 1000);
  // One who only reads the file is told by whom too.
  if (seconds >= 7 * 86_400) {
    const when = new Date(edited).toLocaleDateString(language, { month: "long", day: "numeric" });
    return by ? t("head.editedByOn", { when, name: by }) : t("head.editedOn", { when });
  }
  const said = new Intl.RelativeTimeFormat(language, { numeric: "always" });
  const when = seconds < 60 ? t("head.secondsAgo")
    : seconds < 3600 ? said.format(-Math.floor(seconds / 60), "minute")
    : seconds < 86_400 ? said.format(-Math.floor(seconds / 3600), "hour")
    : said.format(-Math.floor(seconds / 86_400), "day");
  return by ? t("head.editedBy", { when, name: by }) : t("head.edited", { when });
}

/**
 * How far a file just made has come: nothing of how it is kept is said, nor its history or a place to move it offered, till
 * something is written in it ("" → "written"), and those two once that is in the drive ("saved"), as every other file is.
 */
function useBegun(fileId: string, state: FileState | null, name: string): "" | "written" | "saved" {
  const [begun, setBegun] = useState<"" | "written" | "saved">(() => (leftAsMade(fileId) ? "" : "saved"));
  const named = useRef("");
  useEffect(() => {
    if (state === null) return;
    // Another name is a change too, in the drive at once.
    const renamed = named.current !== "" && named.current !== name;
    named.current = name;
    setBegun((now) => (now === "saved" || renamed ? "saved" : state !== "saved" && state !== "readOnly" ? "written" : now === "written" ? "saved" : now));
  }, [state, name]);
  return begun;
}

export function EditorHead({ fileId, name, format, facts, state, failing, session, leaving, menus, naming, onNaming, onNamed, onDetails, detailsShown,
  onComments, onPresent, presenter, onVersions, onShared, coming, mode, lock }: {
  fileId: string;
  onComments?: () => void;
  /** Opens the editor's own version history; without it, the drive's versions dialog. */
  onVersions?: () => void;
  /** One of the drive's windows closed, which may have changed who opens the file and how. */
  onShared?: () => void;
  /** Starts a presentation's slideshow, the Slideshow beside Share; its presenter view only where `presenter`. */
  onPresent?: (from: Started, inWindow?: boolean) => void;
  presenter?: boolean;
  name: string;
  format: HeadFormat | null;
  facts: DriveFacts | null;
  /** How the file is kept; null before it is open, and where its page says it otherwise. */
  state: FileState | null;
  /** Why what was changed isn't saved, where a save failed by something other than the connection (saveFailure.ts). */
  failing?: SaveFailure | null;
  session: Session;
  /** The menu bar, where the file is edited. */
  menus?: ReactNode;
  /** The name is being changed. */
  naming?: boolean;
  onNaming?: (naming: boolean) => void;
  /** The file has another name. */
  onNamed?: (name: string) => void;
  /** Shows what the drive knows of the file. */
  onDetails?: () => void;
  /** Details in the head whoever opens it: a page with no File menu of its own (the Hangul editor's studio has its own). */
  detailsShown?: boolean;
  /** What the editor does before its person signs out; null while it edits nothing. */
  leaving: () => Leaving | null;
  /** What is said beside how the file is kept while the editor comes (coming.tsx). */
  coming?: ReactNode;
  /** A document's mode while its editor reads it in Viewing (ModePill.tsx): in place of the history, its details where the file's keeping is said. */
  mode?: ReactNode;
  /** A locked document's lock, for who may let go of it (fileLock.tsx), in place of the history, which File has too. */
  lock?: ReactNode;
}) {
  const may = facts?.capabilities;
  const reads = may !== undefined && !may.canReadRevisions;
  // A workbook's or a presentation's viewer: its toolbar's 'View only' asks for edit access, the head's clock only
  // tells who changed the file last, and its details are in File.
  const viewer = reads && (format?.ext === "xlsx" || format?.ext === "pptx");
  const lastEdit = useLastEdit(facts?.modifiedTime, state, viewer ? facts?.lastModifyingUser?.displayName || t("head.someone") : undefined);
  const [starred, setStar] = useState<boolean | null>(null);
  const [dialog, setDialog] = useState<DriveDialogKind | null>(null);
  // How many of the drive's windows closed: each may have changed who opens the file.
  const [turns, setTurns] = useState(0);
  const closed = useCallback(() => (setDialog(null), setTurns((now) => now + 1), onShared?.()), [onShared]);
  const sharing = useSharing(fileId, turns, facts);
  // Once the file is open, the drive's windows for it are kept ready to come at once (driveFrame.ts).
  const open = state !== null;
  const begun = useBegun(fileId, state, name);
  useEffect(() => (open ? keepDriveFrame(fileId) : undefined), [fileId, open]);
  // The mark goes to the kind's home, drawn at once while the browser goes there — but where leaving asks first.
  const going = useGoing();
  const unsaved = useUnsaved();
  const [asking, setAsking] = useState(false);
  const [told, setTold] = useState("");
  // Where the name was pressed to change it, the caret's place in it; null for all of it chosen (File › Rename, or the keys).
  const [caret, setCaret] = useState<number | null>(null);
  useEffect(() => {
    if (!told) return;
    const timer = window.setTimeout(() => setTold(""), toastFor);
    return () => window.clearTimeout(timer);
  }, [told]);
  const shownStar = starred ?? Boolean(facts?.starred);
  const stem = format ? name.replace(new RegExp(`\\.${format.ext}$`, "iu"), "") : name;
  const star = () => {
    const next = !shownStar;
    setStar(next);
    setStarred(fileId, next).catch((error: unknown) => (setStar(!next), setTold(t("home.failed", { message: saidOf(error) }))));
  };
  return (
    <header className="office-head">
      {format && (
        <a className={`kind-mark home-mark ${format.kindClass}`} href={homeAddress(format.home)}
          onClick={(event) => {
            if (unsaved || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
            event.preventDefault();
            going.go(homeAddress(format.home), "home");
          }}
          aria-label={t("head.home", { kind: t(kindInfo[format.home].title) })} title={t("head.home", { kind: t(kindInfo[format.home].title) })}>
          {format.mark}
        </a>
      )}
      <div className="head-middle">
      <div className="head-line">
      {naming && onNaming ? (
        <NameBox stem={stem} caret={caret} onDone={(written) => {
          onNaming(false);
          setCaret(null);
          // Emptied, it is the kind's untitled name; left as it was or let go of, the name stays.
          const next = written === "" && format ? t(kindInfo[format.home].untitled) : written;
          if (!next || next === stem) return;
          const whole = format ? `${next}${name.slice(stem.length)}` : next;
          rename(fileId, whole).then(() => onNamed?.(shownFileName(whole)), (error: unknown) => setTold(t("home.failed", { message: saidOf(error) })));
        }} />
      ) : may?.canRename && onNaming ? (
        <button className="file-title" title={t("menu.rename")} onClick={(event) => (setCaret(event.detail ? caretAt(event.clientX, event.clientY) : null), onNaming(true))}>{stem}</button>
      ) : (
        <span className="file-title" title={name}>{stem}</span>
      )}
      {sharing?.outside && <OutsideMark />}
      <EarlyAccess service="office" />
      {facts && (
        <button className="round small head-star" aria-pressed={shownStar} aria-label={t(shownStar ? "editor.unstar" : "editor.star")}
          title={t(shownStar ? "editor.unstar" : "editor.star")} onClick={star}>
          <StarIcon filled={shownStar} />
        </button>
      )}
      {facts && begun === "saved" && (may?.canMoveItemWithinDrive ? (
        <button className="round small" aria-label={t("editor.move")} title={t("editor.move")} onClick={() => setDialog("move")}>
          <MoveIcon />
        </button>
      ) : (
        <button className="round small" aria-label={t("editor.addShortcut")} title={t("editor.addShortcut")} onClick={() => setDialog("shortcut")}>
          <ShortcutIcon />
        </button>
      ))}
      {((reads && !viewer) || detailsShown || mode) && onDetails && (
        <button className="round small" aria-label={t("details.title")} title={t("details.title")} onClick={onDetails}>
          <InfoIcon />
        </button>
      )}
      {state && begun && !mode && <FileStatus fileId={fileId} state={state} failing={failing} owner={session.user.id} keeps={may?.canDownload !== false} edits={may?.canEdit !== false} />}
      {coming}
      </div>
      {menus}
      </div>
      <span className="head-gap" />
      {mode ? mode : lock ? lock : viewer ? (
        <button className="round head-history" aria-disabled="true" aria-label={lastEdit ?? t("editor.versions")} title={lastEdit ?? undefined}>
          <HistoryIcon size={24} />
        </button>
      ) : reads ? (
        <button className="pill head-ask" onClick={() => setAsking(true)}>{t("access.ask")}</button>
      ) : begun === "saved" && (
        <button className="round head-history" aria-label={lastEdit ?? t("editor.versions")} title={lastEdit ?? t("editor.versions")}
          onClick={() => (onVersions ? onVersions() : setDialog("versions"))}>
          <HistoryIcon size={24} />
        </button>
      )}
      {onComments && (
        <button className="round head-comments" aria-label={t("comments.title")} title={t("comments.title")} onClick={onComments}>
          <CommentIcon size={24} />
        </button>
      )}
      {onPresent && <SlideshowButton fileId={fileId} onPresent={onPresent} presenter={presenter} />}
      <ShareButton fileId={fileId} sharing={sharing} onOpen={setDialog} onTold={setTold} />
      <AccountMenu session={session} leaving={leaving} />
      {asking && (
        <AccessRequest fileId={fileId} owner={facts?.owners?.[0]?.emailAddress ?? facts?.owners?.[0]?.displayName}
          roles={may?.canComment ? ["writer"] : ["commenter", "writer"]}
          onClose={() => setAsking(false)} onSent={(message) => (setAsking(false), setTold(message))} />
      )}
      {told && <div className="toast" role="status">{told}</div>}
      {dialog && <DriveDialog key={dialog} fileId={fileId} which={dialog} onClose={closed} />}
      <GoingTo to={going.going} onLeft={going.stop} />
    </header>
  );
}

/** The place in the words pressed at a point, where the caret goes. */
function caretAt(x: number, y: number): number | null {
  const at = document.caretPositionFromPoint?.(x, y);
  const range = at ? null : (document as Document & { caretRangeFromPoint?: (x: number, y: number) => Range | null }).caretRangeFromPoint?.(x, y);
  const node = at?.offsetNode ?? range?.startContainer;
  return node?.nodeType === Node.TEXT_NODE ? (at?.offset ?? range?.startOffset ?? null) : null;
}

/** The file's name in a box as wide as it, without its ending, which it keeps; the caret where it was pressed, or all of it chosen. */
function NameBox({ stem, caret, onDone }: { stem: string; caret: number | null; onDone: (next: string | null) => void }) {
  const [named, setNamed] = useState(stem);
  return (
    <span className="file-title name-box" data-name={named}>
      <input autoFocus size={1} aria-label={t("home.name")} value={named} onChange={(event) => setNamed(event.target.value)}
        onFocus={(event) => (caret === null ? event.target.select() : event.target.setSelectionRange(caret, caret))}
        onBlur={() => onDone(named.trim())} onKeyDown={(event) => {
          if (entered(event)) event.currentTarget.blur();
          else if (event.key === "Escape") onDone(null);
          else return;
          event.preventDefault();
        }} />
    </span>
  );
}
