import { blockItemText } from "./blockItemLabels";
import { editorBlockChildren } from "./editorGraphModel";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { focusMadeLine } from "./focus";
import { heldMark } from "./heldControlPress";
import { insertBoxRoot } from "./insertBoxRemoval";
import { i18next } from "@/i18n";
import styles from "./editorStyles.generated.module.css";
import boxStyles from "./insertBoxEmpty.module.css";

/**
 * Starts writing in an empty original, including through one of its copies:
 * the line takes the caret where the block was pressed, `at`, inside the
 * copy when it is a copy drawing its original (focusMadeLine). An original
 * that is a whole page's body (null) starts the page's top level.
 */
export function SyncedEmptyContent({ adapter, originalId, at, drawsOriginal = false }: {
  adapter: NativeEditorGraphAdapter; originalId: string | null; at: string; drawsOriginal?: boolean;
}) {
  // A button's insert box left with no block says what its empty line says (NativeAutomationBlockDraft), not a synced block's words.
  const box = insertBoxRoot(adapter.graph.blocks.find((block) => block.id === originalId));
  // Not the page's words: out of the editable area, so not spell-checked, as an empty toggle's hint.
  return <button type="button" contentEditable={false} className={box ? boxStyles.empty : styles.syncedEmpty} disabled={adapter.readOnly}
    data-press-to-block={heldMark(adapter)} data-editor-empty-content data-empty-hint data-insert-box-empty={box || undefined}
    onClick={() => focusMadeLine(() => editorBlockChildren(adapter.graph, originalId)[0] ?? adapter.insertChild(originalId), at, drawsOriginal)}>
    {box ? i18next.t("databaseView:blockDraftHint") : blockItemText(adapter.readOnly ? "synced.empty" : "synced.addContent")}
  </button>;
}
