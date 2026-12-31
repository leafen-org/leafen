import { useMemo, useState } from "react";
import type { TextSpan } from "@/lib/types";
import { draftHolds, keptCommentDraftStore } from "./commentDraftsKept";

/**
 * One's own comment being edited. A press outside leaves the edit as it is: the
 * card it is in closed, the page left or loaded again, its words and the files
 * added stand in the comment again till they are saved or let go of
 * (commentDraftsKept.ts). An edit that says the comment's own words keeps nothing.
 */
export function useKeptCommentEdit(userId: string, comment: { id: string }, spans: TextSpan[], canEdit: boolean) {
  const kept = useMemo(() => keptCommentDraftStore(userId, { edit: comment.id }), [comment.id, userId]);
  const [draft, setDraft] = useState<TextSpan[] | null>(() => canEdit && draftHolds(kept) ? (kept.get().length ? kept.get() : spans) : null);
  const [started, setStarted] = useState(false);
  return {
    /** The words in the edit's field; none while it isn't edited. */
    draft,
    files: kept.files,
    /** It was begun here, and takes the caret; one come back leaves it where it is. */
    started,
    start() { setStarted(true); setDraft(spans); },
    change(next: TextSpan[]) {
      setDraft(next);
      kept.set(JSON.stringify(next) === JSON.stringify(spans) ? [] : next);
    },
    end() {
      kept.files.clear();
      kept.set([]);
      setDraft(null);
    },
  };
}
