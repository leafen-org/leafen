import { useEffect, useRef } from "react";
import { chordLetter, matchesKeyboardShortcut, primaryModifier } from "@/lib/keyboardShortcuts";
import { lineArrowStep } from "@/lib/readingDirection";
import { ownsHeldWords, waitForHeldToRest } from "@/lib/heldInPlace";
import {
  type BodyFocus, consumePageTitleFocus, PAGE_TITLE_FOCUS_EVENT, scrollPastPageOptionsOnPhone, typeHeldTypingIntoTitle,
  whenPageTitleCanTakeFocus,
} from "@/lib/pageTitleFocus";
import type { TextSpan } from "@/lib/types";
import { mergeTitleValues, sameTitle, type TitleValue } from "@/lib/titleMerge";
import { DatabaseTitleField } from "../database/DatabaseTitleField";
import type { RichTextCellHandle } from "../database/RichTextCellEditor";
import { cellSpans } from "../database/richTextCellModel";
import { asPartOfStep, notePageHistoryStep, requestPageUndo } from "../editor/pageUndo";
import { fieldEnter, fieldEscape } from "@/lib/fieldKeyBoundary";

/** A full-page database's name, which its page's title shows, and its writing. */
export type DatabasePageName = {
  spans?: readonly TextSpan[];
  /** `typedOn`: the name it was typed on, as its field says it; what another wrote in it since stays (sourceWordsOver.ts). */
  onChange(title: string, spans: TextSpan[], typedOn?: TitleValue): void;
};

type Named = { title: string; spans: TextSpan[] };
let steps = 0;

/**
 * A full-page database's title: its name as rich text (DatabaseTitleField), with the keys a page's title has there
 * (PageHeader): Escape takes the caret to its start, ⌘Z is
 * the page's, a run of typing one step of it, ⌘⇧R opens
 * the rename popover, ⌘A chooses the name and then the body, and ↓ at its
 * end goes to the database under it. Enter leaves the caret where it is, in
 * the name. A page just made asks for its caret
 * (requestPageTitleFocus).
 */
export function DatabasePageNameField({ pageId, title, name, className, label, untitled, onFocusBody, onRename }: {
  pageId: string;
  title: string;
  name: DatabasePageName;
  className: string;
  label: string;
  untitled: string;
  onFocusBody(focus: BodyFocus): void;
  /** ⌘⇧R: the rename popover, with the name as it stands. */
  onRename(title: string): void;
}) {
  const field = useRef<RichTextCellHandle>(null);
  const latest = useRef({ name, title }); latest.current = { name, title };
  const typed = useRef(title);
  const burst = useRef<{ from: Named; to: Named } | null>(null);
  const shownElement = () => document.querySelector<HTMLElement>(`[data-database-page-name="${CSS.escape(pageId)}"]`);

  useEffect(() => {
    let stop = () => {};
    const take = () => {
      stop();
      stop = whenPageTitleCanTakeFocus(pageId, shownElement, (shown) => {
        // Typed in its empty title's place, a name is written at each key as one typed in it is, and kept so: written only
        // as the title goes, it came after its page's writing had ended (2026-12-28: a new database's Korean name, left by
        // the way back, was lost).
        ownsHeldWords(shown, { names: (words) => typedInPlace.current(words), stay: true });
        if (waitForHeldToRest(() => shown, take, pageId) || !consumePageTitleFocus(pageId)) return;
        field.current?.focusEnd();
        scrollPastPageOptionsOnPhone(shown);
        typeHeldTypingIntoTitle();
      });
    };
    take();
    const asked = (event: Event) => { if ((event as CustomEvent<string>).detail === pageId) take(); };
    window.addEventListener(PAGE_TITLE_FOCUS_EVENT, asked);
    return () => { stop(); window.removeEventListener(PAGE_TITLE_FOCUS_EVENT, asked); };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pageId]);

  // What the name was last written as in this run of typing: a key that
  // leaves it as it is writes nothing. A space typed at its ends is kept.
  const written = useRef<Named | null>(null);
  function write(next: Named, typedOn?: TitleValue) {
    typed.current = next.title;
    const { title: shownTitle, name: { spans: shownSpans } } = latest.current;
    const before = written.current ?? { title: shownTitle, spans: cellSpans(shownSpans, shownTitle) ?? [] };
    const after = { title: next.title, spans: next.spans };
    if (sameTitle(before, after)) return;
    written.current = after;
    // Its run of typing is the step `changed` notes.
    asPartOfStep(() => latest.current.name.onChange(after.title, after.spans, typedOn));
  }

  const shown = (): Named => { const { title: now, name: { spans } } = latest.current; return { title: now, spans: cellSpans(spans, now) ?? [] }; };
  function changed(next: Named, typedOn?: TitleValue) {
    // Words another wrote between two keys are no part of the run before them.
    if (burst.current && !(typedOn && !sameTitle(burst.current.to, typedOn))) { burst.current.to = next; write(next, typedOn); return; }
    const step = { from: typedOn ? { title: typedOn.title, spans: [...typedOn.spans ?? []] } : shown(), to: next };
    burst.current = step;
    notePageHistoryStep(pageId, `database-name:${pageId}:${++steps}`, async (forward) => {
      // What was typed alone is taken back or put again, what another wrote in the name since staying.
      const on = shown(), left = mergeTitleValues(forward ? step.from : step.to, forward ? step.to : step.from, on, true);
      const value = { title: left.title, spans: [...left.spans ?? []] };
      burst.current = null;
      field.current?.set(value.spans.length ? value.spans : value.title ? [{ text: value.title }] : []);
      write(value, on);
      return true;
    });
    write(next, typedOn);
  }

  const typedInPlace = useRef<(words: string) => void>(() => undefined);
  typedInPlace.current = (words) => changed({ title: words, spans: [] });

  function keyDown(event: KeyboardEvent) {
    const plain = !(event.metaKey || event.ctrlKey || event.altKey || event.shiftKey);
    const at = field.current?.range();
    if (fieldEscape(event) && plain) {
      field.current?.caretAt(0);
      return true;
    }
    if (primaryModifier(event) && !event.altKey && ["z", "y"].includes(chordLetter(event))) {
      burst.current = null;
      return requestPageUndo(pageId, event.shiftKey || chordLetter(event) === "y") ? true : undefined;
    }
    if (matchesKeyboardShortcut("renamePage", event)) {
      burst.current = null;
      onRename(typed.current);
      return true;
    }
    // Enter adds no line to a name, and stays in it.
    if (fieldEnter(event)) return true;
    // A full-page database's title has no line to go to. The arrow on at its
    // end goes to it: ← where the name reads from the right (lineArrowStep).
    const on = (event.key === "ArrowLeft" || event.key === "ArrowRight") && lineArrowStep(event.key, event.target as Element, typed.current) > 0;
    if ((event.key === "ArrowDown" || on) && plain && at && at.start === at.length && at.end === at.length) {
      onFocusBody("start");
      return true;
    }
    return undefined;
  }

  return (
    <DatabaseTitleField className={className} value={title} spans={name.spans} placeholder={untitled} ariaLabel={label}
      dataAttributes={{ "data-page-title-editor": "true", "data-database-page-name": pageId }} names={pageId}
      onTitleChange={(next, spans, typedOn) => { typed.current = next; changed({ title: next, spans }, typedOn); }}
      onTitleMade={(next, spans, typedOn) => latest.current.name.onChange(next, spans, typedOn)}
      onFinish={() => { burst.current = null; written.current = null; }}
      onKeyDown={keyDown} handleRef={field} />
  );
}
