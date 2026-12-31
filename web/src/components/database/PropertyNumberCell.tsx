import { useEffect, useRef, useState, useLayoutEffect } from "react";
import { useCellText } from "./cellText";
import { afterNextPaint } from "@/lib/afterPress";
import { holdUntilPageGoes } from "@/lib/typedWrites";
import type { DbProperty } from "@/lib/types";
import { changeNumberDraft, openNumberDraft, putInField } from "./numberDraft";
import { formatNumberForProperty, numberInputText, parseNumberInput } from "./numberFormat";
import { NumberValueDisplay } from "./NumberValueDisplay";
import styles from "./databaseSheet";
import { readOnlyStop, useCellReadOnly } from "./cellReadOnly";
import { showFieldEnd } from "@/lib/fieldEnd";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { useOptionalProductToast } from "@/lib/productToast";
import { valueFieldKeyboard } from "./valueFieldKeyboard";
import { writesCellWords } from "./cellFieldWords";

/**
 * A number's cell, its editor writing the value as it is typed. The typed
 * character shows first; the write, which sorts and counts, goes after the
 * next frame, a newer key's taking its place. What doesn't read as a number
 * ("-", "1e") writes nothing until it does. It opens with the value as its
 * format writes it ("₩1,234,568", "25.6%": numberInputText).
 */
export function PropertyNumberCell({
  prop,
  value,
  autoFocus,
  onCommit,
}: {
  prop: DbProperty;
  value: unknown;
  autoFocus?: boolean;
  onCommit: (v: number | null) => void;
}) {
  const t = useCellText();
  const readOnly = useCellReadOnly();
  const property = { config: (prop.config ?? {}) as Record<string, unknown> };
  const [text, setText] = useState(() => numberInputText(value, property));
  const [editing, setEditing] = useState(!!autoFocus);
  const inputRef = useRef<HTMLInputElement>(null);
  // The number this editor last wrote or its opening text reads as: a key that reads the same writes
  // nothing, so a value the opening text rounds ("₩1,234,568" for 1234567.891) keeps its own until one changes it.
  const written = useRef<number | null | undefined>(parseNumberInput(text, property));
  // The text as its keys leave it, its points those between the thousands it opened with or not (numberDraft.ts).
  const draft = useRef(openNumberDraft(text));
  const pending = useRef<{ text: string; cancel(): void } | null>(null);
  const composing = useRef(false);
  const display = formatNumberForProperty(value, property);
  const toast = useOptionalProductToast();

  // The editor opens over its cell where it is, the table not scrolled to
  // it, the caret in it, showing its end with the caret there
  // (showFieldEnd). Closed, it leaves the focus nowhere, in a center peek
  // too (data-focus-leaves), so the next Escape closes the peek.
  useLayoutEffect(() => {
    if (!editing) return;
    const openField = () => {
      const input = inputRef.current;
      if (!input || document.activeElement === input) return;
      input.focus({ preventScroll: true });
      showFieldEnd(input);
    };
    openField();
    requestAnimationFrame(openField);
  }, [editing]);
  // Its cell gone as it is typed in (its row trashed elsewhere, the page left by a key), the last key is written still.
  const leaving = useRef(() => {});
  leaving.current = () => { if (pending.current) write(pending.current.text); };
  useEffect(() => () => leaving.current(), []);

  function read(words: string) {
    return parseNumberInput(words, property, draft.current.grouped);
  }

  function letPendingGo() {
    pending.current?.cancel();
    pending.current = null;
  }

  function write(next: string) {
    letPendingGo();
    const number = read(next);
    if (number === undefined || number === written.current) return;
    written.current = number;
    onCommit(number);
  }

  // Typed over its value on the chosen cell, its editor closed.
  function writeOver(words: string) {
    written.current = parseNumberInput(numberInputText(value, property), property);
    draft.current = openNumberDraft("");
    write(words);
  }

  function typed(next: string, put?: string | null) {
    draft.current = changeNumberDraft(draft.current, next, put);
    setText(next);
    letPendingGo();
    // Digits an input method still makes wait for it, or for the page or the cell to go.
    if (composing.current) {
      pending.current = { text: next, cancel: holdUntilPageGoes(() => write(next)) };
      return;
    }
    // Typed as the page goes, before that frame, it is written with it.
    const unpainted = afterNextPaint(() => write(next)), going = holdUntilPageGoes(() => write(next));
    pending.current = { text: next, cancel: () => { unpainted(); going(); } };
  }

  // Words with no number in them, left so, empty the cell and say so; what is still being typed waits (write).
  function close() {
    composing.current = false;
    const left = inputRef.current?.value ?? text;
    draft.current = changeNumberDraft(draft.current, left);
    if (read(left) === undefined) {
      letPendingGo();
      toast?.notify(t("propertyCell:notANumber"));
      if (written.current !== null) { written.current = null; onCommit(null); }
    } else write(left);
    setEditing(false);
  }

  if (!editing || readOnly) {
    return (
      <button
        type="button"
        className={styles.numberDisplay}
        data-number=""
        ref={readOnly ? undefined : (shown) => writesCellWords(shown, writeOver)}
        aria-label={t("propertyCell:edit", { name: prop.name })}
        {...readOnlyStop(readOnly)}
        onClick={() => {
          if (readOnly) return;
          const opened = numberInputText(value, property);
          written.current = parseNumberInput(opened, property);
          draft.current = openNumberDraft(opened);
          setText(opened);
          setEditing(true);
        }}
      >
        {display ? <NumberValueDisplay value={value} property={property} /> : <span className={styles.cellEmpty}>&nbsp;</span>}
      </button>
    );
  }

  return (
    <input
      ref={inputRef}
      className={styles.cellInput}
      data-number=""
      data-focus-leaves=""
      type="text"
      {...valueFieldKeyboard("number")}
      aria-label={t("propertyCell:edit", { name: prop.name })}
      value={text}
      onChange={(e) => typed(e.target.value, putInField(e))}
      onCompositionStart={() => { composing.current = true; }}
      onCompositionEnd={(e) => {
        composing.current = false;
        typed(e.currentTarget.value);
      }}
      onBlur={close}
      onKeyDown={(e) => {
        if (imeComposing(e)) return;
        // Escape keeps what was typed, as Enter does: the number editor
        // keeps it when closed.
        if (fieldEnter(e) || e.key === "Escape") {
          e.preventDefault();
          (e.target as HTMLInputElement).blur();
        }
      }}
    />
  );
}
