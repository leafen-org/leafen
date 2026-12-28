// The box a number is typed in, the same in every service. What is typed stays
// as it is typed until the box is left: written anew at each key from the
// number read so far, "0.05" lost its zeros and kept 5, and a box emptied to
// type 30 kept the 1 put in its place and said 130. What it says so far is
// handed on at each key, null where that is no number the box takes — empty,
// "0.", a minus, one out of its bounds — so that whoever keeps it keeps
// nothing meanwhile. Left with one, the box says it is wrong and keeps what was
// typed; left with a number, it writes that anew.
import { useLayoutEffect, useRef, useState, type InputHTMLAttributes, type KeyboardEvent } from "react";
import { imeComposing } from "./fieldKeyBoundary";
import { readNumber, writeNumber } from "./typedNumber";

export type NumberBoxProps = Omit<InputHTMLAttributes<HTMLInputElement>, "value" | "defaultValue" | "onChange" | "type" | "inputMode" | "min" | "max" | "step"> & {
  /** The number kept, null for none. */
  value: number | null;
  /** What is typed says this now; null where it is no number the box takes, which `text` tells from an empty box. */
  onNumber: (number: number | null, text: string) => void;
  /** The language of the screen, whose decimal mark it writes with. */
  language: string;
  least?: number;
  most?: number;
  /** Takes whole numbers alone. */
  whole?: boolean;
  /** May be left empty, which keeps none. */
  optional?: boolean;
  /** What was typed and is kept as it is, though it says no number: shown while there is none. */
  words?: string;
  /** Whether such words may be left, for whoever keeps and reads them. */
  takes?: (words: string) => boolean;
};

export function NumberBox({ value, onNumber, language, least = -Infinity, most = Infinity, whole = false, optional = false, words = "", takes, onBlur, onKeyDown, ...rest }: NumberBoxProps) {
  // The text as typed, null once what is kept is written.
  const [typed, setTyped] = useState<string | null>(null);
  const [left, setLeft] = useState(false);
  const box = useRef<HTMLInputElement>(null);
  const read = (text: string): number | null => {
    const number = readNumber(text, language, whole);
    return number !== null && number >= least && number <= most ? number : null;
  };
  // What is kept changed by other hands — cancelled, another chosen beside it: that is what the box says.
  useLayoutEffect(() => {
    if (box.current !== document.activeElement) setTyped(null);
  }, [value, rest.disabled]);
  // What it takes changed beside it, as a unit does: what was typed and couldn't be read is read anew.
  const bounds = useRef(`${least} ${most} ${whole}`);
  useLayoutEffect(() => {
    if (bounds.current === `${least} ${most} ${whole}`) return;
    bounds.current = `${least} ${most} ${whole}`;
    if (typed === null || box.current === document.activeElement) return;
    const number = read(typed);
    if (number !== null) setTyped(null);
    onNumber(number, typed);
  });
  const say = (text: string) => {
    setLeft(false);
    setTyped(text);
    onNumber(read(text), text);
  };
  const step = (event: KeyboardEvent, by: 1 | -1) => {
    event.preventDefault();
    const from = typed === null ? value : read(typed);
    const next = Math.min(most, Math.max(least, (from ?? 0) + by));
    if (next !== from) say(writeNumber(Number(next.toFixed(10)), language));
  };
  const fits = (text: string) => read(text) !== null || (optional && !text.trim()) || takes?.(text) === true;
  const shown = typed ?? (value === null || Number.isNaN(value) ? words : writeNumber(value, language));
  const wrong = typed !== null ? left : words !== "" && value === null && !fits(words);
  return (
    <input
      autoComplete="off"
      {...rest}
      ref={box}
      type="text"
      inputMode={whole ? "numeric" : "decimal"}
      role="spinbutton"
      aria-valuemin={Number.isFinite(least) ? least : undefined}
      aria-valuemax={Number.isFinite(most) ? most : undefined}
      aria-valuenow={(typed === null ? value : read(typed)) ?? undefined}
      aria-invalid={wrong || rest["aria-invalid"] || undefined}
      value={shown}
      onChange={(event) => say(event.target.value)}
      onBlur={(event) => {
        if (typed !== null && fits(typed)) setTyped(null);
        else setLeft(true);
        onBlur?.(event);
      }}
      onKeyDown={(event) => {
        if (!imeComposing(event) && !event.altKey && !event.ctrlKey && !event.metaKey && (event.key === "ArrowUp" || event.key === "ArrowDown")) step(event, event.key === "ArrowUp" ? 1 : -1);
        onKeyDown?.(event);
      }}
    />
  );
}
