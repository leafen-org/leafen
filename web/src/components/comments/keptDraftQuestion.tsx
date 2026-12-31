import { confirmActions } from "@/components/ConfirmActionDialog";
import { i18next } from "@/i18n";
import { CommentIcon } from "@/icons/leafen";
import type { NewCommentPlace } from "./commentDraftsKept";
import styles from "./KeptDraftQuestion.module.css";

/** What a comment is started on: a block, and which of its words. */
type Place = Pick<NewCommentPlace, "initialQuoteStart" | "initialQuoteEnd"> & { blockId?: string | null };
/** A new comment's draft put away with words in it: going back to it, or deleting it; `at`, one on a block. */
export type KeptCommentDraft = { back(): void; drop(): void; at?: Place };

const samePlace = (one: Place, other: Place) => Boolean(one.blockId) && one.blockId === other.blockId
  && one.initialQuoteStart === other.initialQuoteStart && one.initialQuoteEnd === other.initialQuoteEnd;

// Starting any new comment asks about one draft first, wherever it was written
// — a page's text, a database's value or words of it —: the last told of, and
// as that goes the one told of before it, as a page's under a peek.
const drafts = new Map<string, KeptCommentDraft>();
const keptNow = () => [...drafts.values()].at(-1) ?? null;

/** Keeps `owner`'s draft as the one a new comment asks about; null lets it go. */
export function keepCommentDraft(owner: string, draft: KeptCommentDraft | null) {
  drafts.delete(owner);
  if (draft) drafts.set(owner, draft);
}

/**
 * Starts a new comment, or, with a draft kept, asks first: "back" takes the
 * draft up again and "delete" deletes it, and either way nothing new opens;
 * Escape asks nothing more. Started where the draft is, it is the draft.
 */
export function startNewComment(start: () => void, at?: Place) {
  const asked = keptNow();
  if (!asked) { start(); return; }
  if (at && asked.at && samePlace(at, asked.at)) { asked.back(); return; }
  void askAboutKeptDraft().then((answer) => {
    if (keptNow() !== asked) return;
    if (answer === "back") asked.back();
    if (answer === "delete") asked.drop();
  });
}

/**
 * The question when a new comment is started while a draft is kept:
 * its comment
 * mark with a yellow dot, "댓글 초안 작성을 완료하시겠습니까?", what starting
 * another does, a blue "초안으로 돌아가기" over a red-outlined "삭제".
 */
function askAboutKeptDraft() {
  return confirmActions({
    message: i18next.t("commentsPanel:draft.unfinished"),
    detail: i18next.t("commentsPanel:draft.unfinishedDetail"),
    icon: <span className={styles.draftMark}><CommentIcon style={{ width: 32, height: 32 }} /><span className={styles.draftDot} /></span>,
    accent: true,
    cancelLabel: null,
    actions: [
      { value: "back", label: i18next.t("commentsPanel:draft.back") },
      { value: "delete", label: i18next.t("common:actions.delete"), danger: true },
    ],
  });
}
