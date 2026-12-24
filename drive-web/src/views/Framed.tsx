// A file's dialog alone, for the office's editors to show over their page in a frame of its own:
// /drive/file/d/<ID>/view?framed=1&dialog=share|request|letter|move|shortcut|versions|activity|folder|lock
// |approvals|labels|restrictions — and for a page that is no file's, |file, which picks some of the person's files (`most`
// says how many) and tells the page their IDs and names. `ahead` is a frame the editor loads before anything is pressed and keeps out of
// sight: it reads the file and tells the page it is ready, and opens the dialog or pane the page then asks for at
// once, with the file as read, and again with the file as it is now where it changed meanwhile (the share window and
// the letter read it again themselves; a lock goes by the file as it is now). The page is see-through but for the
// dialog and its scrim; once the dialog closes it tells the page it is framed in — of the same origin only — with the
// notice the dialog's action left, which that page shows as its own. It tells
// it too once the dialog or pane shows, which that page keeps its frame unseen till. Where
// the notice has an Undo, that page's press asks for it here and is told the
// notice undoing leaves. `folder` picks a folder, told with its name, and
// changes nothing. `request` is the share window at the first request for access that waits. `lock` asks to
// lock the file, or to unlock one that is, as the drive's menu does. `approvals`, `labels` and `restrictions` are
// the panes the editors open at their right from the File menu: each stands in the frame where the editor says a pane
// of its own would (framedPane.ts), what couldn't be done in it is told to the page, and its × tells the page it is closed. The approvals open at the one the page names
// (`approval`), with the answer it was pressed for asked first (`ask`), again at each press of the page's band while
// they show; which of them is open is told to it, the band saying less over one that is.
import { useCallback, useEffect, useRef, useState } from "react";
import { api, type DriveFile } from "../api";
import { Dashboard } from "../dashboard/Dashboard";
import { FilePicker } from "../dialogs/FilePicker";
import { FolderPicker } from "../dialogs/FolderPicker";
import { notHere } from "../files/goesInto";
import { useActions } from "../files/actions";
import type { Asked } from "../files/approvalBand";
import { Details } from "../files/Details";
import { isLocked } from "../files/keeping";
import { RestrictionsPane } from "../files/RestrictionsPane";
import { LabelPanel } from "../labels/LabelSection";
import { useEmailFile } from "../share/quickShare";
import { t } from "../i18n";
import { useDrive } from "../state";
import { saidOf } from "../refusals";
import { useFramedPane } from "./framedPane";

const none: string[] = [];

/** The dialog a framed page opens, or "ahead" for one the page asks for later. */
const given = new URLSearchParams(window.location.search);
const named = given.get("dialog");

/** Which approval the approvals open at, "" for their list, and the answer asked first of it. */
type At = { approval: string; ask: Asked };
const atOf = (approval: unknown, ask: unknown): At =>
  ({ approval: typeof approval === "string" ? approval : "", ask: { kind: ask === "approve" || ask === "decline" ? ask : null } });

/** Those opened from the file as read ahead, at once: each is opened again if the file is otherwise now. A lock is taken or
 * let go of as the file is now, and the share window and the letter read it again themselves. */
const fromAhead = new Set(["move", "shortcut", "versions", "activity", "approvals", "labels", "restrictions"]);
const readsItself = new Set(["share", "request", "letter"]);
/** What a dialog opened from the file shows of it, which a newer read changes. */
const shownOf = (file: DriveFile) => JSON.stringify([file.name, file.parents, file.driveId, file.version, file.capabilities]);

function tell(message: Record<string, unknown>) {
  if (window.parent !== window) window.parent.postMessage({ leafenDrive: "framed", ...message }, window.location.origin);
}

export function Framed({ id }: { id: string }) {
  const { about, dialog, openDialog, tick, toasts, undoLast, setFocused } = useDrive();
  const [pane, setPane] = useState<{ kind: "approvals" | "labels" | "restrictions"; file: DriveFile } | null>(null);
  const actions = useActions();
  const email = useEmailFile();
  const opened = useRef(false);
  const [asked, setAsked] = useState(named === "ahead" ? null : named);
  const [at, setAt] = useState(() => atOf(given.get("approval"), given.get("ask")));
  // A frame loaded ahead: the file read meanwhile, and what the page asks for once it is wanted.
  const ahead = useRef<Promise<DriveFile> | null>(null);
  useEffect(() => {
    if (named === "ahead") {
      ahead.current = api.get(id);
      ahead.current.catch(() => undefined);
    }
    const heard = (event: MessageEvent) => {
      if (event.origin !== window.location.origin || event.source !== window.parent) return;
      const told = event.data as { leafenDrive?: string; dialog?: unknown; approval?: unknown; ask?: unknown } | null;
      if (told?.leafenDrive !== "open" || typeof told.dialog !== "string") return;
      if (told.dialog === "approvals") setAt(atOf(told.approval, told.ask));
      setAsked((now) => now ?? (told.dialog as string));
    };
    window.addEventListener("message", heard);
    tell({ ready: true });
    return () => window.removeEventListener("message", heard);
  }, [id]);
  const toast = toasts.at(-1);
  const undoable = Boolean(toast?.actions?.some((action) => action.label === t("toast.undo")));
  const latest = useRef<{ notice?: string; undo: boolean }>({ undo: false });
  latest.current = { notice: toast?.text, undo: undoable };
  useEffect(() => {
    if (!asked) return;
    let live = true;
    if (asked === "folder") {
      const pick = async (folder: DriveFile) =>
        tell({ folder: { id: folder.id, name: folder.id === about.rootFolderId ? t("nav.myDrive") : folder.name } });
      // Picked to save something in, one that takes nothing from them can't be.
      const saves = given.get("for") === "save";
      openDialog(<FolderPicker title={t(saves ? "pickFolder.save" : "kind.folder")} action={t(saves ? "pickFolder.saveHere" : "admin.pickPerson")} exclude={none} onPick={pick}
        {...(saves ? { notHere: (folder: DriveFile) => notHere([], folder) } : {})} />);
      return;
    }
    if (asked === "file") {
      const most = Math.max(1, Math.floor(Number(given.get("most")) || 1));
      openDialog(<FilePicker most={most} onPick={(files) => tell({ files: files.map(({ id, name }) => ({ id, name })) })} />);
      return;
    }
    const open = (file: DriveFile) => {
      if (asked === "move") actions.move([file]);
      else if (asked === "shortcut") actions.addShortcut([file]);
      else if (asked === "versions") actions.versions(file);
      else if (asked === "letter") email(file);
      else if (asked === "activity") openDialog(<Dashboard file={file} />);
      else if (asked === "lock") (isLocked(file) ? actions.unlock(file) : actions.lock(file));
      else if (asked === "approvals" || asked === "labels" || asked === "restrictions") {
        setFocused(file);
        setPane({ kind: asked, file });
      } else if (asked === "request") api.proposals(id).then((answer) => live && actions.share(file, answer.accessProposals[0]?.proposalId), () => live && actions.share(file));
      else actions.share(file);
    };
    const failed = (error: unknown) => live && tell({ closed: true, notice: saidOf(error) });
    const read = ahead.current && (fromAhead.has(asked) || readsItself.has(asked)) ? ahead.current : null;
    if (!read) {
      api.get(id).then((file) => live && open(file), failed);
    } else {
      // Opened from the file as read ahead, and again where it is otherwise now — at once, before a hand is on it.
      void read.then(
        (was) => {
          if (!live) return;
          open(was);
          if (readsItself.has(asked)) return;
          api.get(id).then((now) => live && shownOf(now) !== shownOf(was) && open(now), () => undefined);
        },
        () => live && api.get(id).then((file) => live && open(file), failed),
      );
    }
    return () => {
      live = false;
    };
    // Opened once for the file the address names, as asked.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id, asked]);
  useEffect(() => {
    if (dialog) {
      opened.current = true;
      return;
    }
    // A window over a pane closes alone: the pane stays till its own ×, and the frame with it, which may be saving what the window was answered.
    if (opened.current && !pane) tell({ closed: true, ...latest.current });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [dialog]);
  // Told once the dialog is drawn, its scrim first: one may read what it shows before it draws (the activity
  // dashboard), and the page keeps its own dimmed till then.
  const shown = useRef(false);
  useEffect(() => {
    if (!dialog || shown.current) return;
    const drawn = () => {
      if (!document.querySelector(".scrim")) return false;
      shown.current = true;
      tell({ shown: true });
      return true;
    };
    if (drawn()) return;
    const watcher = new MutationObserver(() => drawn() && watcher.disconnect());
    watcher.observe(document.body, { childList: true, subtree: true });
    return () => watcher.disconnect();
  }, [dialog]);
  // A pane says so too as it shows; its × says it closed.
  const paneShown = useRef(false);
  useEffect(() => {
    if (!pane || paneShown.current) return;
    paneShown.current = true;
    tell({ shown: true });
  }, [pane]);
  const approvalOpen = useCallback((approval: string | null) => tell({ approval }), []);
  // The page's Undo of the notice told: done once the drive's lists are to be
  // read again, or with the notice of why it wasn't.
  const undoing = useRef<{ tick: number; toast: number } | null>(null);
  useEffect(() => {
    const heard = (event: MessageEvent) => {
      if (event.origin !== window.location.origin || event.source !== window.parent) return;
      if ((event.data as { leafenDrive?: string } | null)?.leafenDrive !== "undo") return;
      undoing.current = { tick, toast: toast?.id ?? 0 };
      undoLast();
    };
    window.addEventListener("message", heard);
    return () => window.removeEventListener("message", heard);
  }, [tick, toast, undoLast]);
  useEffect(() => {
    const from = undoing.current;
    if (!from || (tick === from.tick && (!toast || toast.id === from.toast))) return;
    undoing.current = null;
    tell({ undone: true, notice: tick === from.tick ? toast?.text : undefined });
  }, [tick, toast]);
  const standing = useFramedPane(pane !== null, tell);
  // The pane stays: the page shows its notices as they come.
  useEffect(() => void (pane && toast && tell({ notice: toast.text })), [pane, toast]);
  if (!pane) return null;
  const close = () => (setPane(null), tell({ closed: true, ...latest.current }));
  return (
    <div className="framed-pane" style={standing}>
      {pane.kind === "labels" ? (
        <LabelPanel file={pane.file} onClose={close} />
      ) : pane.kind === "restrictions" ? (
        <RestrictionsPane file={pane.file} onClose={close} />
      ) : (
        <Details title={t("details.tabApprovals")} only="approvals" approval={at.approval} ask={at.ask} onApproval={approvalOpen} onClose={close} />
      )}
    </div>
  );
}
