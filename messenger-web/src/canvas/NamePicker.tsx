// "@" and some letters in a canvas list the workspace's people, "#" its
// channels, under the caret: ↑↓ move, Enter or Tab put one in, Esc closes. A
// name is written whole, its spaces too, and called on as in the box messages
// are written in (peopleNames.ts); the list closes once it calls on nobody.
import type { Editor } from "@tiptap/core";
import { useContext, useEffect, useState } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";

import { MarkOf } from "../channelMark";
import { Avatar } from "../ui";
import { PeopleContext } from "../usePeople";
import type { Words } from "../words";
import { holdNames, isCode } from "./codeNames";
import { callsOn, personCalled } from "../peopleNames";

type Asked = { mark: "@" | "#"; typed: string; from: number; to: number; start: number; top: number };
type Found = { id: string; name: string };

/** What is being typed before the caret: a name after "@" or "#". */
function askedAt(editor: Editor): Asked | null {
  const { $from, empty } = editor.state.selection;
  if (!empty || !editor.isFocused || editor.view.composing || $from.parent.type.name === "title") return null;
  const before = $from.parent.textBetween(0, $from.parentOffset, undefined, (leaf) => (leaf.type.name === "hardBreak" ? "\n" : "￼"));
  const match = /(?:^|\s)(?:(@)((?:[^\s@￼][^@\n￼]{0,60})?)|(#)([^\s@#￼]{0,30}))$/.exec(before);
  if (!match) return null;
  const mark = match[1] ? "@" : "#", typed = match[2] ?? match[4] ?? "";
  const from = $from.pos - typed.length - 1;
  const at = editor.view.coordsAtPos(from);
  return { mark, typed: typed.toLowerCase(), from, to: $from.pos, start: sidesOf(at).start, top: at.bottom + 6 };
}

export function NamePicker(props: { t: Words; editor: Editor; channels: Found[]; keys: { current: ((event: KeyboardEvent) => boolean) | null } }) {
  const { t, editor, keys } = props;
  const { users } = useContext(PeopleContext);
  const [asked, setAsked] = useState<Asked | null>(null);
  const [marked, setMarked] = useState(0);
  // Where the list was closed by Esc: it stays so until another is asked.
  const [shut, setShut] = useState(-1);
  useEffect(() => {
    const look = () => setAsked(askedAt(editor));
    const away = () => setAsked(null);
    editor.on("update", look);
    editor.on("selectionUpdate", look);
    editor.on("blur", away);
    return () => {
      editor.off("update", look);
      editor.off("selectionUpdate", look);
      editor.off("blur", away);
    };
  }, [editor]);
  useEffect(() => setMarked(0), [asked?.typed, asked?.mark]);
  const everyone: Found[] = asked?.mark === "#" ? props.channels : Object.values(users).filter((one) => !one.deleted && !one.is_bot).map((one) => ({ id: one.id,
    name: one.name || one.real_name || one.id }));
  // Those called on whole before those called on but for a letter.
  const called = (one: Found) => (asked!.mark === "#" ? callsOn([one.name], asked!.typed) : personCalled(one, asked!.typed));
  const found = !asked || asked.from === shut ? [] : ([0, 1] as const).flatMap((near) => everyone.filter((one) => called(one) === near)).slice(0, 8);
  const take = (one: Found) => {
    if (!asked) return;
    const node = asked.mark === "#" ? { type: "channel", attrs: { channel: one.id } } : { type: "mention", attrs: { user: one.id } };
    // In code it stands as it is put; elsewhere the next word goes on after it.
    const code = isCode(editor.state.doc.resolve(asked.from).parent);
    editor.chain().focus().command(({ tr }) => (holdNames(tr, tr.doc.resolve(asked.from).before(), editor.state), true))
      .insertContentAt({ from: asked.from, to: asked.to }, code ? [node] : [node, { type: "text", text: " " }]).run();
  };
  keys.current = found.length === 0 ? null : (event) => {
    if (event.key === "ArrowDown" || event.key === "ArrowUp") setMarked((now) => (now + (event.key === "ArrowDown" ? 1 : -1) + found.length) % found.length);
    else if (event.key === "Enter" || event.key === "Tab") take(found[Math.min(marked, found.length - 1)]!);
    else if (event.key === "Escape") setShut(asked!.from);
    else return false;
    return true;
  };
  if (found.length === 0) return null;
  return (
    <div className="m-menu m-canvas-names" role="listbox" aria-label={t("mention")} style={{ insetInlineStart: asked!.start, top: Math.min(asked!.top, window.innerHeight - 36 * found.length - 24) }}>
      {found.map((one, at) => (
        <button key={one.id} type="button" role="option" aria-selected={at === marked} onMouseDown={(event) => (event.preventDefault(), take(one))}>
          {asked!.mark === "#" ? <MarkOf id={one.id} size={16} /> : <Avatar name={one.name} size={20} id={one.id} />} <span>{one.name}</span>
        </button>
      ))}
    </div>
  );
}
