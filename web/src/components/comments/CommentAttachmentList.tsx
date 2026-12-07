import { useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { CommentAttachment } from "@/commentWire.generated";
import { DotsHorizontal, FileText, ImportIcon, ZoomInIcon } from "@/icons/leafen";
import { filePreviewWidth, useWorkspaceFile, useWorkspaceFileUrl } from "@/lib/fileUrls";
import { useImageLoadFailure } from "@/lib/imageLoadFailure";
import { nativeWorkspaceFileLocator } from "@/lib/workspaceFileTransport";
import { formatFileSize } from "../database/files";
import { ImageLoadFailure } from "../editor/ImageLoadFailure";
import { HoverTip } from "../IconTipButton";
import styles from "./CommentAttachments.module.css";
import { CommentFileCards } from "./CommentAttachmentSlider";
import { downloadCommentFile, openCommentFile, useCommentFileMenu, type CommentFileEditor } from "./CommentFileMenu";
import { savesOnDevice } from "@/lib/browserFileDownload";
import { CommentPictureView } from "./CommentPictureView";
import { useFileOpening } from "@/components/apps/fileOpenRule";
import { useProductPages } from "@/components/product/productPagesContext";
import { fieldEnter } from "@/lib/fieldKeyBoundary";

export type { CommentFileEditor } from "./CommentFileMenu";

/**
 * A comment's files after its text, as Notion's (seen 2026-09-30; laid out
 * as seen 2026-11-29 in Chrome at 1440, dpr 1): its pictures first — up to
 * three under each other, each whole within 240 square; four as 48 squares
 * cut to fill on one line, 4 apart; from five the first three so and the
 * fourth under a "+N" naming the rest — then its other files' chips, each
 * in a frame 6 wide, up to three one under another and from four on one
 * sliding line (CommentFileCards). A picture,
 * or the "+N" from the fourth, opens the comment's pictures in the picture
 * view (CommentPictureView); a chip, with its name and size, opens by the
 * one rule a file opens by (fileOpenRule.ts) — Leafen's preview of a Word,
 * Excel, PowerPoint or PDF file, as Notion's opens its preview (seen
 * 2026-11-29, a Word and a PDF file, two tabs) with its "페이지에 추가", with
 * no app, which has no place to save a comment's file back to — else opens
 * at its address in a new tab, where the browser shows what it can, as
 * Notion's comment file does (a Markdown file, seen 2026-12-05 in two tabs;
 * an app's window, which opens no tab, saves it) — and its "…"
 * offers deleting it from the comment (the comment's writer), viewing the
 * original and downloading (useCommentFileMenu). A picture whole within 240
 * shows its own "⋯" with that menu under the pointer (CommentPictureTools).
 */
export function CommentAttachmentList({ comment, attachments, canRemove, editor, onRemove, pictureTools = true }: {
  /** The comment holding the files, for its preview's "페이지에 추가". */
  comment: CommentPlace;
  attachments?: readonly CommentAttachment[];
  canRemove: boolean;
  editor?: CommentFileEditor;
  onRemove: (fileId: string) => void;
  /** Whether its pictures show their tools under the pointer: not in a card under its block, as Notion's narrow page. */
  pictureTools?: boolean;
}) {
  const [viewing, setViewing] = useState<number | null>(null);
  if (!attachments?.length) return null;
  const pictures = attachments.filter((file) => file.contentType.startsWith("image/"));
  const files = attachments.filter((file) => !file.contentType.startsWith("image/"));
  const small = pictures.length > 3;
  const rest = pictures.length > 4 ? pictures.length - 3 : 0;
  const faces = (small ? pictures.slice(0, 4) : pictures).map((file, index) => (
    <CommentImage key={file.id} file={file} small={small} rest={index === 3 ? rest : 0} onOpen={() => setViewing(index)}
      tools={pictureTools && !small ? { canRemove, editor, onRemove: () => onRemove(file.id) } : null} />
  ));
  return (
    <div className={styles.list} data-comment-attachments>
      {pictures.length ? <div className={small ? styles.pictureRow : styles.pictures}>{faces}</div> : null}
      {viewing !== null && pictures.length ? (
        <CommentPictureView pictures={pictures} at={viewing} onStep={setViewing} onClose={() => setViewing(null)} />
      ) : null}
      {files.length ? (
        <CommentFileCards>
          {files.map((file) => (
            <span key={file.id} className={styles.chipFrame}>
              <CommentFileChip comment={comment} file={file} canRemove={canRemove} editor={editor} onRemove={() => onRemove(file.id)} />
            </span>
          ))}
        </CommentFileCards>
      ) : null}
    </div>
  );
}

// A picture that couldn't be loaded shows the page's failure state at the
// picture's size, as an image in Notion's pages and feed does (seen
// 2026-10-21); Notion's own comment files don't go missing. The fourth of
// five or more carries "+N" over it, white bold on a 40% black veil (seen
// 2026-11-29), and is named by it. Its file's name names it to a screen
// reader but shows no browser tip under a resting pointer, as Notion's
// picture shows none (seen 2026-12-02, two tabs, 3 s at rest).
function CommentImage({ file, small, rest, onOpen, tools }: {
  file: CommentAttachment;
  small: boolean;
  rest: number;
  onOpen: () => void;
  /** Its tools under the pointer, none for a 48 square or in a card under its block. */
  tools: Omit<PictureToolsProps, "file" | "onOpen" | "picture"> | null;
}) {
  const { t } = useTranslation("commentsPanel");
  const shown = useWorkspaceFile(nativeWorkspaceFileLocator(file.id), ["data:image/"], { width: filePreviewWidth(small ? 48 : 240) });
  const url = shown.url;
  const failure = useImageLoadFailure(url, shown.failedStatus);
  const picture = useRef<HTMLImageElement>(null);
  if (failure.failed) {
    return (
      <div className={styles.imageFailed} data-small={small || undefined} title={file.name} data-comment-attachment={file.id}>
        <ImageLoadFailure url={url} refused={shown.failedStatus} />
      </div>
    );
  }
  if (!url) return <span className={styles.imagePlaceholder} data-small={small || undefined} data-comment-attachment={file.id} aria-hidden="true" />;
  const face = (
    <button type="button" className={styles.picture} data-small={small || undefined} onClick={onOpen}
      aria-label={rest ? t("attachments.morePictures", { count: rest }) : undefined} aria-haspopup="dialog">
      <img ref={picture} className={styles.image} data-small={small || undefined} src={url} alt={file.name}
        data-comment-attachment={file.id} onError={failure.fail} />
      {rest ? <span className={styles.morePictures} aria-hidden="true">+{rest}</span> : null}
    </button>
  );
  return tools ? <CommentPictureTools file={file} picture={picture} onOpen={onOpen} {...tools}>{face}</CommentPictureTools> : face;
}

type PictureToolsProps = {
  file: CommentAttachment;
  /** The picture drawn, whose width says how many tools fit over it. */
  picture: { current: HTMLImageElement | null };
  onOpen: () => void;
  canRemove: boolean;
  editor?: CommentFileEditor;
  onRemove: () => void;
};

/** How wide a picture is drawn, border and all, to carry full screen and download beside its "⋯" (Notion's 231, seen 2026-12-02). */
const FULL_TOOLS_WIDTH = 231;

/**
 * A sent picture's tools under the pointer, as Notion's (seen 2026-12-02 in
 * Chrome at 1440, the margin's resting and open card and a page's comment,
 * and at 1024 and 1280, by the writer, a page's owner and a guest): a dark
 * group 4 inside its top right corner — the page's picture tools' look —
 * holding its "⋯", which opens the file menu headed "이미지"; for one who
 * may delete the file from the comment — its writer (useCommentPowers;
 * Notion's menu offers the workspace's owner too, but its server refuses
 * them) — a picture drawn at least 231 wide carries full screen (the picture
 * view) and download before it; anyone else sees another's picture with the
 * "⋯" alone. None shows on a 48 square or in a card under its block
 * (Notion's narrow page).
 */
function CommentPictureTools({ file, picture, onOpen, canRemove, editor, onRemove, children }: PictureToolsProps & { children: ReactNode }) {
  const { t } = useTranslation(["commentsPanel", "blockItem", "blockHandle"]);
  const url = useWorkspaceFileUrl(nativeWorkspaceFileLocator(file.id));
  const host = useRef<HTMLSpanElement>(null);
  const menu = useCommentFileMenu({ head: t("commentsPanel:attachments.image"), url, name: file.name, canRemove, editor, onRemove, host });
  const [wide, setWide] = useState(false);
  const measure = () => setWide((picture.current?.getBoundingClientRect().width ?? 0) >= FULL_TOOLS_WIDTH);
  const full = wide && canRemove;
  return (
    <span ref={host} className={styles.pictureFrame} onPointerEnter={measure} onFocus={measure}>
      {children}
      <span className={styles.pictureTools} role="group" aria-label={t("blockHandle:menu.ariaLabel")} data-open={menu.menuOpen || undefined}
        data-comment-picture-tools={full ? "full" : "menu"}>
        {full ? <button type="button" aria-label={t("blockItem:image.tools.fullScreen")} onClick={onOpen}>
          <ZoomInIcon size="small" aria-hidden="true" />
        </button> : null}
        {full ? <button type="button" aria-label={t("blockItem:image.tools.download")} onClick={() => downloadCommentFile(url, file.name)}>
          <ImportIcon size="small" aria-hidden="true" />
        </button> : null}
        <button type="button" aria-label={t("blockItem:image.tools.menu")} aria-haspopup="menu" aria-expanded={menu.menuOpen} onClick={menu.toggle}>
          <DotsHorizontal size="small" aria-hidden="true" />
        </button>
      </span>
      {menu.menu}
    </span>
  );
}

/** Where a comment is: its ID, its page (a database page's own) and workspace. */
export type CommentPlace = { id: string; pageId: string; workspaceId: string };

function CommentFileChip({ comment, file, canRemove, editor, onRemove }: {
  comment: CommentPlace;
  file: CommentAttachment;
  canRemove: boolean;
  editor?: CommentFileEditor;
  onRemove: () => void;
}) {
  const { t } = useTranslation("commentsPanel");
  const url = useWorkspaceFileUrl(nativeWorkspaceFileLocator(file.id));
  const session = useProductPages()?.session;
  const opening = useFileOpening({ session, file: { name: file.name, contentType: file.contentType, fileId: file.id },
    preview: session && url ? { resolve: async () => url, download: () => downloadCommentFile(url, file.name),
      pageId: comment.pageId, workspaceId: comment.workspaceId, commentFile: { commentId: comment.id, fileId: file.id } } : null });
  const press = () => (opening ? opening.open() : savesOnDevice() ? downloadCommentFile(url, file.name) : openCommentFile(url));
  const host = useRef<HTMLDivElement>(null);
  const menu = useCommentFileMenu({ head: t("attachments.file"), url, name: file.name, canRemove, editor, onRemove, host });

  return (
    <div ref={host} className={styles.chip} role="button" tabIndex={0} data-comment-attachment={file.id}
      aria-label={opening ? t("file.previewNamed", { ns: "blockItem", fileName: file.name })
        : savesOnDevice() ? t("attachments.download", { name: file.name }) : t("file.openNamed", { ns: "blockItem", fileName: file.name })}
      aria-haspopup={opening ? "dialog" : undefined}
      onClick={press}
      onKeyDown={(event) => {
        if (event.target !== event.currentTarget || (!fieldEnter(event) && event.key !== " ")) return;
        event.preventDefault();
        press();
      }}>
      <span className={styles.chipIconBox}><FileText size="regular" aria-hidden="true" /></span>
      <span className={styles.chipText}>
        <HoverTip label={file.name} placement="top" className={styles.chipName} personWords>{file.name}</HoverTip>
        <span className={styles.chipSize}>{formatFileSize(file.size)}</span>
      </span>
      <button type="button" className={styles.more} aria-haspopup="menu" aria-expanded={menu.menuOpen}
        aria-label={t("attachments.more", { name: file.name })} onClick={menu.toggle}>
        <DotsHorizontal size="regular" aria-hidden="true" />
      </button>
      {menu.menu}
    </div>
  );
}
