import { createContext, useContext } from "react";
import type { BlockPickerSnapshot } from "@/components/editor/blockPickerModel";

// What a comment's @ menu offers — dates, the people and the pages, as the
// page body's @ menu does — for
// comments written outside the body's editing, a read-only page's too.
export const CommentMentionContext = createContext<BlockPickerSnapshot | null>(null);

export function useCommentMentionSnapshot() {
  return useContext(CommentMentionContext);
}
