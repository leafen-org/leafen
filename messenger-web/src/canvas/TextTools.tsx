// The bar over chosen words: what kind of line they are, their formats, a
// quote, code, a link, a callout, an emoji and a comment on them.
import type { Editor } from "@tiptap/core";
import { BubbleMenu } from "@tiptap/react/menus";
import { useEditorState } from "@tiptap/react";
import { useEffect, useRef, useState } from "react";

import * as I from "../icons";
import { Catch } from "../Under";
import type { Word, Words } from "../words";
import { holdNames, inCode } from "./codeNames";
import { sectionAt } from "./useBlockOver";

export const KINDS: [Word, (editor: Editor) => boolean, (editor: Editor) => void][] = [
  ["blockParagraph", (editor) => editor.isActive("paragraph") && !editor.isActive("listItem") && !editor.isActive("taskItem") && !inCode(editor.state),
    (editor) => void (inCode(editor.state) ? editor.chain().focus().toggleCodeBlock() : editor.chain().focus().clearNodes()).run()],
  ["blockH1", (editor) => editor.isActive("heading", { level: 1 }), (editor) => void editor.chain().focus().setHeading({ level: 1 }).run()],
  ["blockH2", (editor) => editor.isActive("heading", { level: 2 }), (editor) => void editor.chain().focus().setHeading({ level: 2 }).run()],
  ["blockH3", (editor) => editor.isActive("heading", { level: 3 }), (editor) => void editor.chain().focus().setHeading({ level: 3 }).run()],
  ["blockChecklist", (editor) => editor.isActive("taskItem"), (editor) => void editor.chain().focus().toggleTaskList().run()],
  ["blockBullet", (editor) => editor.isActive("bulletList"), (editor) => void editor.chain().focus().toggleBulletList().run()],
  ["blockOrdered", (editor) => editor.isActive("orderedList"), (editor) => void editor.chain().focus().toggleOrderedList().run()],
  ["blockCode", (editor) => inCode(editor.state), (editor) => void editor.chain().focus().toggleCodeBlock().run()],
];

// The bar stands over the words, the box a link's address is written in under them.
const BAR = { placement: "top-start", offset: 8 } as const;
const BOX = { placement: "bottom", offset: 8 } as const;
const TOOLS = "canvasTextTools";
// The words a link is being put on look it already (canvas.css).
const LINKING = "m-linking";

export function TextTools({ t, editor, linking, onComment, onReact, onVariable }: {
  // A turn each time the link's key is pressed: its address asked for on the words chosen, the link the caret is in whole.
  t: Words; linking: number; onVariable: (name: string) => void; editor: Editor; onComment: (section: string, quote: string) => void; onReact: (section: string, quote: string, at: DOMRect) => void;
}) {
  const [kinds, setKinds] = useState(false);
  const [link, setLink] = useState<string | null>(null);
  // The bar comes a moment after the words are chosen, and what is hidden takes no focus: the address's field has it once the bar is there.
  const field = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (link === null) return;
    const { from, to } = editor.state.selection;
    const [start, end] = [editor.view.domAtPos(from), editor.view.domAtPos(to)];
    const words = new Range();
    words.setStart(start.node, start.offset);
    words.setEnd(end.node, end.offset);
    CSS.highlights?.set(LINKING, new Highlight(words));
    let turn = 0;
    let left = 60;
    const take = () => {
      field.current?.focus();
      if (document.activeElement !== field.current && left-- > 0) turn = requestAnimationFrame(take);
    };
    take();
    return () => (cancelAnimationFrame(turn), void CSS.highlights?.delete(LINKING));
  }, [link === null]);
  useEffect(() => {
    if (!linking) return;
    editor.commands.extendMarkRange("link");
    setLink(String(editor.getAttributes("link").href ?? ""));
  }, [linking]);
  // Turned from the one to the other, it is placed anew.
  useEffect(() => void editor.view.dispatch(editor.state.tr.setMeta(TOOLS, "updatePosition")), [link === null]);
  const on = useEditorState({
    editor,
    selector: ({ editor: now }) => ({
      kind: KINDS.find(([, is]) => is(now))?.[0] ?? "blockParagraph",
      bold: now.isActive("bold"),
      italic: now.isActive("italic"),
      underline: now.isActive("underline"),
      strike: now.isActive("strike"),
      quote: now.isActive("blockquote"),
      code: now.isActive("code"),
      link: now.isActive("link"),
      callout: now.isActive("callout"),
      inCode: inCode(now.state),
    }),
  });
  const tool = (word: Word, Icon: typeof I.Bold, pressed: boolean, run: (button: HTMLElement) => void, off?: boolean) => (
    <button type="button" className="m-icon-button" aria-label={t(word)} title={t(word)} aria-pressed={pressed} disabled={off} onClick={(event) => run(event.currentTarget)}>
      <Icon size={16} />
    </button>
  );
  // On the words chosen, or as many of them as the block they begin in has.
  const chosen = (say: (section: string, quote: string) => void) => {
    const { doc, selection } = editor.state;
    const section = sectionAt(doc, selection.from);
    const id = String(section?.node.attrs.id ?? "");
    if (!section || !id) return;
    say(id, doc.textBetween(selection.from, Math.min(selection.to, section.at + section.node.nodeSize - 1), " ").trim());
    editor.commands.setTextSelection(selection.to);
  };
  const save = () => {
    const address = (link ?? "").trim();
    const whole = address && !/^[a-z]+:/i.test(address) ? `https://${address}` : address;
    // In code too, by its key alone: the bar has it for no code.
    if (whole) editor.chain().focus().command(({ tr }) => (holdNames(tr, tr.selection.$from.before(), editor.state), true)).extendMarkRange("link").setLink({ href: whole }).run();
    else editor.chain().focus().extendMarkRange("link").unsetLink().run();
    // What is typed next goes on after those words, and isn't of the link.
    editor.chain().setTextSelection(editor.state.selection.to).unsetMark("link").run();
    setLink(null);
  };
  // Back to the bar, the words chosen as they were.
  const leave = () => (setLink(null), void editor.commands.focus());
  return (
    <BubbleMenu
      editor={editor}
      pluginKey={TOOLS}
      options={link === null ? BAR : BOX}
      shouldShow={({ editor: now, from, to }) => now.isEditable && from !== to && !now.isActive("title") && now.state.doc.textBetween(from, to, " ").trim() !== ""}
    >
      <div className="m-canvas-tools" role="toolbar" aria-label={t("formatting")} onMouseDown={(event) => (event.target as HTMLElement).tagName !== "INPUT" && event.preventDefault()}>
        {link === null ? (
          <>
            <span className="m-menu-holder">
              <button type="button" className="m-canvas-kind" aria-expanded={kinds} onClick={() => setKinds(!kinds)}>{t(on.kind)} <I.Caret size={10} /></button>
              {kinds && <Catch onClose={() => setKinds(false)} />}
              {kinds && (
                <div className="m-menu" role="menu">
                  {KINDS.map(([word, , run]) => (
                    <button key={word} type="button" role="menuitemradio" aria-checked={on.kind === word} onClick={() => (setKinds(false), run(editor))}><span>{t(word)}</span></button>
                  ))}
                </div>
              )}
            </span>
            <span className="m-composer-sep" />
            {tool("bold", I.Bold, on.bold, () => editor.chain().focus().toggleBold().run(), on.inCode)}
            {tool("italic", I.Italic, on.italic, () => editor.chain().focus().toggleItalic().run(), on.inCode)}
            {tool("underline", I.Underline, on.underline, () => editor.chain().focus().toggleUnderline().run(), on.inCode)}
            {tool("strike", I.Strike, on.strike, () => editor.chain().focus().toggleStrike().run(), on.inCode)}
            <span className="m-composer-sep" />
            {tool("blockQuote", I.Quote, on.quote, () => editor.chain().focus().toggleBlockquote().run())}
            {tool("code", I.Code, on.code, () => editor.chain().focus().toggleCode().run(), on.inCode)}
            {tool("link", I.LinkIcon, on.link, () => setLink(String(editor.getAttributes("link").href ?? "")), on.inCode)}
            {tool("variableNew", I.Braces, false, () => onVariable(editor.state.doc.textBetween(editor.state.selection.from, editor.state.selection.to, " ").trim()), on.inCode)}
            {tool("blockCallout", I.Info, on.callout, () => editor.chain().focus().toggleWrap("callout").run(), on.inCode)}
            <span className="m-composer-sep" />
            {tool("reactToSection", I.Smile, false, (button) => chosen((section, quote) => onReact(section, quote, button.getBoundingClientRect())))}
            {tool("addComment", I.Thread, false, () => chosen(onComment))}
          </>
        ) : (
          <form className="m-canvas-link" onSubmit={(event) => (event.preventDefault(), save())}>
            <input
              ref={field}
              value={link}
              placeholder="https://"
              aria-label={t("link")}
              onChange={(event) => setLink(event.target.value)}
              onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), leave())}
            />
            <button type="submit" className="m-icon-button" aria-label={t("save")} title={t("save")}><I.Check size={18} /></button>
            <button type="button" className="m-icon-button" aria-label={t("cancel")} title={t("cancel")} onClick={leave}><I.Close size={18} /></button>
          </form>
        )}
      </div>
    </BubbleMenu>
  );
}
