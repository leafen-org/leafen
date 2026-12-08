import { type RefObject, useState } from "react";
import { useTranslation } from "react-i18next";
import type { GraphBlock } from "@/contentGraph";
import { blockAnchor } from "@/lib/blockAddress";
import { copyText } from "@/lib/copyText";
import { absolutePageUrl } from "@/lib/navigation";
import { canPresentPage, requestPresentation } from "@/lib/pageSlides";
import { useOptionalProductToast } from "@/lib/productToast";
import { BlockActionMenu } from "./editor/BlockActionMenu";
import { emptyBlock } from "./editor/blockOwnComment";
import { type EditorBlockMenuAnchor, useEditorBlockCommand } from "./editor/editorCommands";
import type { NativeEditorGraphAdapter } from "./editor/editorRuntimeTypes";
import { useBlockFileMenu } from "./editor/useBlockFileMenu";
import { useBlockImageMenu } from "./editor/useBlockImageMenu";

/**
 * What a version's picture, video or PDF tools ask (ImageBlockTools), heard
 * within its own `scope` and not by the page's editor under the history, whose
 * block of the same id may stand otherwise now: the reader's menu at the press
 * — its copy, download, full screen and original, the block's link and present
 * from here — and its full screen, download and original, as a reader's
 * handle has them (ReadOnlyBlockHandle), without the handle a version's lines
 * don't draw. Its menu has its search, as Notion's preview's has for whoever
 * may open the history, who may edit the page (seen 2026-12-08 in two tabs).
 */
export function PageHistoryMediaMenu({ adapter, block, scope }: {
  adapter: NativeEditorGraphAdapter;
  block: GraphBlock;
  scope: RefObject<HTMLElement | null>;
}) {
  const { t } = useTranslation("blockHandle");
  const toast = useOptionalProductToast();
  const [anchor, setAnchor] = useState<EditorBlockMenuAnchor | null>(null);
  const close = () => setAnchor(null);
  const notify = (message: string, tone?: "default" | "success" | "error") => toast?.notify(message, tone);
  const imageMenu = useBlockImageMenu(adapter, block, close, notify, () => scope.current);
  const fileMenu = useBlockFileMenu(adapter, block, close, notify, () => scope.current);
  const media = imageMenu.image ?? fileMenu.file;

  async function copyBlockLink() {
    close();
    const url = new URL(absolutePageUrl(adapter.pageId));
    url.hash = blockAnchor(adapter.pageId, block.id);
    const ok = await copyText(url.toString());
    notify(ok ? t("menu.copiedBlockLink") : t("notifications.couldNotCopyLink"), ok ? "success" : "error");
  }

  useEditorBlockCommand(block.id, (command, at) => {
    if (command === "menu" && at) setAnchor(at);
    else if (command === "copyLink") void copyBlockLink();
    else if (command === "imageFullScreen") (imageMenu.image?.onFullScreen ?? fileMenu.file?.onFullScreen)?.();
    else if (command === "imageDownload") media?.onDownload();
    else if (command === "mediaOriginal") media?.onViewOriginal();
  }, () => scope.current);

  const presentable = canPresentPage(adapter.pageId) && !emptyBlock(adapter, block);
  return <>
    {imageMenu.overlays}{fileMenu.overlays}
    {anchor ? <BlockActionMenu readOnly searchable pressed anchor={anchor} activeColor="" activeType={block.type} selectionCount={1}
      image={imageMenu.image} file={fileMenu.file} onClose={close} onCopyLink={() => void copyBlockLink()}
      onPresent={presentable ? () => { close(); requestPresentation({ pageId: adapter.pageId, blockId: block.id }); } : undefined}
      onColor={() => {}} onDelete={() => {}} onDuplicate={() => {}} onMove={() => {}} toggleCaption={() => {}} turnInto={() => {}} /> : null}
  </>;
}
