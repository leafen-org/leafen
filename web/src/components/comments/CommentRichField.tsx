import { useMemo, type Ref } from "react";
import { fieldEscape } from "@/lib/fieldKeyBoundary";
import type { TextSpan } from "@/lib/types";
import { RichTextCellEditor, type RichTextCellChange, type RichTextCellHandle } from "@/components/database/RichTextCellEditor";
import { commentBoxSends, useDisplayPreferences } from "@/lib/displayPreferences";
import { layerOpenOver, routeOverlayKeyDown } from "@/lib/overlayLayer";
import { phoneScreen } from "@/lib/screenKind";
import { appReadsFromRight, wordsNameDirection } from "@/lib/textDirection";
import { historyPageOf, requestPageUndo } from "@/components/editor/pageUndo";
import { useCommentMentionSnapshot } from "./commentMentionContext";
import { useCommentPage } from "./commentPageContext";
import styles from "../CommentsPanel.module.css";

export type CommentFieldHandle = RichTextCellHandle;

const wordsOf = (change: RichTextCellChange): TextSpan[] => change.spans ?? (change.value ? [{ text: change.value }] : []);

/**
 * A comment's text box: ⌘B, ⌘I, ⌘U, ⌘⇧S and
 * ⌘E mark the text, a selection shows the formatting bar, ⌘K links it, and @
 * mentions a date, a person or a page. Enter sends, or Cmd/Ctrl+Enter when
 * the account makes Enter break the line; Shift+Enter breaks it. An edit
 * saves the same way. On a phone the keyboard's
 * return breaks the line in every one, new, reply or edit, and the box's
 * button sends it. ⌘Z takes back what was typed in it, and once it is empty
 * the page's last step.
 */
export function CommentRichField({
  ariaLabel,
  attach,
  autoFocus,
  className,
  containerClassName,
  dataAttributes,
  handleRef,
  pageId,
  placeholder,
  spans,
  onChange,
  onMade,
  onEscape,
  onFocus,
  onSubmit,
}: {
  ariaLabel: string;
  autoFocus?: boolean;
  className?: string;
  containerClassName?: string;
  dataAttributes?: Record<`data-${string}`, string>;
  handleRef?: Ref<CommentFieldHandle>;
  /**
   * Where files pasted in the box go: the comment's own files. Files that come with
   * words in rich text stay out and the words go in, as on a page's line
   * (pastedFiles): a copy from Word or Excel carries a picture of itself.
   * The box takes the files then. Without it a paste puts in its words.
   */
  attach?: (files: File[]) => void;
  /** The page the comment is on, which the @ menu leaves out of its pages. */
  pageId?: string;
  placeholder?: string;
  spans: readonly TextSpan[];
  onChange: (spans: TextSpan[]) => void;
  /** Its words with letters an input method still makes among them, kept with its draft alone (CommentDraftSource made). */
  onMade?: (spans: TextSpan[]) => void;
  /** Escape, once the @ menu is closed: true when the box took it, false to
   * leave it to what the box sits in. Without it the key passes on. */
  onEscape?: () => boolean;
  onFocus?: () => void;
  onSubmit: () => void;
}) {
  const { enterAddsNewLine } = useDisplayPreferences();
  const mentionSnapshot = useCommentMentionSnapshot();
  // A row's thread is kept on its database's page but is on the row's own (commentPageContext.ts).
  const onPage = useCommentPage() ?? pageId;
  // Marked as a comment's box, whose keys put the page's bar away (typingFade.ts).
  // Under a right-to-left screen its words read their own way while they are
  // written, from the side they start on, as the comment reads once sent
  // (CommentCard's dir="auto"): German typed under Hebrew reads "@Niklas …"
  // from the left, not with its "@" thrown to the far end. Empty, or with no
  // letter yet, it keeps the screen's way, its placeholder and caret where
  // the screen starts.
  const ownWay = appReadsFromRight() && wordsNameDirection(spans.map((span) => span.text).join(""));
  const fieldAttributes = useMemo(() => ({ ...dataAttributes, "data-comment-field": "",
    ...(ownWay ? { dir: "auto" } : {}) }), [dataAttributes, ownWay]);
  return (
    <RichTextCellEditor
      spans={spans}
      value={spans.map((span) => span.text).join("")}
      multiline
      commitOn="input"
      autoFocus={autoFocus}
      // A box not opened to write in has its editor made after the frame it shows in (RichTextCellEditor).
      afterPaint={!autoFocus}
      ariaLabel={ariaLabel}
      className={`${styles.commentField} ${className ?? ""}`}
      containerClassName={`${styles.commentFieldBox} ${containerClassName ?? ""}`}
      placeholder={placeholder}
      pageId={onPage}
      dataAttributes={fieldAttributes}
      mentionSnapshot={mentionSnapshot}
      commentMention
      takesFiles={attach ? (files) => { attach(files); return true; } : undefined}
      toolbarLayout="row"
      handleRef={handleRef}
      onFocus={onFocus}
      onChange={(change) => onChange(wordsOf(change))}
      onMade={onMade && ((change) => onMade(wordsOf(change)))}
      // What was typed in it first; then, empty, what was done before it on the page: the comment just sent from it.
      onStepBeyond={(forward) => Boolean(onPage) && requestPageUndo(historyPageOf(onPage!), forward)}
      onKeyDown={(event) => {
        if (commentBoxSends(event, enterAddsNewLine || phoneScreen())) {
          event.stopPropagation();
          onSubmit();
          return true;
        }
        if (fieldEscape(event)) {
          if (onEscape?.()) {
            event.stopPropagation();
            return true;
          }
          // A picker opened over what the box sits in, the box keeping the
          // caret (a resting margin card's reaction, restingCardReaction.tsx):
          // Escape leaves the box alone and the picker stays.
          if (event.target instanceof Element && layerOpenOver(event.target)) {
            if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
            event.stopPropagation();
            return true;
          }
          // Nothing of the box's own took it: Escape closes what the box sits
          // in — a popover — before the field's editor can cancel the key
          // (2026-10-16: a property's discussion stayed open); a
          // margin card, which Escape leaves open, and a box in no layer leave
          // it to the page.
          routeOverlayKeyDown(event);
          return event.defaultPrevented;
        }
        return undefined;
      }}
    />
  );
}
