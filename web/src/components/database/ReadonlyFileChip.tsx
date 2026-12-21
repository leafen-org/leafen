import { fileNameInLine, shownFileName } from "../../../../shared-web/src/fileNames";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { filePreviewWidth, useWorkspaceFile, useWorkspaceFileUrl } from "@/lib/fileUrls";
import { useBackgroundImageFailure } from "@/lib/imageLoadFailure";
import { mergeStyleModules } from "@/lib/styleModules";
import type { FileAttachment } from "@/lib/types";
import { FileBlank, ImageBrokenIcon } from "../icons";
import { AttachmentOpenLink, type AttachmentPlace } from "./AttachmentOpenLink";
import databaseStyles from "./database.module.css";
import sheet from "./databaseSheet";
import { fileAttachmentAddress, isImageAttachment } from "./files";
import { FileImagePreview } from "./PropertyFilesCellView";
import { ownWords } from "@/lib/textDirection";

const styles: Record<string, string> = mergeStyleModules(sheet, databaseStyles);

/**
 * A files value's file on a card, a list's line or a feed (PropValue): its
 * picture, or its icon and name, opening as the cell's chip does
 * (AttachmentOpenLink, the open rule of fileOpenRule.ts).
 */
export function ReadonlyFileChip({
  file,
  place,
}: {
  file: FileAttachment;
  /** The database page and the files property holding it. */
  place: AttachmentPlace;
}) {
  const url = useWorkspaceFileUrl(fileAttachmentAddress(file), ["data:image/"]);
  // The thumbnail is a small preview; the link opens the original.
  const thumb = useWorkspaceFile(fileAttachmentAddress(file), ["data:image/"], { width: filePreviewWidth(120) });
  if (isImageAttachment(file)) {
    return (
      <span className={styles.fileImageChip}>
        <ReadonlyFileLink file={file} href={url} place={place}><FileImagePreview file={file} /></ReadonlyFileLink>
      </span>
    );
  }
  return (
    <span className={styles.fileChip}>
      <ReadonlyFileLink file={file} href={url} place={place}>
        <ReadonlyFileThumb file={file} url={thumb.url} refused={thumb.failedStatus} />
        <span className={styles.fileName} {...ownWords()}>{shownFileName(file.name)}</span>
      </ReadonlyFileLink>
    </span>
  );
}

function ReadonlyFileLink({
  file,
  href,
  place,
  children,
}: {
  file: FileAttachment;
  href: string;
  place: AttachmentPlace;
  children: ReactNode;
}) {
  const { t } = useTranslation(["propValue", "common"]);

  return (
    <AttachmentOpenLink
      file={file}
      href={href}
      className={styles.fileChipLink}
      ariaLabel={t("propValue:openOrDownloadFile", { name: fileNameInLine(file.name) })}
      place={place}
    >
      {children}
    </AttachmentOpenLink>
  );
}

function ReadonlyFileThumb({ file, url, refused }: { file: FileAttachment; url: string; refused: number }) {
  const isImage = isImageAttachment(file);
  // A picture that couldn't be loaded shows a broken picture and any other file a blank page, as the cell's do.
  const failed = useBackgroundImageFailure(isImage ? url : undefined, isImage ? refused : 0);
  const style = isImage && url && !failed ? { backgroundImage: `url("${url.replace(/"/g, '\\"')}")` } : undefined;

  return (
    <span className={styles.fileThumb} data-image={isImage ? "true" : undefined} data-image-failed={failed ? "true" : undefined} style={style}>
      {!isImage && <FileBlank size="regular" aria-hidden="true" />}
      {failed && <ImageBrokenIcon size="regular" aria-hidden="true" />}
    </span>
  );
}
