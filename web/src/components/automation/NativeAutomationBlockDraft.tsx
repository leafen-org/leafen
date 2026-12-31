import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Editor } from "@/components/editor/Editor";
import type { NativeEditorGraphAdapter } from "@/components/editor/editorRuntimeTypes";
import type { InsertBlocksAutomationAction } from "@/lib/types";
import { noteServerCopiedWords } from "@/lib/serverCopiedWords";
import { createAutomationBlockDraft } from "./automationBlockDraft";
import { useNativeTiptapAdapter } from "@/components/editor/nativeTiptapReactContext";
import styles from "./automationActionEditor.module.css";

// Words written with the draft, which the page's text history takes no step of.
const buttonsOwnWords = Symbol("button-draft-words");

/** Draft blocks belong to the host's native graph/text/file owners. The button
 * shows them only inside its setup; ordinary page and database services work. */
export function NativeAutomationBlockDraft({ action, context, ownerId, onChange }: {
  action: InsertBlocksAutomationAction; context: NativeEditorGraphAdapter; ownerId: string;
  onChange(action: InsertBlocksAutomationAction): void;
}) {
  const { t } = useTranslation("databaseView");
  // Its editor is drawn from the page's adapter as each redraw of the page leaves it: the button's view
  // draws again only when the button changes, and the one it hands down reads the newest graph without
  // drawing — a line the box turned into a toggle by "> " stayed drawn a line, and a toggle given a line
  // inside kept its "empty" hint.
  const drawn = useNativeTiptapAdapter(context);
  const initializing = useRef(false);
  const [rootId, setRootId] = useState(action.sourceBlockId);
  useEffect(() => {
    if (action.sourceBlockId) { setRootId(action.sourceBlockId); return; }
    if (initializing.current || context.readOnly || !context.isCurrent()) return;
    initializing.current = true;
    const draft = createAutomationBlockDraft(action.blocks, true);
    const blocks = draft.graph.blocks.map(block => block.id === draft.rootId
      ? { ...block, parentId: ownerId, content: { buttonDraft: true } } : block);
    const owner = context.graph.blocks.find(block => block.id === ownerId), document = context.collaborationDocument;
    if (owner && context.fillBlock) {
      // The button's own, made with its settings: no step of the page's ⌘Z, nor their words.
      context.fillBlock(owner, {}, { made: blocks });
      document?.transact(() => {
        for (const block of blocks) {
          const delta = draft.document.getText(`block:${block.id}`).toDelta();
          if (delta.length) document.getText(`block:${block.id}`).applyDelta(delta);
        }
      }, buttonsOwnWords);
      if (document) noteServerCopiedWords(document, blocks.map(({ id }) => ({ sourceId: id, copyId: id })));
      setRootId(draft.rootId);
      onChange({ ...action, sourceBlockId: draft.rootId, blocks: [] });
    }
    else initializing.current = false;
    draft.document.destroy();
  }, [action.sourceBlockId, context.generation, ownerId]);
  if (!rootId || !context.graph.blocks.some(block => block.id === rootId)) return <div aria-busy="true" />;
  return <div className={styles.blockDraft} data-button-block-draft data-hint={t("blockDraftHint")}>
    <Editor adapter={drawn} rootBlockId={rootId} loading={false} showPageStarter={false}
      onAddParagraph={() => { context.insertChild(rootId); }}
      onAddDatabase={() => { const block = context.insertChild(rootId); if (block) context.database.onChooseDatabase?.({ lineId: block.id, replaceLine: true, create: true }); }} />
  </div>;
}
