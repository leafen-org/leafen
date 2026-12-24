// A line of text that saves itself a moment after it is typed.
import { useEffect, useRef, useState } from "react";
import { formatNumber, t } from "../../i18n";
import { OutlinedBox } from "../../labels/Picks";

export function SavedText({ label, value, most, required = false, hint, web = false, focus = false, onSave }: {
  label: string; value: string; most: number; required?: boolean; hint?: string; focus?: boolean; onSave: (value: string) => void;
  /** An address on the web, saved once it is whole. */
  web?: boolean;
}) {
  const [text, setText] = useState(value);
  const typed = useRef<string | null>(null);
  const save = useRef(onSave);
  save.current = onSave;
  useEffect(() => {
    if (typed.current === null) setText(value);
  }, [value]);
  const fits = (words: string) => (!required || words.trim() !== "") && (!web || words === "" || /^https?:\/\/\S+\.\S+/.test(words));
  const settle = () => {
    const words = typed.current;
    if (words === null || !fits(words)) return;
    typed.current = null;
    save.current(words);
  };
  useEffect(() => {
    if (typed.current === null) return;
    const wait = window.setTimeout(settle, 600);
    return () => window.clearTimeout(wait);
  }, [text]);
  // What was typed last goes with it, should the page be left first.
  useEffect(() => settle, []);
  const bad = !fits(text);
  return (
    <OutlinedBox label={label} required={required} filled={text !== ""} missing={bad} hint={bad && web ? t("admin.labels.wantsAddress") : hint} count={`${text.length}/${formatNumber(most)}`}>
      <input
        aria-label={label}
        aria-invalid={bad}
        autoFocus={focus}
        maxLength={most}
        value={text}
        onChange={(event) => {
          typed.current = event.target.value;
          setText(event.target.value);
        }}
        onBlur={settle}
      />
    </OutlinedBox>
  );
}
