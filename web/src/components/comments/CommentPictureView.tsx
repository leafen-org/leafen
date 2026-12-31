import { isShownPictureCopy } from "@/lib/offlineFiles";
import { ShowsWhenConnected } from "../ShowsWhenConnected";
import { useTranslation } from "react-i18next";
import type { CommentAttachment } from "@/commentWire.generated";
import { useWorkspaceFile } from "@/lib/fileUrls";
import { nativeWorkspaceFileLocator } from "@/lib/workspaceFileTransport";
import { ImagePreviewDialog } from "../ImagePreviewDialog";

/** The picture view's words, the image block's "전체 화면" own (blockItem). */
function useViewLabels(name: string) {
  const { t } = useTranslation("blockItem");
  return {
    label: t("image.preview"),
    closeLabel: t("image.closePreview"),
    downloadLabel: t("file.downloadNamed", { fileName: name }),
    downloadText: t("common.download"),
    toolbarLabel: t("image.previewControls"),
    zoomInLabel: t("image.zoomIn"),
    zoomOutLabel: t("image.zoomOut"),
    zoomLevelLabel: t("image.zoomLevel"),
  };
}

/**
 * A sent comment's pictures in the one picture view an image block's "전체
 * 화면" opens (ImagePreviewDialog):
 * the pressed picture at most its own size, its zoom, download and way out,
 * and with more than one picture in the comment back and next through that
 * comment's pictures alone ("다음 4개 중 3번째" in a reply of four, the
 * thread's others not counted) by its bar or the arrow keys, each coming at
 * 100%. Its file is the picture whole, not the small one the comment shows.
 */
export function CommentPictureView({ pictures, at, onStep, onClose }: {
  pictures: readonly CommentAttachment[];
  at: number;
  onStep: (at: number) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation("blockItem");
  const shown = pictures[Math.max(0, Math.min(at, pictures.length - 1))];
  const file = useWorkspaceFile(shown ? nativeWorkspaceFileLocator(shown.id) : undefined, ["data:image/"]);
  const labels = useViewLabels(shown?.name ?? "");
  if (!shown) return null;
  return <ImagePreviewDialog {...labels} src={file.url} alt={shown.name} square onClose={onClose}
    failure={file.away ? <ShowsWhenConnected boxed /> : undefined} downloads={!isShownPictureCopy(file.url)}
    steps={{
      at, count: pictures.length,
      go: (by) => onStep(Math.max(0, Math.min(pictures.length - 1, at + by))),
      backLabel: t("image.back"),
      nextLabel: t("image.next"),
      placeNote: (position, count) => t("image.place", { position, count }),
    }} />;
}

/**
 * A picture a comment being written will hold, pressed: the view with its
 * own pixels alone — no download nor back and next.
 */
export function CommentDraftPictureView({ name, src, onClose }: { name: string; src: string; onClose: () => void }) {
  const labels = useViewLabels(name);
  return <ImagePreviewDialog {...labels} src={src} alt={name} downloads={false} onClose={onClose} />;
}
