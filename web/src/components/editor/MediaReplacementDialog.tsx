import { useContext, useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import type { GraphBlock } from "@/contentGraph";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import { isSandboxedHtmlFile, normalizedFileContentType } from "@/lib/fileSecurity";
import { sandboxedHtmlContentType } from "@/fileSecurityPolicy.generated";
import { BlockEmptyLinkPane, BlockEmptyUploadPane } from "./BlockEmptyPopover";
import { BlockUnsplashPane, useUnsplashEnabled } from "./BlockUnsplashPane";
import { UnsplashTabMark } from "../page/PageCoverUnsplash";
import { CodeIcon } from "@/icons/leafen";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { useMediaBlockUpload } from "./mediaBlockUpload";
import { givenWebLink, safeMediaUrl } from "./mediaBlockUrl";
import { emptyText } from "./MediaUploadForm";
import { typedFileName } from "./fileLinkWindow";
import { blockItemText } from "./blockItemLabels";
import { NativeTiptapReactContext } from "./nativeTiptapReactContext";
import { readBookmarkMetadata, UNREAD_BOOKMARK } from "./bookmarkMetadata";
import { EMBED_DEFAULT_HEIGHT, embedServiceTaking, ownBlockService, serviceWindowText } from "./embedServices";
import styles from "./BlockEmptyPopover.module.css";
import { focusOpenedField } from "./openedFieldCaret";
import { fieldFocusOnOpen, phoneScreen } from "@/lib/screenKind";
import { replacedPictureSize } from "./frameKeptWidth";
import { BlockEmptyPhoneSheet } from "./BlockEmptyPhoneSheet";

const PRESENTATION = ["caption", "captionVisible", "width", "sizedWidth", "fullWidth", "align", "altText", "imageLink", "color"] as const;
function externalReplacementContent(block: GraphBlock, url: string) {
  const content: Record<string, unknown> = Object.fromEntries(PRESENTATION.filter(key => block.content[key] !== undefined)
    .map(key => [key, block.content[key]]));
  Object.assign(content, replacedPictureSize(block, false));
  // A crop belongs to its original image; the replacement starts uncut.
  content.url = url;
  // An embed keeps the box the block API made it with (a link's and a picture file's each given another link in
  // the editor); an upload takes the editor's own size.
  if (block.type === "embed" && block.content.blockWidth !== undefined) content.blockWidth = block.content.blockWidth;
  // A service with a block of its own stays that service's (EmbedService.ownBlock), its height with it, but for
  // a link its window makes a plain embed (embedServiceTaking); any other embed's new link frames at a plain
  // embed's height (embedDefaultHeight).
  const service = block.type === "embed" && block.content.service ? ownBlockService(block) : undefined;
  if (service && embedServiceTaking(service, url) === service) content.service = block.content.service;
  else if (block.type === "embed") content.height = EMBED_DEFAULT_HEIGHT;
  if (block.type === "file") { content.source = "external"; content.name = Array.from(typedFileName(url)).slice(0, 255).join(""); }
  return content;
}

/**
 * The window for changing a block's file or a bookmark's address, the one an
 * empty block opens, under the block: a picture's with its Unsplash tab, an
 * HTML file's its own "추가" tab and drop area. The current file stays until the new one has
 * come: a wrong type or a failed upload leaves it, and the window comes back
 * with what went wrong.
 * A phone's is the empty block's whole screen, "파일" for a file or PDF,
 * "북마크" for a bookmark, an HTML file's half sheet and "임베드" for the rest,
 * on an iPhone and an Android phone alike (an embed's, a file's and a
 * picture's).
 */
export function MediaReplacementDialog({ adapter, block, onClose }: {
  adapter: NativeEditorGraphAdapter; block: GraphBlock; onClose(): void;
}) {
  const { t } = useTranslation(["blockHandle"]);
  // A new link is one step of the page's history, ⌘Z bringing the old one back.
  const run = useContext(NativeTiptapReactContext)?.controller.run ?? ((change: () => void) => change());
  const root = useRef<HTMLDivElement>(null);
  const before = useRef(String(block.content.fileId ?? block.content.url ?? ""));
  // An embed's opens on its link, the tab first, its file uploaded or not; a
  // picture's, video's or file's on its upload even when linked (uploaded
  // embeds of a picture, video, sound, PDF, text and Word file alike).
  const linkFirst = block.type === "embed";
  const kind = block.type === "image" || block.type === "video" || block.type === "audio" || block.type === "pdf" ? block.type : "file";
  const html = block.type === "embed" && normalizedFileContentType(String(block.content.contentType ?? "")) === sandboxedHtmlContentType;
  const bookmark = block.type === "bookmark";
  const { upload, progress, error, setError } = useMediaBlockUpload(adapter, block, kind);
  const words = emptyText(kind);
  // A service's own block opens its own window, its link alone (a map's and
  // a form's); a plain embed the embed window,
  // and a bookmark its link window alone, the one its Enter opens.
  const service = block.type === "embed" ? ownBlockService(block) : undefined;
  const own = service ? serviceWindowText(service) : undefined;
  const text = own ? { ...words, ...own } : bookmark ? { ...words, placeholder: blockItemText("blockEmpty.bookmark.placeholder"),
    submit: blockItemText("blockEmpty.bookmark.submit"), hint: blockItemText("blockEmpty.bookmark.hint") }
    : block.type === "embed" ? { ...words, placeholder: blockItemText("blockEmpty.bookmark.placeholder"),
      submit: blockItemText("blockEmpty.embed.submit") } : words;
  // A picture's offers Unsplash too where the server has a key, as its empty block's window.
  const unsplash = useUnsplashEnabled(block.type === "image");
  const tabs: readonly ("upload" | "link" | "unsplash")[] = own || bookmark ? [] : html ? ["upload"] : linkFirst ? ["link", "upload"]
    : unsplash ? ["upload", "link", "unsplash"] : ["upload", "link"];
  const first = tabs[0] ?? "link";
  const [tab, setTab] = useState<"upload" | "link" | "unsplash">(first);
  const open = !progress;
  // A phone's screen is the sheet's own, its close and Esc too.
  const phone = phoneScreen();
  const { zIndex } = useOverlayLayer(open && !phone, { kind: "picker", ref: root, onEscape: onClose, onOutsidePress: onClose });
  // Centered under what the block shows (a file's whole row, a bookmark's
  // card) and its caption when one shows (a Miro board's,
  // under the caption, not over it), over them when only
  // that side has room, and whole in the window: with room on neither side
  // of a tall block, under it moved up into view (PopoverOptions.whole).
  const place = usePopoverPlacement(root, open && !phone ? () => {
    const row = document.querySelector(`[data-block-id="${CSS.escape(block.id)}"]`);
    const frame = (block.type === "file" ? null : row?.querySelector("figure, [data-block-empty], [data-bookmark-card]")) ?? row;
    const shown = popoverRectOf(frame) ?? { top: 0, bottom: 0, left: 0, right: 0 };
    const caption = row?.querySelector("[data-native-caption]");
    const captionBox = caption && frame && !frame.contains(caption) ? caption.getBoundingClientRect() : null;
    const anchor = captionBox && captionBox.height > 0 && captionBox.bottom > shown.bottom
      ? { top: shown.top, bottom: captionBox.bottom, left: shown.left, right: shown.right, contextElement: frame ?? undefined } : shown;
    return { anchor, placement: "bottom", gap: 0, options: { whole: true } };
  } : null, [block.id, tab], undefined, false);
  // The file on its way shows in the block, whose job it now is; the window is done.
  useEffect(() => { if (progress) onClose(); }, [progress, onClose]);
  // After the menu that opened it has given focus back, what is typed from the press going in (focusOpenedField):
  // the link field, but on a touch screen, which opens with its keyboard down (fieldFocusOnOpen), the tab.
  useEffect(() => {
    if (!open || phone) return undefined;
    return focusOpenedField(() => root.current?.querySelector<HTMLElement>(first === "link" && fieldFocusOnOpen()
      ? "[data-block-empty-link]" : "[data-block-empty-tab]"), { scroll: false, from: 2 });
  }, [open]);
  useEffect(() => {
    if (adapter.readOnly || String(block.content.fileId ?? block.content.url ?? "") !== before.current) onClose();
  }, [adapter.readOnly, block.content.fileId, block.content.url, onClose]);
  function replaceWith(url: string) {
    const current = adapter.graph.blocks.find(candidate => candidate.id === block.id);
    if (current && !adapter.readOnly) run(() => adapter.replaceBlocks([{ ...current, content: externalReplacementContent(current, url) }]));
    onClose();
  }
  function saveLink(value: string) {
    // A file takes what was typed as it is, as its empty window does
    // (typedFileContent; "바꾸기").
    if (block.type === "file") {
      replaceWith(value);
      return "";
    }
    const url = givenWebLink(value);
    // A link it can't take is refused in the words of the block's own link
    // window: a bookmark's, else the one every media and embed
    // window says (giveMediaLink).
    if (!url) return blockItemText(bookmark ? "bookmark.invalidLink" : "embed.invalidLink");
    if (bookmark) {
      // The new page is read first, so its address and card are one step ⌘Z takes back.
      onClose();
      void readBookmarkMetadata(adapter, url).then((found) => {
        const live = adapter.graph.blocks.find(candidate => candidate.id === block.id);
        if (!live || adapter.readOnly || !adapter.isCurrent() || adapter.signal.aborted) return;
        run(() => adapter.updateBlock(live, { url, ...(found ?? UNREAD_BOOKMARK) }));
      });
      return "";
    }
    replaceWith(url);
    return "";
  }
  if (!open) return null;
  // A picture's or video's window shows its own kind of files; the others any file.
  const accept = html ? ".html,.htm,text/html" : kind === "image" || kind === "video" ? `${kind}/*` : "";
  const tabButtons = tabs.length ? tabs.map(id => (
    <button key={id} type="button" role="tab" className={styles.tab} aria-selected={tab === id} data-block-empty-tab={id}
      onClick={() => {
        setTab(id);
        // The link tab puts the caret in its field, as the empty block's window does (a letter typed goes into the
        // field); a phone's waits for a tap.
        if (id === "link" && !phone) focusOpenedField(() => root.current?.querySelector<HTMLElement>("[data-block-empty-link]"), { scroll: false });
      }}>{id === "unsplash" ? <><span className={styles.tabIcon} aria-hidden="true"><UnsplashTabMark /></span>Unsplash</>
        : blockItemText(id === "link" ? "blockEmpty.link" : html ? "htmlEmbed.tab" : "blockEmpty.upload")}</button>
  )) : null;
  const pane = <>
    {tab === "unsplash" ? <BlockUnsplashPane onPick={(url) => {
      if (!safeMediaUrl(url)) return false;
      replaceWith(url);
      return true;
    }} /> : tab === "upload" && !own ? <BlockEmptyUploadPane accept={accept} choose={text.choose} progress={progress} outlined={kind === "image"}
      kind={html ? undefined : kind} phoneChoose={html ? blockItemText("htmlEmbed.phoneChoose") : undefined}
      drop={html ? { title: blockItemText("htmlEmbed.upload"), hint: blockItemText("htmlEmbed.drop"), icon: <CodeIcon size="wide" /> } : undefined}
      onFile={(chosen) => {
        if (html && chosen && !isSandboxedHtmlFile(chosen)) { setError(blockItemText("htmlEmbed.wrongType")); return; }
        upload(chosen);
      }} /> : <BlockEmptyLinkPane placeholder={text.placeholder} submit={text.submit} hint={text.hint}
        asTyped={block.type === "file"} onLink={saveLink} />}
    {error ? <div className={styles.error} role="alert">{error}</div> : null}
  </>;
  if (phone) {
    const title = blockItemText(bookmark ? "bookmark.label" : html ? "htmlEmbed.phoneTitle"
      : block.type === "file" || block.type === "pdf" ? "file.label" : "common.embed");
    return <BlockEmptyPhoneSheet name="replace" title={title} half={html} onClose={onClose} data={{ "data-media-replacement": "" }}
      tabs={tabButtons ? <div className={styles.phoneTabs} role="tablist" data-half={html ? "true" : undefined}>{tabButtons}</div> : null}>
      {pane}
    </BlockEmptyPhoneSheet>;
  }
  return createPortal(<div ref={root} className={styles.popover} role="dialog" aria-label={t("blockHandle:media.replace")} data-media-replacement
    style={{ ...popoverPlacementStyle(place), zIndex, "--block-empty-width": kind === "image" || html ? "540px" : "300px" } as never}>
    {tabButtons ? <div className={styles.tabs} role="tablist">{tabButtons}</div> : null}
    {pane}
  </div>, document.body);
}
