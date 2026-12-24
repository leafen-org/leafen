import type { ContentGraph, GraphBlock, GraphBlockType, GraphOperation, GraphViewType } from "@/contentGraph";
import { blocksTurnInto } from "./blockTurnRule";
import { unwrapEditorCallouts, wrapEditorBlocksInCallouts } from "./calloutGraphModel";
import {
  changeEditorBlocksToTables, changeEditorBlocksToTabs, changeEditorBlockTypes, NEW_TABLE_SIZE, turnEditorBlockIntoNewTabs,
} from "./editorGraphModel";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import type { NativeEditorGraphAdapterInput } from "./nativeEditorGraphAdapter";
import { newSimpleTableWidths } from "./simpleTableColumns";
import { changeToToggleHeading, takesInFollowersAsToggleHeading, toggleHeadingType } from "./toggleHeadingModel";
import { textsAfterTurn, turnedTextChange, type TurnReader } from "./turnedBlockText";

/**
 * The page's change of blocks' kinds (NativeEditorGraphAdapter.changeType),
 * where every "전환" ends: a block menu's, a computer's or a phone's, ⌘⌥0–9's
 * and the "/" menu's. Blocks that don't turn (blockTurnRule.ts) stay as they
 * are, whatever asked, and the ids given stand for them still.
 */
export function createBlockTypeChange({ input, graph, commit, blockText, reader, writeTexts, nameNewTabs }: {
  input: NativeEditorGraphAdapterInput;
  /** The page's graph after this adapter's earlier changes. */
  graph(): ContentGraph;
  commit(next: ContentGraph, operations: readonly GraphOperation[], openPageId?: string, database?: { title: string; view?: GraphViewType }): boolean;
  blockText(block: GraphBlock): string;
  reader: TurnReader;
  writeTexts(texts: { id: string; text: string }[]): void;
  nameNewTabs(items: readonly GraphBlock[]): void;
}): NativeEditorGraphAdapter["changeType"] {
  return (requested, type: GraphBlockType, options) => {
    if (!options?.ownTurn && !blocksTurnInto({ graph: graph(), moveContext: input.moveContext }, requested, type)) return requested;
    // What becomes a callout goes inside one and a callout with no text of
    // its own lets its lines go, each staying the block it is:
    // the ids stand for what the change left.
    if (type === "callout") {
      const wrapped = wrapEditorBlocksInCallouts(graph(), requested);
      if (wrapped.ids.length && !commit(wrapped.graph, wrapped.operations)) return requested;
      return wrapped.ids;
    }
    const unwrapped = unwrapEditorCallouts(graph(), requested, blockText);
    if (unwrapped.operations.length) {
      const simple = !["tab", "table", "child_page"].includes(type) && !toggleHeadingType(type);
      if (!simple) {
        if (!commit(unwrapped.graph, unwrapped.operations)) return requested;
      } else {
        const turned = turnedTextChange(unwrapped.graph, changeEditorBlockTypes(unwrapped.graph, unwrapped.turned, type), type, reader);
        if (commit(turned.graph, [...unwrapped.operations, ...turned.operations])) writeTexts(textsAfterTurn(unwrapped.graph, unwrapped.turned, type, reader));
        return unwrapped.ids;
      }
    }
    const blockIds = unwrapped.operations.length ? unwrapped.ids : requested;
    if (type === "tab") {
      // An empty line starts a tab block as "/탭" does; a line with
      // text or blocks under it becomes a tab holding them.
      const only = blockIds.length === 1 ? graph().blocks.find((block) => block.id === blockIds[0]) : undefined;
      if (only && !blockText(only).trim() && !graph().blocks.some((block) => block.parentId === only.id)) {
        const fresh = turnEditorBlockIntoNewTabs(graph(), only.id);
        if (fresh && commit(fresh.graph, fresh.operations)) nameNewTabs(fresh.items);
        return blockIds;
      }
      const result = changeEditorBlocksToTabs(graph(), blockIds);
      if (!commit(result.graph, result.operations)) return blockIds;
      for (const transfer of result.transfers) {
        const label = blockText(transfer.source);
        input.changeText(transfer.item, label);
        input.changeText(transfer.source, "");
      }
      return blockIds;
    }
    if (type === "table") {
      const result = changeEditorBlocksToTables(graph(), blockIds, (id) => newSimpleTableWidths(id, NEW_TABLE_SIZE));
      commit(result.graph, result.operations);
      return blockIds;
    }
    // A heading that becomes a toggle heading takes in what follows it; any
    // other block leaves it where it is (toggleHeadingModel).
    const toggleHeading = blockIds.length === 1 ? toggleHeadingType(type) : null;
    const turned = graph().blocks.find((block) => block.id === blockIds[0]);
    if (toggleHeading && turned && takesInFollowersAsToggleHeading(turned.type)) {
      const result = changeToToggleHeading(graph(), turned.id, toggleHeading);
      if (result) {
        commit(result.graph, result.operations);
        return blockIds;
      }
    }
    const result = turnedTextChange(graph(), changeEditorBlockTypes(graph(), blockIds, type), type, reader, options?.omit);
    const openPageId = type === "child_page" && options?.openPage ? blockIds[0] : undefined;
    // A full-page database is named after its line, as the page is.
    const database = openPageId && options?.database ? {
      title: input.collaborationDocument?.getText(`block:${openPageId}`).toString() ?? "",
      view: options.database.view,
    } : undefined;
    // A sub-page turned back into a line reads as the page's title, an equation as its formula.
    const texts = textsAfterTurn(graph(), blockIds, type, reader, input.moveContext?.pages);
    if (commit(result.graph, result.operations, openPageId, database)) writeTexts(texts);
    return blockIds;
  };
}
