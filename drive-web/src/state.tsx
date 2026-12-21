// What every screen of the drive shares: who is signed in and their My
// Drive, their settings, the notices at the foot of the page, the dialog
// open over it, the details pane, starting uploads (files/uploads.ts keeps
// them), and a tick that tells the lists to read again after a change.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, useSyncExternalStore, type ReactNode } from "react";
import { ApiError, saidOf } from "./refusals";
import { api, type About, type DriveFile, type Settings, type SettingsChange, type SharedDrive } from "./api";
import type { Sent } from "./files/dropped";
import { uploadInto } from "./files/uploading";
import { UploadOptions } from "./files/uploadOptions";
import { t } from "./i18n";
import { lookSoon, onSent } from "./offline/offline";
import { endedUploadsOf, uploadAgainInto } from "./files/uploads";
import { hearStopped, personNow } from "./asPerson";
import { edited, fileEdits } from "./files/shown";
import { followChanges, useLostHeard } from "./files/following";

/** The details pane's tabs. */
export type DetailsTab = "details" | "activity" | "approvals";

/** A notice and what it offers; `redo` does again what its Undo took back. */
export type Toast = { id: number; text: string; actions?: ToastAction[] };
export type ToastAction = { label: string; run: () => void; redo?: () => void };


type Drive = {
  about: About;
  settings: Settings;
  saveSettings: (patch: SettingsChange) => Promise<void>;
  toasts: Toast[];
  notify: (text: string, actions?: Toast["actions"]) => void;
  dismiss: (id: number) => void;
  /** Shows the last notice again (⌥G then K). */
  repeatLast: () => void;
  /** Runs what a notice offers, and lets the notice go. */
  runToast: (toast: Toast, action: ToastAction) => void;
  /** Runs the last notice's Undo (⌘Z), once. */
  undoLast: () => void;
  /** Keeps an undo for ⌘Z of an action the original tells nothing of, as making a folder. */
  keepUndo: (run: () => void, redo?: () => void) => void;
  /** Does again what was undone last (⌘Y), until something else is done. */
  redoLast: () => void;
  fail: (error: unknown) => void;
  dialog: ReactNode;
  openDialog: (dialog: ReactNode) => void;
  /** Opens a dialog that closed as it was answered, what it asked for refused since: where another is open by now, not over it. */
  reopenDialog: (dialog: ReactNode) => void;
  closeDialog: () => void;
  detailsOpen: boolean;
  setDetailsOpen: (open: boolean) => void;
  detailsTab: DetailsTab;
  setDetailsTab: (tab: DetailsTab) => void;
  /** The one part of the details the pane was opened for, unfolded alone: what limits the item. */
  detailsPart: "limits" | null;
  setDetailsPart: (part: "limits" | null) => void;
  /** All that is picked in the list. */
  picked: DriveFile[];
  setPicked: (files: DriveFile[]) => void;
  focused: DriveFile | null;
  setFocused: (file: DriveFile | null) => void;
  /** The folder the page lists, which the details pane tells of when nothing in it is picked; null for other lists. */
  place: Place | null;
  setPlace: (place: Place | null) => void;
  /** The folder of the address the person has no access to, which its page asks for. */
  closedFolder: { id: string; gone?: boolean } | null;
  setClosedFolder: (closed: { id: string; gone?: boolean } | null) => void;
  /** The shared drive the page shows a folder of, if it is in one. */
  currentDrive: SharedDrive | null;
  setCurrentDrive: (drive: SharedDrive | null) => void;
  layout: "list" | "grid";
  setLayout: (layout: "list" | "grid") => void;
  tick: number;
  refresh: () => void;
  /** How many times items went out of the person's reach elsewhere, for a screen showing one to read it again on (following.ts). */
  lost: number;
  /** What isn't a list of items reads again after a change the lists showed by themselves: the folders' tree, the shared drives. */
  aside: number;
  refreshAside: () => void;
  uploadFiles: (sent: Sent, parent: string) => void;
};

/** A folder listed: My Drive (root), a shared drive's top, or a folder in one. */
export type Place = { id: string; name: string; root?: boolean; drive?: boolean; /** The person may put nothing in it. */ shut?: boolean; /** The folder itself, whose details the pane shows while nothing in it is picked. */ folder?: DriveFile;
  /** Reached in what others shared, outside one's My Drive. */ received?: boolean };

const DriveContext = createContext<Drive | null>(null);

/** The drive where one is open, as useDrive, and null where none is: a page read with no sign-in. */
export const useDriveIfAny = (): Drive | null => useContext(DriveContext);

export function useDrive(): Drive {
  const drive = useContext(DriveContext);
  if (!drive) throw new Error("useDrive outside DriveProvider");
  return drive;
}

let nextId = 1;

/** Whether the window is a phone's width, as styles-phone.css has it; usePhone follows it as the window changes. */
const phoneWidth = "(max-width: 600px)";
export const onPhone = () => window.matchMedia(phoneWidth).matches;
const watchPhone = (change: () => void) => {
  const query = window.matchMedia(phoneWidth);
  query.addEventListener("change", change);
  return () => query.removeEventListener("change", change);
};
export const usePhone = () => useSyncExternalStore(watchPhone, onPhone);

export function DriveProvider({ about, initialSettings, children }: { about: About; initialSettings: Settings; children: ReactNode }) {
  const [settings, setSettings] = useState(initialSettings);
  const [toasts, setToasts] = useState<Toast[]>([]);
  const [dialog, setDialog] = useState<ReactNode>(null);
  // The pane stays as it was left, beside the list; on a phone it covers the page, so a page opens without it.
  const [detailsOpen, setDetailsOpenState] = useState(() => !onPhone() && localStorage.getItem("leafen:drive:details") === "open");
  const setDetailsOpen = useCallback((open: boolean) => {
    if (!onPhone()) localStorage.setItem("leafen:drive:details", open ? "open" : "closed");
    setDetailsOpenState(open);
  }, []);
  const [currentDrive, setCurrentDrive] = useState<SharedDrive | null>(null);
  const [detailsTab, setDetailsTab] = useState<DetailsTab>("details");
  const [detailsPart, setDetailsPart] = useState<"limits" | null>(null);
  const [focused, setFocused] = useState<DriveFile | null>(null);
  const [picked, setPicked] = useState<DriveFile[]>([]);
  const [place, setPlace] = useState<Place | null>(null);
  const [closedFolder, setClosedFolder] = useState<{ id: string; gone?: boolean } | null>(null);
  const [layout, setLayoutState] = useState<"list" | "grid">(() => (localStorage.getItem("leafen:drive:layout") === "grid" ? "grid" : "list"));
  const [tick, setTick] = useState(0);
  const [aside, setAside] = useState(0);
  const timers = useRef(new Map<number, number>());

  const dismiss = useCallback((id: number) => {
    setToasts((all) => all.filter((toast) => toast.id !== id));
    window.clearTimeout(timers.current.get(id));
    timers.current.delete(id);
  }, []);
  const last = useRef<Toast | null>(null);
  const undone = useRef<(() => void) | null>(null);
  // An action done again by ⌘Y tells only that, as the original's: "작업 다시실행", its undo kept for ⌘Z.
  const redoing = useRef(false);
  const notify = useCallback(
    (text: string, actions?: Toast["actions"]) => {
      const id = nextId++;
      last.current = { id, text, actions };
      if (actions?.some((action) => action.redo)) undone.current = null;
      const redone = redoing.current && Boolean(actions?.length);
      redoing.current = false;
      const shown = redone ? { id, text: t("toast.redone") } : { id, text, actions };
      // One notice at a time, as the original's: a new one takes the place of the one before.
      for (const timer of timers.current.values()) window.clearTimeout(timer);
      timers.current.clear();
      setToasts([shown]);
      timers.current.set(id, window.setTimeout(() => dismiss(id), 8000));
    },
    [dismiss],
  );
  const repeatLast = useCallback(() => {
    if (last.current) notify(last.current.text, last.current.actions);
  }, [notify]);
  const runToast = useCallback((toast: Toast, action: ToastAction) => {
    if (last.current?.id === toast.id) last.current = null;
    dismiss(toast.id);
    action.run();
    if (action.redo) undone.current = action.redo;
    // As the original's, an undone action is told of.
    if (action.label === t("toast.undo")) notify(t("toast.undone"));
  }, [dismiss, notify]);
  const undoLast = useCallback(() => {
    const toast = last.current;
    const undo = toast?.actions?.find((action) => action.label === t("toast.undo"));
    if (toast && undo) runToast(toast, undo);
  }, [runToast]);
  const keepUndo = useCallback((run: () => void, redo?: () => void) => {
    last.current = { id: nextId++, text: "", actions: [{ label: t("toast.undo"), run, redo }] };
    undone.current = null;
  }, []);
  const redoLast = useCallback(() => {
    const redo = undone.current;
    undone.current = null;
    if (!redo) return;
    redoing.current = true;
    redo();
  }, []);
  const fail = useCallback((error: unknown) => notify(error instanceof ApiError ? error.message : t("toast.failed", { message: saidOf(error) })), [notify]);
  const refresh = useCallback(() => {
    setTick((value) => value + 1);
    lookSoon();
  }, []);
  const refreshAside = useCallback(() => {
    setAside((value) => value + 1);
    lookSoon();
  }, []);
  // What is done to an item shows in its details as in the lists; one gone from every list leaves them too.
  useEffect(() => fileEdits.listen((edit) => setFocused((now) => now && (edit([now], "", false)?.length === 0 ? null : edited(now, edit)))), []);
  // And what is done elsewhere, as the server says it.
  useEffect(() => followChanges(refreshAside), [refreshAside]);
  const lost = useLostHeard();
  // What was going up or being done as the sign-in changed, told of on the next person's screen without its names.
  useEffect(() => hearStopped(({ files, items }) => {
    notify([files && t("upload.signInChanged", { count: files }), items && t("work.signInChanged", { count: items })].filter(Boolean).join(" "));
  }), [notify]);
  // What the server's ending of their sign-in kept from going up, told by name as they are back, with the way to send it again.
  useEffect(() => {
    const ended = endedUploadsOf(personNow());
    if (!ended) return;
    const named = ended.names.map(fileNameInLine);
    const names = named.length > 3 ? t("upload.namesMore", { names: named.slice(0, 3).join(", "), count: named.length - 3 }) : named.join(", ");
    notify(t("upload.endedNotSent", { count: ended.count, names }), [{ label: t("upload.again"), run: () => uploadAgainInto(ended.parent, about.rootFolderId) }]);
  }, [notify]); // eslint-disable-line react-hooks/exhaustive-deps
  // What was made and changed without the server, told of as it gets there.
  useEffect(() => {
    onSent(({ change, how }) => {
      if (how === "failed") return;
      notify(t(how === "copied" ? "offline.sentCopy" : "offline.sent", { name: fileNameInLine(change.facts.name ?? "") }));
      refresh();
    });
  }, [notify, refresh]);
  const setLayout = useCallback((next: "list" | "grid") => {
    localStorage.setItem("leafen:drive:layout", next);
    setLayoutState(next);
  }, []);
  const saveSettings = useCallback(
    async (patch: SettingsChange) => {
      setSettings((now) => ({ ...now, ...patch }));
      try {
        setSettings(await api.saveSettings(patch));
      } catch (error) {
        fail(error);
      }
    },
    [fail],
  );
  const uploadFiles = useCallback(
    (sent: Sent, parent: string) =>
      uploadInto(sent, parent, { refresh, fail, ask: (one, go) => setDialog(<UploadOptions one={one} onUpload={go} />) }),
    [refresh, fail],
  );

  const value = useMemo<Drive>(
    () => ({
      about,
      settings,
      saveSettings,
      toasts,
      notify,
      dismiss,
      repeatLast,
      runToast,
      undoLast,
      keepUndo,
      redoLast,
      fail,
      dialog,
      openDialog: setDialog,
      reopenDialog: (again) => setDialog((now: ReactNode) => now ?? again),
      closeDialog: () => setDialog(null),
      detailsOpen,
      setDetailsOpen,
      detailsTab,
      setDetailsTab,
      detailsPart,
      setDetailsPart,
      picked,
      setPicked,
      focused,
      setFocused,
      place,
      setPlace,
      closedFolder,
      setClosedFolder,
      currentDrive,
      setCurrentDrive,
      layout,
      setLayout,
      tick,
      refresh,
      lost,
      aside,
      refreshAside,
      uploadFiles,
    }),
    [
      about, settings, saveSettings, toasts, notify, dismiss, repeatLast, runToast, undoLast, keepUndo, redoLast, fail, dialog, detailsOpen, detailsTab, detailsPart,
      picked, focused, place, closedFolder, currentDrive, layout, setLayout, tick, refresh, lost, aside, refreshAside, uploadFiles,
    ],
  );
  return <DriveContext.Provider value={value}>{children}</DriveContext.Provider>;
}
