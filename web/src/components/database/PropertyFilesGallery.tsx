import { fileNameInLine, shownFileName } from "../../../../shared-web/src/fileNames";
import { useContext, type CSSProperties, type ReactNode, type Ref } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import type { PageLayoutFileStyle } from "@/lib/databasePageLayout";
import { filePreviewWidth, useWorkspaceFile } from "@/lib/fileUrls";
import type { FileAttachment } from "@/lib/types";
import { ownWords } from "@/lib/textDirection";
import type { AttachmentPlace } from "./AttachmentOpenLink";
import { fileAttachmentAddress, isImageAttachment } from "./files";
import { FILE_TILE_SIZES, FilesCardStyleContext, FilesLineContext } from "./filesCardStyle";
import { PinnedFiles, PinnedFilesRead } from "./PinnedFiles";
import { ShowsWhenConnected } from "../ShowsWhenConnected";
import { PropertyFileOpenLink } from "./PropertyFilesCellView";
import { ReadonlyFileChip } from "./ReadonlyFileChip";
import sheet from "./databaseSheet";
import { DotsHorizontal, FileBlank, Plus } from "../icons";
import styles from "./PropertyFilesGallery.module.css";

/**
 * A files value in a page layout's card of its own: a grid of tiles in the
 * card's style — landscape 170×100, portrait 112×150, square 130×130, each
 * column as wide as its tile and no narrower than 150, 100 or 130, a tile
 * shrinking to the column on a narrow screen — 8 apart, each framed in the
 * secondary border, rounded 8. A picture fills its tile; another file shows
 * its 22px page and its name. A tile opens its file; its "⋯" in its top
 * corner (on a hover, always on a touch screen) holds the file's actions, and
 * a last "+" tile of the same size adds files. Read only, the tiles alone; in
 * the builder's preview, drawn only.
 */
export function PropertyFilesGallery({ files, styleName, place, mode, addRef, adding = false, menuFor = null, onAdd, onMenu, children }: {
  files: readonly FileAttachment[];
  styleName: PageLayoutFileStyle;
  place?: AttachmentPlace;
  mode: "edit" | "read" | "preview";
  /** The "+" tile, which the add window hangs from. */
  addRef?: Ref<HTMLButtonElement>;
  adding?: boolean;
  /** The file whose actions are open. */
  menuFor?: string | null;
  onAdd?(): void;
  onMenu?(file: FileAttachment, trigger: HTMLButtonElement): void;
  /** What opens over the tiles, drawn over the page: the add window, a file's actions or its new name. */
  children?: ReactNode;
}) {
  const { t } = useTranslation(["propertyCell"]);
  const size = FILE_TILE_SIZES[styleName];
  const grid = { "--file-tile-width": `${size.width}px`, "--file-tile-height": `${size.height}px`, "--file-tile-min": `${size.min}px` } as CSSProperties;
  return (<>
    <div className={styles.gallery} style={grid} data-files-gallery={styleName} data-mode={mode} role="group">
      {files.map((file) => (
        <div key={file.id} className={styles.tile} data-files-tile={file.id}>
          {mode === "preview" ? <span className={styles.open}><TileFace file={file} /></span> : (
            <PropertyFileOpenLink file={file} className={styles.open} ariaLabel={t("propertyCell:open", { name: fileNameInLine(file.name) })} place={place}>
              <TileFace file={file} />
            </PropertyFileOpenLink>
          )}
          {mode === "edit" ? (
            <button type="button" className={styles.more} aria-label={t("propertyCell:fileMenu", { name: fileNameInLine(file.name) })} aria-haspopup="menu"
              aria-expanded={menuFor === file.id} data-files-tile-more onClick={(event) => { event.stopPropagation(); onMenu?.(file, event.currentTarget); }}>
              <DotsHorizontal pixels={14} aria-hidden="true" />
            </button>
          ) : mode === "preview" ? <span className={styles.more} aria-hidden="true"><DotsHorizontal pixels={14} /></span> : null}
        </div>
      ))}
      {mode === "edit" ? (
        <button ref={addRef} type="button" className={`${styles.tile} ${styles.add}`} aria-label={t("propertyCell:addFileOrImage")} aria-haspopup="dialog"
          aria-expanded={adding} data-files-tile-add onClick={onAdd}>
          <Plus pixels={23} aria-hidden="true" />
        </button>
      ) : mode === "preview" ? <span className={`${styles.tile} ${styles.add}`} aria-hidden="true"><Plus pixels={23} /></span> : null}
    </div>
    {children ? createPortal(children, document.body) : null}
  </>);
}

/** A picture filling its tile, or another file's page and name. */
function TileFace({ file }: { file: FileAttachment }) {
  const picture = useWorkspaceFile(isImageAttachment(file) ? fileAttachmentAddress(file) : "", ["data:image/"], { width: filePreviewWidth(340) });
  if (isImageAttachment(file)) {
    return picture.url && !picture.failedStatus ? <img className={styles.picture} src={picture.url} alt="" draggable={false} />
      : <span className={styles.picture} data-pending={picture.failedStatus ? undefined : "true"}>{picture.away ? <ShowsWhenConnected small /> : null}</span>;
  }
  return (
    <span className={styles.file}>
      <FileBlank pixels={22} aria-hidden="true" />
      <span className={styles.name} {...ownWords()}>{shownFileName(file.name)}</span>
    </span>
  );
}

/** A files value read only: its chips, a page layout card's tiles in its style, or a pinned line's squares; drawn only in the builder's preview. */
export function ReadonlyFilesValue({ files, place, name }: { files: readonly FileAttachment[]; place: AttachmentPlace; name: string }) {
  const card = useContext(FilesCardStyleContext), line = useContext(FilesLineContext);
  if (line === "preview") return <span className={sheet.filesChips} data-readonly="true"><PinnedFiles files={files} /></span>;
  if (line) return <PinnedFilesRead files={files} place={place} name={name} />;
  if (card) return <PropertyFilesGallery files={files} styleName={card.style} place={place} mode={card.preview ? "preview" : "read"} />;
  return (
    <span className={sheet.filesChips} data-readonly="true">
      {files.map((file) => <ReadonlyFileChip key={file.id} file={file} place={place} />)}
    </span>
  );
}
