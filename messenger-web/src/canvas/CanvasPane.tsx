// A canvas on the screen: its document, edited together with whoever else
// has it open, under its title; the bar at its foot that puts things in, the
// bar over chosen words, the ⠿ beside a block, and the menu of the canvas
// itself. Loaded apart from the messenger's screens, as it is opened.
import { EditorContent, useEditor } from "@tiptap/react";
import { useEffect, useMemo, useRef, useState } from "react";
import { flushSync } from "react-dom";

import "./canvas.css";
import { callMethod } from "../api";
import { useComments } from "../Comments";
import { EmojiPicker } from "../EmojiPicker";
import { ReadFailed } from "../FailedLine";
import * as I from "../icons";
import { broadcast, useLive } from "../liveBus";
import { useSoon } from "../readFiles";
import { useGivenTitle } from "../useTabTitle";
import { Catch } from "../Under";
import { upload } from "../useAttachments";
import type { Word } from "../words";
import { BlockHandle } from "./BlockHandle";
import { useCardFile } from "../cardFile";
import { CanvasContext, type CanvasNames } from "./blocks";
import { CanvasMenu } from "./CanvasMenu";
import { TalkMarks, TalksPane, type Talking } from "./CanvasTalks";
import { GivenPick } from "../GivenPick";
import { editsKey, shared } from "./collab";
import { columns, putBlock, table } from "./insert";
import { InsertMenu, useInserts } from "./InsertMenu";
import { canvasExtensions } from "./schema";
import { NamePicker } from "./NamePicker";
import { Placeholders } from "./placeholders";
import { TextTools } from "./TextTools";
import { useBlockOver } from "./useBlockOver";
import { useCanvasLive, type CanvasLive } from "./useCanvasLive";
import { prefNow, clockShape } from "../myPrefs";

export type CanvasProps = CanvasNames & {
  id: string;
  me: string;
  channels: { id: string; name: string }[];
  // A section to bring into view (its link was followed).
  section?: string;
  // A thread of it to open (the activity named it).
  comment?: string;
  onGone: () => void;
  // On a page of its own: the browser tab is called by its name.
  alone?: boolean;
};

/** What a canvas says around itself (canvases.info). */
export type CanvasInfo = {
  id: string;
  title: string;
  access: "read" | "write" | "owner";
  owner: string;
  updated: number;
  updated_by?: string;
  everyone: "" | "read" | "write";
  is_template: boolean;
  is_empty: boolean;
  users: { id: string; access: string }[];
  channels: { id?: string; access: string }[];
  channel_canvas_of?: string;
};

export default function CanvasPane(props: CanvasProps) {
  const { t, id } = props;
  const { live, why, again } = useCanvasLive(id);
  const [info, setInfo] = useState<CanvasInfo | null>(null);
  // Why what it is (who has it, its versions) couldn't be read: said where its menu stands.
  const [infoWhy, setInfoWhy] = useState("");
  const [turn, setTurn] = useState(0);
  useEffect(() => {
    let alive = true;
    void callMethod("canvases.info", { canvas_id: id }).then((answer) => {
      if (!alive) return;
      setInfoWhy(answer.ok ? "" : answer.error);
      if (answer.ok) setInfo(answer.canvas as CanvasInfo);
    });
    return () => {
      alive = false;
    };
  }, [id, turn, live?.access]);
  useLive((event) => {
    if (event.type === "file_change" && event.file_id === id) setTurn((n) => n + 1);
    if (event.type === "file_deleted" && event.file_id === id) props.onGone();
  });
  useGivenTitle(props.alone && info ? info.title || t("untitled") : undefined);
  if (!live && why)
    return (
      <div className="m-canvas">
        {why === "canvas_not_found" ? <p className="m-empty">{t("canvasNotFound")}</p> : <ReadFailed t={t} why={why} words={t("canvasFailed")} onRetry={again} />}
      </div>
    );
  if (!live) return <div className="m-canvas" aria-busy="true"><div className="m-older" /></div>;
  // The editor is made anew when the document is, or what may be done in it.
  return (
    <CanvasContext.Provider value={props}>
      <CanvasEditor key={`${live.doc.guid}-${live.access}`} {...props} live={live} info={info} infoWhy={infoWhy} onInfo={() => setTurn((n) => n + 1)} />
    </CanvasContext.Provider>
  );
}

function CanvasEditor(props: CanvasProps & { live: CanvasLive; info: CanvasInfo | null; infoWhy: string; onInfo: () => void }) {
  const { t, live, info } = props;
  const editable = live.access !== "read";
  const box = useRef<HTMLDivElement>(null);
  const [edited, setEdited] = useState(0);
  // The insert menu: where it opened, and what "/" was typed with.
  const [menu, setMenu] = useState<{ left: number; top?: number; bottom?: number; from?: number } | null>(null);
  const [find, setFind] = useState("");
  const keys = useRef<((event: KeyboardEvent) => boolean) | null>(null);
  const naming = useRef<((event: KeyboardEvent) => boolean) | null>(null);
  const [emoji, setEmoji] = useState<{ left: number; bottom: number } | null>(null);
  const [layout, setLayout] = useState(false);
  // Its comments, and the thread open beside it.
  const comments = useComments(props.id);
  const talks = comments.talks ?? [];
  const [talking, setTalking] = useState<Talking>(props.comment ? { talk: props.comment } : null);
  const [handling, setHandling] = useState(false);
  const [picking, setPicking] = useState(false);
  const menuRef = useRef(menu);
  menuRef.current = menu;
  const extensions = useMemo(
    () => [...canvasExtensions(editable), shared(live.doc, setEdited), Placeholders.configure({ title: t("canvasTitlePlaceholder"), line: t("canvasLinePlaceholder") })],
    [],
  );
  const editor = useEditor({
    extensions,
    editable,
    immediatelyRender: true,
    editorProps: {
      attributes: { class: "m-canvas-words", "aria-label": t("canvas"), spellcheck: prefNow("spellcheck") === "false" ? "false" : "true" },
      handleKeyDown: (view, event) => {
        if (event.isComposing) return false;
        if (naming.current?.(event) || (menuRef.current && keys.current?.(event))) {
          event.preventDefault();
          return true;
        }
        const { $from, empty } = view.state.selection;
        // "/" at the start of an empty line opens the menu; it is typed as
        // any letter, and goes as something is put in.
        if (event.key === "/" && empty && $from.parent.type.name === "paragraph" && $from.parent.content.size === 0) {
          const at = view.coordsAtPos($from.pos);
          setFind("");
          // Drawn at once: the very next key is already the menu's.
          flushSync(() => setMenu({ left: at.left, top: at.bottom + 6, from: $from.pos }));
        }
        return false;
      },
      handleDrop: (_view, event) => {
        const files = [...((event as DragEvent).dataTransfer?.files ?? [])];
        if (files.length === 0) return false;
        event.preventDefault();
        void putFiles(files);
        return true;
      },
      handlePaste: (_view, event) => {
        const files = [...(event.clipboardData?.files ?? [])];
        if (files.length === 0) return false;
        void putFiles(files);
        return true;
      },
    },
    onUpdate: ({ editor: now }) => {
      const open = menuRef.current;
      if (open?.from === undefined) return;
      // What follows the "/" narrows the menu; taken back, it closes.
      const { $from } = now.state.selection;
      const typed = $from.parent.type.name === "paragraph" ? $from.parent.textContent : "";
      if (!typed.startsWith("/") || typed.includes(" ")) setMenu(null);
      else setFind(typed.slice(1));
    },
  });

  const pointed = useBlockOver(editor, box, handling);

  const closeMenu = () => {
    const open = menuRef.current;
    setMenu(null);
    if (open?.from === undefined) return;
    // The "/…" it was opened by goes with it.
    const { $from } = editor.state.selection;
    if ($from.parent.textContent.startsWith("/")) editor.chain().focus().deleteRange({ from: $from.start(), to: $from.end() }).run();
  };

  // A file put on the server and, once it is there, in the canvas.
  const [uploading, setUploading] = useState(0);
  async function putFiles(files: File[]) {
    for (const file of files) {
      setUploading((n) => n + 1);
      const went = await upload(file, file.name);
      const answer = "id" in went ? await callMethod("files.completeUploadExternal", { files: JSON.stringify([{ id: went.id, title: file.name }]) }) : null;
      setUploading((n) => n - 1);
      if (!answer?.ok || !("id" in went)) {
        broadcast({ type: "refused", why: "id" in went ? (answer && !answer.ok ? answer.error : "network") : went.why });
        continue;
      }
      putBlock(editor, { type: file.type.startsWith("image/") ? "image" : "file", attrs: { file: went.id } });
    }
  }
  const pick = useRef<HTMLInputElement>(null);
  const choose = (accept: string, then: (files: File[]) => void) => {
    const input = pick.current;
    if (!input) return;
    input.accept = accept;
    input.onchange = () => {
      then([...(input.files ?? [])]);
      input.value = "";
    };
    input.click();
  };
  const inserts = useInserts({
    image: () => choose("image/*", (files) => void putFiles(files)),
    file: () => choose("", (files) => void putFiles(files)),
    canvas: () => setPicking(true),
  });

  // A canvas with nothing in it yet is written from its title on.
  useEffect(() => {
    if (!editable || props.section) return;
    const timer = window.setTimeout(() => {
      const { doc } = editor.state;
      if (doc.textContent === "" && doc.childCount <= 2 && !doc.lastChild?.isAtom) editor.commands.focus("start");
    }, 50);
    return () => window.clearTimeout(timer);
  }, []);
  // The section a link names, once it is drawn.
  useEffect(() => {
    if (!props.section) return;
    const timer = window.setTimeout(() => box.current?.querySelector(`[data-id="${CSS.escape(props.section ?? "")}"]`)?.scrollIntoView({ block: "center" }), 100);
    return () => window.clearTimeout(timer);
  }, [props.section]);

  const cover = editor.state.doc.firstChild?.attrs.cover as string | null;
  const setCover = (file: string | null) => {
    const title = editor.state.doc.firstChild;
    if (title) editor.view.dispatch(editor.state.tr.setNodeMarkup(0, undefined, { ...title.attrs, cover: file }));
  };
  const chooseCover = () =>
    choose("image/*", (files) => {
      const file = files[0];
      if (!file) return;
      void upload(file, file.name).then(async (went) => {
        if (!("id" in went)) return broadcast({ type: "refused", why: went.why });
        const answer = await callMethod("files.completeUploadExternal", { files: JSON.stringify([{ id: went.id, title: file.name }]) });
        if (answer.ok) setCover(went.id);
        else broadcast({ type: "refused", why: answer.error });
      });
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
  const soonUpdated = useSoon(String(info?.updated ?? ""));
  const edits = info?.updated_by
    ? t("lastUpdatedBy", {
        name: props.names[info.updated_by] ?? "",
        when: new Intl.DateTimeFormat(props.language, { month: "long", day: "numeric", ...clockShape() }).format(new Date(Number(soonUpdated) * 1000)),
      })
    : "";
  return (
    <div className="m-canvas" data-readonly={editable ? undefined : ""}>
      <div className="m-canvas-top">
        {!live.up && <span className="m-canvas-state" role="status">{t("canvasReconnecting")}</span>}
        {!editable && <span className="m-canvas-state">{t("canvasReadOnly")}</span>}
        {uploading > 0 && <span className="m-canvas-state" role="status">{t("processingUpload")}</span>}
        {props.infoWhy && !info && <ReadFailed t={t} why={props.infoWhy} words={t("canvasInfoFailed")} onRetry={props.onInfo} />}
        {info && (
          <CanvasMenu
            t={t}
            language={props.language}
            names={props.names}
            channelName={props.channelName}
            info={info}
            access={live.access}
            hasCover={Boolean(cover)}
            onCover={editable ? () => (cover ? setCover(null) : chooseCover()) : undefined}
            onInfo={props.onInfo}
            onOpen={props.openCanvas}
            onThreads={() => setTalking("all")}
          />
        )}
      </div>
      {edited > 0 && (
        <div className="m-new-below m-canvas-news" role="status">
          <button type="button" onClick={() => box.current?.querySelector(".m-canvas-edited")?.scrollIntoView({ block: "center", behavior: "smooth" })}>{t("newEdits")}</button>
          <button type="button" aria-label={t("close")} onClick={() => editor.view.dispatch(editor.state.tr.setMeta(editsKey, "seen"))}><I.Close size={12} /></button>
        </div>
      )}
      <div className="m-canvas-page" ref={box}>
        {cover && <Cover id={cover} />}
        {editable && !cover && <button type="button" className="m-canvas-cover-add" onClick={chooseCover}><I.Plus size={14} /> {t("addCover")}</button>}
        <EditorContent editor={editor} />
        {editable && (
          <BlockHandle
            t={t}
            editor={editor}
            over={pointed}
            open={handling}
            onOpen={setHandling}
            edited={edits}
            onCopyLink={(section) => broadcast({ type: "copy_canvas_link", file: props.id, section })}
            onComment={(over) => setTalking({ anchor: over.id, quote: over.words })}
          />
        )}
        <TalkMarks t={t} editor={editor} box={box} over={pointed} talks={talks} talking={talking} onOpen={setTalking} />
        {comments.why && !comments.talks && <ReadFailed t={t} why={comments.why} words={t("commentsFailed")} onRetry={comments.again} />}
        {editable && <TextTools t={t} editor={editor} onComment={(anchor, quote) => setTalking({ anchor, quote })} />}
        {editable && <NamePicker t={t} editor={editor} channels={props.channels} keys={naming} />}
        {/* A press under the last line goes on there. */}
        {editable && <button type="button" tabIndex={-1} className="m-canvas-rest" aria-hidden="true" onClick={() => goOn()} />}
      </div>
      {talking && (
        <TalksPane t={t} language={props.language} me={props.me} names={props.names} file={props.id} owner={live.access === "owner"} talking={talking} talks={talks} put={comments.put} onOpen={setTalking} />
      )}
      {editable && (
        <div className="m-canvas-bar" role="toolbar" aria-label={t("canvasTools")}>
          {bar("openInsertMenu", I.Plus, (event) => (setFind(""), setMenu(menu ? null : over(event.currentTarget))), Boolean(menu && menu.from === undefined))}
          {bar("emoji", I.Smile, (event) => setEmoji(over(event.currentTarget)))}
          {bar("insertFile", I.Files, () => choose("", (files) => void putFiles(files)))}
          {bar("blockChecklist", I.Checklist, () => editor.chain().focus().toggleTaskList().run())}
          {bar("blockTable", I.ListTable, () => putBlock(editor, table(3, 3)))}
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
      )}
      {menu && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={() => setMenu(null)} />
          <InsertMenu t={t} editor={editor} inserts={inserts} find={find} style={{ position: "fixed", ...menu, zIndex: 41 }} keys={keys} onDone={closeMenu} />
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
      <input ref={pick} type="file" multiple hidden />
    </div>
  );

  function goOn() {
    const last = editor.state.doc.lastChild;
    if (last?.type.name === "paragraph" && last.content.size === 0) editor.commands.focus("end");
    else editor.chain().insertContentAt(editor.state.doc.content.size, { type: "paragraph" }).focus("end").run();
  }
}

function Cover({ id }: { id: string }) {
  // Read the one way a file's address is: anew before it ends.
  const url = useCardFile(id)?.url ?? "";
  return url ? <img className="m-canvas-cover" src={url} alt="" /> : <div className="m-canvas-cover" />;
}
