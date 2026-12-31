import { addressHere, useForPlayer } from "../../../../shared-web/src/forPlayer";
import { fileNameInLine, shownFileName } from "../../../../shared-web/src/fileNames";
import { type ReactNode, useEffect, useState } from "react";
import type { GraphBlock } from "@/contentGraph";
import { formatFileSize } from "../database/files";
import { BlockEmptyLinkPane, BlockEmptyPopover, BlockEmptyUploadPane } from "./BlockEmptyPopover";
import { i18next } from "@/i18n";
import { blockItemText } from "./blockItemLabels";
import { blockUploadProgressLabel, type DroppedFileBlockType } from "./fileDrop";
import type { BlockUploadJob } from "./blockUploadJobs";
import { comingFile, stillComing } from "./comingFile";
import { useMediaBlockUpload } from "./mediaBlockUpload";
import { safeMediaUrl } from "./mediaBlockUrl";
import { UnsplashTabMark } from "../page/PageCoverUnsplash";
import emptyStyles from "./BlockEmptyPopover.module.css";
import { emptyRowMark } from "./emptyRowMarks";
import { BlockUnsplashPane, useUnsplashEnabled } from "./BlockUnsplashPane";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import styles from "./editorStyles.generated.module.css";
import { ownWords } from "@/lib/textDirection";
import { useServerAwayHere } from "@/lib/serverAwayHere";

function UploadSpinner() {
  return <svg className={emptyStyles.uploadingSpinner} viewBox="0 0 16 16" aria-hidden="true">
    <circle cx="8" cy="8" r="6.5" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeDasharray="30 11" />
  </svg>;
}

/**
 * "업로드 중", and how far once the server confirmed part of it (a large file's
 * parts; lib/storage.ts). With no server to send it to, that it goes once there
 * is one — and that it goes with this tab, where this device couldn't keep it.
 */
function uploadStatus({ progress, keeping, brought }: BlockUploadJob, away: boolean) {
  if (away) return blockItemText(brought || keeping === "full" || keeping === "none" ? "uploadLostIfClosed" : "uploadWhenConnected");
  const label = blockUploadProgressLabel(progress);
  return progress.phase === "uploading" && progress.percent > 0 && !progress.waiting ? `${label} ${Math.round(progress.percent)}%` : label;
}

/**
 * A file on its way: the block's window closes at
 * once. A picture or video shows from its bytes with a small "업로드 중" in its
 * corner; anything else, or until that shows, a gray row with its name and size.
 */
export function UploadingMedia({ kind, job }: {
  /** Its file is shown as it goes; none for a copy the server makes of another workspace's file (bringBlockFile). */
  kind: DroppedFileBlockType; job: BlockUploadJob;
}) {
  const { file, read, progress, size } = job;
  const away = useServerAwayHere(false);
  const visual = kind === "image" || kind === "video";
  const [source, setSource] = useState("");
  const film = useForPlayer(kind === "video" ? source : "");
  const [shown, setShown] = useState(false);
  const [naturalWidth, setNaturalWidth] = useState(0);
  useEffect(() => {
    if (!visual || !file) return undefined;
    const url = addressHere(file);
    setSource(url);
    setShown(false);
    return () => URL.revokeObjectURL(url);
  }, [file, visual]);
  // One taken up again from this device is read from it as it is shown.
  useEffect(() => { if (visual && !file) void read?.(); }, [file, read, visual]);
  const status = uploadStatus(job, away);
  const chip = <span className={emptyStyles.uploadingChip} role="status"><UploadSpinner />{status}</span>;
  return <>
    {!shown ? <div className={emptyStyles.root} contentEditable={false} data-media-uploading={kind}>
      <div className={emptyStyles.uploadingRow} role="status">
        <span className={emptyStyles.rowIcon} aria-hidden="true">{emptyRowMark(kind)}</span>
        <span className={emptyStyles.uploadingText}>
          <span className={emptyStyles.uploadingName} {...ownWords()}>{shownFileName(progress.fileName)}</span>
          <span className={emptyStyles.uploadingMeta}>{size ? `${formatFileSize(size)} – ` : null}<UploadSpinner />{status}</span>
        </span>
      </div>
    </div> : null}
    {kind === "video" && film ? <figure className={styles.videoBlock} contentEditable={false} data-file-source="managed"
      data-media-uploading={kind} style={shown ? undefined : { display: "none" }}>
      <div className={styles.videoFrame}>
        <video className={styles.videoPlayer} src={film} muted playsInline preload="auto" onLoadedData={() => setShown(true)} />
        {chip}
      </div>
    </figure> : null}
    {kind === "image" && source ? <figure className={styles.imageBlock} contentEditable={false} data-align="center"
      data-media-uploading={kind} style={shown ? undefined : { display: "none" }}>
      <div className={styles.imageFrame}>
        <img src={source} alt="" onLoad={(event) => { setNaturalWidth(event.currentTarget.naturalWidth); setShown(true); }}
          style={naturalWidth ? { width: Math.max(1, naturalWidth - 32) } : undefined} />
        {chip}
      </div>
    </figure> : null}
  </>;
}

/**
 * The row of an empty image or file block whose file is on its way from
 * another device (comingFile), or one an import left where a file it couldn't
 * bring in stood: the file's name, to add it again there; none for any other
 * empty block.
 */
export function missingFileRow(block: GraphBlock) {
  const coming = comingFile(block);
  if (coming && stillComing(coming)) return blockItemText("blockEmpty.coming", { name: fileNameInLine(coming.name) });
  const name = typeof block.content.name === "string" ? block.content.name.trim() : "";
  if (!name || String(block.content.fileId ?? "").trim() || String(block.content.url ?? "").trim()) return undefined;
  return blockItemText("blockEmpty.missing", { name: fileNameInLine(name) });
}

// The words for each block's row, window and link.
export function emptyText(kind: DroppedFileBlockType) {
  const text = (key: string) => blockItemText(`blockEmpty.${key}`);
  switch (kind) {
    case "image":
      return { row: text("image.row"), placeholder: text("image.placeholder"), submit: text("image.submit"), hint: text("image.hint"),
        choose: text("image.upload") };
    case "video":
      return { row: text("video.row"), placeholder: text("video.placeholder"), submit: text("video.submit"), hint: text("video.hint"),
        choose: text("chooseVideo") };
    case "audio":
      return { row: text("audio.row"), placeholder: text("linkPlaceholder"), submit: text("audio.submit"), hint: text("audio.hint"),
        choose: text("chooseFile") };
    case "pdf":
      return { row: text("pdf.row"), placeholder: "https://...", submit: text("pdf.submit"), hint: text("pdf.hint"),
        choose: text("chooseFile") };
    default:
      return { row: text("file.row"), placeholder: text("file.placeholder"), submit: text("file.submit"), hint: text("file.hint"),
        choose: text("chooseFile") };
  }
}

/**
 * The empty state of an image, video, audio, PDF or file block: a gray row
 * and its window, to upload a file (an image's dashed area, the
 * others' blue button) or paste a link. `onLink` returns an error to show,
 * or "" once the block took the link. A block whose link is being replaced
 * starts from that link. A file dropped on the editor uploads here, its
 * progress under the row.
 */
export function MediaUploadForm({
  adapter,
  block,
  kind,
  accept,
  icon,
  initialLink = "",
  row,
  linkAsTyped,
  onLink,
}: {
  adapter: NativeEditorGraphAdapter;
  block: GraphBlock;
  kind: DroppedFileBlockType;
  accept: string;
  icon: ReactNode;
  initialLink?: string;
  /** The row's words where they aren't its kind's own (an empty PDF on a phone says a file's). */
  row?: string;
  /** Its link tab hands on what was typed as it is (BlockEmptyLinkPane's asTyped): a file's. */
  linkAsTyped?: boolean;
  onLink: (url: string) => string;
}) {
  const { progress, error, upload, retry, save } = useMediaBlockUpload(adapter, block, kind);
  const text = emptyText(kind);
  const image = kind === "image";
  const unsplash = useUnsplashEnabled(image);
  return (
    // A file's window opens 8px under its row; a picture's, video's, audio's
    // and PDF's touch theirs.
    // On a phone a whole screen, "파일" for a file or PDF and "임베드" for the others.
    <BlockEmptyPopover blockId={block.id} name={kind} icon={icon} label={row ?? text.row} width={image ? 540 : 300} gap={kind === "file" ? 8 : 0}
      phoneTitle={blockItemText(kind === "file" || kind === "pdf" ? "file.label" : "common.embed")}
      tabs={[{ id: "upload", label: blockItemText("blockEmpty.upload") },
        { id: "link", label: blockItemText("blockEmpty.link") }, ...(unsplash ? [{ id: "unsplash", label: "Unsplash", icon: <UnsplashTabMark /> }] : [])]}
      rowHint={error ? <div className={styles.imageError} role="alert">{error}
        {retry ? <button type="button" className={styles.imageErrorRetry} data-block-upload-retry onClick={retry}>{i18next.t("common:retry")}</button> : null}
        {save ? <button type="button" className={styles.imageErrorRetry} data-block-upload-save onClick={save}>{blockItemText("common.download")}</button> : null}
      </div> : null}>
      {(tab) => tab === "upload" ? (
        <BlockEmptyUploadPane accept={accept} choose={text.choose} progress={progress} outlined={image} kind={kind}
          onFile={upload} />
      ) : tab === "unsplash" ? (
        <BlockUnsplashPane onPick={(url) => {
          if (!safeMediaUrl(url)) return false;
          adapter.updateBlock(block, { url });
          return true;
        }} />
      ) : (
        <BlockEmptyLinkPane placeholder={text.placeholder} submit={text.submit} hint={text.hint} initial={initialLink}
          asTyped={linkAsTyped} onLink={onLink} />
      )}
    </BlockEmptyPopover>
  );
}
