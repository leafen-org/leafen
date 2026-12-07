import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { CreatedTime } from "@/components/CreatedTime";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { blockItemText } from "@/components/editor/blockItemText";
import { focusNativeTiptapBlock } from "@/components/editor/nativeTiptapFocus";
import { ChevronUpDown } from "@/icons/leafen";
import type { NativeComment } from "@/lib/commentService";
import { closedTogglesAroundBlock, openTogglesAroundBlock } from "@/components/editor/foldedBlocks";
import { viewsWaiting } from "@/components/editor/NativeEditorContent";
import { commentBlockElement, commentWordsBlockId } from "./commentBlockElement";
import { authorLabel, commentAuthorFace } from "./commentModel";
import type { useCommentsPanelController } from "./useCommentsPanelController";
import styles from "./MarginDiscussions.module.css";

type CommentsController = ReturnType<typeof useCommentsPanelController>;

/** The margin key of the card standing for the discussions a closed toggle hides. */
export const foldedCardKey = (toggleId: string) => `folded:${toggleId}`;

const CLOSED_TOGGLE = '[data-native-collapsed="true"]';

/**
 * How far over its closed toggle's top the card for the discussions it hides
 * stands, as Notion's (seen 2026-12-02 in Chrome at 1440, two pages in two
 * tabs at different times: 208 by a toggle at 260, 488 by one at 540, on
 * opening the page with the toggle closed and on closing it — its 50px card
 * ending 2px over the toggle).
 */
const FOLDED_RISE = 52;

/** The closed toggles around a block, outermost first. */
function closedTogglesAround(block: Element) {
  const folds: HTMLElement[] = [];
  for (let fold = block.parentElement?.closest<HTMLElement>(CLOSED_TOGGLE); fold;
    fold = fold.parentElement?.closest<HTMLElement>(CLOSED_TOGGLE)) folds.unshift(fold);
  return folds;
}

/** Where the card stands for the discussions a closed toggle (its own box, `toggle`) hides. */
const placeBy = (toggle: HTMLElement, origin: number) => (
  { key: foldedCardKey(toggle.id.slice("block-".length)), top: Math.round(toggle.getBoundingClientRect().top - origin) - FOLDED_RISE }
);

/**
 * Where the card for a hidden block's discussions stands from `origin`, and
 * the toggle it stands for; null for a block drawn. `block`: its element, or
 * its ID when it has none — a closed toggle's lines aren't drawn
 * (closedToggleLines.ts), so the toggles around it are the page's editor's
 * (closedTogglesAroundBlock).
 */
export function foldedCardPlace(block: Element | string, origin: number) {
  if (typeof block === "string") {
    // The first toggle drawn going out from the block: a toggle shut inside another stands in its card.
    const toggle = closedTogglesAroundBlock(block).reverse().map((id) => commentBlockElement(id)).find((fold) => fold?.getClientRects().length);
    return toggle ? placeBy(toggle, origin) : null;
  }
  if (block.getClientRects().length) return null;
  const toggle = closedTogglesAround(block).reverse().find((fold) => fold.getClientRects().length)
    ?.querySelector<HTMLElement>('[id^="block-"]');
  return toggle ? placeBy(toggle, origin) : null;
}

/** The last line drawn before an element's own words in its page, by its block. */
function lineBefore(element: HTMLElement) {
  const own = element.querySelector<HTMLElement>("[data-rt-editable]");
  const fields = [...(element.closest(".ProseMirror") ?? document).querySelectorAll<HTMLElement>("[data-rt-editable]")];
  for (let index = own ? fields.indexOf(own) - 1 : -1; index >= 0; index--) {
    if (fields[index].getClientRects().length) return commentWordsBlockId(fields[index]);
  }
  return null;
}

/** Opens the closed toggles around a block, outermost first, by their own carets; how many there were. */
export function unfoldAround(block: Element) {
  const folds = closedTogglesAround(block);
  for (const fold of folds) fold.querySelector<HTMLButtonElement>('button[aria-expanded="false"][data-leaves-handles]')?.click();
  return folds.length;
}

/**
 * Tells `then` once a block is drawn, looked at each frame for about a
 * second — and on while a page's editor draws its views a part a frame, as
 * a long toggle's lines are as it opens (viewsWaiting) — or that it never was.
 */
export function whenBlockDrawn(blockId: string, then: (drawn: boolean) => void) {
  let frames = 0;
  const wait = () => {
    if (commentBlockElement(blockId)?.getClientRects().length) then(true);
    else if (++frames < 60 || viewsWaiting()) window.requestAnimationFrame(wait);
    else then(false);
  };
  window.requestAnimationFrame(wait);
}

/**
 * Opens the closed toggles around a hidden discussion's block (unfoldAround),
 * and once the block is drawn opens its card (`open`) with the caret at the
 * end of the line before the outermost toggle, as Notion's (seen 2026-12-02
 * in Chrome at 1440, two pages in two tabs, the card pressed on a page just
 * opened, a letter typed after: it went on the end of the line before the
 * toggle, the card's reply field empty).
 */
export function openFolded(thread: NativeComment, open: (thread: NativeComment) => void) {
  if (!thread.blockId) return;
  const block = commentBlockElement(thread.blockId);
  // A block a closed toggle's lines hold isn't drawn: its toggles are the page's editor's.
  const outermost = block ? closedTogglesAround(block)[0] : closedTogglesAroundBlock(thread.blockId).map((id) => commentBlockElement(id))[0];
  if (!block && !outermost) return;
  const before = outermost ? lineBefore(outermost) : null;
  if (block) unfoldAround(block);
  else openTogglesAroundBlock(thread.blockId);
  whenBlockDrawn(thread.blockId, (drawn) => {
    if (!drawn) return;
    open(thread);
    if (before) focusNativeTiptapBlock(before, "end");
  });
}

/**
 * An open card whose toggle closes over its words goes, the toggle's card
 * standing for it (`letGo`): it is asked only as the toggles change, so a
 * card opened as its toggle opens is left open, and only of one that stood
 * beside its words before (`anchors`, where the cards stood). One opened at
 * its address before its words were first found folded stays open while its
 * toggles are opened for it (commentLinks.ts); let go then, it was gone once
 * they drew it.
 */
export function useFoldedOpenCard(folds: ReadonlyMap<string, readonly string[]>, anchors: ReadonlyMap<string, number>,
  openId: string | null, letGo: () => void) {
  const open = useRef(openId); open.current = openId;
  // Where the cards stood before the toggles last changed: this effect runs before the one keeping it.
  const stood = useRef(anchors);
  useEffect(() => {
    const id = open.current;
    if (id && stood.current.has(id) && [...folds.values()].some((ids) => ids.includes(id))) letGo();
  }, [folds, letGo]);
  useEffect(() => { stood.current = anchors; }, [anchors]);
}

/**
 * The one resting card beside a closed toggle for the discussions its shut
 * lines hide, as Notion's (seen 2026-12-02 in Chrome at 1440, two pages in
 * two tabs): the faces of who wrote in them, how many comments they hold,
 * replies too ("댓글 3개" for two discussions and a reply), and when the
 * last came — under the pointer "⇕ 펼치기" in its place, the card's ground
 * darker, the card staying where it is. Pressed, it opens the toggle and the
 * first of them (openFolded), its block washed as chosen as a card pressed
 * open does.
 */
export function FoldedDiscussionsCard({ threads, controller, userId, onOpen }: {
  threads: readonly NativeComment[];
  controller: CommentsController;
  userId: string;
  onOpen: () => void;
}) {
  const { t } = useTranslation("commentsPanel");
  const comments = threads.flatMap((thread) => [thread, ...(controller.repliesByParent.get(thread.id) ?? [])]);
  const writers = [...new Map(comments.map((comment) => [comment.authorId, comment])).values()];
  const last = comments.reduce<NativeComment | undefined>((latest, comment) =>
    !latest || (comment.createdAt ?? "") > (latest.createdAt ?? "") ? comment : latest, undefined);
  return (
    <button type="button" className={styles.folded} onClick={onOpen} data-margin-folded>
      <span className={styles.foldedFaces}>
        {writers.map((comment) => <PersonAvatar key={comment.authorId} className={styles.avatar} size={24}
          name={authorLabel(comment, userId, controller.actorProfiles)} {...commentAuthorFace(comment, controller.actorProfiles)} />)}
      </span>
      <span className={styles.foldedCount}>{blockItemText("comments.count", { count: comments.length })}</span>
      <CreatedTime className={styles.foldedTime} value={last?.createdAt} />
      <span className={styles.foldedUnfold}><ChevronUpDown size="micro" aria-hidden="true" />{t("margin.unfold")}</span>
    </button>
  );
}
