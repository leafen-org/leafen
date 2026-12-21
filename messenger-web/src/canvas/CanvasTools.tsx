// The bar at a canvas's foot that puts things in — its insert menu, emoji,
// files, a checklist, a table, columns —, and the insert menu itself, which
// "/" on an empty line opens too.
import type { Editor } from "@tiptap/core";
import { useEditorState } from "@tiptap/react";
import { useState, type RefObject } from "react";

import { clearOfCard } from "../earlyCard";
import { EmojiPicker } from "../EmojiPicker";
import { GivenPick } from "../GivenPick";
import * as I from "../icons";
import { Catch } from "../Under";
import type { Word, Words } from "../words";
import type { useCanvasFiles } from "./canvasFiles";
import { columns, putBlock, table } from "./insert";
import { InsertMenu, useInserts } from "./InsertMenu";
import { KINDS } from "./TextTools";

// The kinds in the order Slack's "서식 메뉴" has them, each with its mark.
const FORMATS: (Word | null)[] = ["blockCode", "blockBullet", "blockOrdered", "blockChecklist", null, "blockH3", "blockH2", "blockH1", "blockParagraph"];
const MARKS: Partial<Record<Word, typeof I.Plus>> = {
  blockCode: I.CodeBlock, blockBullet: I.BulletList, blockOrdered: I.OrderedList, blockChecklist: I.Checklist,
  blockH3: I.HeadingThree, blockH2: I.HeadingTwo, blockH1: I.HeadingOne, blockParagraph: I.Paragraph,
};

/** Where the insert menu opened, and the place "/" was typed at. */
export type InsertAt = { left: number; top?: number; bottom?: number; from?: number };

export function CanvasTools(props: {
  t: Words;
  editor: Editor;
  id: string;
  names: Record<string, string>;
  files: ReturnType<typeof useCanvasFiles>;
  menu: InsertAt | null;
  onMenu: (menu: InsertAt | null) => void;
  // What was typed after the "/".
  find: string;
  keys: RefObject<((event: KeyboardEvent) => boolean) | null>;
}) {
  const { t, editor, files, menu, onMenu } = props;
  const [emoji, setEmoji] = useState<{ left: number; bottom: number } | null>(null);
  const [layout, setLayout] = useState(false);
  const [kinds, setKinds] = useState(false);
  // What kind of line is written on, none while the caret is in no line of the canvas's.
  const kind = useEditorState({
    editor,
    selector: ({ editor: now }) => (now.isFocused || kinds) && !now.isActive("title") ? (KINDS.find(([, is]) => is(now))?.[0] ?? "blockParagraph") : "",
  });
  const [picking, setPicking] = useState(false);
  const inserts = useInserts({
    image: () => files.choose("image/*", (chosen) => void files.putFiles(chosen)),
    file: () => files.choose("", (chosen) => void files.putFiles(chosen)),
    canvas: () => setPicking(true),
  });
  const bar = (word: Word, Icon: typeof I.Plus, run: (event: { currentTarget: HTMLElement }) => void, expanded?: boolean) => (
    <button type="button" className="m-icon-button" aria-label={t(word)} title={t(word)} aria-expanded={expanded} onMouseDown={(event) => event.preventDefault()} onClick={run}>
      <Icon size={18} />
    </button>
  );
  const over = (button: HTMLElement) => {
    const at = button.getBoundingClientRect();
    return { left: at.left, bottom: window.innerHeight - at.top + 8 };
  };
  const closeMenu = () => {
    onMenu(null);
    if (menu?.from === undefined) return;
    // The "/…" it was opened by goes with it.
    const { $from } = editor.state.selection;
    if ($from.parent.textContent.startsWith("/")) editor.chain().focus().deleteRange({ from: $from.start(), to: $from.end() }).run();
  };
  return (
    <>
      <div className="m-canvas-bar" role="toolbar" aria-label={t("canvasTools")} ref={clearOfCard}>
        {bar("openInsertMenu", I.Plus, (event) => onMenu(menu ? null : over(event.currentTarget)), Boolean(menu && menu.from === undefined))}
        <span className="m-menu-holder">
          <button type="button" className="m-icon-button m-canvas-aa" aria-label={t("openFormatMenu")} title={t("openFormatMenu")} aria-haspopup="menu" aria-expanded={kinds}
            disabled={!kind && !kinds} onMouseDown={(event) => event.preventDefault()} onClick={() => setKinds(!kinds)}>Aa</button>
          {kinds && (
            <>
              <Catch onClose={() => setKinds(false)} keepFocus />
              <div className="m-menu m-canvas-up m-canvas-formats" role="menu" onMouseDown={(event) => event.preventDefault()}>
                {FORMATS.map((word) => {
                  if (word === null) return <div key="line" className="m-menu-line" role="separator" />;
                  const Mark = MARKS[word]!;
                  return (
                    <button key={word} type="button" role="menuitemradio" aria-checked={kind === word} onClick={() => (setKinds(false), KINDS.find(([one]) => one === word)![2](editor))}>
                      <span className="m-menu-check">{kind === word && <I.Check size={14} />}</span>
                      <Mark size={18} />
                      <span>{t(word === "blockCode" ? "codeBlock" : word)}</span>
                    </button>
                  );
                })}
              </div>
            </>
          )}
        </span>
        {bar("emoji", I.Smile, (event) => setEmoji(over(event.currentTarget)))}
        {bar("insertFile", I.Files, () => files.choose("", (chosen) => void files.putFiles(chosen)))}
        {bar("insertChecklist", I.Checklist, () => editor.chain().focus().toggleTaskList().run())}
        {bar("insertTable", I.ListTable, () => putBlock(editor, table(3, 3)))}
        <span className="m-menu-holder">
          {bar("layoutMenu", I.Board, () => setLayout(!layout), layout)}
          {layout && (
            <>
              <div className="m-menu-catch" role="presentation" onClick={() => setLayout(false)} />
              <div className="m-menu m-canvas-up" role="menu">
                {[2, 3].map((count) => (
                  <button key={count} type="button" role="menuitem" onClick={() => (setLayout(false), putBlock(editor, columns(count)))}><span>{t("columnsCount", { count })}</span></button>
                ))}
              </div>
            </>
          )}
        </span>
      </div>
      {menu && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={() => onMenu(null)} />
          <InsertMenu t={t} editor={editor} inserts={inserts} find={props.find} style={{ position: "fixed", ...menu, zIndex: 41 }} keys={props.keys} onDone={closeMenu} />
        </>
      )}
      {emoji && (
        <>
          <Catch onClose={() => setEmoji(null)} />
          <EmojiPicker
            t={t}
            style={{ position: "fixed", ...emoji }}
            onClose={() => setEmoji(null)}
            onPick={(name) => {
              setEmoji(null);
              editor.chain().focus().insertContent({ type: "emoji", attrs: { name } }).run();
            }}
          />
        </>
      )}
      {picking && (
        <GivenPick
          t={t}
          names={props.names}
          except={props.id}
          onClose={() => setPicking(false)}
          onPick={(file) => {
            setPicking(false);
            putBlock(editor, { type: "file", attrs: { file } });
          }}
        />
      )}
    </>
  );
}
