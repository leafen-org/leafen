import type { Dispatch, SetStateAction } from "react";
import type { ContentGraph, GraphBlock, GraphOperation } from "@/contentGraph";

/**
 * The database writer's trash of an inline database on a page its lock
 * holds (components/editor/heldDatabaseTrash.ts): the block leaves the page
 * as it is pressed, its deletion sent as the editor's would be; one the
 * server refuses comes back as the page is read again.
 */
export function heldDatabaseTrashWriter({ pageId, persistGraphOperations, rereadGraph, setGraph }: {
  pageId: string | null;
  persistGraphOperations(pageId: string, operations: GraphOperation[]): Promise<boolean>;
  rereadGraph?(pageId: string): Promise<boolean>;
  setGraph: Dispatch<SetStateAction<ContentGraph>>;
}) {
  return {
    trashHeldDatabase(block: GraphBlock) {
      if (!pageId) return;
      setGraph((current) => ({ ...current, blocks: current.blocks.filter((item) => item.id !== block.id) }));
      void persistGraphOperations(pageId, [{ kind: "deleteBlock", deletion: { blockId: block.id } }]).then((taken) => {
        if (!taken) void rereadGraph?.(pageId);
      });
    },
  };
}
