import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import type { UsableAppFileOpener } from "@/appPlatformWire.generated";
import { request } from "@/apiTransport";
import { appText } from "@/components/admin/administratorAppsApi";
import { ArrowLeft, X } from "@/icons/leafen";
import { useProductPages } from "@/components/product/productPagesContext";
import { api } from "@/api";
import { triggerBrowserFileDownload, triggerBrowserURLDownload } from "@/lib/browserFileDownload";
import { createFileDownloadCapabilityResolver } from "@/lib/fileDownloadCapability";
import { AddFileToPageButton } from "./DocumentPreview";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { usePageNames } from "@/lib/pageNames";
import { touchScreen } from "@/lib/screenKind";
import { followVisualViewport } from "@/lib/visualViewportPlace";
import type { Session } from "@/types";
import { appFilePlacePath, type AppFileConflict, type AppFileConflictChoice, type AppFileEdits, type AppFileSaveTarget } from "./appFileSave";
import { AppPlaceFrame } from "./AppPlaceFrame";
import { ServiceFileFrame } from "./ServiceFileFrame";
import type { FileOpenerApp } from "./serviceFileOpeners";
import { announceAppFileSaved } from "./appFileOpening";
import { confirmAction } from "../ConfirmActionDialog";
import styles from "./AppFileOpener.module.css";
import { PreviewDownloadMark, PreviewDriveCopyMark } from "./previewHeadMarks";
import { useServiceAnswers } from "@/lib/serverServices";
import { saveFileCopyToDrive } from "@/lib/driveCopy";
import { appBridgeRefusal } from "./appFrameBridge";
import { useNoteUnderHead } from "./useNoteUnderHead";
import { useHeadRoom } from "./useHeadRoom";
import { useTypedToFrame } from "./useTypedToFrame";
import { askBeforeScreenGoes } from "@/lib/screenLeaveAsks";
import { losesTab } from "../../../../shared-web/src/tabRest";

// A file opened with an app — a block's file, or one of a database page's
// files property (fileOpenRule.ts): the app's screen over the page, as a
// medium's full screen is, closed by its button or Escape. The app learns
// the file — its block or property, page, id, name, type and size — and
// whether the person may change the page; it reads the file through the
// native API as the person. Nobody holds the file: Leafen shows who else has
// it open, and when a save meets a newer version, asks here, outside the
// app, how to keep it.

export type AppOpenedFile = {
  workspaceId: string; pageId: string; blockId: string; fileId: string; name: string; contentType: string; size: number;
  /** A database page's files property holding the file, where it is one of its files ("" blockId). */
  propertyId?: string;
  canEdit: boolean;
  /** Opened away from its page (the library): whether the page's lock keeps the file as it is for the person, who then only reads it. */
  locked?: boolean;
  /** The version opened, as saving names it. */
  version: string;
};


const OPEN_RENEW_MS = 15_000;
// How long an editor's frame waits for the keys, to be the file's latest.
const LATEST_WAIT_MS = 3_000;
// The least of a name a narrow head shows, some five letters (.nameRead).
const NAME_READ_PX = 72;

function pageAreaLeft() {
  const main = document.querySelector("main");
  return main ? Math.max(0, Math.round(main.getBoundingClientRect().left)) : 0;
}

/**
 * The apps, and their openers, that open a file of this name and type: an
 * app once, as the page's organization has it when the person has it in more
 * than one.
 */
export function fileOpenersFor(apps: readonly FileOpenerApp[], name: string, contentType: string, organizationId?: string) {
  const extension = /\.[^./]+$/u.exec(name.toLowerCase())?.[0] ?? "";
  const type = contentType.split(";")[0].trim().toLowerCase();
  const found = new Map<string, { app: FileOpenerApp; opener: UsableAppFileOpener }>();
  for (const app of apps) {
    for (const opener of app.fileOpeners ?? []) {
      if (!opener.types.some((kind) => kind === extension || kind === type)) continue;
      // A service's opener names its service in place of an install.
      const key = `${app.service ? `service:${app.service.name}` : app.installId}:${opener.key}`;
      if (!found.has(key) || app.tenancyKey === `org:${organizationId}`) found.set(key, { app, opener });
    }
  }
  return [...found.values()];
}

export function AppFileOpener({ session, app, opener, file, from, canEditNow = true, lockedNow = false, onClose }: {
  session: Session;
  /** An installed app, or a service's opener (serviceFileOpeners.ts). */
  app: FileOpenerApp;
  opener: UsableAppFileOpener;
  file: AppOpenedFile;
  /** Where it was opened, which its back button names: the file's page, unless said. */
  from?: string;
  /** Whether the page can still be edited by the person; when it no longer can, saving stops and the window says so. */
  canEditNow?: boolean;
  /** Only the page's lock keeps the person from editing it: the window says where to unlock it. */
  lockedNow?: boolean;
  onClose: () => void;
}) {
  const { t, i18n } = useTranslation("common");
  const page = useProductPages()?.pages.find((one) => one.id === file.pageId);
  const pageNames = usePageNames();
  const back = from || (page ? pageNames.title(page) : t("actions.back"));
  const backdrop = useRef<HTMLDivElement>(null), root = useRef<HTMLDivElement>(null);
  const head = useRef<HTMLElement>(null), othersLine = useRef<HTMLSpanElement>(null), markLine = useRef<HTMLSpanElement>(null), backLine = useRef<HTMLSpanElement>(null);
  const port = useRef<MessagePort | null>(null);
  // The file in view: the one opened, then a copy this person kept or the
  // latest they reopened.
  const [shown, setShown] = useState(file);
  const [generation, setGeneration] = useState(0);
  const [others, setOthers] = useState<string[]>([]);
  const [conflict, setConflict] = useState<{ found: AppFileConflict; settle: (choice: AppFileConflictChoice) => void } | null>(null);
  const version = useRef(file.version);
  const held = useRef(file.fileId);
  held.current = shown.fileId;
  const edits = Boolean(opener.edit) && shown.canEdit && canEditNow;
  // The page's lock keeps the file as it is, wherever it was opened: read only, and where to unlock it said.
  const lockKeeps = Boolean(opener.edit) && !canEditNow && lockedNow;
  const editingEnded = Boolean(opener.edit) && shown.canEdit && !canEditNow && !lockedNow;
  // Whether the app has changes not saved yet, as it told (setUnsaved), and
  // whether it tells at all: one that never does saves whatever it sends.
  const unsaved = useRef(false);
  const tells = useRef(false);
  // A fresh frame on the latest file starts with nothing unsaved: the old
  // frame's changes went with it, and the new one only tells when it changes
  // (2026-11-07: after "최신본 열기" closing asked about changes long gone).
  const restarts = useRef(0);
  const restart = () => {
    restarts.current += 1;
    // The window holds the focus the old frame had until the new one shows (giveFrameFocus).
    if (document.activeElement instanceof HTMLIFrameElement && root.current?.contains(document.activeElement)) root.current.focus({ preventScroll: true });
    unsaved.current = false;
    setGeneration((count) => count + 1);
  };
  // What is typed before a service's editor has its frame goes to it with the keys (giveFrameFocus).
  const [touch] = useState(touchScreen);
  const typed = useTypedToFrame(root, Boolean(app.service) && edits && !touch, t("appScreens:typedAhead.field"));
  const appFrame = () => root.current?.querySelector<HTMLIFrameElement>("iframe[data-app-place-frame]");
  // Changes not saved yet go only once the person says so. Kept, the app's frame has the focus again,
  // not the button that asked, and the app gives its editor the caret back, so the next key goes into
  // the document.
  const mayClose = async () => !unsaved.current && !typed.typing() || await confirmAction({
    message: t("appPlace.closeUnsaved"), detail: t("appPlace.closeUnsavedDetail"),
    confirmLabel: t("appPlace.closeWithoutSaving"), danger: true, opener: appFrame(),
  });
  const requestClose = async () => { if (await mayClose()) onClose(); };
  // Another of the server's screens taking the pages' place in the tab — the
  // service chooser at the root, the server's page — takes the window with
  // them: changes not saved yet ask first, as closing does, and the window
  // closes once the person lets them go (lib/screenLeaveAsks.ts).
  const closing = useRef({ mayClose, onClose });
  closing.current = { mayClose, onClose };
  useEffect(() => askBeforeScreenGoes({ holds: () => unsaved.current || typed.typing(), ask: async () => {
    const go = await closing.current.mayClose();
    if (go) closing.current.onClose();
    return go;
  } }), []);
  // Out of sight while the file goes to a page (AddFileToPageButton), the page behind it free.
  const [leaving, setLeaving] = useState(false);
  // Leaving the page asks too, while there are unsaved changes.
  useEffect(() => {
    const ask = (event: BeforeUnloadEvent) => {
      if (!unsaved.current && !typed.typing()) return;
      event.preventDefault();
      event.returnValue = "";
    };
    window.addEventListener("beforeunload", ask);
    const known = losesTab(() => unsaved.current || typed.typing());
    return () => {
      window.removeEventListener("beforeunload", ask);
      known();
    };
  }, []);
  // The app gone from the server for this window (removed, not installed
  // again for the person): the window stays with the changes in it, says it
  // can't save, and gives what the app last tried to save as a file.
  const [appGone, setAppGone] = useState(false);
  const [notSaved, setNotSaved] = useState<AppFileEdits | null>(null);
  // A save the page's lock refused, the page locked since the file opened: said with where to unlock it.
  const [lockRefused, setLockRefused] = useState(false);
  const downloadNotSaved = () => {
    if (notSaved) void triggerBrowserFileDownload(new Blob([notSaved.bytes], { type: notSaved.contentType }), notSaved.name, { revokeAfterMs: 60_000 });
  };
  const extra = async (method: string, params: Record<string, unknown>) => {
    // The screen closes its own window, as its Escape does while it has the focus; changes not saved are asked about.
    if (method === "closeEditor") {
      void requestClose();
      return null;
    }
    if (method !== "setUnsaved") throw appBridgeRefusal("unknownCall");
    tells.current = true;
    unsaved.current = params.unsaved === true;
    return null;
  };
  // The files a copy was asked for with and no answer came for, till a copy or a save is settled.
  const copiesAsked = useRef<string[]>([]);
  const fileSave = useRef<AppFileSaveTarget | null>(null);
  fileSave.current = edits ? {
    workspaceId: shown.workspaceId, pageId: shown.pageId, blockId: shown.blockId, propertyId: shown.propertyId, name: shown.name, contentType: shown.contentType,
    get baseVersion() { return version.current; },
    set baseVersion(next: string) { version.current = next; },
    // A files property's file is named by the file it holds, which a save replaces before this draws again.
    get fileId() { return held.current; },
    set fileId(next: string) { held.current = next; },
    get nothingToSave() { return tells.current && !unsaved.current; },
    copyName: copyNameOf(shown.name, (base) => t("appPlace.copyName", { name: base, copied: true })),
    // When that name is taken on the page, the server numbers it: "{n}" is 2, 3…
    copyNameNumbered: copyNameOf(shown.name, (base) => t("appPlace.copyNameNumbered", { name: base, n: "{n}", copied: true })),
    choose: (found) => new Promise((settle) => setConflict({ found, settle })),
    get copiesAsked() { return copiesAsked.current; },
    kept: (copy) => {
      copiesAsked.current = [];
      version.current = copy.version;
      held.current = copy.fileId;
      setShown((before) => ({ ...before, blockId: copy.blockId, fileId: copy.fileId, name: copy.name, size: copy.size, version: copy.version }));
    },
    renamed: (name) => setShown((before) => ({ ...before, name })),
    // The saved file is the one in view, as a frame opened again reads it and the head's download
    // gives it (2026-11-20: after a save the window's frame, opened again on the app installed
    // again, read the file as first opened). A save that went through ends the notice too.
    saved: (file) => {
      copiesAsked.current = [];
      setShown((before) => ({ ...before, fileId: file.fileId, size: file.size, version: version.current }));
      setNotSaved(null);
      setAppGone(false);
      setLockRefused(false);
      announceAppFileSaved(shown.pageId);
    },
    reopen: (latest) => {
      copiesAsked.current = [];
      version.current = latest.version;
      setShown((before) => ({ ...before, fileId: latest.fileId, name: latest.name, size: latest.size, version: latest.version }));
      restart();
    },
    notSaved: setNotSaved,
    locked: (edits) => { setNotSaved(edits); setLockRefused(true); },
    appGone: () => setAppGone(true),
  } : null;

  // Saying the file is open, while it is, answers who else has it open and,
  // the first time, what the block holds now: the page can be behind the
  // server, and a file saved a moment ago opened as it was before.
  const checkedLatest = useRef(false);
  // Known once it answered, or in a moment: a frame opened anew for a later version would take what was typed in it along.
  const latestKnown = useRef<{ known: Promise<void>; now: () => void } | null>(null);
  if (!latestKnown.current) {
    let now = () => undefined as void;
    latestKnown.current = { known: new Promise<void>((done) => { now = done; }), now };
  }
  useEffect(() => {
    let live = true;
    const late = window.setTimeout(() => latestKnown.current?.now(), LATEST_WAIT_MS);
    const path = `${appFilePlacePath(shown)}/file-open`;
    const say = () => request<{ others: { name: string }[]; current?: AppFileConflict }>(path, { method: "PUT" }, session)
      .then((answer) => {
        if (!live) return;
        setOthers(answer.others.map((other) => other.name));
        const latest = answer.current;
        if (!checkedLatest.current && latest && latest.version !== version.current) {
          version.current = latest.version;
          setShown((before) => ({ ...before, fileId: latest.fileId, name: latest.name, size: latest.size, version: latest.version }));
          restart();
        }
        checkedLatest.current = true;
      })
      .catch(() => undefined)
      .finally(() => latestKnown.current?.now());
    void say();
    const timer = window.setInterval(() => void say(), OPEN_RENEW_MS);
    return () => {
      live = false;
      window.clearInterval(timer);
      window.clearTimeout(late);
      void request(path, { method: "DELETE" }, session).catch(() => undefined);
    };
  }, [session, shown.pageId, shown.blockId, shown.propertyId, shown.propertyId ? shown.fileId : ""]);

  // The question about a newer version takes the focus as it shows, so keys go to it, not to the
  // app's editor under it (2026-11-19: a finger's Save leaves the editor its focus and iPad Safari
  // its keyboard, and letters went on into the document behind the question). Answered, the app's
  // frame has the focus again and the app gives its editor the caret back, so the next key lands
  // there as after any save (2026-11-19: it went to the window's close button); "최신본 열기" opens
  // the app again in a new frame, which takes the focus from the window as it shows.
  const conflictBox = useRef<HTMLDivElement>(null);
  useEffect(() => { if (conflict) conflictBox.current?.focus({ preventScroll: true }); }, [conflict]);
  const settle = (choice: AppFileConflictChoice) => {
    conflict?.settle(choice);
    setConflict(null);
    const frame = choice !== "latest" ? appFrame() : root.current;
    frame?.focus({ preventScroll: true });
  };
  // The page area's edge, so the sidebar stays in sight; a phone's page area starts at the window's edge.
  const [left, setLeft] = useState(pageAreaLeft);
  useEffect(() => {
    const follow = () => setLeft(pageAreaLeft());
    window.addEventListener("resize", follow);
    return () => window.removeEventListener("resize", follow);
  }, []);
  // A touch screen's soft keyboard covers the window's foot without making
  // it shorter (iPad Safari), and an app's editor in the frame can't see it:
  // the caret went on under the keyboard, or the window slid up and took the
  // head and the app's own Save out of sight.
  // The screen keeps to what shows above the keyboard, the frame shortened to
  // it, as a phone's sheets do.
  useEffect(() => (touch ? followVisualViewport(backdrop.current) : undefined), [touch]);
  const { zIndex } = useOverlayLayer(!leaving, { kind: "dialog", ref: root, modalOwned: () => [root.current], restoreFocus: true,
    initialFocus: root, onEscape: () => (conflict ? settle("cancel") : void requestClose()) });
  // The window takes the focus as it opens, and an app
  // that edits the file takes it on as it shows, unless the person has moved
  // it, so what is typed goes into the document. Its screen is told, as a browser
  // tells a frame of another process only as the first key comes: till then the
  // editor in it had its caret nowhere, and the first letter typed was lost
  // (builtin-apps/shared-ui/frame-keys.js).
  // What was typed over the window till then goes first (useTypedToFrame.ts).
  const giveFrameFocus = async (frame: HTMLIFrameElement) => {
    const opened = restarts.current;
    if (app.service) await latestKnown.current?.known;
    if (!frame.isConnected || opened !== restarts.current) return;
    await typed.give(frame);
    if (!edits || (document.activeElement !== root.current && document.activeElement !== document.body)) return;
    frame.focus({ preventScroll: true });
    frame.contentWindow?.postMessage({ leafenFrame: "focus" }, "*");
  };
  const name = appText(opener.name, i18n.language) || appText(app.name, i18n.language);
  // The file in view as saved last, read through its own download capability.
  const downloadShown = async () => {
    const resolver = createFileDownloadCapabilityResolver(() => api.managedFileCapability(session, shown.fileId));
    try { triggerBrowserURLDownload((await resolver.resolve()).url, shown.name); } catch { /* the row's download stays */ } finally { resolver.clear(); }
  };
  // The file in view as saved last, copied into the person's own drive while the server's drive answers.
  const driveAnswers = useServiceAnswers("drive");
  // A head short of room shows the copy's mark alone, then the download's, then no copy; then adding to a page by its mark
  // alone, no "alpha", and last no adding either (useHeadRoom).
  const copyRoom = useHeadRoom(head, 6);
  const saveCopyToDrive = () => { saveFileCopyToDrive({ session, fileId: shown.fileId, name: shown.name }); };
  // A screen that edits the file learns the person's display name, and only that, for what they write
  // in it — the name an editor records new comments and tracked changes under, as a desktop editor
  // does. It goes nowhere but into the document the person saves, which keeps the screen's reach to the
  // file opened; a person without a name gives none. A service's own editor learns their account's number
  // too, by which a comment stays its writer's; whatever an installed app is called, it is told none.
  const author = edits ? session.user.name.trim() : "";
  const someone = (who: string | undefined) => who || t("appPlace.someone");
  // Who else has it open is read whole: under the head when the head can't hold it beside its buttons.
  const othersText = !others.length ? "" : others.length === 1 ? t("appPlace.fileAlsoOpen", { name: someone(others[0]) })
    : t("appPlace.fileAlsoOpenMany", { name: someone(others[0]), count: others.length - 1 });
  const othersUnder = useNoteUnderHead(head, othersLine, othersText);
  const mark = app.service ? name : `${name} · ${t("appPlace.mark")}`;
  const markCut = useNoteUnderHead(head, markLine, mark);
  const backCut = useNoteUnderHead(head, backLine, back, NAME_READ_PX);
  return createPortal(
    <div ref={backdrop} className={styles.backdrop} style={{ zIndex, left, visibility: leaving ? "hidden" : undefined }} data-visual-viewport={touch ? "" : undefined}>
      <div ref={root} className={styles.dialog} role="dialog" aria-modal="true" aria-label={`${shown.name} — ${name}`} tabIndex={-1} data-app-file-opener={opener.key}>
        <header ref={head} className={styles.header}>
          {/* Back to where it was opened, by its name, and the file's own; the screen under it names neither. */}
          <button type="button" className={styles.back} title={back} aria-label={t("appPlace.backTo", { name: back })} onClick={() => void requestClose()} data-app-file-back>
            <ArrowLeft aria-hidden="true" />{backCut ? null : <span ref={backLine}>{back}</span>}</button>
          <span className={`${styles.fileName} ${styles.nameRead}`} title={shown.name} data-app-file-name>{shown.name}</span>
          <span className={styles.spacer} />
          {othersText && !othersUnder ? <span ref={othersLine} className={styles.others} data-app-file-others>{othersText}</span> : null}
          {/* An app is named a page plugin; a service's editor, the service's own, by its name alone; whole or not at all. */}
          {markCut ? null : <span ref={markLine} className={styles.mark} data-app-file-mark>{mark}</span>}
          {app.service?.alpha && copyRoom < 5 ? <span className={styles.alpha} title={t("appPlace.alphaHint")} data-app-file-alpha>{t("appPlace.alpha")}</span> : null}
          {/* The file preview's head of an Office file: "파일 다운로드", "Drive에 사본 저장" while the drive answers, and "페이지에 추가" before close. */}
          <button type="button" className={styles.download} onClick={() => void downloadShown()} data-app-file-download
            aria-label={copyRoom > 1 ? t("blockItem:file.previewDownloadDocument") : undefined} title={copyRoom > 1 ? t("blockItem:file.previewDownloadDocument") : undefined}>
            <PreviewDownloadMark />{copyRoom > 1 ? null : t("blockItem:file.previewDownloadDocument")}</button>
          {driveAnswers && copyRoom < 3 ? <button type="button" className={styles.download} onClick={saveCopyToDrive} data-app-file-drive-copy
            aria-label={copyRoom ? t("blockItem:file.saveCopyToDrive") : undefined} title={copyRoom ? t("blockItem:file.saveCopyToDrive") : undefined}>
            <PreviewDriveCopyMark />{copyRoom ? null : t("blockItem:file.saveCopyToDrive")}</button> : null}
          {/* A files property's file stays where it is: "페이지에 추가" adds a block's. */}
          {shown.blockId && copyRoom < 6 ? <AddFileToPageButton short={copyRoom > 3} pageId={shown.pageId} blockId={shown.blockId} workspaceId={shown.workspaceId}
            onLeave={async () => { if (!await mayClose()) return false; setLeaving(true); return true; }}
            onAdded={onClose} onRefused={() => setLeaving(false)} /> : null}
          <button type="button" className={styles.close} aria-label={t("actions.close")} onClick={() => void requestClose()}><X aria-hidden="true" /></button>
        </header>
        {othersText && othersUnder ? <p className={styles.othersUnder} data-app-file-others>{othersText}</p> : null}
        {editingEnded ? <p className={styles.editingEnded} role="status" data-app-file-editing-ended>{t("appPlace.editingEnded")}</p> : null}
        {lockKeeps || lockRefused ? <p className={`${styles.editingEnded} ${styles.appGone}`} role="status" data-app-file-page-locked>
          <span>{t(lockRefused && notSaved ? "appPlace.pageLockedKept" : "appPlace.pageLocked")}</span>
          {lockRefused && notSaved ? <button type="button" className={styles.download} onClick={downloadNotSaved} data-app-file-download-edits>
            <PreviewDownloadMark />{t("appPlace.downloadEdits")}</button> : null}
        </p> : null}
        {appGone && edits ? <p className={`${styles.editingEnded} ${styles.appGone}`} role="status" data-app-file-app-gone>
          <span>{t(notSaved ? "appPlace.appGoneKept" : "appPlace.appGone")}</span>
          {notSaved ? <button type="button" className={styles.download} onClick={downloadNotSaved} data-app-file-download-edits>
            <PreviewDownloadMark />{t("appPlace.downloadEdits")}</button> : null}
        </p> : null}
        {/* The screen gets the file in view; one that saves it may keep a save as a copy beside it (saveFile's copy). */}
        {app.service ? <ServiceFileFrame key={generation} session={session} service={app.service.name} screen={app.service.screen} slug={app.slug} title={name}
          style={{ flex: "1 1 auto", minHeight: 0, width: "100%", border: 0 }} fileId={() => held.current}
          context={() => ({ file: { ...shown, ...(edits ? { canSaveCopy: true } : {}), ...(author ? { author: { name: author, account: session.user.id } } : {}) } })}
          port={port} fileSave={fileSave} extra={extra} onShown={giveFrameFocus} /> : <AppPlaceFrame key={generation} session={session} usable={app} place="fileOpener"
          opens={shown.propertyId ? { surface: "fileOpener", opener: opener.key, pageId: shown.pageId, fileProperty: shown.propertyId, fileId: shown.fileId }
            : { surface: "fileOpener", opener: opener.key, pageId: shown.pageId, fileBlockId: shown.blockId }} title={name} style={{ flex: "1 1 auto", minHeight: 0, width: "100%", border: 0 }}
          context={() => ({ file: { ...shown, ...(edits ? { canSaveCopy: true } : {}), ...(author ? { author: { name: author } } : {}) } })}
          port={port} fileSave={fileSave} extra={extra} onShown={giveFrameFocus} />}
        {conflict ? <div ref={conflictBox} className={styles.conflict} role="alertdialog" aria-modal="true" aria-labelledby="app-file-conflict-title"
          tabIndex={-1} data-app-file-conflict>
          <div className={styles.conflictBox}>
            <h2 id="app-file-conflict-title" className={styles.conflictTitle}>
              {conflict.found.savedBy ? t("appPlace.saveConflictTitle", { name: conflict.found.savedBy }) : t("appPlace.saveConflictTitleUnknown")}</h2>
            <p className={styles.conflictBody}>{t("appPlace.saveConflictBody")}</p>
            {/* A files property's file someone replaced or took out has no newer version to save over or open: kept as a copy. */}
            {(conflict.found.version ? ["overwrite", "copy", "latest"] as const : ["copy"] as const).map((choice) => (
              <button key={choice} type="button" className={styles.choice} data-app-file-choice={choice} onClick={() => settle(choice)}>
                <span className={styles.choiceName}>{t(`appPlace.saveChoice.${choice}`)}</span>
                <span className={styles.choiceHint}>{t(`appPlace.saveChoice.${choice}Hint`)}</span>
              </button>
            ))}
            <button type="button" className={styles.cancel} onClick={() => settle("cancel")}>{t("actions.cancel")}</button>
          </div>
        </div> : null}
      </div>
    </div>,
    document.body,
  );
}

/** A copy's name: the file's own with the language's "copy" before its extension. */
function copyNameOf(name: string, copy: (base: string) => string): string {
  const dot = name.lastIndexOf(".");
  return dot > 0 ? `${copy(name.slice(0, dot))}${name.slice(dot)}` : copy(name);
}
