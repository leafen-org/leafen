import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { fileNameInLine, shownFileName } from "../../../../shared-web/src/fileNames";
import type { FileAttachment } from "@/lib/types";
import { ownWords } from "@/lib/textDirection";
import type { AttachmentPlace } from "./AttachmentOpenLink";
import sheet from "./databaseSheet";
import { isImageAttachment } from "./files";
import { FilesEditorFrame } from "./FilesEditorFrame";
import { FileImagePreview, FileMenuImage, FileMenuText, FileThumb } from "./PropertyFilesCellView";
import styles from "./PinnedFiles.module.css";

/** How many files a pinned line draws; the rest are counted. */
const PINNED_FILES_MOST = 3;

/**
 * A files value's files on a pinned line (FilesLineContext): the first three,
 * a picture a 24px square it fills whatever its shape and another file its
 * pill, whose name gives way, then "+N" for the rest. They are no links: a
 * press on the value opens the list of its files, where each opens.
 */
export function PinnedFiles({ files }: { files: readonly FileAttachment[] }) {
  const rest = files.length - PINNED_FILES_MOST;
  return <>
    {files.slice(0, PINNED_FILES_MOST).map((file) => isImageAttachment(file) ? (
      <span key={file.id} className={styles.square} role="img" aria-label={fileNameInLine(file.name)} data-pinned-file="picture">
        <FileImagePreview file={file} className={styles.picture} />
      </span>
    ) : (
      <span key={file.id} className={sheet.fileChip} data-pinned-file="file">
        <FileThumb file={file} className={sheet.fileThumb} iconSize="regular" />
        <span className={sheet.fileName} {...ownWords()}>{shownFileName(file.name)}</span>
      </span>
    ))}
    {rest > 0 ? <span className={styles.more} data-pinned-files-more>{`+${rest}`}</span> : null}
  </>;
}

/**
 * The same value where it is only read: pressed, it opens the list of its
 * files over it, as the files editor stands, each line opening its file and
 * nothing to change them by.
 */
export function PinnedFilesRead({ files, place, name }: { files: readonly FileAttachment[]; place: AttachmentPlace; name: string }) {
  const { t } = useTranslation("propertyCell");
  const [open, setOpen] = useState(false);
  const button = useRef<HTMLButtonElement>(null), list = useRef<HTMLDivElement>(null);
  return <div className={sheet.filesCell}>
    <button ref={button} type="button" className={sheet.filesChips} aria-haspopup="dialog" aria-expanded={open} aria-label={name}
      data-file-attachments data-pinned-files-read onClick={() => setOpen(true)}><PinnedFiles files={files} /></button>
    {open ? <FilesEditorFrame label={name || t("filesSheetTitle")} triggerRef={button} editorRef={list} onClose={() => setOpen(false)}>
      <div className={sheet.filesMenuDropSurface} data-files-list><div className={sheet.filesMenuList} role="list">
        {files.map((file) => {
          const picture = isImageAttachment(file);
          return <div key={file.id} className={`${sheet.filesMenuItem} ${styles.line}`} role="listitem" data-image-line={picture ? "true" : undefined}>
            {picture ? <FileMenuImage file={file} place={place} /> : <>
              <FileThumb file={file} className={`${sheet.fileMenuThumb} ${styles.mark}`} iconSize="regular" />
              <FileMenuText file={file} place={place} />
            </>}
          </div>;
        })}
      </div></div>
    </FilesEditorFrame> : null}
  </div>;
}
