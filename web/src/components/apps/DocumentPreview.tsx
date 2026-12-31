import { shownFileName } from "../../../../shared-web/src/fileNames";
import { type CSSProperties, type MutableRefObject, useEffect, useId, useLayoutEffect, useRef, useState, useSyncExternalStore } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { LeafenApiError, request } from "@/apiTransport";
import { formatFileSize } from "@/components/database/files";
import { BlockMoveToDialog } from "@/components/editor/BlockMoveToDialog";
import { HeldPlace } from "@/components/editor/HeldFrame";
import { HtmlFrameStopped, HtmlFrameView } from "@/components/editor/HtmlFrameView";
import { useHeldRevision, usePageHeld } from "@/lib/heldThings";
import { useHtmlFrame } from "@/components/editor/useHtmlFrame";
import { movePopoverAnchorOf } from "@/components/movePopoverPlacement";
import { useProductPages } from "@/components/product/productPagesContext";
import { X } from "@/icons/leafen";
import { blockAnchor } from "@/lib/blockAddress";
import { pageHref } from "@/lib/navigation";
import { pushRoute } from "@/lib/router";
import { randomUUID } from "@/lib/browserCrypto";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { focusForLastPress, openerOf } from "@/lib/lastPress";
import { afterPageMade } from "@/lib/pagesNotYetMade";
import type { Session } from "@/types";
import type { EmbedDocumentKind } from "@/lib/documentKinds";
import { onServerAnswersAgain, serverAway } from "@/lib/serverAnswers";
import { isActiveServerOrigin, serverUrl } from "@/lib/serverOrigin";
import { fileWaitsForServer } from "@/lib/serverReach";
import { fetchRuntimeConfig } from "@/lib/runtimeConfigService";
import type { EngineInfo } from "../../../../shared-web/src/engineWire.generated";
import { fileComing, useFileComing } from "../../../../shared-web/src/filesComing";
import { frameLinks } from "../../../../shared-web/src/frameLinks";
import { LEADS_OUT } from "../../../../shared-web/src/linkOut";
import { previewCame, type PreviewCame } from "../../../../shared-web/src/previewCame";
import { readShownText } from "../../../../shared-web/src/readText";
import { fetchSignedIn } from "../../../../shared-web/src/signedInRequests";
import styles from "./AppFileOpener.module.css";
import placeStyles from "./AppPlaceFrame.module.css";
import { DocumentPreviewFailedCard } from "./DocumentPreviewFailedCard";
import { DocumentSheetTabs, useDocumentSheets } from "./DocumentSheetTabs";
import { useHeadRoom } from "./useHeadRoom";
import { PreviewAddToPageMark, PreviewDownloadMark } from "./previewHeadMarks";
import { DocumentPreviewZoom, documentPreviewZoomState, type DocumentPreviewZoomState, type DocumentPreviewZoomStep } from "./DocumentPreviewZoom";
import { DocumentPreviewSheetZoom } from "./DocumentPreviewSheetZoom";
import { ownWords } from "@/lib/textDirection";

// Leafen's own preview of a Word, Excel or PowerPoint file (and an uploaded
// HTML file's embed, in its frame with no origin), where no document app opens the format (2026-11-05, built-in
// document viewing): the server's preview page (internal/app/documentpreview)
// draws the bytes this window reads and posts to it, in a frame with no
// origin. The window lies over the page area as a document app's does, with
// "다운로드하기", "페이지에 추가" — the file at a chosen page's end, shown
// in that page, for a block's file and a comment's — and close.
// A Word, Excel or PowerPoint file's head also names the
// file, and its button says it saves the file: "다운로드하기" alone read as
// getting an app.

export type DocumentPreviewFile = {
  /**
   * A CSV file is shown as a sheet, as its embed's full screen; another sheet but an .xlsx file as a plain table, its sheets' tabs in the head.
   */
  name: string; kind: EmbedDocumentKind | "pdf" | "html";
  /** An HTML file's own frame (useHtmlFrame): its file, the block it is in and who asks for it. */
  html?: { fileId: string; blockId: string; session: Session };
  /** The file's address for this person, or its bytes read another way (a linked PDF's, through the server). */
  resolve?: () => Promise<string>;
  read?: () => Promise<ArrayBuffer>;
  /** None for a linked PDF, whose preview has only close. */
  download?: () => void;
  /** Where the file is, for adding it to another page: its page and its block there, or the comment holding it. */
  pageId?: string; blockId?: string; workspaceId?: string;
  commentFile?: CommentFileRef;
};

/** A file one of a page's comments holds. */
export type CommentFileRef = { commentId: string; fileId: string };

const PREVIEW_MAX_BYTES = 100 * 1024 * 1024;
// The frame comes from the name the page was opened at when the page is the
// server's own, as the server lets only the name asked for frame it: one server
// opened by two names (127.0.0.1 and a LAN or tailnet name) shows it under
// either (2026-11-07: opened by another name it was refused). The frame has no
// origin (sandbox), so the page's own name gives it nothing. The apps open it
// at the server's address.
const DOCUMENT_PREVIEW_PATH = "/api/leafen/v1/document-preview/index.html";
const frameAddress = () => /^https?:$/u.test(window.location.protocol) && isActiveServerOrigin(window.location.origin)
  ? new URL(DOCUMENT_PREVIEW_PATH, window.location.origin).toString()
  : serverUrl(DOCUMENT_PREVIEW_PATH);

/**
 * Where the Office Editor's package files are for the person, at the frame's
 * server: the frame draws a Word file's or a deck's text in the editor's faces
 * from there (internal/app/documentpreview light-fonts.js), as the office's
 * reading does. Asked once a page; null where the server has no editors —
 * none where it has the office off, which isn't asked (lib/serverServices.ts).
 */
let editorFiles: Promise<string | null> | null = null;
const editorFilesAt = () => (editorFiles ??= fetchRuntimeConfig().then(({ config }) => (config.services?.includes("office")
  ? fetchSignedIn("/office/engine/info") : Promise.reject(new Error("the office is off")))).then(async (answer) => {
  const info = answer.ok ? ((await answer.json()) as EngineInfo) : null;
  return info?.available && info.base?.startsWith("/office/engine/") ? new URL(info.base, frameAddress()).href : null;
}).catch(() => null));

let previewing: DocumentPreviewFile | null = null;
let version = 0;
const listeners = new Set<() => void>();
const publish = () => {
  version += 1;
  for (const listener of listeners) listener();
};

export function openDocumentPreview(file: DocumentPreviewFile) {
  // Its head shows its name as a file's name shows (shownFileName).
  previewing = { ...file, name: shownFileName(file.name) || file.name };
  publish();
}

function closeDocumentPreview() {
  previewing = null;
  publish();
}

export function DocumentPreviewHost() {
  useSyncExternalStore((listener) => {
    listeners.add(listener);
    return () => { listeners.delete(listener); };
  }, () => version, () => 0);
  useEffect(() => closeDocumentPreview, []);
  return previewing ? <DocumentPreview key={version} file={previewing} onClose={closeDocumentPreview} /> : null;
}

/** A Word, Excel or PowerPoint file, or a spreadsheet the preview draws as a plain table. */
const officeKind = (kind: DocumentPreviewFile["kind"]) => kind === "docx" || kind === "xlsx" || kind === "pptx" || kind === "sheet";

function pageAreaLeft() {
  const main = document.querySelector("main");
  return main ? Math.max(0, Math.round(main.getBoundingClientRect().left)) : 0;
}

/** Reads the file, how much of it has come told of by `of` (shared-web filesComing.ts). */
async function readFile(file: DocumentPreviewFile, of: string) {
  if (file.read) return file.read();
  if (!file.resolve) throw new Error("no file");
  const response = await fetch(await file.resolve());
  if (!response.ok) throw new Error(`file ${response.status}`);
  if (Number(response.headers.get("content-length")) > PREVIEW_MAX_BYTES) throw new Error("too large");
  const data = await fileComing(of, response);
  if (data.byteLength > PREVIEW_MAX_BYTES) throw new Error("too large");
  return data.buffer;
}

// A PDF block's own "펼치기" tool gets the focus back as its preview closes, ringed after Escape. Elsewhere a
// control on a block gives the focus to the page (focusGoesToPage).
const GIVES_FOCUS_BACK = '[data-image-tools="pdf"] [data-image-tool="full-screen"]';

function DocumentPreview({ file, onClose }: { file: DocumentPreviewFile; onClose: () => void }) {
  const { t } = useTranslation("blockItem");
  const root = useRef<HTMLDivElement>(null);
  const head = useRef<HTMLElement>(null);
  // A head short of room shows the download's mark alone, then adding to a page's, and then no adding.
  const room = useHeadRoom(head, 3);
  const [opener] = useState(() => {
    const focused = document.activeElement instanceof HTMLElement && document.activeElement !== document.body ? document.activeElement : null;
    const control = openerOf(focused);
    return control?.matches(GIVES_FOCUS_BACK) ? control : null;
  });
  useEffect(() => () => {
    if (opener) requestAnimationFrame(() => { if (opener.isConnected && document.activeElement === document.body) focusForLastPress(opener, { preventScroll: true }); });
  }, [opener]);
  const [zoom, setZoom] = useState<DocumentPreviewZoomState | null>(null);
  const zoomStep = useRef<((which: DocumentPreviewZoomStep) => void) | null>(null);
  // An Excel or CSV file's zoom, which its head shows and its frame draws at.
  const sheetKind = file.kind === "xlsx" || file.kind === "csv";
  const [sheetZoom, setSheetZoom] = useState(100);
  const [left, setLeft] = useState(pageAreaLeft);
  useEffect(() => {
    const follow = () => setLeft(pageAreaLeft());
    window.addEventListener("resize", follow);
    return () => window.removeEventListener("resize", follow);
  }, []);
  // Out of sight while the file goes to a page (AddFileToPageButton), the page behind it free.
  const [leaving, setLeaving] = useState(false);
  // The window takes the focus, no button of it.
  const { zIndex } = useOverlayLayer(!leaving, { kind: "dialog", ref: root, modalOwned: () => [root.current], restoreFocus: !opener,
    initialFocus: root, onEscape: onClose });
  const sheets = useDocumentSheets();
  // What the frame says till it has drawn the file: that it opens, and how much of a large one has come.
  const of = `document-preview ${useId()}`;
  const coming = useFileComing(of);
  const amount = !coming ? "" : coming.stalled ? t("file.previewStalled") : !coming.there ? formatFileSize(coming.come)
    : t("file.previewComing", { come: formatFileSize(coming.come), there: formatFileSize(coming.there), percent: Math.min(99, Math.floor((coming.come / coming.there) * 100)) });
  const office = officeKind(file.kind);
  const downloadWords = t(office ? "file.previewDownloadDocument" : "file.previewDownload");
  return createPortal(
    <div className={styles.backdrop} style={{ zIndex, left, visibility: leaving ? "hidden" : undefined }}>
      <div ref={root} className={styles.dialog} role="dialog" aria-modal="true" aria-label={t("file.previewNamed", { fileName: file.name })}
        tabIndex={-1} data-document-preview={file.kind}>
        <header ref={head} className={styles.header}>
          {/* The head itself names nothing; the window's label does, and an Office file's name starts it.
              A plain-table sheet's tabs start it, after the name. */}
          {office ? <span className={styles.fileName} title={file.name} data-document-preview-name {...ownWords()}>{file.name}</span> : null}
          <DocumentSheetTabs names={sheets.names} at={sheets.at} onPick={sheets.pick} label={t("file.previewSheets")} />
          {/* User HTML is marked wherever it is drawn, as its embed's head. */}
          {file.kind === "html" ? <span className={styles.htmlMark} title={t("htmlEmbed.markHint")}>{t("htmlEmbed.mark")}</span> : null}
          <span className={styles.spacer} />
          {file.kind === "pdf" ? <DocumentPreviewZoom zoom={zoom} step={(which) => zoomStep.current?.(which)} /> : null}
          {sheetKind ? <DocumentPreviewSheetZoom percent={sheetZoom} onZoom={setSheetZoom} /> : null}
          {file.download ? <button type="button" className={styles.download} onClick={file.download} data-document-preview-download
            {...(room ? { "aria-label": downloadWords, title: downloadWords } : {})}>
            <PreviewDownloadMark />{room ? null : downloadWords}</button> : null}
          {file.pageId && (file.blockId || file.commentFile) && file.workspaceId && room < 3
            ? <AddFileToPageButton short={room > 1} pageId={file.pageId} blockId={file.blockId} commentFile={file.commentFile} workspaceId={file.workspaceId}
              onLeave={() => { setLeaving(true); return true; }} onAdded={onClose} onRefused={() => setLeaving(false)} /> : null}
          <button type="button" className={styles.close} aria-label={t("file.previewExit")} onClick={onClose}><X aria-hidden="true" /></button>
        </header>
        {file.kind === "html" ? file.html ? <HtmlFilePreview {...file.html} title={file.name} pageId={file.pageId} /> : null
          : <DocumentPreviewFrame kind={file.kind} title={file.name} read={() => readFile(file, of)} waiting={amount} className={styles.frame}
            failedClassName={styles.previewFailed} onEscape={onClose} sheet={sheets.at} zoomStep={zoomStep} sheetZoom={sheetKind ? sheetZoom : undefined}
            onFrameMessage={(message) => { sheets.heard(message); const state = documentPreviewZoomState(message); if (state) setZoom(state); }} />}
      </div>
    </div>,
    document.body,
  );
}

/** An HTML file filling the window, or, of one that came in turned off, what asks to turn it on (HeldPlace). */
function HtmlFilePreview({ fileId, blockId, session, title, pageId = "" }: NonNullable<DocumentPreviewFile["html"]> & { title: string; pageId?: string }) {
  const state = useHtmlFrame(fileId, blockId, session, null, useHeldRevision(pageId)), shut = state.kind === "shut";
  const held = usePageHeld(session, pageId, shut);
  if (shut) return <div className={styles.htmlFrame}><HeldPlace session={session} pageId={pageId} fills shown="html" name={title} state={pageId ? held.state : "ready"}
    thing={[...held.things.values()].find((one) => one.blockId === blockId)} /></div>;
  return <><div className={styles.htmlFrame}><HtmlFrameView state={state} title={title} /></div><HtmlFrameStopped state={state} className={styles.htmlStopped} /></>;
}

/**
 * A CSV file in UTF-8 with its mark, however its own letters are written: the
 * frame's sheet reader takes one with no mark for Windows-1252.
 */
function csvInMarkedUTF8(data: ArrayBuffer) {
  return new TextEncoder().encode(`\ufeff${readShownText(new Uint8Array(data)).text}`).buffer;
}

/**
 * The server's preview page in a frame with no origin, drawing the bytes
 * read posts to it once it listens; a document it can't draw says so. The
 * preview window, a page's document embed and a presentation use it.
 */
export function DocumentPreviewFrame({ kind, title, read, className, style, failedClassName, onEscape, present, sheet, onFrameMessage, embedded, onDownload,
  zoomStep, sheetZoom, waiting }: {
  /** A CSV file's words are drawn as a sheet's (an embed of one). */
  kind: Exclude<DocumentPreviewFile["kind"], "html">; title: string; read: () => Promise<ArrayBuffer>;
  className?: string; style?: CSSProperties; failedClassName?: string;
  /** Escape pressed inside the frame, where the window's own keys don't hear it. */
  onEscape?: () => void;
  /** A PowerPoint file drawn a slide at a time to present, this one (from 0) in view. */
  present?: number;
  /** A plain-table sheet's sheet (from 0) in view, as its head's tabs pick (DocumentSheetTabs). */
  sheet?: number;
  /** The frame's other words: a presentation's slides, keys and pointer moves, a plain-table sheet's names, a PDF's zoom (preview.js). */
  onFrameMessage?: (message: { type: string; count?: unknown; key?: unknown; names?: unknown; fitting?: unknown; canZoomIn?: unknown; canZoomOut?: unknown }) => void;
  /** Set to ask a PDF's frame for a step of its zoom, by its window's head (DocumentPreviewZoom). */
  zoomStep?: MutableRefObject<((which: DocumentPreviewZoomStep) => void) | null>;
  /** The percent an Excel or CSV file is drawn at, as its window's head sets it (DocumentPreviewSheetZoom). */
  sheetZoom?: number;
  /** Set where the frame says that the file opens till it has drawn it: how much of it has come, or "". */
  waiting?: string;
  /** Drawn in a page's document embed, whose pages and slides stand as an embed draws them (preview.js). */
  embedded?: boolean;
  /** Saves the file, from the card an embedded plain-table sheet shows when it can't be read. */
  onDownload?: () => void;
}) {
  const { t, i18n } = useTranslation("blockItem");
  const frame = useRef<HTMLIFrameElement>(null);
  const [failed, setFailed] = useState<false | "failed" | "shut" | "away">(false);
  // The page the frame is, and the file unless this device keeps it, come
  // from the server: read again as it answers.
  const [again, setAgain] = useState(0);
  useEffect(() => failed === "away" ? onServerAnswersAgain(() => setAgain((times) => times + 1)) : undefined, [failed]);
  // A frame put in while the server was thought to answer, whose page did not come.
  const [pageAway, setPageAway] = useState(false);
  const stands = !failed, came = useRef<PreviewCame | null>(null);
  // Followed from the moment it is in the page: what it says first comes before a later effect runs.
  useLayoutEffect(() => {
    if (!stands || !frame.current) return undefined;
    const follows = previewCame(frame.current, { away: setPageAway, failed: () => setFailed("failed") });
    came.current = follows;
    return () => {
      follows.stop();
      setPageAway(false);
    };
  }, [stands]);
  const reader = useRef(read);
  reader.current = read;
  const escaped = useRef(onEscape);
  escaped.current = onEscape;
  const named = useRef(title);
  named.current = title;
  const presenting = useRef(present !== undefined);
  const embedding = useRef(embedded === true);
  // The frame's own words (a sheet's), each in the person's language where
  // Leafen has it, else in English (preview.js).
  const words = useRef<Record<string, string>>({});
  words.current = {
    pickCell: t("file.previewPickCell"),
    sheetsLeft: t("file.previewSheetsLeft"), sheetsRight: t("file.previewSheetsRight"),
    sealedTitle: t("file.sealedTitle"), sealedBody: t("file.sealedBody"), sealedWrong: t("file.sealedWrong"),
    sealedPassword: t("file.sealedPassword"), sealedOpen: t("file.sealedOpen"),
    unreadable: t("file.previewSheetUnreadable"), unreadableWhy: t("file.previewSheetUnreadableWhy"), noSlides: t("file.previewNoSlides"),
    unseenHere: t("file.previewUnseenHere"), unseenCharts: t("file.previewUnseenCharts"), unseenPictures: t("file.previewUnseenPictures"),
    unseenShapes: t("file.previewUnseenShapes"), unseenSlicers: t("file.previewUnseenSlicers"), unseenControls: t("file.previewUnseenControls"),
    unseenObjects: t("file.previewUnseenObjects"), unseenRules: t("file.previewUnseenRules"), chartSeries: t("file.previewChartSeries"),
  };
  const heard = useRef(onFrameMessage);
  heard.current = onFrameMessage;
  useEffect(() => {
    if (present !== undefined) frame.current?.contentWindow?.postMessage({ type: "leafen:document-preview:slide", at: present }, "*");
  }, [present]);
  useEffect(() => {
    if (sheet !== undefined) frame.current?.contentWindow?.postMessage({ type: "leafen:document-preview:sheet", at: sheet }, "*");
  }, [sheet]);
  // Said again once the sheet is drawn: one set while it was still drawing would be lost.
  const sheetZoomNow = useRef(sheetZoom);
  sheetZoomNow.current = sheetZoom;
  useEffect(() => {
    if (sheetZoom !== undefined) frame.current?.contentWindow?.postMessage({ type: "leafen:document-preview:sheet-zoom", to: sheetZoom }, "*");
  }, [sheetZoom]);
  const theme = () => document.documentElement.dataset.theme === "dark" ? "dark" : "light";
  const waits = useRef<() => void>(() => undefined);
  waits.current = () => {
    if (waiting !== undefined) frame.current?.contentWindow?.postMessage({ type: "leafen:document-preview:waiting", words: t("file.previewOpening"), amount: waiting, theme: theme() }, "*");
  };
  useEffect(() => waits.current(), [waiting]);
  useEffect(() => {
    if (!zoomStep) return undefined;
    zoomStep.current = (step) => frame.current?.contentWindow?.postMessage({ type: "leafen:document-preview:zoom", step }, "*");
    return () => { zoomStep.current = null; };
  }, [zoomStep]);
  useEffect(() => {
    let live = true;
    setFailed(serverAway() ? "away" : false);
    if (serverAway()) return undefined;
    const reading = kind === "csv" ? reader.current().then(csvInMarkedUTF8) : reader.current();
    reading.catch(async (error: unknown) => {
      const waits = await fileWaitsForServer(error);
      if (live) setFailed(waits ? "away" : "failed");
    });
    const links = frameLinks(() => frame.current, i18n.language);
    const answer = (event: MessageEvent) => {
      if (event.source !== frame.current?.contentWindow || came.current?.takes(event.data) || typeof event.data?.type !== "string" || links.hear(event.data)) return;
      if (event.data.type === "leafen:document-preview:failed") setFailed("failed");
      if (event.data.type === "leafen:document-preview:shut") setFailed("shut");
      if (event.data.type === "leafen:document-preview:escape" && !links.escape()) escaped.current?.();
      if (event.data.type === "leafen:document-preview:shown" && sheetZoomNow.current !== undefined && sheetZoomNow.current !== 100) {
        frame.current?.contentWindow?.postMessage({ type: "leafen:document-preview:sheet-zoom", to: sheetZoomNow.current }, "*");
      }
      heard.current?.(event.data);
      if (event.data.type !== "leafen:document-preview:ready") return;
      waits.current();
      const fonts = kind === "docx" || kind === "pptx" ? editorFilesAt() : Promise.resolve(null);
      came.current?.ready(() => void Promise.all([reading, fonts]).then(([data, fontsAt]) => {
        if (!live) return;
        frame.current?.contentWindow?.postMessage({ type: "leafen:document-preview", ext: kind, data, language: i18n.language, words: words.current,
          theme: theme(), name: named.current, present: presenting.current, embed: embedding.current, fonts: fontsAt, links: LEADS_OUT }, "*", [data]);
      }, () => undefined));
    };
    window.addEventListener("message", answer);
    return () => { live = false; links.stop(); window.removeEventListener("message", answer); };
  }, [kind, i18n.language, again]);
  // One that will not draw keeps the frame's size (a block's document embed, ManagedEmbedBlock), and says so
  // as its kind's engine does: a plain-table sheet's embed a card
  // (DocumentPreviewFailedCard), a document drawn through a PDF that one line, as its PDF view's.
  if (failed === "away") return <p className={failedClassName} style={style} role="status">{t("showsWhenConnected")}</p>;
  if (failed) return embedded && kind === "sheet" ? <DocumentPreviewFailedCard style={style} onDownload={onDownload} />
    : <p className={failedClassName} style={style} role="status">{t(failed === "shut" ? "file.sealedUnknown" : "file.previewFailed")}</p>;
  return <>
    {pageAway ? <div className={failedClassName} style={style} role="status" data-document-preview-away="">
      {t("common:appHost.unreachable")}
      <button type="button" className={`${placeStyles.action} ${styles.previewAgain}`} onClick={() => came.current?.now()}>{t("common:appHost.retry")}</button>
    </div> : null}
    <iframe ref={frame} className={className} style={pageAway ? { display: "none" } : style} src={frameAddress()} title={title} data-work-frame="" sandbox="allow-scripts" referrerPolicy="no-referrer" />
  </>;
}

/**
 * "⊞ 페이지에 추가" in a file window's head: the person picks a page
 * they can edit (BlockMoveToDialog leaves out the rest) and the file goes to
 * its end as an embed that shows it there. The window leaves
 * sight at once, as a preview closes (a press answers on the next
 * frame), and closes once the server has added it,
 * a new private page made here first included (pagesNotYetMade); then the
 * screen goes to the page at the new block, chosen. Refused, it comes back with why, so the person is where they
 * were.
 */
export function AddFileToPageButton({ short = false, pageId, blockId = "", commentFile, workspaceId, onLeave, onAdded, onRefused }: {
  /** Its mark alone, its words its label, in a head short of room. */
  short?: boolean;
  pageId: string; blockId?: string; commentFile?: CommentFileRef; workspaceId: string;
  /** Takes the window out of sight; false when it stays (changes the person chose to keep). */
  onLeave: () => Promise<boolean> | boolean;
  /** The file is on the page: the window closes. */
  onAdded: () => void;
  /** The server refused it: the window shows again. */
  onRefused: () => void;
}) {
  const { t } = useTranslation("blockItem");
  const product = useProductPages();
  const button = useRef<HTMLButtonElement>(null);
  const [adding, setAdding] = useState(false);
  // The request that adds it to each page, the same till it is answered: sent again, it adds nothing more.
  const requests = useRef(new Map<string, string>());
  const session = product?.session;
  if (!session || !product) return null;
  return <>
    <button ref={button} type="button" className={styles.download} onClick={() => setAdding(true)} aria-expanded={adding}
      data-file-add-to-page {...(short ? { "aria-label": t("file.previewAddToPage"), title: t("file.previewAddToPage") } : {})}>
      <PreviewAddToPageMark />{short ? null : t("file.previewAddToPage")}</button>
    {adding ? <BlockMoveToDialog
      blockId={blockId} sourcePageId={pageId} workspaceId={workspaceId} pages={product.pages} session={session}
      title={t("file.previewAddToPage")} placeholder={t("file.previewAddToPageSearch")} sourcePage="always"
      place={{ current: t("file.previewCurrentPage"), none: t("file.previewNoPages"), create: t("file.previewNewPrivatePage") }}
      doneMessage={null} failedMessage={t("file.previewAddFailed")} madeHere
      anchor={movePopoverAnchorOf(button.current)}
      onChooseDestination={async (destinationPageId) => {
        const at = commentFile ? `comments/${encodeURIComponent(commentFile.commentId)}/attachments/${encodeURIComponent(commentFile.fileId)}`
          : `blocks/${encodeURIComponent(blockId)}`;
        const requestId = requests.current.get(destinationPageId) ?? randomUUID();
        requests.current.set(destinationPageId, requestId);
        const added = afterPageMade(destinationPageId).then(() => request<{ pageId: string; blockId: string }>(
          `/pages/${encodeURIComponent(pageId)}/${at}/add-to-page`, { method: "POST", body: JSON.stringify({ destinationPageId, requestId }) }, session));
        void added.then(() => requests.current.delete(destinationPageId), () => undefined);
        return () => void Promise.resolve(onLeave()).then((left) => added.then((result) => {
          // A window that stayed open, with changes the person keeps, says it was added instead.
          if (!left) { product.onStatus?.(t("file.previewAdded"), "success"); return; }
          onAdded();
          pushRoute(pageHref(result.pageId) + blockAnchor(result.pageId, result.blockId));
        }, (error: unknown) => {
          if (left) { onRefused(); requestAnimationFrame(() => button.current?.focus({ preventScroll: true })); }
          product.onStatus?.(t(addRefusedForLock(error) ? "file.previewAddLocked"
            : addRefusedForAccess(error) ? "file.previewAddNoAccess" : "file.previewAddFailed"), "error");
        }));
      }}
      onClose={() => setAdding(false)}
      onPageChange={() => { void product.refreshPages?.(); }}
      onStatus={product.onStatus} /> : null}
  </>;
}

/** Whether the server refused the file because the page's lock keeps it as it is, as the editor is refused. */
function addRefusedForLock(error: unknown) {
  return error instanceof LeafenApiError && error.code === "LEAFEN_PAGE_LOCKED";
}

/** Whether the server refused the file because the person can't edit the page. */
function addRefusedForAccess(error: unknown) {
  return error instanceof LeafenApiError && (error.status === 403 || error.code === "LEAFEN_PERMISSION_DENIED");
}
