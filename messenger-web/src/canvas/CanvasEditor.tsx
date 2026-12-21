// A canvas being written or read: its document under its title, the bar over
// chosen words, the ⠿ beside a block, its comments, and what stands round
// it — its head or ⋮, its details, its history.
import { EditorContent, useEditor, useEditorState } from "@tiptap/react";
import { useEffect, useMemo, useRef, useState } from "react";
import { flushSync } from "react-dom";

import { ViewOnly } from "../AskAccess";
import { useCardFile } from "../cardFile";
import { useComments } from "../Comments";
import { EmojiPicker } from "../EmojiPicker";
import { ReadFailed } from "../FailedLine";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import { openInSplit, useSplitOffered } from "../splitView";
import { Catch } from "../Under";
import { clockShape, prefNow } from "../myPrefs";
import { useSoon } from "../readFiles";
import { BlockHandle } from "./BlockHandle";
import { CanvasAutomations, putVariable, VariableDialog } from "./CanvasAutomations";
import { CanvasDetails, CanvasHead } from "./CanvasHead";
import { CanvasHistory } from "./CanvasHistory";
import { CanvasMenu, CanvasWindows, type CanvasMenuProps, type CanvasWhat } from "./CanvasMenu";
import { useCanvasFiles } from "./canvasFiles";
import type { CanvasInfo, CanvasProps } from "./CanvasPane";
import { CanvasMargin, type Reacting } from "./CanvasMargin";
import { CanvasStarts } from "./CanvasStarts";
import { TalksPane, type Talking } from "./CanvasTalks";
import { CanvasTools, type InsertAt } from "./CanvasTools";
import { editsKey, shared } from "./collab";
import { NamePicker } from "./NamePicker";
import { Placeholders } from "./placeholders";
import { canvasExtensions } from "./schema";
import { TextTools } from "./TextTools";
import { forgetTitle, typeTitle } from "./typedTitle";
import { useBlockOver } from "./useBlockOver";
import { useCanvasReactions } from "./useCanvasReactions";
import type { CanvasLive } from "./useCanvasLive";

export function CanvasEditor(props: CanvasProps & { live: CanvasLive; info: CanvasInfo | null; infoWhy: string; onInfo: () => void }) {
  const { t, live, info } = props;
  const offered = useSplitOffered();
  const editable = live.access !== "read";
  // Read with nothing to write in ("읽기 전용 보기"), by one who may write.
  const [reading, setReading] = useState(false);
  const writing = editable && !reading;
  const box = useRef<HTMLDivElement>(null);
  const [edited, setEdited] = useState(0);
  // Until when an edit that comes is of a version the reader put back.
  const restoring = useRef(0);
  // The insert menu: where it opened, and what "/" was typed with.
  const [menu, setMenu] = useState<InsertAt | null>(null);
  const [find, setFind] = useState("");
  const keys = useRef<((event: KeyboardEvent) => boolean) | null>(null);
  const naming = useRef<((event: KeyboardEvent) => boolean) | null>(null);
  // Its comments, and the thread open beside it.
  const comments = useComments(props.id);
  const talks = comments.talks ?? [];
  const [talking, setTalking] = useState<Talking>(props.comment ? { talk: props.comment } : null);
  const reactions = useCanvasReactions(props.id, props.me);
  const [reacting, setReacting] = useState<Reacting>(null);
  const [handling, setHandling] = useState(false);
  const [what, setWhat] = useState<CanvasWhat>("");
  const [side, setSide] = useState<"" | "details" | "automations">("");
  const details = side === "details";
  // A variable being made, from the words chosen.
  const [variable, setVariable] = useState<string | null>(null);
  const menuRef = useRef(menu);
  menuRef.current = menu;
  const files = useCanvasFiles(() => editor);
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
        const dropped = [...((event as DragEvent).dataTransfer?.files ?? [])];
        if (dropped.length === 0) return false;
        event.preventDefault();
        void files.putFiles(dropped);
        return true;
      },
      handlePaste: (_view, event) => {
        const pasted = [...(event.clipboardData?.files ?? [])];
        if (pasted.length === 0) return false;
        void files.putFiles(pasted);
        return true;
      },
    },
    onUpdate: ({ editor: now }) => {
      const head = now.state.doc.firstChild;
      typeTitle(props.id, head?.type.name === "title" ? head.textContent : "");
      const open = menuRef.current;
      if (open?.from === undefined) return;
      // What follows the "/" narrows the menu; taken back, it closes.
      const { $from } = now.state.selection;
      const typed = $from.parent.type.name === "paragraph" ? $from.parent.textContent : "";
      if (!typed.startsWith("/") || typed.includes(" ")) setMenu(null);
      else setFind(typed.slice(1));
    },
  });

  // The server puts a version back, so it comes as anyone's edit does: the reader's own is no news to them.
  useEffect(() => {
    if (edited > 0 && Date.now() < restoring.current) editor.view.dispatch(editor.state.tr.setMeta(editsKey, "seen"));
  }, [editor, edited]);
  useEffect(() => () => forgetTitle(props.id), []);
  // Nothing under the title yet: Slack's cards stand under its first line.
  const blank = useEditorState({
    editor,
    selector: ({ editor: now }) => {
      const { doc } = now.state;
      return doc.childCount === 2 && doc.child(1).type.name === "paragraph" && doc.child(1).content.size === 0;
    },
  });
  const says = info?.can_comment !== false;
  const pointed = useBlockOver(editor, box, handling);

  useEffect(() => void (editor.isEditable !== writing && editor.setEditable(writing)), [editor, writing]);
  // ⌘⌥R: reading it, or writing in it again.
  useEffect(() => {
    if (!editable) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.code !== "KeyR" || !event.altKey || event.shiftKey || !(event.metaKey || event.ctrlKey)) return;
      event.preventDefault();
      setReading((now) => !now);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [editable]);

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

  // The cover, read as it changes: set or taken away, it shows at once, not at the next drawing.
  const cover = useEditorState({ editor, selector: ({ editor: now }) => (now.state.doc.firstChild?.attrs.cover as string | null) ?? null });
  const soonUpdated = useSoon(String(info?.updated ?? ""));
  const edits = info?.updated_by
    ? t("lastUpdatedBy", {
        name: props.names[info.updated_by] ?? "",
        when: new Intl.DateTimeFormat(props.language, { month: "long", day: "numeric", ...clockShape() }).format(new Date(Number(soonUpdated) * 1000)),
      })
    : "";
  // In a split view it stands as on a page of its own, with ☆ · its name · ⋮ · ✕ above it.
  const split = props.onClose;
  const alone = Boolean(props.alone || split);
  const menuOf: CanvasMenuProps | null = info && {
    t,
    info,
    access: live.access,
    hasCover: Boolean(cover),
    onCover: writing ? () => (cover ? files.setCover(null) : files.chooseCover()) : undefined,
    onInfo: props.onInfo,
    onOpen: props.openCanvas,
    onThreads: () => setTalking("all"),
    onWhat: setWhat,
    onDetails: () => setSide(details ? "" : "details"),
    onAutomations: () => setSide("automations"),
    reading,
    onReading: editable ? () => setReading(!reading) : undefined,
    say: props.say,
    tab: !alone,
    onSplit: split || !offered ? undefined : () => openInSplit({ kind: "given", view: `canvas:${props.id}` }),
  };
  const state = (
    <>
      {!live.up && <span className="m-canvas-state" role="status">{t("canvasReconnecting")}</span>}
      {!editable && <ViewOnly t={t} file={props.id} levels={says ? ["write"] : ["write", "comment"]} />}
      {files.uploading > 0 && <span className="m-canvas-state" role="status">{t("processingUpload")}</span>}
      {props.infoWhy && !info && <ReadFailed t={t} why={props.infoWhy} words={t("canvasInfoFailed")} onRetry={props.onInfo} />}
    </>
  );
  const history = what === "versions";
  return (
    <>
      {history && (
        <CanvasHistory
          t={t}
          language={props.language}
          names={props.names}
          id={props.id}
          writes={editable}
          talks={talks}
          head={alone ? (shown) => <div className="m-given-head m-canvas-shown"><span>{shown}</span></div> : undefined}
          onRestoring={() => void (restoring.current = Date.now() + 10_000)}
          onClose={() => setWhat("")}
        />
      )}
      {/* Kept as it is under its history: what was written can still be taken back. */}
      <div className="m-canvas-whole" hidden={history}>
        {alone && (menuOf ? <CanvasHead {...menuOf} details={details} state={state} onClose={split} /> : <div className="m-given-head">{state}</div>)}
        <div className="m-canvas-with">
          <div className="m-canvas" data-readonly={writing ? undefined : ""}>
            {!alone && (
              <div className="m-canvas-top">
                {state}
                {menuOf && <CanvasMenu {...menuOf} />}
              </div>
            )}
            {edited > 0 && (
              <div className="m-new-below m-canvas-news" role="status">
                <button type="button" onClick={() => box.current?.querySelector(".m-canvas-edited")?.scrollIntoView({ block: "center", behavior: "smooth" })}>{t("newEdits")}</button>
                <button type="button" aria-label={t("close")} onClick={() => editor.view.dispatch(editor.state.tr.setMeta(editsKey, "seen"))}><I.Close size={12} /></button>
              </div>
            )}
            <div className="m-canvas-page" ref={box}>
              {cover && <Cover id={cover} />}
              {writing && !cover && <button type="button" className="m-canvas-cover-add" onClick={files.chooseCover}><I.Picture size={16} />{t("addCover")}</button>}
              <EditorContent editor={editor} />
              {writing && blank && <CanvasStarts t={t} id={props.id} names={props.names} onFill={() => void (restoring.current = Date.now() + 10_000)} />}
              {writing && (
                <BlockHandle
                  t={t}
                  editor={editor}
                  over={pointed}
                  open={handling}
                  onOpen={setHandling}
                  edited={edits}
                  onCopyLink={(section) => broadcast({ type: "copy_canvas_link", file: props.id, section })}
                  onComment={(over) => setTalking({ anchor: over.id, quote: over.words })}
                  onReact={(over, at) => setReacting({ anchor: over.id, quote: over.words, at })}
                />
              )}
              <CanvasMargin
                t={t}
                editor={editor}
                box={box}
                over={pointed}
                me={props.me}
                says={says}
                talks={talks}
                talking={talking}
                onOpen={setTalking}
                reactions={reactions.all}
                onReact={reactions.react}
                reacting={reacting}
                onReacting={setReacting}
              />
              {comments.why && !comments.talks && <ReadFailed t={t} why={comments.why} words={t("commentsFailed")} onRetry={comments.again} />}
              {reactions.why && <ReadFailed t={t} why={reactions.why} words={t("reactionsFailed")} onRetry={reactions.again} />}
              {writing && (
                <TextTools
                  t={t}
                  editor={editor}
                  onComment={(anchor, quote) => setTalking({ anchor, quote })}
                  onReact={(anchor, quote, at) => setReacting({ anchor, quote, at })}
                  onVariable={setVariable}
                />
              )}
              {writing && <NamePicker t={t} editor={editor} channels={props.channels} keys={naming} />}
              {/* A press under the last line goes on there. */}
              {writing && <button type="button" tabIndex={-1} className="m-canvas-rest" aria-hidden="true" onClick={() => goOn()} />}
            </div>
            {talking && (
              <TalksPane t={t} language={props.language} me={props.me} names={props.names} file={props.id} owner={live.access === "owner"} talking={talking} talks={talks} put={comments.put} onOpen={setTalking} />
            )}
            {writing && <CanvasTools t={t} editor={editor} id={props.id} names={props.names} files={files} menu={menu} onMenu={(next) => (setFind(""), setMenu(next))} find={find} keys={keys} />}
            {reading && (
              <p className="m-canvas-reading" role="status">{t("canvasReadingNow")} <button type="button" className="m-link-button" onClick={() => setReading(false)}>{t("canvasReadingOff")}</button></p>
            )}
            {reacting && (
              <>
                <Catch onClose={() => setReacting(null)} />
                <EmojiPicker
                  t={t}
                  style={{ position: "fixed", insetInlineStart: Math.max(8, Math.min(reacting.at.left, window.innerWidth - 370)), top: Math.max(8, Math.min(reacting.at.bottom + 6, window.innerHeight - 500)) }}
                  onClose={() => setReacting(null)}
                  onPick={(name) => (setReacting(null), reactions.react({ anchor: reacting.anchor, quote: reacting.quote.slice(0, 300), name }))}
                />
              </>
            )}
            <input ref={files.picker} type="file" multiple hidden />
          </div>
          {details && menuOf && <CanvasDetails {...menuOf} canvas={props} onClose={alone ? undefined : () => setSide("")} />}
          {side === "automations" && (
            <CanvasAutomations
              t={t}
              editor={editor}
              id={props.id}
              title={info?.title ?? ""}
              writing={writing}
              onAdd={() => setVariable("")}
              onBuild={props.openWorkflow}
              onClose={() => setSide("")}
            />
          )}
        </div>
      </div>
      {variable !== null && <VariableDialog t={t} name={variable} onClose={() => setVariable(null)} onDone={(made) => (setVariable(null), putVariable(editor, made))} />}
      {info && <CanvasWindows canvas={props} what={what} info={info} onClose={() => setWhat("")} />}
    </>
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
