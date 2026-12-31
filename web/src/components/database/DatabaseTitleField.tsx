import { type RefObject, useEffect, useId, useRef, useState } from "react";
import { chordLetter, primaryModifier } from "@/lib/keyboardShortcuts";
import type { TitleValue } from "@/lib/titleMerge";
import { madeWordsKept } from "@/lib/typedGraphChanges";
import type { TextSpan } from "@/lib/types";
import { useCommentMentionSnapshot } from "@/components/comments/commentMentionContext";
import { RichTextCellEditor, type RichTextCellChange, type RichTextCellHandle } from "./RichTextCellEditor";
import { RichTextCellText } from "./RichTextCellText";
import { cellSpans } from "./richTextCellModel";
import editorStyles from "../editor/editorStyles.generated.module.css";
import { listenForSteppedName } from "../editor/nameRunSteps";
import { requestPageUndo } from "../editor/pageUndo";
import styles from "./DatabaseTitleField.module.css";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { useNameRestsOnWideTouch } from "./restingNameTouch";

/**
 * What a database's name is drawn in, read or written: its own way, at the
 * start of the frame's line (DatabaseTitleField.module.css). A box holding
 * a name read (DatabaseTitleText) takes it.
 */
export const databaseNameReading = Object.freeze({ dir: "auto", className: styles.ownWay });

/**
 * A database's name read, with its formatting where it is the database's
 * own title (its page, its block); lists, links and the window show its text.
 */
export function DatabaseTitleText({ title, spans, fallback }: { title: string; spans?: readonly TextSpan[]; fallback?: string }) {
  const formatted = title ? cellSpans(spans, title) : undefined;
  return formatted ? <RichTextCellText spans={formatted} className={editorStyles.plainMarks} interactive /> : <>{title || fallback}</>;
}

/**
 * A name's formatting for new words written to it from outside it, as a line
 * joined to it and its Undo: the words it keeps keep their formatting, the
 * new ones come plain.
 */
export function respelledName(spans: readonly TextSpan[] | undefined, from: string, to: string): TextSpan[] {
  let same = 0;
  while (same < from.length && same < to.length && from[same] === to[same]) same += 1;
  const kept: TextSpan[] = [];
  let left = cellSpans(spans, from) ? same : 0;
  for (const span of spans ?? []) {
    if (left <= 0) break;
    const text = span.text.slice(0, left);
    kept.push({ ...span, text });
    left -= text.length;
  }
  const written = kept.reduce((sum, span) => sum + span.text.length, 0);
  return to.length > written ? [...kept, { text: to.slice(written) }] : kept;
}

/**
 * A database's name as rich text: ⌘B, ⌘I, ⌘U, ⌘⇧S and ⌘E format the words
 * chosen and ⌘K opens the link box under them — the rich text cell's — but no
 * bar shows over chosen words, and the formatting draws in the name's own
 * look, its links underlined (plainMarks). It wraps, unless its owner's style
 * keeps it on one. It stays one line of text: Enter keeps the caret where it
 * is and line breaks pasted in become spaces. Escape leaves the field,
 * choosing nothing. Its owner takes keys first (`onKeyDown`, as the rich text
 * cell's). "@" opens the mention menu — dates, people and pages — as a page's
 * name does. It reads its own way at the start of the frame's line
 * (databaseNameReading). On a wide touch screen it rests, its words only,
 * until a tap or the caret's coming makes it editable (useNameRestsOnWideTouch).
 */
export function DatabaseTitleField({ value, spans, onTitleChange, onTitleMade, onKeyDown, className, dataAttributes, steps, handleRef, ...rest }: {
  value: string;
  /** The name's formatting, when it has any. */
  spans?: readonly TextSpan[];
  /** The name typed, with its formatting: none is an empty list, the name written plain; and the name it was typed on. */
  onTitleChange(title: string, spans: TextSpan[], typedOn?: TitleValue): void;
  /** The same writing, run for letters an input method still makes in the name: kept on this device alone (madeWordsKept). */
  onTitleMade?(title: string, spans: TextSpan[], typedOn?: TitleValue): void;
  ariaLabel: string;
  className?: string;
  containerClassName?: string;
  placeholder?: string;
  element?: "div" | "h1";
  dataAttributes?: Partial<Record<`data-${string}` | "dir", string>>;
  /** "input" writes each change; "blur" when typing pauses and on leaving. */
  commitOn?: "input" | "blur";
  autoFocus?: boolean;
  pageId?: string;
  /** The page whose title the name is (a full-page database's): shown where it is named at each key, composing too (RichTextCellEditor). */
  names?: string;
  onKeyDown?(event: KeyboardEvent): boolean | undefined;
  onFocus?(): void;
  onFinish?(): void;
  handleRef?: RefObject<RichTextCellHandle | null>;
  /** The page whose ⌘Z its typing is a step of, and whose name it is there (nameRunSteps.ts): ⌘Z in it is the page's. */
  steps?: { pageId: string; target: string };
}) {
  const own = useRef<RichTextCellHandle>(null), field = handleRef ?? own, target = steps?.target;
  // A name a step writes shows though the caret is in the field, which holds off others' till it leaves.
  useEffect(() => target ? listenForSteppedName(target, ({ title, spans: stepped }) => field.current?.set(stepped.length ? stepped : title ? [{ text: title }] : []))
    : undefined, [field, target]);
  const mentions = useCommentMentionSnapshot();
  const [madeKept] = useState(() => madeWordsKept("title"));
  const fieldId = useId();
  useNameRestsOnWideTouch(() => document.querySelector<HTMLElement>(`[data-name-field="${CSS.escape(fieldId)}"]`));
  return (
    <RichTextCellEditor {...rest} handleRef={field} className={`${editorStyles.plainMarks} ${databaseNameReading.className} ${className ?? ""}`} spans={spans} value={value}
      dataAttributes={{ dir: databaseNameReading.dir, ...dataAttributes, "data-name-field": fieldId }}
      mentionSnapshot={mentions} holds="title" typedRules phoneName follows
      onChange={(change) => { madeKept.ended(); onTitleChange(...typedName(change)); }}
      onMade={onTitleMade && ((change) => madeKept.made(change, () => onTitleMade(...typedName(change))))}
      onKeyDown={(event) => {
        const owned = onKeyDown?.(event), letter = chordLetter(event);
        if (owned !== undefined) return owned;
        if (steps && primaryModifier(event) && !event.altKey && (letter === "z" || letter === "y")) {
          requestPageUndo(steps.pageId, event.shiftKey || letter === "y");
          return true;
        }
        // Enter, with ⇧ or ⌘ too, keeps the caret in the name.
        return fieldEnter(event) ? true : undefined;
      }} />
  );
}

// A change of the name as its owners take it: its words, their formatting and the name they were typed on.
const typedName = (change: RichTextCellChange): [string, TextSpan[], TitleValue | undefined] =>
  [change.value, change.spans ?? [], change.typedOn && { title: change.typedOn.value, spans: change.typedOn.spans }];
