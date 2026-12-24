// The bar at a canvas's foot that puts things in — its + menu, emoji,
// files, a checklist, a table, columns —, the menu "/" opens on an empty
// line, and the windows what they put in is asked for by.
import type { Editor } from "@tiptap/core";
import { useEditorState } from "@tiptap/react";
import { useCallback, useContext, useRef, useState, type RefObject } from "react";

import { sidesOf } from "@leafen/shared-web/readingSides";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { ClipRecorder } from "../ClipRecorder";
import { clearOfCard } from "../earlyCard";
import { EmojiPicker } from "../EmojiPicker";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import { Catch } from "../Under";
import { PeopleContext } from "../usePeople";
import { WorkflowPick } from "../workflow/WorkflowPick";
import type { Word, Words } from "../words";
import type { useCanvasFiles } from "./canvasFiles";
import { useBlockAsks } from "./blockAsks";
import { barMenu, columns, fillPlace, putBlock, putGiven, slashMenu, table, type Asks } from "./insert";
import { AddMark, BarMenu, InsertMenu } from "./InsertMenu";
import { GivenAttach, GivenShareAsk, unseenIn, type Put } from "./GivenAttach";
import { PersonAsk } from "./PersonAsk";
import { PlaceAsk, PlaceLinkAsk } from "./PlaceholderBlock";
import { placeOf, type PlaceKind } from "./placeholderKinds";
import { SoundAsk } from "./SoundAsk";
import { KINDS } from "./TextTools";

// The kinds in the order "서식 메뉴" has them, each with its mark.
const FORMATS: (Word | null)[] = ["blockCode", "blockBullet", "blockOrdered", "blockChecklist", null, "blockH3", "blockH2", "blockH1", "blockParagraph"];
const MARKS: Partial<Record<Word, typeof I.Plus>> = {
  blockCode: I.CodeBlock, blockBullet: I.BulletList, blockOrdered: I.OrderedList, blockChecklist: I.Checklist,
  blockH3: I.HeadingThree, blockH2: I.HeadingTwo, blockH1: I.HeadingOne, blockParagraph: I.Paragraph,
};

/** Where "/" was typed: its place in the document, and its line on the screen. */
export type InsertAt = { start: number; top: number; bottom: number; from: number };

export function CanvasTools(props: {
  t: Words;
  editor: Editor;
  language: string;
  id: string;
  me: string;
  names: Record<string, string>;
  // The channel it is a canvas of, if any: what is put in is asked to be shown there too.
  channel?: { id: string; name: string };
  files: ReturnType<typeof useCanvasFiles>;
  menu: InsertAt | null;
  onMenu: (menu: InsertAt | null) => void;
  // What was typed after the "/".
  find: string;
  keys: RefObject<((event: KeyboardEvent) => boolean) | null>;
  // Nothing in the canvas yet: it offers a template, and the bar comes with its first words.
  blank: boolean;
}) {
  const { t, editor, files, menu, onMenu } = props;
  const [emoji, setEmoji] = useState<{ insetInlineStart: number; bottom: number } | null>(null);
  const [layout, setLayout] = useState(false);
  const [kinds, setKinds] = useState(false);
  // What kind of line is written on, none while the caret is in no line of the canvas's.
  const kind = useEditorState({
    editor,
    selector: ({ editor: now }) => (now.isFocused || kinds) && !now.isActive("title") ? (KINDS.find(([, is]) => is(now))?.[0] ?? "blockParagraph") : "",
  });
  const { users } = useContext(PeopleContext);
  const [adding, setAdding] = useState<{ insetInlineStart: number; bottom: number } | null>(null);
  // The window open of what is asked for before it is put in; the canvas or list put in to share.
  const [asking, setAsking] = useState<{ what: "canvas" | "video" | "audio" | "workflow" | "list" | "person" | "link"; into: string } | null>(null);
  const [placing, setPlacing] = useState<PlaceKind | null>(null);
  const [sharing, setSharing] = useState<Put | null>(null);
  const foot = useRef<HTMLDivElement>(null);
  // Each asked for by its window, to go into a placeholder (its ID) or, "", in at the caret.
  const asksFor = (into: string) => {
    const ask = (what: NonNullable<typeof asking>["what"]) => () => setAsking({ what, into });
    const choose = (accept: string) => () => files.choose(accept, (chosen) => void files.putFiles(chosen, into), into !== "");
    return { image: choose("image/*"), file: choose(""), canvas: ask("canvas"), video: ask("video"), audio: ask("audio"), workflow: ask("workflow"), list: ask("list"), person: ask("person"), link: ask("link") };
  };
  const putPlace = (kind: PlaceKind, title: string) => putBlock(editor, { type: "placeholder", attrs: { kind, title } });
  const asks: Asks = { ...asksFor(""), place: (kind) => ("titled" in placeOf(kind) ? setPlacing(kind) : putPlace(kind, "")) };
  useBlockAsks(editor, (asked) => {
    if (asked.ask === "fill") asksFor(asked.id)[asked.kind === "profile" ? "person" : asked.kind]();
  });
  const what = asking?.what, into = asking?.into ?? "";
  const shut = () => setAsking(null);
  const standing = useCallback((bar: HTMLDivElement | null) => {
    foot.current = bar;
    return clearOfCard(bar);
  }, []);
  // It stands on the bar, a little out before its start.
  const openBar = () => {
    const at = foot.current?.getBoundingClientRect();
    setAdding(at && !adding ? { insetInlineStart: Math.max(8, sidesOf(at).start - 17), bottom: window.innerHeight - at.top - 3 } : null);
  };
  // One made for it stands there as its card, whatever line it was asked for on.
  const putIn = async (put: Put, made: boolean) => {
    if (into || made) fillPlace(editor, into, { type: "file", attrs: { file: put.id } });
    else putGiven(editor, put.id);
    if (props.channel && (await unseenIn(put, props.channel.id))) setSharing(put);
  };
  const bar = (word: Word, Icon: typeof I.Plus, run: (event: { currentTarget: HTMLElement }) => void, expanded?: boolean) => (
    <button type="button" className="m-icon-button" aria-label={t(word)} title={t(word)} aria-expanded={expanded} onMouseDown={(event) => event.preventDefault()} onClick={run}>
      <Icon size={18} />
    </button>
  );
  const over = (button: HTMLElement) => {
    const at = button.getBoundingClientRect();
    return { insetInlineStart: sidesOf(at).start, bottom: window.innerHeight - at.top + 8 };
  };
  const closeMenu = () => {
    onMenu(null);
    if (!menu) return;
    // The "/…" it was opened by goes with it.
    const { $from } = editor.state.selection;
    if ($from.parent.textContent.startsWith("/")) editor.chain().focus().deleteRange({ from: $from.start(), to: $from.end() }).run();
  };
  return (
    <>
      {!props.blank && <div className="m-canvas-bar" role="toolbar" aria-label={t("canvasTools")} ref={standing}>
        <button type="button" className="m-icon-button" aria-label={t("openInsertMenu")} title={t("openInsertMenu")} aria-haspopup="menu" aria-expanded={Boolean(adding)} onMouseDown={(event) => event.preventDefault()} onClick={openBar}>
          <AddMark open={Boolean(adding)} />
        </button>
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
      </div>}
      {menu && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={() => onMenu(null)} />
          <InsertMenu t={t} editor={editor} groups={slashMenu(asks)} find={props.find} line={menu} keys={props.keys} onDone={closeMenu} />
        </>
      )}
      {adding && (
        <>
          <Catch keepFocus onClose={() => setAdding(null)} />
          <BarMenu t={t} editor={editor} groups={barMenu(asks)} place={adding} onDone={() => setAdding(null)} />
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
      {(what === "canvas" || what === "list") && (
        <GivenAttach t={t} kind={what} language={props.language} names={props.names} me={props.me} except={props.id} onClose={shut}
          onPick={(id, made) => void putIn({ kind: what, id }, made)} />
      )}
      {what === "video" && (
        <ClipRecorder t={t} me={{ name: props.names[props.me] ?? "", photo: users[props.me]?.profile?.image_512 }} onClose={shut} onDone={(file, facts) => void files.putClip(file, facts, into)} />
      )}
      {what === "audio" && <SoundAsk t={t} onClose={shut} onDone={(file, facts) => void files.putClip(file, facts, into)} onFailed={(words) => broadcast({ type: "refused", words })} />}
      {what === "workflow" && (
        <WorkflowPick t={t} title="wfAddTitle" yes="add" onClose={shut} onPick={(one) => fillPlace(editor, into, { type: "bookmark", attrs: { url: `${linkOrigin()}${one.link}` } })} />
      )}
      {what === "person" && <PersonAsk t={t} onClose={shut} onPick={(user) => fillPlace(editor, into, { type: "userCard", attrs: { user } })} />}
      {what === "link" && <PlaceLinkAsk t={t} onClose={shut} onPut={(url) => fillPlace(editor, into, { type: "bookmark", attrs: { url } })} />}
      {placing && <PlaceAsk t={t} kind={placing} onClose={() => setPlacing(null)} onPut={(title) => putPlace(placing, title)} />}
      {sharing && props.channel && <GivenShareAsk t={t} put={sharing} channel={props.channel.id} name={props.channel.name} onClose={() => setSharing(null)} />}
    </>
  );
}
