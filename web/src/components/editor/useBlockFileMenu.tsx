import { shownFileName } from "../../../../shared-web/src/fileNames";
import { useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { isManagedFileBlock, type GraphBlock } from "@/contentGraph";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { blockItemText } from "./blockItemLabels";
import { NativeTiptapReactContext } from "./nativeTiptapReactContext";
import { embedOwnService } from "./embedServices";
import { useBlockFileActions } from "./useBlockFileActions";
import { safeMediaUrl } from "./mediaBlockUrl";
import { MediaReplacementDialog } from "./MediaReplacementDialog";
import { embedNarrowed, embedWithoutFullScreen, FILE_MENU_TYPES, fileBlockTurnChoices, fileBlockAlignment } from "./blockFileMenuModel";
import { embedShowsPdf } from "./pdfEmbedRule";
import { BlockMediaPreviewDialog } from "./BlockMediaPreviewDialog";
import type { BlockTurnChoice } from "./blockTurnInto";
import renameStyles from "@/components/page/PageRenamePopover.module.css";
import { appText } from "@/components/admin/administratorAppsApi";
import { fileOpenersFor } from "@/components/apps/AppFileOpener";
import { openAppFile } from "@/components/apps/appFileOpening";
import { blockAppFile } from "./useBlockDocumentApp";
import { useFileOpenerApps } from "@/components/apps/serviceFileOpeners";
import { useProductPages } from "@/components/product/productPagesContext";
import { documentKindOf } from "@/lib/documentKinds";
import { libraryHref, pushRoute } from "@/lib/router";
import { copyText } from "@/lib/copyText";
import { openDocumentPreview } from "@/components/apps/DocumentPreview";
import { readPdfBytes } from "@/lib/pdfPreview";
import { createUrlMetadataApi } from "@/urlMetadataApi";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { keptFullWidth, keptSized } from "./frameKeptWidth";
import { openUploadedEmbedPreview } from "./uploadedEmbedPreview";
import { Backdrop } from "@/lib/overlayLayer";
import { useServiceAnswers } from "@/lib/serverServices";
import { saveFileCopyToDrive } from "@/lib/driveCopy";

export type BlockMenuFile = {
  turnChoices: BlockTurnChoice[]; align?: { active: "left" | "center" | "right"; onSelect(value: "left" | "center" | "right"): void };
  onReplace(): void; onDownload(): void; onViewOriginal(): void; onFullScreen?: () => void; onRename?: () => void;
  /** "Drive에 사본 저장": an uploaded file copied into the person's own drive, while the server's drive answers (lib/driveCopy.ts). */
  onSaveCopyToDrive?: () => void;
  /** The apps that open this kind of file, by name, with their app's (appName) the menu's search finds them by too. */
  openWith?: { id: string; name: string; appName: string; run(): void }[];
  /** Opens the library's documents, for a document's block. */
  onAllDocuments?: () => void;
  /** A block showing a link rather than an uploaded file copies the link ("원본 링크 복사"). */
  onCopySource?: () => void;
  /** The menu's heading where it is not the block type's: a service's own block's name ("Google Maps"). */
  label?: string;
  /** A file row's original and rename stand under "추가 옵션" whether or not it turns into another block, and its caption too where it does (fileCaptionInMore). */
  groupMore?: boolean;
  /**
   * An uploaded embed, or one showing a PDF: its full screen and original go
   * under "추가 옵션" where it has a fit too, and on a phone with its fit.
   */
  embedMore?: boolean;
};

const RENAME_WIDTH = 380;

/**
 * A file's rename box: the 380×36 box its
 * pages rename in, centered under the block's handle 4px down, the name
 * chosen whole; Enter, Escape or a press outside keeps what was typed.
 */
function FileNameBox({ name, at, onSave, onClose }: {
  name: string; at: { top: number; left: number }; onSave(name: string): void; onClose(): void;
}) {
  const { t } = useTranslation(["blockHandle", "common"]);
  const input = useRef<HTMLInputElement>(null);
  const [value, setValue] = useState(name);
  useEffect(() => { input.current?.focus(); input.current?.select(); }, []);
  const close = () => {
    const next = value.replace(/[\r\n]/gu, "").trim();
    if (next && next !== name) onSave(Array.from(next).slice(0, 255).join(""));
    onClose();
  };
  return createPortal(<>
    <Backdrop under="menu" className={renameStyles.backdrop} onClick={close} />
    <div className={renameStyles.popover} role="dialog" aria-label={t("blockHandle:media.rename")} data-file-rename style={at}>
      <input ref={input} className={renameStyles.title} value={value} placeholder={t("common:labels.untitled")}
        aria-label={t("blockHandle:media.rename")} spellCheck={false} onChange={event => setValue(event.currentTarget.value)}
        onKeyDown={event => {
          if (imeComposing(event) || (!fieldEnter(event) && event.key !== "Escape")) return;
          event.preventDefault(); event.stopPropagation(); close();
        }} />
    </div>
  </>, document.body);
}

/** Centered under the handle, 4px down, kept inside the window. */
function renameBoxUnder(handle: Element | null | undefined, row: Element | null | undefined) {
  const rect = (handle ?? row)?.getBoundingClientRect();
  if (!rect) return { top: 16, left: 12 };
  const left = Math.round(rect.left + rect.width / 2 - RENAME_WIDTH / 2);
  return { top: Math.min(Math.round(rect.bottom + 4), window.innerHeight - 48),
    left: Math.max(12, Math.min(left, window.innerWidth - RENAME_WIDTH - 12)) };
}

/**
 * A PDF block's file in Leafen's preview: an uploaded one's address, or a
 * link's bytes read through the server from the address the block itself
 * shows (safeMediaUrl: one kept without its scheme over https, as a text
 * link opens it).
 */
export function openPdfPreview(adapter: NativeEditorGraphAdapter, block: GraphBlock, actions: ReturnType<typeof useBlockFileActions>) {
  const session = adapter.session;
  if (!session) return;
  const name = shownFileName(String(block.content.name ?? "")) || "PDF";
  if (typeof block.content.fileId === "string") {
    openDocumentPreview({ name, kind: "pdf", resolve: actions.resolve, download: actions.download,
      pageId: adapter.pageId, blockId: block.id, workspaceId: adapter.workspaceId });
    return;
  }
  const url = safeMediaUrl(block.content.url);
  openDocumentPreview({ name, kind: "pdf",
    read: async () => readPdfBytes(await createUrlMetadataApi().readLinkedPdf(session, url)) });
}

export function useBlockFileMenu(adapter: NativeEditorGraphAdapter, block: GraphBlock, onDone: () => void,
  notify?: (message: string, tone?: "default" | "success" | "error") => void, handle?: () => Element | null): {
  file?: BlockMenuFile; overlays: ReactNode;
  /** A bookmark's link window, which its Enter opens while it is chosen. */
  relink?: () => void;
} {
  const actions = useBlockFileActions(block, adapter.session);
  const { phone, touch } = useSidebarLayout(true);
  // What the menu changes is one step of the page's history.
  const editor = useContext(NativeTiptapReactContext);
  const run = editor?.controller.run ?? ((change: () => void) => change());
  const [replacing, setReplacing] = useState(false);
  const [fullScreen, setFullScreen] = useState(false), [rename, setRename] = useState<{ top: number; left: number } | null>(null);
  // The block as the graph holds it now, read only where a window of its own
  // shows it or an app opens it: every block's handle runs this, and reading
  // it for each walked the page's blocks once per block — a 30,000-line
  // toggle's handles drawn again as its page went to the trash spent half a
  // minute there (2026-12-06).
  const liveBlock = () => adapter.graph.blocks.find(candidate => candidate.id === block.id);
  const live = replacing || rename || fullScreen ? liveBlock() : undefined;
  const source = String(block.content.fileId ?? block.content.url ?? "");
  const [previewSource, setPreviewSource] = useState("");
  const { i18n } = useTranslation();
  const productPages = useProductPages();
  const usable = useFileOpenerApps(adapter.session, FILE_MENU_TYPES.has(block.type) && Boolean(block.content.fileId));
  const driveAnswers = useServiceAnswers("drive");
  const openers = typeof block.content.fileId === "string"
    ? fileOpenersFor(usable.apps, String(block.content.name ?? ""), String(block.content.contentType ?? ""), productPages?.organizationId) : [];
  // Another file's or block's, not on waking: the tool that woke this sleeping handle has just opened one.
  const shownFile = `${block.id}/${block.type}/${source}/${adapter.readOnly}`;
  const lastShownFile = useRef(shownFile);
  useEffect(() => {
    if (lastShownFile.current === shownFile) return;
    lastShownFile.current = shownFile;
    setFullScreen(false); setRename(null); setReplacing(false);
  }, [shownFile]);
  const replacement = replacing && live && !adapter.readOnly
    ? <MediaReplacementDialog adapter={adapter} block={live} onClose={() => setReplacing(false)} /> : null;
  if (block.type === "bookmark" && source) return { overlays: replacement, relink: () => { if (!adapter.readOnly) setReplacing(true); } };
  if (!FILE_MENU_TYPES.has(block.type) || block.type === "image" || !actions.available) return { overlays: null };
  const update = (next: Record<string, unknown>) => {
    const current = adapter.graph.blocks.find(candidate => candidate.id === block.id);
    if (current && !adapter.readOnly) run(() => adapter.updateBlock(current, next));
  };
  // A link's block: its link copied, and no download or fit — but a PDF
  // still downloads, and an embed fits once made narrower than the column:
  // one across it has no "맞춤" (a map, a form, a pen and example.com, each
  // the column wide), as one the block API made in its narrower box has
  // (embedBoxWidth).
  const external = typeof block.content.fileId !== "string" && typeof block.content.url === "string" && block.content.url !== "";
  const narrowed = embedNarrowed(block), pdfEmbed = embedShowsPdf(block), uploadedEmbed = block.type === "embed" && isManagedFileBlock(block);
  const ownService = block.type === "embed" ? embedOwnService(block) : undefined;
  const spansColumn = block.content.columnWide === true && !keptSized(block.content);
  const file: BlockMenuFile = {
    turnChoices: fileBlockTurnChoices(block),
    ...(ownService ? { label: ownService.name } : {}),
    ...(pdfEmbed || uploadedEmbed ? { embedMore: true } : {}),
    // A touch screen's file row keeps its original and rename under "추가 옵션", a .txt's too, where
    // a desktop shows a row that turns into nothing else with them in the menu.
    ...(touch && block.type === "file" ? { groupMore: true } : {}),
    // A phone's PDF is a row, with nothing to fit.
    // An upload the block API made spans its column with no box, and no "맞춤" until sized
    // (a video's menu and its phone sheet, a PDF's; uploadedFrameBox);
    // one at full width has none either (keptFullWidth).
    ...(!keptFullWidth(block.content) && (block.type === "embed" && narrowed
      || !external && !spansColumn && (block.type === "video" || block.type === "pdf" && !phone)) ? {
      align: { active: fileBlockAlignment(block.content.align), onSelect: (value: "left" | "center" | "right") => { update({ align: value }); onDone(); } },
    } : {}),
    onReplace: () => { if (!adapter.readOnly) setReplacing(true); onDone(); },
    onDownload: () => { actions.download(); onDone(); }, onViewOriginal: () => { actions.open(); onDone(); },
    // Whoever may download an uploaded file may keep a copy of it in their own drive.
    ...(driveAnswers && adapter.session && typeof block.content.fileId === "string" ? { onSaveCopyToDrive: () => {
      if (adapter.session && typeof block.content.fileId === "string") saveFileCopyToDrive({ session: adapter.session,
        fileId: block.content.fileId, name: String(block.content.name ?? block.content.fileName ?? "") });
      onDone();
    } } : {}),
    // Its source link is copied with "링크 복사 완료", an embed's and a bookmark's alike.
    ...(external ? { onCopySource: () => {
      void copyText(String(block.content.url)).then((copied) => notify?.(
        String(i18n.t(copied ? "selectionToolbar:linkEditor.copiedLink" : "blockHandle:notifications.couldNotCopyLink")),
        copied ? "success" : "error"));
      onDone();
    } } : {}),
    // A PDF opens over the page area in Leafen's own preview: an uploaded
    // one with "다운로드하기" and "페이지에 추가", a linked one, read through
    // the server, with close alone; its zoom in the head too
    // (DocumentPreviewZoom).
    // A phone's PDF is a row that opens it so, and its menu has no "전체 화면".
    ...(block.type === "pdf" && adapter.session && !phone ? { onFullScreen: () => { openPdfPreview(adapter, block, actions); onDone(); } } : {}),
    // An uploaded document's or HTML file's embed opens in Leafen's preview
    // over the page area (openUploadedEmbedPreview), a PDF's as a PDF block's,
    // a phone's too; a video's or sound's has none.
    ...(block.type === "embed" && !embedWithoutFullScreen(block) ? { onFullScreen: () => {
      if (pdfEmbed && adapter.session) openPdfPreview(adapter, block, actions);
      else if (!openUploadedEmbedPreview(block, { session: adapter.session, actions, pageId: adapter.pageId, workspaceId: adapter.workspaceId })) {
        setPreviewSource(source); setFullScreen(true);
      }
      onDone();
    } } : {}),
    // The block is let go of as its rename box opens.
    ...(block.type === "file" ? { onRename: () => {
      if (!adapter.readOnly) {
        setRename(renameBoxUnder(handle?.(), document.querySelector(`[data-block-id="${CSS.escape(block.id)}"]`)));
        editor?.setSelection(new Set());
      }
      onDone();
    } } : {}),
    ...(typeof block.content.fileId === "string" && documentKindOf(String(block.content.name ?? ""), String(block.content.contentType ?? ""))
      ? { onAllDocuments: () => { pushRoute(libraryHref("documents")); onDone(); } } : {}),
    ...(openers.length ? { openWith: openers.map(({ app, opener }) => ({
      id: `${app.installId}:${opener.key}`,
      name: appText(opener.name, i18n.language) || appText(app.name, i18n.language),
      appName: appText(app.name, i18n.language),
      run: () => {
        // The window belongs to the page, not this block, so it stays while the editor draws again.
        const opened = liveBlock();
        if (opened && adapter.session) openAppFile({ session: adapter.session, app, opener, file: blockAppFile(adapter, opened) });
        onDone();
      },
    })) } : {}),
  };
  const overlays = <>
    {replacement}
    {actions.error ? <span role="alert" data-file-menu-error>{blockItemText(actions.blocked ? "file.downloadBlocked" : "file.loadFailed")}</span> : null}
    {rename && live && !adapter.readOnly ? <FileNameBox name={shownFileName(String(live.content.name ?? ""))} at={rename}
      onClose={() => setRename(null)} onSave={name => update({ name })} /> : null}
    {fullScreen && live && source === previewSource ? <BlockMediaPreviewDialog key={source} adapter={adapter} block={live}
      onClose={() => setFullScreen(false)} /> : null}
  </>;
  return { file, overlays };
}
