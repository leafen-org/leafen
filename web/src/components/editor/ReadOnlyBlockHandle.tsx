import { useContext, useRef, useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { DragHandleIcon, Plus } from "@/icons/leafen";
import { optionKeyName } from "@/lib/keyboardShortcuts";
import { AddHereTip, HandleTip, IconTipButton } from "../IconTipButton";
import { commentOnOwnBlock, emptyBlock, wordlessBlock } from "./blockOwnComment";
import type { GraphBlock } from "@/contentGraph";
import { copyText } from "@/lib/copyText";
import { absolutePageUrl } from "@/lib/navigation";
import { canPresentPage, requestPresentation } from "@/lib/pageSlides";
import { useOptionalProductToast } from "@/lib/productToast";
import { BlockActionMenu } from "./BlockActionMenu";
import { BlockMenuFooter } from "./BlockMenuFooter";
import { blockMenuCountedTexts, blockMenuOwnTextReads } from "./blockHandleModel";
import { blockAnchor } from "@/lib/blockAddress";
import { childPageBlockPageId } from "./useBlockPageMenu";
import { useHandlesDrawn } from "./drawnHandles";
import { useEditorBlockCommand, type EditorBlockMenuAnchor } from "./editorCommands";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import styles from "./editorStyles.generated.module.css";
import { inlineStartX } from "@/lib/readingDirection";
import { NativeTiptapReactContext } from "./nativeTiptapReactContext";
import { suggestedRemovalBlocks } from "./suggestedRemoval";
import { suggestedNextBlock } from "./suggestingInputModel";
import { useSuggestingMode } from "./suggestingMode";
import { useBlockImageMenu } from "./useBlockImageMenu";
import { useBlockFileMenu } from "./useBlockFileMenu";
import { useBlockDatabaseMenu } from "./useBlockDatabaseMenu";

/**
 * A block's handle on a page the reader can't change, as Notion's on a
 * locked page (seen 2026-10-31): "⋮⋮" alone, no "+" and no drag, named
 * "클릭하여 메뉴를 여세요" with no drag line in its tip (HandleTip) — while
 * suggesting, a text block's "+" before it, which suggests a block of its
 * own after it and opens the "/" menu there (Notion's, measured 2026-11-18
 * for the owner and a guest with comment access); a press
 * selects the block and opens a short menu — the block's kind, its link,
 * comment and present from here. Comment is there for whoever may comment
 * (a view-only reader's has none). Whoever may suggest edits — while
 * suggesting, or with comment access — also has "편집 내용 제안 ⌘⇧⌥X",
 * which turns suggesting on or off, the block kept chosen; while
 * suggesting, a text block's menu has "삭제" after its link, which suggests
 * the block away. Who last edited the block shows at its foot only for
 * someone who may edit the page (suggesting, or under its lock), and its
 * search only while they suggest: a commenter's and a viewer's menu has
 * neither (Notion's, measured 2026-11-18 in Chrome at 1440, a guest given
 * comment and then view access, in two tabs once the page had taken the
 * access; the owner suggesting and on the locked page. Straight after the
 * access changed, Notion's menu was the editor's with 전환 ›, 색 › and a
 * greyed 옮기기 until the page was read again — not the commenter's menu).
 * The menu a picture's or a PDF's own "⋯" opens has its search for anyone,
 * a viewer too, its field taking the next key; the "⋮⋮" one's hasn't
 * (Notion's, seen 2026-12-08 in Chrome at 1440 for a guest with view access
 * half an hour on, in two tabs: a linked and an uploaded picture and an
 * uploaded PDF).
 */
export function ReadOnlyBlockHandle({ adapter, block, row, onSelect }: {
  adapter: NativeEditorGraphAdapter;
  block: GraphBlock;
  /** Its block's row, which says whether it draws its button (drawnHandles). */
  row: RefObject<HTMLElement | null>;
  onSelect?: () => void;
}) {
  const { t } = useTranslation("blockHandle");
  const toast = useOptionalProductToast();
  const [open, setOpen] = useState(false);
  const [anchor, setAnchor] = useState<EditorBlockMenuAnchor>();
  const button = useRef<HTMLButtonElement>(null);
  const suggesting = useSuggestingMode(), controller = useContext(NativeTiptapReactContext)?.controller;
  const removable = suggesting.active && controller && suggestedRemovalBlocks([block]).length > 0;
  const addable = suggesting.active && controller && suggestedNextBlock(block.type, true) !== null;
  // A line with no words of its own takes none (wordlessBlock).
  const commentable = Boolean(adapter.session) && (adapter.database.canComment ?? !adapter.readOnly) && !wordlessBlock(adapter, block);
  // Someone who may edit the page, read only only while suggesting or under its lock.
  const editor = adapter.database.writableWhileSuggesting === true || adapter.database.lockableUnderPageLock === true;

  // The menu closes, as Notion's (seen 2026-11-06).
  async function copyBlockLink() {
    setOpen(false);
    const url = new URL(absolutePageUrl(adapter.pageId));
    url.hash = blockAnchor(adapter.pageId, block.id);
    const ok = await copyText(url.toString());
    const message = ok ? t("menu.copiedBlockLink") : t("notifications.couldNotCopyLink");
    if (toast) toast.notify(message, ok ? "success" : "error");
    else adapter.moveContext?.onStatus?.(message, ok ? "success" : "error");
  }

  // A picture's, a PDF's or another file's own rows that change nothing —
  // download, full screen, the original, a link's own link — lead its menu
  // (blockActionMenuItems), and its tools
  // (ImageBlockTools) ask them here, as an editor's ask its handle's.
  const notify = (message: string, tone?: "default" | "success" | "error") => {
    if (toast) toast.notify(message, tone);
    else adapter.moveContext?.onStatus?.(message, tone === "error" ? "error" : "success");
  };
  const imageMenu = useBlockImageMenu(adapter, block, () => setOpen(false), notify, () => row.current?.closest("[data-block-id]") ?? null);
  const fileMenu = useBlockFileMenu(adapter, block, () => setOpen(false), notify, () => button.current);
  // An inline database's own menu for someone who may unlock the page, its foot under it (useBlockDatabaseMenu).
  const databaseMenu = useBlockDatabaseMenu(adapter, block, () => setOpen(false), notify, open);
  const database = adapter.database.lockableUnderPageLock === true ? databaseMenu : undefined;
  const openMenu = (at?: EditorBlockMenuAnchor) => {
    onSelect?.();
    setAnchor(at);
    setOpen(true);
  };

  // A "/" row picked while suggesting acts on its line's block here, the
  // page's own handle not being drawn then (suggestedSlashRows.ts); a
  // file's tools ask for its menu, a comment and its own rows.
  useEditorBlockCommand(block.id, (command, at) => {
    if (command === "copyLink") void copyBlockLink();
    else if (command === "present" && canPresentPage(adapter.pageId)) requestPresentation({ pageId: adapter.pageId, blockId: block.id });
    else if (command === "menu") openMenu(at);
    else if (command === "comment" && commentable) commentOnOwnBlock(adapter, block);
    else if (command === "imageFullScreen") (imageMenu.image?.onFullScreen ?? fileMenu.file?.onFullScreen)?.();
    else if (command === "imageDownload") (imageMenu.image ?? fileMenu.file)?.onDownload();
    else if (command === "mediaOriginal") (imageMenu.image ?? fileMenu.file)?.onViewOriginal();
  }, () => button.current ?? row.current);
  const drawn = useHandlesDrawn(row);
  if (!drawn && !open) return <>{imageMenu.overlays}{fileMenu.overlays}</>;
  return (<>
    {imageMenu.overlays}{fileMenu.overlays}
    <div className={styles.gutter} contentEditable={false} data-edit-control data-menu-open={open ? "true" : undefined} data-read-only-handle data-resting={open ? undefined : ""}
      data-adds={addable ? "" : undefined}>
      {addable ? <IconTipButton tabIndex={-1} className={styles.gutterBtn} label={t("buttons.addBlockBelow", { key: optionKeyName() })}
        tip={<AddHereTip />} placement="bottom" wait="handle" onClick={() => controller?.suggestLineBelow(block.id)}><Plus size="regular" aria-hidden="true" /></IconTipButton> : null}
      <IconTipButton ref={button} tabIndex={-1} className={styles.gutterBtn} label={t("buttons.clickHint")} tip={<HandleTip drag={false} />} wait="handle"
        placement="bottom" aria-haspopup="menu" aria-expanded={open} onClick={() => {
          if (open) { setOpen(false); return; }
          // The menu stands beside its handle, as an editable page's does
          // (Notion's locked page, seen 2026-11-01).
          const rect = button.current?.getBoundingClientRect();
          openMenu(rect ? { x: inlineStartX(rect, -10, button.current), y: rect.bottom + 4,
            handle: { top: rect.top, bottom: rect.bottom, left: rect.left, right: rect.right } } : undefined);
        }}>
        <DragHandleIcon size="regular" aria-hidden="true" /></IconTipButton>
      {open ? (
        <BlockActionMenu readOnly pressed searchable={(editor && suggesting.active) || anchor?.tools === true} anchor={anchor} returnFocusRef={button} activeColor="" activeType={block.type} selectionCount={1}
          footer={editor ? <BlockMenuFooter session={adapter.session ?? null} pageId={adapter.pageId} blockIds={[block.id]}
            texts={blockMenuCountedTexts(adapter.graph, [block.id], (item) => blockMenuOwnTextReads(adapter, item,
              (page) => adapter.moveContext?.pages.find((entry) => entry.id === childPageBlockPageId(page))))} textsOf={adapter.graph} /> : undefined}
          image={imageMenu.image} file={fileMenu.file} database={database}
          onClose={() => setOpen(false)}
          onCopyLink={() => void copyBlockLink()}
          onSuggestRemoval={removable ? () => { setOpen(false); controller?.suggestRemoval([block.id]); } : undefined}
          onComment={commentable ? () => { setOpen(false); commentOnOwnBlock(adapter, block); } : undefined}
          onSuggest={suggesting.onChange ? () => { setOpen(false); suggesting.onChange?.(!suggesting.active); } : undefined}
          onPresent={canPresentPage(adapter.pageId) && !emptyBlock(adapter, block) ? () => { setOpen(false); requestPresentation({ pageId: adapter.pageId, blockId: block.id }); } : undefined}
          onColor={() => {}} onDelete={() => {}} onDuplicate={() => {}} onMove={() => {}} toggleCaption={() => {}} turnInto={() => {}} />
      ) : null}
    </div>
  </>);
}
