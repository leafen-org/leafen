// The box a message is written in, as Slack's: its formatting tools above
// (Aa hides them), *bold* _italic_ ~struck~ `code` turning into their
// style as the closing mark is typed, its other tools below, Enter to send
// (never while a Korean, Chinese or Japanese word is still being put
// together), Shift+Enter for a new line or list item, and @ to call on
// someone — a list of the workspace's people under the caret, ↑↓ to move,
// Enter or Tab to pick, Esc to close. What it sends is Slack's rich text
// blocks with their text beside them (richtext.ts).
import { useContext, useEffect, useRef, useState, type FormEvent, type KeyboardEvent, type MutableRefObject, type ReactNode } from "react";

import { overLimit } from "./boxLimit";
import { caretToEnd, useComposing } from "./boxWords";
import type { Conversation, Person } from "./Frame";
import { useNamed } from "./hidePeople";
import { ClipRecorder } from "./ClipRecorder";
import * as I from "./icons";
import { blockAt, caretInto, choose, ensureLines, escapeHTML, insertWhole, kindOf, lineAt, markdown, textBeforeCaret, upFromField, type LineKind } from "./editing";
import { addDivider, lineKeys, setLineKind } from "./composerLines";
import { lineAfterWord, linesAtWord } from "./lineBreaks";
import { plainOnceEmpty, toggleCode } from "./inlineCode";
import { CustomTime } from "./CustomTime";
import { clearOfCard } from "./earlyCard";
import { useBoxEmoji } from "./BoxEmoji";
import { FormatTools } from "./FormatTools";
import { GivenInBox } from "./GivenInBox";
import { FailedLine } from "./FailedLine";
import { LinkDialog } from "./LinkDialog";
import { ComposerSend } from "./ComposerSend";
import { whenLabel } from "./schedule";
import { IconButton } from "./ui";
import { AttachMenu, useAttachments, type WaitingFile } from "./useAttachments";
import { TypingLine } from "./TypingLine";
import { smartTyping, typedEmoticons } from "./composeTyping";
import { sayTyping } from "./typing";
import { useSuggestions } from "./useSuggestions";
import type { SentFile, ShownFile } from "./sendFiles";
import type { SlashBox } from "./slash";
import { SoundRecorder } from "./SoundRecorder";
import { PeopleContext } from "./usePeople";
import { narrow, phoneKeys } from "./phone";
import type { Words } from "./words";
import { useBoxDraft } from "./useBoxDraft";
import { failedAt, useBoxSend, type Taken } from "./useBoxSend";
import { snippetKey } from "./snippetKeys";
import { prefNow, useMyPref } from "./myPrefs";
import { chosenWords, copyWhole, insertChip, pastedLink } from "./simpleLink";
import { ShareGreeting } from "./ShareLink";

export type { Taken } from "./useBoxSend";

export function Composer(props: {
  t: Words;
  // Where it sends; none for a to-do's box.
  current?: Conversation;
  people: Person[];
  // Each answers what went wrong (null when it went), so what was written
  // comes back into the box when it didn't.
  onSend?: (text: string, alsoChannel: boolean, blocks?: string) => Promise<string | null> | void;
  // Sends a message with files put in the box (useAttachments); none: the
  // box takes no files.
  onSendFiles?: (text: string, blocks: string | undefined, files: SentFile[], shown: ShownFile[]) => Promise<string | null>;
  onSchedule?: (text: string, at: Date, blocks?: string) => Promise<string | null> | void;
  // What "/" lists and runs; none: a box that takes no commands.
  slash?: SlashBox;
  scheduled?: { at: Date } | null;
  language?: string;
  thread?: boolean;
  // Opened to be written in: it has the caret at once.
  opensToWrite?: boolean;
  // What the empty box says, when not the conversation's own words.
  placeholder?: string;
  // The draft left here before (its rich text blocks), and where to keep
  // what is written as it changes — kept only once the drafts are known
  // (draftsKnown), so a draft not read yet is never written over.
  draft?: unknown;
  // The files the draft was left with, waiting in the box.
  draftFiles?: WaitingFile[];
  draftsKnown?: boolean;
  // Where the box writes (its conversation and thread), for what is told there later.
  place?: string;
  names?: Record<string, string>;
  onDraft?: (text: string, blocks: string, files: WaitingFile[]) => Promise<boolean> | void;
  onSeeScheduled?: () => void;
  // ↑ in the empty box: the last message gets the focus; ⌘↑: one's own last
  // is edited.
  onUp?: (edit: boolean) => void;
  // ⌘Z in the empty box: the last message sent unsent.
  onUndoSend?: () => void;
  // A to-do's box, as Slack's: no headings or divider, below it only Aa,
  // emoji and @, and this word on its button in place of sending's.
  addLabel?: string;
  // A note sent by its window's own button (a forward's): below it only Aa,
  // emoji and @, and what it holds taken from here.
  takeRef?: MutableRefObject<(() => Taken) | null>;
  // More tools of the box's window's own (a workflow's values, a code
  // channel's files), each putting what it makes (HTML) where the caret
  // was, or files in the box; and whether the box opens with its formatting
  // tools away (Aa brings them).
  tools?: (insert: (html: string | string[]) => void, addFiles: (files: File[]) => void) => ReactNode;
  toolsAway?: boolean;
  // A scheduled message being edited, as Slack's: its button saves the
  // changes (✓, Enter too), its ▾ sends it now or keeps it as a draft.
  editing?: {
    onSave: (text: string, blocks: string) => Promise<string | null>;
    onSendNow: (text: string, blocks: string) => Promise<string | null>;
    onToDraft: (text: string, blocks: string) => Promise<string | null>;
  };
  // A sent message edited in place, as Slack's: the caret at its end,
  // Cancel and Save (Enter) on the right, nothing else to send with.
  inlineEdit?: {
    onSave: (text: string, blocks: string) => Promise<string | null>;
    onCancel: () => void;
  };
}) {
  const { t, current, people, onSend, onSchedule, scheduled, thread } = props;
  const language = props.language ?? "en";
  const [custom, setCustom] = useState(false);
  const [alsoChannel, setAlsoChannel] = useState(false);
  // 환경설정 › 고급 "태그로 메시지 서식 지정": the tools away, the box's words
  // written with Slack's marks (*bold*, _italic_…) as they are.
  const markup = useMyPref("format_markup") === "true";
  const [showTools, setShowTools] = useState(() => !narrow() && !props.toolsAway && prefNow("format_markup") !== "true");
  const [link, setLink] = useState<{ text: string; url: string } | null>(null);
  const linkRange = useRef<Range | null>(null);
  const toolRange = useRef<Range | null>(null);

  const editor = useRef<HTMLDivElement>(null);
  // Whether a Korean, Chinese or Japanese word is being put together in the
  // box: its letters are the input method's until the word is done.
  const composing = useComposing();
  // The box's lines as the word now put together was begun, the caret's first.
  const wordLines = useRef<HTMLElement[]>([]);
  const [ready, setReady] = useState(false);
  // The first word is being put together: the box changes nothing about itself yet, but its button sends it. An
  // Android keyboard has all of a word so until a space.
  const [begun, setBegun] = useState(false);
  // How far over Slack's length what is written is (0: not), said at the box's corner.
  const [over, setOver] = useState(0);
  // Why the last send or schedule failed, what was written back in the box.
  const [failed, setFailed] = useState<string | null>(() => (props.place ? (failedAt.get(props.place) ?? null) : null));
  useEffect(() => {
    if (props.place) failedAt.delete(props.place);
  }, []);
  const suggest = useSuggestions({ t, editor, people, current, slash: props.slash, language, changed: () => (setReady(true), keepDraft()) });
  const { picked, setPicked } = suggest;
  const pickedRef = useRef(picked);
  pickedRef.current = picked;
  // 환경설정 › 언어 및 지역 "맞춤법 검사" (on as it comes).
  const spelled = useMyPref("spellcheck") !== "false";
  const attach = useAttachments({ t, enabled: Boolean(props.onSendFiles), place: props.place, draft: props.draftFiles, onKept: keepDraft, onRefused: setFailed });
  const filesRef = useRef(attach.waiting);
  filesRef.current = attach.waiting;
  const kept = useBoxDraft({
    editor,
    composing,
    draft: props.draft,
    draftsKnown: props.draftsKnown,
    onDraft: props.onDraft,
    place: props.place,
    names: props.names ?? {},
    picked: pickedRef,
    onPicked: (more) => setPicked((now) => ({ ...now, ...more })),
    files: () => filesRef.current(),
    hasContent,
    onFilled: () => (setReady(true), setOver(overLimit(editor.current, pickedRef.current))),
  });
  // A box gone with a word unfinished: what waited for it is done, as with a box gone.
  useEffect(() => () => composing.settled(), []);
  // Said by name where the box's other hooks, made before this one, call it.
  function keepDraft() {
    kept.keep();
  }
  // The box as it opens: a message edited in place, or one opened to write in, takes the caret at its end.
  useEffect(() => {
    const box = editor.current;
    if (!box || !(props.inlineEdit || props.opensToWrite)) return;
    box.focus();
    ensureLines(box);
    caretToEnd(box);
  }, []);
  // The video clip's window, and why a sound couldn't be recorded.
  const [clipping, setClipping] = useState(false);
  const [recordWhy, setRecordWhy] = useState("");
  const everyone = useContext(PeopleContext).users;
  const me = everyone[people.find((person) => person.me)?.id ?? ""];
  const named = useNamed(t, language);
  const placeholder =
    props.placeholder ??
    (thread
      ? t("replyPlaceholder")
      : current?.kind === "channel"
        ? t("messageTo", { channel: current.name })
        : current?.kind === "dm"
          ? t(current.person.me ? "ownSpaceWrite" : "messageToPerson", { name: named.name(current.person) })
          : // A group not made yet, as Slack's new message; one that is, by its name (one the reader hid unnamed).
            t(current?.id ? "messageToPerson" : "messageToGroup", { name: current ? named.conversation(current) : "", names: current ? named.conversation(current) : "" }));

  const emoji = useBoxEmoji({ t, editor, onPicked: () => (setReady(true), keepDraft()) });
  const { send, schedule, giveRef, snippet } = useBoxSend({
    editor,
    picked,
    setPicked,
    clearSuggestions: suggest.clear,
    composing,
    kept,
    keepDraft,
    files: () => filesRef.current(),
    attach,
    me: me?.id ?? "",
    alsoChannel,
    setReady,
    setBegun,
    setOver,
    setFailed,
    setCustom,
    current,
    place: props.place,
    onSend,
    onSendFiles: props.onSendFiles,
    onSchedule,
    onDraft: props.onDraft,
    slash: props.slash,
    takeRef: props.takeRef,
    editing: props.editing,
    inlineEdit: props.inlineEdit,
  });

  // Asked under every key and letter: by the box's words as they are, never its layout, which would be laid out
  // there and then while an input method is between two keys (on Windows the first letter after a space or a break was lost).
  function hasContent(): boolean {
    const box = editor.current;
    return Boolean(box && ((box.textContent ?? "").replace(/\u200b/g, "").trim() || box.querySelector('[data-kind="divider"]')));
  }

  // One of the box's formatting commands, on what is chosen.
  function format(command: string, value?: string) {
    editor.current?.focus();
    document.execCommand(command, false, value);
    setReady(hasContent());
  }

  // Where the caret was as the box was left, for what its window's tools put in (several: a line each).
  function insertTool(html: string | string[]) {
    const box = editor.current;
    if (!box) return;
    const left = toolRange.current;
    box.focus();
    ensureLines(box);
    if (left && box.contains(left.startContainer)) choose(left);
    else if (box.lastElementChild instanceof HTMLElement) caretInto(box.lastElementChild);
    [html].flat().forEach((one, at) => (at > 0 && document.execCommand("insertParagraph"), insertWhole(one)));
    setReady(true);
    keepDraft();
  }

  // The box's "/" button: what it lists, when nothing is written yet.
  function slashHere() {
    const box = editor.current;
    if (!box || hasContent()) return;
    box.focus();
    ensureLines(box);
    document.execCommand("insertText", false, "/");
  }

  // The caret's line made a kind (or plain again), a divider under it,
  // inline code around what is chosen (composerLines.ts).
  function setKind(kind: LineKind) {
    if (!editor.current) return;
    setLineKind(editor.current, kind);
    setReady(hasContent());
  }
  function divider() {
    if (!editor.current) return;
    addDivider(editor.current);
    setReady(true);
  }
  function inlineCode() {
    if (!editor.current) return;
    toggleCode(editor.current);
    setReady(hasContent());
    keepDraft();
  }

  function lookForMention(event?: FormEvent<HTMLDivElement>) {
    const box = editor.current;
    if (!box) return;
    if (!props.editing && !props.inlineEdit) sayTyping(props.place);
    // While a word is being put together, nothing about the box changes:
    // its letters stay where the input method has them, and the screen
    // around it stays as it is — moved, styled or redrawn, the word would end
    // half made (안녕 coming out as ㅇ ㅏ녕). All of it catches up once the
    // word is done (compositionend).
    if (composing.now() || (event?.nativeEvent as InputEvent | undefined)?.isComposing) return setBegun(hasContent());
    setBegun(false);
    if (event) composing.settled();
    ensureLines(box);
    lineAfterWord(box, wordLines.current.splice(0));
    if (/^delete/.test((event?.nativeEvent as InputEvent | undefined)?.inputType ?? "")) plainOnceEmpty(box);
    if (!markup) markdown(box);
    smartTyping(box, event?.nativeEvent as InputEvent | undefined);
    typedEmoticons(box, event?.nativeEvent as InputEvent | undefined);
    setReady(hasContent());
    setOver(overLimit(box, pickedRef.current));
    keepDraft();
    suggest.look(textBeforeCaret(box));
  }

  function onKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    // Enter while a Korean, Chinese or Japanese word is still being put
    // together ends the word; it does not send (keyCode 229 is a browser's
    // "the input method has this key").
    if (event.nativeEvent.isComposing || event.keyCode === 229) return;
    if (suggest.keyDown(event)) return;
    if (snippet && snippetKey(event.nativeEvent)) return void (event.preventDefault(), snippet());
    // Which Enter sends (환경설정 › 고급): in a code block, ⇧Enter when the
    // reader chose so; with Enter for a new line, ⌘Enter; else Enter alone —
    // none on a phone, whose return starts a new line (phoneKeys).
    const inCode = prefNow("code_enter_newline") === "true" && editor.current !== null && kindOf(lineAt(editor.current)) === "pre";
    const sends = event.key === "Enter" && !phoneKeys() && (inCode ? event.shiftKey : prefNow("enter_newline") === "true" ? event.metaKey || event.ctrlKey : !event.shiftKey);
    if (sends) {
      event.preventDefault();
      send();
      return;
    }
    if ((event.metaKey || event.ctrlKey) && !event.shiftKey && (event.code === "KeyZ" || event.key === "z") && props.onUndoSend && !hasContent()) {
      event.preventDefault();
      props.onUndoSend();
      return;
    }
    const up = props.onUp && upFromField(event, hasContent(), editor.current);
    if (typeof up === "boolean") return void (event.preventDefault(), props.onUp?.(up));
    lineKeys(event, editor.current, { format, setKind, inlineCode, kept: keepDraft });
  }

  return (
    <div
      className="m-composer"
      ref={clearOfCard}
      onDragOver={(event) => props.onSendFiles && event.dataTransfer.types.includes("Files") && event.preventDefault()}
      onDrop={(event) => {
        if (!props.onSendFiles || event.dataTransfer.files.length === 0) return;
        event.preventDefault();
        attach.add([...event.dataTransfer.files]);
      }}
    >
      {failed && <FailedLine t={t} why={failed} todo={Boolean(props.addLabel)} onClose={() => setFailed(null)} />}
      {scheduled && !thread && (
        <div className="m-scheduled-banner">
          <I.Clock size={16} />
          <span>{t("willSend", { when: whenLabel(t, language, scheduled.at) })}</span>
          <button type="button" className="m-marker-link" onClick={props.onSeeScheduled}>{t("seeScheduled")}</button>
        </div>
      )}
      {suggest.list}
      <FormatTools
        t={t}
        hidden={!showTools}
        plain={Boolean(props.addLabel)}
        kind={() => (editor.current ? blockAt(editor.current) : "p")}
        format={format}
        setKind={setKind}
        inlineCode={inlineCode}
        divider={divider}
        link={() => {
          const selection = window.getSelection();
          linkRange.current = selection && selection.rangeCount > 0 ? selection.getRangeAt(0).cloneRange() : null;
          setLink({ text: chosenWords(), url: "" });
        }}
      />
      {current?.kind === "channel" && !thread && !ready && !props.editing && !props.inlineEdit && (
        <ShareGreeting t={t} channel={current.id} box={editor} onFilled={() => (setReady(true), keepDraft())} />
      )}
      <div
        ref={editor}
        className={`m-editor${ready ? "" : " m-blank"}`}
        contentEditable
        spellCheck={spelled}
        role="textbox"
        aria-multiline="true"
        aria-label={placeholder}
        data-placeholder={placeholder}
        onKeyDown={onKeyDown}
        onFocus={() => editor.current && ensureLines(editor.current)}
        onInput={lookForMention}
        onCompositionStart={() => ((wordLines.current = linesAtWord(editor.current)), composing.begun())}
        onCompositionEnd={(event) => {
          composing.done(event.data);
          lookForMention();
        }}
        onBlur={() => {
          const selection = window.getSelection();
          if (props.tools && selection?.rangeCount && editor.current?.contains(selection.anchorNode)) toolRange.current = selection.getRangeAt(0).cloneRange();
        }}
        onCopy={(event) => copyWhole(event.clipboardData) && event.preventDefault()}
        onCut={(event) => {
          if (!copyWhole(event.clipboardData)) return;
          event.preventDefault();
          document.execCommand("delete");
        }}
        onPaste={(event) => {
          // Pasted words come as words, without the page's styles; pasted
          // files come into the box as its files.
          event.preventDefault();
          const words = event.clipboardData.getData("text/plain");
          // In code an address is words, as the rest of it.
          const at = window.getSelection()?.anchorNode;
          const code = blockAt(event.currentTarget) === "pre" || Boolean((at instanceof Element ? at : at?.parentElement)?.closest("code"));
          const chip = code ? null : pastedLink(words);
          if (props.onSendFiles && event.clipboardData.files.length > 0) attach.add([...event.clipboardData.files]);
          else if (chip) insertChip(event.currentTarget, chip);
          else document.execCommand("insertText", false, words);
        }}
      />
      {attach.cards}
      {recordWhy && (
        <p className="m-record-why" role="alert">
          {recordWhy} <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => setRecordWhy("")}><I.Close size={12} /></button>
        </p>
      )}
      {current && onSend && !props.inlineEdit && !props.editing && <GivenInBox t={t} box={editor} current={current} me={me?.id ?? ""} giveRef={giveRef} />}
      {thread && current?.kind === "channel" && (
        <label className="m-also">
          <input type="checkbox" checked={alsoChannel} onChange={(event) => setAlsoChannel(event.target.checked)} />
          {t("alsoSend", { channel: current.name })}
        </label>
      )}
      {over > 0 && <span className="m-over" role="status">-{over.toLocaleString(language)}</span>}
      <div className="m-composer-bottom">
        {snippet ? <AttachMenu t={t} onFiles={attach.add} onSnippet={snippet} /> : null}
        {!markup && <IconButton label={t("formatting")} onClick={() => setShowTools(!showTools)}><I.Formatting size={18} /></IconButton>}
        {emoji.button}
        <IconButton
          label={t("mention")}
          onClick={() => {
            const box = editor.current;
            if (!box) return;
            box.focus();
            ensureLines(box);
            // "@" where the caret is, after a space if it follows a word.
            const before = window.getSelection()?.anchorNode?.textContent?.slice(0, window.getSelection()?.anchorOffset) ?? "";
            document.execCommand("insertText", false, before && !/\s$/.test(before) ? " @" : "@");
          }}
        >
          <I.At size={18} />
        </IconButton>
        {props.tools?.(insertTool, attach.add)}
        {!props.addLabel && !props.takeRef && !props.inlineEdit && (
          <>
            <span className="m-composer-sep" />
            <IconButton label={t("clip")} onClick={props.onSendFiles && (() => setClipping(true))}><I.Video size={18} /></IconButton>
            <SoundRecorder t={t} onDone={attach.addClip} onFailed={setRecordWhy} />
            <span className="m-composer-sep" />
            <IconButton label={t("shortcuts")} onClick={props.slash && slashHere}><I.Slash size={18} /></IconButton>
          </>
        )}
        <ComposerSend
          t={t}
          language={language}
          kind={props.inlineEdit ? "inline" : props.addLabel ? "todo" : props.takeRef ? "note" : props.editing ? "scheduled" : "message"}
          ready={(ready || begun || (attach.has && !attach.busy)) && over === 0}
          addLabel={props.addLabel}
          canSchedule={Boolean(onSchedule)}
          onSend={(how) => void send(how)}
          onSchedule={(at) => void schedule(at)}
          onCustomTime={() => setCustom(true)}
          onCancel={props.inlineEdit?.onCancel}
        />
      </div>
      {!props.editing && !props.inlineEdit && <TypingLine t={t} place={props.place} names={props.names ?? {}} />}
      {(ready || props.editing) && !thread && !props.addLabel && !props.takeRef && !props.inlineEdit && <div className="m-newline-hint">{t("newLineHint")}</div>}
      {emoji.picker}
      {link && (
        <LinkDialog
          t={t}
          start={link}
          onClose={() => setLink(null)}
          onSave={(text, url) => {
            const box = editor.current;
            if (!box) return;
            box.focus();
            if (linkRange.current) choose(linkRange.current);
            format("insertHTML", `<a href="${escapeHTML(url).replace(/"/g, "&quot;")}">${escapeHTML(text || url)}</a>\u200b`);
            setLink(null);
          }}
        />
      )}
      {clipping && <ClipRecorder t={t} me={{ name: me?.profile?.real_name ?? "", photo: me?.profile?.image_512 }} onClose={() => setClipping(false)} onDone={attach.addClip} />}
      {custom && (
        <CustomTime
          t={t}
          maxDays={120}
          onClose={() => setCustom(false)}
          onPick={(at) => schedule(at)}
        />
      )}
    </div>
  );
}
