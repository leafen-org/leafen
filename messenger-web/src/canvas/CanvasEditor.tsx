// A canvas being written or read: its document under its title, the bar over
// chosen words, the ⠿ beside a block, its comments, and what stands round
// it — its head or ⋮, its details, its history.
import { EditorContent, useEditor, useEditorState } from "@tiptap/react";
import { useEffect, useMemo, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { sidesOf } from "@leafen/shared-web/readingSides";

import { ViewOnly } from "../AskAccess";
import { useCardFile } from "../cardFile";
import { useComments } from "../Comments";
import { EmojiPicker } from "../EmojiPicker";
import { ReadFailed } from "../FailedLine";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import { focusFirstItem } from "../menuKeys";
import { uncover, useOwnSide } from "../sidePane";
import { openInSplit, useSplitOffered } from "../splitView";
import { Catch } from "../Under";
import { clockShape, prefNow } from "../myPrefs";
import { useSoon } from "../readFiles";
import { useBlockAsks } from "./blockAsks";
import { BlockHandle } from "./BlockHandle";
import { CanvasAutomations, putVariable, VariableDialog } from "./CanvasAutomations";
import { CanvasDetails, CanvasHead } from "./CanvasHead";
import { CanvasHistory } from "./CanvasHistory";
import { CanvasMenu, CanvasWindows, type CanvasMenuProps, type CanvasWhat } from "./CanvasMenu";
import { useCanvasFiles } from "./canvasFiles";
import { useCanvasKeys } from "./canvasKeys";
import type { CanvasInfo, CanvasProps } from "./CanvasPane";
import { CanvasMargin, type Reacting } from "./CanvasMargin";
import { CanvasStarts } from "./CanvasStarts";
import { TalksPane, type Talking } from "./CanvasTalks";
import { CanvasTools, type InsertAt } from "./CanvasTools";
import { TemplateFrame } from "../TemplateHead";
import { isNamedCode } from "./codeNames";
import { shared } from "./collab";
import { FindBar } from "./FindBar";
import { freshSeen, goToFresh, keepOwn, keepSeen, lightSince } from "./freshBlocks";
import { NamePicker } from "./NamePicker";
import { Placeholders } from "./placeholders";
import { canvasExtensions } from "./schema";
import { TextTools } from "./TextTools";
import { useEditedComment, useScheduledComments } from "../scheduledComments";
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
  // Whether others put something in while the reader was away.
  const [away, setAway] = useState(false);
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
  // A comment of theirs waiting to be made, opened to be written anew, opens where it goes.
  const anew = useEditedComment(props.id);
  const waiting = useScheduledComments().filter((one) => one.file === props.id && !one.thread);
  const [talking, setTalkingNow] = useState<Talking>(props.comment ? { talk: props.comment } : null);
  const reactions = useCanvasReactions(props.id, props.me);
  const [reacting, setReacting] = useState<Reacting>(null);
  const [handling, setHandling] = useState(false);
  const [what, setWhat] = useState<CanvasWhat>("");
  const [side, setSideNow] = useState<"" | "details" | "automations">("");
  // Beside it one thing at a time: its threads, its details or its automations, under a profile opened from it.
  const setTalking = (next: Talking) => (uncover(), next && setSideNow(""), setTalkingNow(next));
  const setSide = (next: typeof side) => (uncover(), next && setTalkingNow(null), setSideNow(next));
  useEffect(() => {
    if (anew) setTalking(anew.thread ? { talk: anew.thread } : { anchor: anew.anchor, quote: anew.quote ?? "" });
  }, [anew?.id]);
  const open = side || (talking && (talking === "all" ? "all" : "talk" in talking ? talking.talk : talking.anchor)) || "";
  const seen = useOwnSide(props.onClose ? "" : open, () => (setSideNow(""), setTalkingNow(null))) || Boolean(props.onClose);
  const details = side === "details" && seen;
  // A variable being made, from the words chosen.
  const [variable, setVariable] = useState<string | null>(null);
  const menuRef = useRef(menu);
  menuRef.current = menu;
  const files = useCanvasFiles(props.id, () => editor);
  // Whose each caret is, by the names as they are now.
  const names = useRef(props.names);
  names.current = props.names;
  const extensions = useMemo(
    // An empty canvas's first line says where it is: in a channel's tab the
    // channel's words, on a page of its own (or beside, split) its own.
    () => [...canvasExtensions(editable), shared(live.doc, { onAway: setAway, quiet: () => Date.now() < restoring.current }, { awareness: live.provider.awareness, name: (id) => names.current[id] ?? "" }),
      Placeholders.configure({ title: t("canvasTitlePlaceholder"), line: t(props.alone || props.onClose ? "canvasLinePlaceholder" : "canvasLineInChannel"), here: t("canvasLineHere") })],
    [],
  );
  const editor = useEditor({
    extensions,
    editable,
    immediatelyRender: true,
    editorProps: {
      attributes: { class: "m-canvas-words", "aria-label": t("canvas"), spellcheck: prefNow("spellcheck") === "false" ? "false" : "true" },
      // Esc under an open menu is that menu's (useShortcuts.ts), not the words'.
      handleDOMEvents: { keydown: (_view, event) => event.key === "Escape" && document.querySelector(".m-menu-catch, .m-modal-back") !== null },
      handleKeyDown: (view, event) => {
        if (event.isComposing) return false;
        if (naming.current?.(event) || (menuRef.current && keys.current?.(event))) {
          event.preventDefault();
          return true;
        }
        const { $from, empty } = view.state.selection;
        // "/" at the start of an empty line opens the menu; it is typed as
        // any letter, and goes as something is put in.
        if (event.key === "/" && empty && $from.parent.type.name === "paragraph" && $from.parent.content.size === 0 && !isNamedCode($from.parent)) {
          const at = view.coordsAtPos($from.pos);
          setFind("");
          // Drawn at once: the very next key is already the menu's.
          flushSync(() => setMenu({ start: sidesOf(at).start, top: at.top, bottom: at.bottom, from: $from.pos }));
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
      handlePaste: (_view, event, slice) => {
        const pasted = [...(event.clipboardData?.files ?? [])];
        if (pasted.length === 0) return files.bringPasted(slice.content), false;
        void files.putFiles(pasted);
        return true;
      },
    },
    onUpdate: ({ editor: now }) => {
      const head = now.state.doc.firstChild;
      typeTitle(props.id, head?.type.name === "title" ? head.textContent : "");
      if (!menuRef.current) return;
      // What follows the "/" narrows the menu; taken back, it closes.
      const { $from } = now.state.selection;
      const typed = $from.parent.type.name === "paragraph" ? $from.parent.textContent : "";
      if (!typed.startsWith("/") || typed.includes(" ")) setMenu(null);
      else setFind(typed.slice(1));
    },
  });

  // What was put in while the reader was away is lit, and what they see is kept as they leave.
  useEffect(() => {
    lightSince(props.id, editor.view);
    const leave = () => keepSeen(props.id, editor.state);
    const off = keepOwn(props.id, editor);
    window.addEventListener("pagehide", leave);
    return () => (off(), window.removeEventListener("pagehide", leave), leave());
  }, [editor, props.id]);
  useEffect(() => () => forgetTitle(props.id), []);
  // Nothing under the title yet: its cards stand under its first line.
  const blank = useEditorState({
    editor,
    selector: ({ editor: now }) => {
      const { doc } = now.state;
      return doc.childCount === 2 && doc.child(1).type.name === "paragraph" && doc.child(1).content.size === 0;
    },
  });
  const says = info?.can_comment !== false;
  const { over: pointed, pointAt } = useBlockOver(editor, box, handling);
  const whole = useRef<HTMLDivElement>(null);
  const [linking, setLinking] = useState(0);
  // The find box, open, and the turn its key was pressed again at.
  const [finding, setFinding] = useState<{ by: number; at: number } | null>(null);
  // What a key opened for the caret's block gives the focus back to the words as it closes; its menu's first row has it meanwhile.
  const [keyed, setKeyed] = useState(false);
  useEffect(() => {
    if (!keyed) return;
    if (handling) return void requestAnimationFrame(() => focusFirstItem(box.current?.querySelector('.m-canvas-handle [role="menu"]')));
    if (reacting || talking) return;
    setKeyed(false);
    requestAnimationFrame(() => document.activeElement === document.body && editor.commands.focus());
  }, [keyed, handling, reacting, talking]);
  useCanvasKeys({
    editor, whole, writing, says,
    onComment: (here) => (setKeyed(true), setTalking({ anchor: here.id, quote: here.words })),
    onReact: (here) => (setKeyed(true), setReacting({ anchor: here.id, quote: here.words, at: here.box })),
    onMenu: (at) => (setKeyed(true), pointAt(at), setHandling(true)),
    onCopyLink: (section) => broadcast({ type: "copy_canvas_link", file: props.id, section }),
    onLink: () => setLinking((now) => now + 1),
    onFile: () => files.choose("", (chosen) => void files.putFiles(chosen)),
    onFind: (by) => setFinding((now) => ({ by, at: now ? now.at + 1 : 0 })),
  });
  // A card's own ⋮ comments and reacts as the margin beside it does.
  useBlockAsks(editor, (asked) => {
    if (asked.ask === "comment") setTalking({ anchor: asked.anchor, quote: asked.quote });
    if (asked.ask === "react") setReacting({ anchor: asked.anchor, quote: asked.quote, at: asked.at });
  });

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
  // The section a link names, or the day a to-do does, once it is drawn.
  useEffect(() => {
    if (!props.section) return;
    const timer = window.setTimeout(() => box.current?.querySelector(`[data-id="${CSS.escape(props.section ?? "")}"], [data-mark="${CSS.escape(props.section ?? "")}"]`)?.scrollIntoView({ block: "center" }), 100);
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
  // The channel it is a canvas of, or is given to.
  const at = info?.channel_canvas_of ?? info?.channels[0]?.id;
  const channel = at ? { id: at, name: props.channelName(at) ?? "" } : undefined;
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
      <div className="m-canvas-whole" data-view-page="" hidden={history} ref={whole}>
        {alone && (menuOf ? <CanvasHead {...menuOf} canvas={props} details={details} state={state} onClose={split} /> : <div className="m-given-head">{state}</div>)}
        <div className="m-canvas-with">
          <TemplateFrame t={t} kind="canvas" on={alone && !split && editable && Boolean(info?.is_template)}>
          <div className="m-canvas" data-readonly={writing ? undefined : ""}>
            {!alone && (
              <div className="m-canvas-top">
                {state}
                {menuOf && <CanvasMenu {...menuOf} />}
              </div>
            )}
            {away && (
              <div className="m-new-below m-canvas-news" role="status">
                <button type="button" onClick={() => goToFresh(editor.view)}>{t("newEdits")}</button>
                <button type="button" aria-label={t("close")} onClick={() => freshSeen(editor.view)}><I.Close size={12} /></button>
              </div>
            )}
            {finding && <FindBar t={t} editor={editor} writing={writing} turn={finding} onClose={() => setFinding(null)} />}
            <div className="m-canvas-page" ref={box}>
              {cover && <Cover id={cover} canvas={props.id} />}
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
                  waiting={waiting}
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
                  linking={linking}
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
              <TalksPane t={t} hidden={!seen} language={props.language} me={props.me} names={props.names} file={props.id} owner={live.access === "owner"}
                talking={talking} talks={talks} put={comments.put} onOpen={setTalking} />
            )}
            {writing && (
              <CanvasTools {...{ t, editor, channel, files, menu, find, keys, blank }} language={props.language} id={props.id} me={props.me} names={props.names}
                onMenu={(next) => (setFind(""), setMenu(next))} />
            )}
            {reading && (
              <p className="m-canvas-reading" role="status">{t("canvasReadingNow")} <button type="button" className="m-link-button" onClick={() => setReading(false)}>{t("canvasReadingOff")}</button></p>
            )}
            {reacting && (
              <>
                <Catch onClose={() => setReacting(null)} />
                <EmojiPicker
                  t={t}
                  style={{ position: "fixed", insetInlineStart: Math.max(8, Math.min(sidesOf(reacting.at).start, window.innerWidth - 370)), top: Math.max(8, Math.min(reacting.at.bottom + 6, window.innerHeight - 500)) }}
                  onClose={() => setReacting(null)}
                  onPick={(name) => (setReacting(null), reactions.react({ anchor: reacting.anchor, quote: reacting.quote.slice(0, 300), name }))}
                />
              </>
            )}
            <input ref={files.picker} type="file" multiple hidden />
          </div>
          </TemplateFrame>
          {details && menuOf && <CanvasDetails {...menuOf} canvas={props} onClose={alone ? undefined : () => setSide("")} />}
          {side === "automations" && seen && (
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

function Cover({ id, canvas }: { id: string; canvas: string }) {
  // Read the one way a file's address is: anew before it ends.
  const url = useCardFile(id, canvas)?.url ?? "";
  return url ? <img className="m-canvas-cover" src={url} alt="" /> : <div className="m-canvas-cover" />;
}
