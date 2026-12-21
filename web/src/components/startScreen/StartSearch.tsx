import { useState, type FocusEventHandler, type KeyboardEvent, type PointerEventHandler, type ReactNode, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { usePhoneToolsRoom } from "@/lib/phoneToolsRoom";
import css from "./StartSearch.module.css";

/**
 * The start screen's search, always in sight in the middle of its foot: it
 * finds an app by a few letters of its name, the hidden ones too, and what it
 * found stands over it (`found`, StartFound.tsx). It comes first in the
 * screen, so the Tab key reaches it before the places, and is laid over the
 * foot's line rather than in it: what is typed moves nothing around it. It
 * holds the focus while the screen rests (useStartField.ts), quietly, and is
 * drawn as in use (`awake`) once pressed, come to by the Tab key or typed in.
 * Its keys are the screen's (`onKeys`). On a phone it is a round field that
 * takes the line's width while it is typed in, over the keyboard.
 */
export function StartSearch({ field, words, onWords, onKeys, awake, lit, list, found, fieldProps }: {
  field: RefObject<HTMLInputElement | null>;
  words: string;
  onWords(words: string): void;
  onKeys(event: KeyboardEvent<HTMLInputElement>): void;
  awake: boolean;
  /** The id of what its keys have lit: a line of what was found, or a place of the screen; "" for none. */
  lit: string;
  /** The id of what was found, while it shows. */
  list: string;
  found: ReactNode;
  fieldProps: { onFocus: FocusEventHandler; onBlur: FocusEventHandler; onPointerDown: PointerEventHandler };
}) {
  const { t } = useTranslation("desktopLanding");
  const [box, setBox] = useState<HTMLElement | null>(null);
  usePhoneToolsRoom(box);
  const { onPointerDown, ...focusProps } = fieldProps;
  return (
    <div ref={setBox} className={css.place} data-typed={words ? "" : undefined}>
      {found}
      <label className={css.search} data-awake={awake ? "" : undefined} onPointerDown={onPointerDown}>
        <svg width="15" height="15" viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="6.5" /><path d="M16 16l4.5 4.5" /></svg>
        <input ref={field} type="search" value={words} placeholder={t("start.search")} aria-label={t("start.search")} autoComplete="off" spellCheck={false}
          role="combobox" aria-autocomplete="list" aria-expanded={Boolean(list)} aria-controls={list || undefined} aria-activedescendant={lit || undefined}
          onChange={(event) => onWords(event.target.value)} onKeyDown={onKeys} {...focusProps} data-start-search="" />
      </label>
    </div>
  );
}
