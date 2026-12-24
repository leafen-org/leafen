// The menus that put things in a canvas. "/" on an empty line opens one at the
// caret — what is typed after it narrows it, ↑↓ move, Enter puts in, Esc closes
// —; the bottom bar's + one that stands on the bar.
import type { Editor } from "@tiptap/core";
import { Fragment, useEffect, useLayoutEffect, useRef, useState, type CSSProperties } from "react";

import { FRESH, stepped, type Chosen } from "../chosenRow";
import * as I from "../icons";
import { Submenu, SubmenuRow } from "../Submenu";
import type { Words } from "../words";
import type { Group, Insert } from "./insert";
import "./insertMenus.css";

// Each menu's height where the whole of it doesn't fit.
const TALL = 264;

export function InsertMenu(props: {
  t: Words;
  editor: Editor;
  groups: Group[];
  find: string;
  // The caret's line: the menu under it, over it where there is no room.
  line: { start: number; top: number; bottom: number };
  onDone: () => void;
  keys: { current: ((event: KeyboardEvent) => boolean) | null };
}) {
  const { t, editor, line } = props;
  const wanted = props.find.trim().toLowerCase();
  const named = (one: Insert) => !wanted || t(one.word).toLowerCase().includes(wanted) || one.key.includes(wanted);
  const groups = props.groups.map((group) => ({ ...group, lines: group.lines.filter(named) })).filter((group) => group.lines.length > 0);
  const shown = groups.flatMap((group) => group.lines);
  // Its first line waits for Enter, lit softly; ↓, ↑ or the pointer moved choose one.
  const [chosen, setChosen] = useState<Chosen>(FRESH);
  const { at, lit } = chosen;
  const list = useRef<HTMLDivElement>(null);
  const [place, setPlace] = useState<CSSProperties>({ opacity: 0 });
  useEffect(() => setChosen(FRESH), [wanted]);
  // (A browser may answer the scroll with a promise, which is no clean-up.)
  useEffect(() => void list.current?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: "nearest" }), [at]);
  useLayoutEffect(() => {
    const tall = Math.min(TALL, list.current?.scrollHeight ?? TALL) + 2;
    const insetInlineStart = Math.max(8, line.start - 17);
    setPlace({ insetInlineStart, ...(line.bottom + 5 + tall > window.innerHeight - 8 && line.top > tall ? { bottom: window.innerHeight - line.top + 5 } : { top: line.bottom + 5 }) });
  }, [shown.length]);
  const put = (one: Insert | undefined) => {
    props.onDone();
    one?.run(editor);
  };
  props.keys.current = (event) => {
    if (event.key === "Escape") return props.onDone(), true;
    if (shown.length === 0) return false;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") return setChosen((now) => stepped(now, event.key === "ArrowDown" ? 1 : -1, shown.length)), true;
    if (event.key === "Enter" || event.key === "Tab") return put(shown[at]), true;
    return false;
  };
  useEffect(() => () => void (props.keys.current = null), []);
  if (shown.length === 0) return null;
  return (
    <div className="m-menu m-canvas-insert" role="listbox" style={place} ref={list} aria-label={t("openInsertMenu")}>
      {groups.map((group) => (
        <div key={group.word} role="group" aria-label={group.word ? t(group.word) : undefined}>
          {group.word && <div className="m-canvas-insert-head">{t(group.word)}</div>}
          {group.lines.map((one) => (
            <button
              key={one.key}
              type="button"
              role="option"
              aria-selected={shown[at] === one}
              data-lit={lit && shown[at] === one ? "" : undefined}
              onMouseMove={() => (lit && shown[at] === one) || setChosen({ at: shown.indexOf(one), lit: true })}
              onMouseDown={(event) => event.preventDefault()}
              onClick={() => put(one)}
            >
              <one.Icon size={20} />
              <span>{t(one.word)}</span>
              {shown[at] === one && !lit && <kbd>Enter</kbd>}
            </button>
          ))}
        </div>
      ))}
    </div>
  );
}

/** The + menu of the bar at a canvas's foot, standing on it. */
export function BarMenu(props: { t: Words; editor: Editor; groups: Group[]; place: CSSProperties; onDone: () => void }) {
  const { t, editor } = props;
  const [beside, setBeside] = useState("");
  const line = (one: Insert) => (
    <button key={one.key} type="button" role="menuitem" onClick={() => (props.onDone(), one.run(editor))}>
      <one.Icon size={18} />
      <span>{t(one.word)}</span>
    </button>
  );
  return (
    <div className="m-menu m-canvas-add" role="menu" aria-label={t("openInsertMenu")} style={props.place} onMouseDown={(event) => event.preventDefault()}>
      {props.groups.map((group, part) => (
        <Fragment key={part}>
          {part > 0 && <div className="m-menu-line" role="separator" />}
          {group.lines.map((one) => one.more ? (
            <SubmenuRow key={one.key} open={beside === one.key} onOpen={() => setBeside(one.key)} onClose={() => setBeside("")}
              row={<><one.Icon size={18} /><span>{t(one.word)}</span><I.CaretRight size={12} /></>}>
              <Submenu className="m-canvas-add-more">{one.more.map(line)}</Submenu>
            </SubmenuRow>
          ) : line(one))}
        </Fragment>
      ))}
    </div>
  );
}

export const AddMark = ({ open }: { open: boolean }) => (open ? <I.Close size={18} /> : <I.Plus size={18} />);
