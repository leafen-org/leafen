// The box that stands under the cells Data › Split text to columns parted: which separator they were parted at, to choose
// another, or write one — the words are parted again from what they were as it is chosen or written — and how many cells
// that had something else were covered, with a way back. Shut by Esc or a press anywhere else, what was parted staying so.
import { useEffect, useId, useLayoutEffect, useRef, useState, type KeyboardEvent } from "react";
import { CaretUpDownIcon, CheckIcon } from "@leafen/shared-web/icons";
import { t, type MessageKey } from "../i18n";
import { pressed } from "./keys";
import type { ByLine } from "./useLineBoxes";

/** A separator as it is chosen: found by itself, one of these, or one written. */
type Choice = "auto" | "custom" | string;
const choices: [Choice, MessageKey][] = [
  ["auto", "import.auto"], [",", "split.comma"], [";", "split.semicolon"], [".", "split.period"], [" ", "split.space"], ["\t", "split.tab"], ["custom", "import.custom"],
];
/** The list's height: opened by the sheet's foot it goes up from the button. */
const tall = 270;
/** How long the one being written rests before the words are parted at it. */
const rest = 200;

export function SplitBox({ at, covered, onPart, onUndo, onClose }: {
  at: ByLine;
  /** How many cells that had something else are covered as they are parted now. */
  covered: number;
  /** Parts the words again at a separator: null finds it by itself, "" leaves them whole. */
  onPart: (separator: string | null) => void;
  /** Puts the cells back as they were, the box shut. */
  onUndo: () => void;
  onClose: () => void;
}) {
  const [chosen, setChosen] = useState<Choice>("auto");
  const [open, setOpen] = useState(false);
  /** The line the keys are at while the list is open. */
  const [on, setOn] = useState(0);
  const [written, setWritten] = useState("");
  const [place, setPlace] = useState({ insetInlineStart: at.start, top: at.top });
  const id = useId();
  const box = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const later = useRef(0);
  useEffect(() => () => window.clearTimeout(later.current), []);
  // On the sheet, whatever was chosen: over its foot where the cells reach under it.
  useLayoutEffect(() => {
    const { offsetWidth: width = 0, offsetHeight: height = 0 } = box.current ?? {};
    const foot = (document.querySelector(".office-stage")?.getBoundingClientRect().bottom ?? window.innerHeight) - 48;
    setPlace({ insetInlineStart: Math.max(8, Math.min(at.start, window.innerWidth - width - 8)), top: Math.max(8, Math.min(at.top, foot - height)) });
  }, [at, chosen, covered]);
  useEffect(() => {
    const press = (event: PointerEvent) => void (event.target instanceof Node && !box.current?.contains(event.target) && onClose());
    document.addEventListener("pointerdown", press, true);
    return () => document.removeEventListener("pointerdown", press, true);
  }, [onClose]);

  const show = () => (setOn(choices.findIndex(([choice]) => choice === chosen)), setOpen(true));
  const choose = ([choice]: (typeof choices)[number]) => {
    setOpen(false);
    window.clearTimeout(later.current);
    // Chosen again, it is as it was.
    if (choice === chosen && choice !== "auto") return;
    setChosen(choice);
    // One still to be written parts nothing: what the last one did stays till then.
    if (choice !== "custom") (button.current?.focus({ preventScroll: true }), setWritten(""), onPart(choice === "auto" ? null : choice));
  };
  const write = (separator: string) => {
    setWritten(separator);
    window.clearTimeout(later.current);
    later.current = window.setTimeout(() => onPart(separator), rest);
  };
  const keys = (event: KeyboardEvent) => {
    const done = () => (event.preventDefault(), event.stopPropagation());
    if (event.key === "Escape") return done(), open ? setOpen(false) : onClose();
    // Its own field takes back its letters.
    if (pressed("Mod+Z", event.nativeEvent) && !(event.target instanceof HTMLInputElement)) return done(), onUndo();
    if (event.key === "Tab") {
      const stops = [...(box.current?.querySelectorAll<HTMLElement>("button, input") ?? [])];
      return done(), setOpen(false), stops[(stops.indexOf(document.activeElement as HTMLElement) + (event.shiftKey ? -1 : 1) + stops.length) % stops.length]?.focus();
    }
    if (event.target !== button.current) return;
    const to = { ArrowDown: on + 1, ArrowUp: on - 1, Home: 0, End: choices.length - 1 }[event.key];
    if (to !== undefined) return done(), open ? setOn((to + choices.length) % choices.length) : show();
    if (event.key === "Enter" || event.key === " ") return done(), open ? choose(choices[on]) : show();
  };
  const name = t(choices.find(([choice]) => choice === chosen)![1]);
  return (
    <div className="split-box" role="dialog" aria-label={t("data.split")} ref={box} style={place} onKeyDown={keys}>
      <div className="split-row">
        <span id={`${id}label`}>{t("split.separator")}</span>
        <span className="split-choice">
          <button ref={button} type="button" autoFocus role="combobox" aria-labelledby={`${id}label ${id}chosen`} aria-haspopup="listbox" aria-expanded={open} aria-controls={`${id}list`}
            aria-activedescendant={open ? `${id}${on}` : undefined} onClick={() => (open ? setOpen(false) : show())}>
            <span id={`${id}chosen`}>{name}</span><CaretUpDownIcon size={14} />
          </button>
          {open && (
            <div className={`split-list${place.top + tall > window.innerHeight ? " up" : ""}`} id={`${id}list`} role="listbox" aria-labelledby={`${id}label`}>
              {choices.map((choice, n) => (
                <div key={choice[0]} id={`${id}${n}`} role="option" aria-selected={choice[0] === chosen} className={`${n === on ? "on" : ""}${choice[0] === "custom" ? " parted" : ""}`}
                  onPointerMove={() => setOn(n)} onPointerDown={(event) => event.preventDefault()} onClick={() => choose(choice)}>
                  <span>{choice[0] === chosen && <CheckIcon size={16} />}</span>{t(choice[1])}
                </div>
              ))}
            </div>
          )}
        </span>
        {chosen === "custom" && (
          <input autoFocus value={written} maxLength={64} placeholder={t("import.customSeparator")} aria-label={t("import.customSeparator")} autoComplete="off" spellCheck={false}
            onChange={(event) => write(event.target.value)} />
        )}
      </div>
      {covered > 0 && (
        <p className="split-covered" role="status">{t("split.covered", { count: covered })} <button type="button" onClick={onUndo}>{t("menu.undo")}</button></p>
      )}
    </div>
  );
}
