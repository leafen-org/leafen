// The bar over chosen words, as Slack's: what kind of line they are, their
// formats, a quote, code, a link, a callout, an emoji and a comment on them.
import type { Editor } from "@tiptap/core";
import { BubbleMenu } from "@tiptap/react/menus";
import { useEditorState } from "@tiptap/react";
import { useState } from "react";

import * as I from "../icons";
import { Catch } from "../Under";
import type { Word, Words } from "../words";
import { sectionAt } from "./useBlockOver";

export const KINDS: [Word, (editor: Editor) => boolean, (editor: Editor) => void][] = [
  ["blockParagraph", (editor) => editor.isActive("paragraph") && !editor.isActive("listItem") && !editor.isActive("taskItem"), (editor) => void editor.chain().focus().clearNodes().run()],
  ["blockH1", (editor) => editor.isActive("heading", { level: 1 }), (editor) => void editor.chain().focus().setHeading({ level: 1 }).run()],
  ["blockH2", (editor) => editor.isActive("heading", { level: 2 }), (editor) => void editor.chain().focus().setHeading({ level: 2 }).run()],
  ["blockH3", (editor) => editor.isActive("heading", { level: 3 }), (editor) => void editor.chain().focus().setHeading({ level: 3 }).run()],
  ["blockChecklist", (editor) => editor.isActive("taskItem"), (editor) => void editor.chain().focus().toggleTaskList().run()],
  ["blockBullet", (editor) => editor.isActive("bulletList"), (editor) => void editor.chain().focus().toggleBulletList().run()],
  ["blockOrdered", (editor) => editor.isActive("orderedList"), (editor) => void editor.chain().focus().toggleOrderedList().run()],
  ["blockCode", (editor) => editor.isActive("codeBlock"), (editor) => void editor.chain().focus().toggleCodeBlock().run()],
];

export function TextTools({ t, editor, onComment, onReact, onVariable }: {
  t: Words; onVariable: (name: string) => void; editor: Editor; onComment: (section: string, quote: string) => void; onReact: (section: string, quote: string, at: DOMRect) => void;
}) {
  const [kinds, setKinds] = useState(false);
  const [link, setLink] = useState<string | null>(null);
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
    }),
  });
  const tool = (word: Word, Icon: typeof I.Bold, pressed: boolean, run: (button: HTMLElement) => void) => (
    <button type="button" className="m-icon-button" aria-label={t(word)} title={t(word)} aria-pressed={pressed} onClick={(event) => run(event.currentTarget)}>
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
    if (whole) editor.chain().focus().extendMarkRange("link").setLink({ href: whole }).run();
    else editor.chain().focus().extendMarkRange("link").unsetLink().run();
    setLink(null);
  };
  return (
    <BubbleMenu
      editor={editor}
      options={{ placement: "top-start", offset: 8 }}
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
            {tool("bold", I.Bold, on.bold, () => editor.chain().focus().toggleBold().run())}
            {tool("italic", I.Italic, on.italic, () => editor.chain().focus().toggleItalic().run())}
            {tool("underline", I.Underline, on.underline, () => editor.chain().focus().toggleUnderline().run())}
            {tool("strike", I.Strike, on.strike, () => editor.chain().focus().toggleStrike().run())}
            <span className="m-composer-sep" />
            {tool("blockQuote", I.Quote, on.quote, () => editor.chain().focus().toggleBlockquote().run())}
            {tool("code", I.Code, on.code, () => editor.chain().focus().toggleCode().run())}
            {tool("link", I.LinkIcon, on.link, () => setLink(String(editor.getAttributes("link").href ?? "")))}
            {tool("variableNew", I.Braces, false, () => onVariable(editor.state.doc.textBetween(editor.state.selection.from, editor.state.selection.to, " ").trim()))}
            {tool("blockCallout", I.Info, on.callout, () => editor.chain().focus().toggleWrap("callout").run())}
            <span className="m-composer-sep" />
            {tool("reactToSection", I.Smile, false, (button) => chosen((section, quote) => onReact(section, quote, button.getBoundingClientRect())))}
            {tool("addComment", I.Thread, false, () => chosen(onComment))}
          </>
        ) : (
          <form className="m-canvas-link" onSubmit={(event) => (event.preventDefault(), save())}>
            <input autoFocus value={link} placeholder="https://" aria-label={t("link")} onChange={(event) => setLink(event.target.value)} onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), setLink(null))} />
            <button type="submit" className="m-green">{t("save")}</button>
          </form>
        )}
      </div>
    </BubbleMenu>
  );
}
