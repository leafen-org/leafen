import { shownFileName } from "../../../../shared-web/src/fileNames";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { ImagePreviewDialog } from "@/components/ImagePreviewDialog";
import { ShowsWhenConnected } from "@/components/ShowsWhenConnected";
import type { GraphBlock } from "@/contentGraph";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { useMediaBlockUrl } from "./mediaBlockUrl";
import { drawnPageImages } from "./pageImageSteps";
import { useBlockFileActions } from "./useBlockFileActions";

/**
 * An image block's picture full screen: the block menu's and tools' "전체
 * 화면" (useBlockImageMenu), and a single press on the picture where the
 * page can't be edited or a phone's tap (pressShowsPicture). With more than one picture drawn
 * on the page it steps back and next through them in reading order by its
 * bar or the arrow keys (drawnPageImages, as the page stood when it opened),
 * each coming at 100%, its download the shown picture's.
 */
export function BlockImagePreview({ adapter, block, opener, url, onClose }: {
  adapter: NativeEditorGraphAdapter;
  block: GraphBlock;
  /** The block's box it opened from, or something in it. */
  opener: () => Element | null;
  /** The block's picture as the page already has it. */
  url: string;
  onClose(): void;
}) {
  const { t } = useTranslation(["blockItem"]);
  const [{ drawn, at: openedAt }] = useState(() => drawnPageImages(adapter.graph.blocks, opener(), block.id));
  const [at, setAt] = useState(openedAt);
  const stepped = at >= 0 ? drawn[at]?.block ?? block : block;
  // Its content as it stands now, should it change while shown.
  const shown = adapter.graph.blocks.find((candidate) => candidate.id === stepped.id) ?? stepped;
  const own = useMediaBlockUrl(shown);
  const src = own.url || (shown.id === block.id ? url : "");
  const fileActions = useBlockFileActions(shown, adapter.session);
  const name = shownFileName(String(shown.content.name ?? shown.content.fileName ?? "")) || "image";
  const alt = String(shown.content.altText ?? shown.content.alt ?? "");
  return <>
    <ImagePreviewDialog
      src={src}
      failure={own.away && !src ? <ShowsWhenConnected boxed /> : undefined}
      credit={own.address}
      alt={alt || name}
      label={t("blockItem:image.preview")}
      closeLabel={t("blockItem:image.closePreview")}
      downloadLabel={t("blockItem:file.downloadNamed", { fileName: name })}
      downloadText={t("blockItem:common.download")}
      toolbarLabel={t("blockItem:image.previewControls")}
      zoomInLabel={t("blockItem:image.zoomIn")}
      zoomOutLabel={t("blockItem:image.zoomOut")}
      zoomLevelLabel={t("blockItem:image.zoomLevel")}
      steps={at >= 0 && drawn.length > 1 ? {
        at, count: drawn.length,
        go: (by) => setAt((current) => Math.max(0, Math.min(drawn.length - 1, current + by))),
        backLabel: t("blockItem:image.back"),
        nextLabel: t("blockItem:image.next"),
        placeNote: (position, count) => t("blockItem:image.place", { position, count }),
      } : undefined}
      onClose={onClose}
      onDownload={fileActions.download}
    />
    {fileActions.failure ? <span role="alert">{t(`blockItem:${fileActions.failure}`)}</span> : null}
  </>;
}
