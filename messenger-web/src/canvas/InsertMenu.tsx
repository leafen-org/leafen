// The insert menu: opened by "/" on an empty line (what is typed after it
// narrows it) or by the bottom bar's +. ↑↓ move, Enter puts in, Esc closes.
import type { Editor } from "@tiptap/core";
import { useEffect, useRef, useState, type CSSProperties } from "react";

import * as I from "../icons";
import type { Words } from "../words";
import { INSERTS, type Insert } from "./insert";

export function useInserts(media: { image: () => void; file: () => void; canvas: () => void }): Insert[] {
  return [
    { key: "canvas", word: "canvas", group: "basics", Icon: I.Canvas, run: media.canvas },
    ...INSERTS,
    { key: "image", word: "image", group: "media", Icon: I.Files, run: media.image },
    { key: "file", word: "fileWord", group: "media", Icon: I.Files, run: media.file },
  ];
}

export function InsertMenu(props: {
  t: Words;
  editor: Editor;
  inserts: Insert[];
  find: string;
  style: CSSProperties;
  onDone: () => void;
  keys: { current: ((event: KeyboardEvent) => boolean) | null };
}) {
  const { t, editor } = props;
  const wanted = props.find.trim().toLowerCase();
  const shown = props.inserts.filter((one) => !wanted || t(one.word).toLowerCase().includes(wanted) || one.key.includes(wanted));
  const [at, setAt] = useState(0);
  const list = useRef<HTMLDivElement>(null);
  useEffect(() => setAt(0), [wanted]);
  // (A browser may answer the scroll with a promise, which is no clean-up.)
  useEffect(() => void list.current?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: "nearest" }), [at]);
  const put = (one: Insert | undefined) => {
    props.onDone();
    one?.run(editor);
  };
  props.keys.current = (event) => {
    if (event.key === "Escape") return props.onDone(), true;
    if (shown.length === 0) return false;
    if (event.key === "ArrowDown") return setAt((now) => (now + 1) % shown.length), true;
    if (event.key === "ArrowUp") return setAt((now) => (now + shown.length - 1) % shown.length), true;
    if (event.key === "Enter" || event.key === "Tab") return put(shown[at]), true;
    return false;
  };
  useEffect(() => () => void (props.keys.current = null), []);
  if (shown.length === 0) return null;
  return (
    <div className="m-menu m-canvas-insert" role="listbox" style={props.style} ref={list} aria-label={t("openInsertMenu")}>
      {(["basics", "media"] as const).map((group) => {
        const some = shown.filter((one) => one.group === group);
        return some.length === 0 ? null : (
          <div key={group} role="group" aria-label={t(group === "basics" ? "insertBasics" : "media")}>
            <div className="m-menu-group">{t(group === "basics" ? "insertBasics" : "media")}</div>
            {some.map((one) => (
              <button
                key={one.key}
                type="button"
                role="option"
                aria-selected={shown[at] === one}
                onMouseEnter={() => setAt(shown.indexOf(one))}
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => put(one)}
              >
                <one.Icon size={16} />
                <span>{t(one.word)}</span>
              </button>
            ))}
          </div>
        );
      })}
    </div>
  );
}
