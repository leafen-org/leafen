// What a message box holds, taken to go: sent or scheduled, with its files, or
// saved as the message edited, the box emptied only once it is on its way,
// and put back — or kept as that place's draft, the box gone — when it didn't
// go, so it is never lost. Composer.tsx is the box itself.
import { keyboardAnew } from "@leafen/shared-web/keyboardAnew";
import { useRef, type Dispatch, type MutableRefObject, type RefObject, type SetStateAction } from "react";

import { KEPT, mayShare, reachOf } from "./askShare";
import { BOX_LIMIT } from "./boxLimit";
import { boxTaken, caretToEnd, giveBack, type Composing } from "./boxWords";
import { emptyBox } from "./editing";
import type { Conversation } from "./Frame";
import { joinWords } from "./joinedWords";
import { openSnippet } from "./snippetKeys";
import { fromEditor, toText, trimmedStart, type RichElement } from "./richtext";
import type { Said } from "./scheduled";
import type { SentFile, ShownFile } from "./sendFiles";
import type { SlashBox } from "./slash";
import type { useAttachments } from "./useAttachments";
import type { useBoxDraft } from "./useBoxDraft";
import { sharesFiles, withGiven, type WaitingFile } from "./waitingFiles";

// Why a send failed at a place whose box had gone by then (another
// conversation opened), told when the box there opens again.
export const failedAt = new Map<string, string>();

/** What a box held, taken to be sent — with putting it back, saying why,
 * when it didn't go — or that it was empty, or refused (too long) and kept. */
// What a window's own button takes from its box: its words, and the files put in it where it takes files.
export type Taken = { text: string; blocks: string; restore: (why: string) => void; files?: SentFile[] } | "empty" | "refused";
// The same still in the box, with emptying it, and its words as written, for
// what decides whether they are a command.
type Held = (Exclude<Taken, string> & { empty: () => void; typed: string }) | "empty" | "refused";

/** What a sent message edited in place says now, with the files it is to have and those new as this page shows them. */
export type MessageEdits = (text: string, blocks: string | undefined, files: WaitingFile[], shown: ShownFile[]) => Promise<string | null>;
// What a scheduled message being edited does, with the files it goes with.
export type ScheduledEdits = (said: Said) => Promise<string | null>;

export function useBoxSend(o: {
  editor: RefObject<HTMLDivElement | null>;
  picked: Record<string, string>;
  setPicked: Dispatch<SetStateAction<Record<string, string>>>;
  clearSuggestions: () => void;
  composing: Composing;
  kept: ReturnType<typeof useBoxDraft>;
  keepDraft: () => void;
  files: () => WaitingFile[];
  attach: ReturnType<typeof useAttachments>;
  me: string;
  alsoChannel: boolean;
  setReady: (ready: boolean) => void;
  setBegun: (begun: boolean) => void;
  setOver: (over: number) => void;
  setFailed: (why: string | null) => void;
  setCustom: (custom: boolean) => void;
  current?: Conversation;
  // It writes in the thread of a comment, which is in no conversation.
  comment?: boolean;
  place?: string;
  onSend?: (text: string, alsoChannel: boolean, blocks?: string) => Promise<string | null> | void;
  onSendFiles?: (text: string, blocks: string | undefined, files: SentFile[], shown: ShownFile[]) => Promise<string | null>;
  onSchedule?: (said: Said, at: Date) => Promise<string | null> | void;
  onDraft?: (text: string, blocks: string, files: WaitingFile[]) => Promise<boolean> | void;
  slash?: SlashBox;
  takeRef?: MutableRefObject<(() => Taken) | null>;
  editing?: { onSave: ScheduledEdits; onSendNow: ScheduledEdits; onToDraft?: ScheduledEdits };
  inlineEdit?: { onSave: MessageEdits };
}) {
  const { editor, kept, composing, attach, current } = o;
  // What came back here once the box was gone, as it was written one after another.
  const backHere = useRef<RichElement[]>([]);
  // What its cards of canvases and lists give the people it goes to, first.
  const giveRef = useRef<(() => (() => Promise<string | null>) | null) | null>(null);

  // What the box holds, as rich text blocks and their text, with emptying it
  // and a way to put it back when sending it failed; the canvases and lists put
  // in it (put) go in its words, as their links. A message over the most it
  // may hold is refused here, the box kept.
  function held(anyLength = false, put: WaitingFile[] = []): Held {
    const box = editor.current;
    if (!box) return "empty";
    const elements = fromEditor(box, o.picked);
    const text = toText(elements);
    const writes = text.trim() || elements.some((element) => element.type === "rich_text_divider");
    const links = put.some((one) => one.given);
    if (!writes && !links) return "empty";
    if (text.length > BOX_LIMIT && !anyLength) return (o.setOver(text.length - BOX_LIMIT), "refused");
    const written = box.innerHTML;
    const named = o.picked;
    const keep = o.onDraft;
    // Sent without the spaces it begins with, its text as its blocks.
    const going = links ? withGiven(writes ? trimmedStart(elements) : [], put) : trimmedStart(elements);
    const said = toText(going);
    const blocks = JSON.stringify([{ type: "rich_text", elements: going }]);
    const place = o.place;
    const empty = () => {
      kept.taken();
      o.setPicked({});
      o.clearSuggestions();
      o.setReady(false);
      o.setBegun(false);
      o.setOver(0);
      o.setFailed(null);
      boxTaken(box);
      emptyBox(box);
      keyboardAnew(box);
    };
    // A send that failed puts what was written back — above what has been
    // written since, once no word is being put together there, or, the box
    // gone (another conversation opened), as that place's draft — so it is
    // never lost.
    const restore = (reason: string) => {
      // One kept back by its sender says nothing went wrong.
      const why = reason === KEPT ? "" : reason;
      const isBack = kept.mounted.current ? kept.comingBack(elements) : undefined;
      composing.whenDone(() => {
        isBack?.();
        if (!kept.mounted.current || !editor.current) {
          backHere.current = joinWords(backHere.current, elements);
          const all = joinWords(backHere.current, kept.lastKept.current ?? []);
          keep?.(toText(all), JSON.stringify([{ type: "rich_text", elements: all }]), o.files());
          if (place) failedAt.set(place, why);
          return;
        }
        giveBack(editor.current, written);
        o.setPicked((now) => ({ ...named, ...now }));
        o.setReady(Boolean(writes));
        o.setFailed(why);
        o.keepDraft();
      });
    };
    return { text: said.trim() ? said : "---", blocks, restore, empty, typed: text };
  }
  // Begins what is done with the box's words, and empties the box only then:
  // whatever goes wrong with the box, the words are on their way already.
  function hand<Answer>(words: Held, begin: () => Promise<Answer>): Promise<Answer> {
    const going = begin();
    if (typeof words !== "string") words.empty();
    return going;
  }

  if (o.takeRef) {
    o.takeRef.current = () => {
      // Its files go with its words once all are up; one going up, or one that didn't, keeps all here.
      if (attach.has && (attach.busy || attach.failed)) return "refused";
      const words = held();
      if (words === "refused" || !attach.has) return (typeof words !== "string" && words.empty(), words);
      const files = attach.files(), box = attach.take(), had = words === "empty" ? null : words;
      had?.empty();
      return { text: had?.text ?? "", blocks: had?.blocks ?? "", files, restore: (why) => (box.back(), had ? had.restore(why) : o.setFailed(why)) };
    };
  }

  // The box's words made a snippet (⇧⌘Enter, + › 텍스트 코드조각): out of the
  // box at once, and back in it — or kept as its place's draft, the box gone —
  // unless the snippet is made, so they are never lost; it goes where the box
  // writes, its thread too, unless another place is chosen.
  const sendHere = o.takeRef ? undefined : o.onSendFiles;
  const snippet = sendHere && (() => {
    const text = editor.current?.innerText.replace(/\n$/, "") ?? "", words = held(true);
    if (typeof words !== "string") words.empty();
    const lent = typeof words !== "string" && text.trim() !== "";
    // Back, the caret is at their end, where writing goes on.
    const back = () => {
      if (typeof words === "string") return;
      words.restore(KEPT);
      requestAnimationFrame(() => editor.current && (editor.current.focus(), caretToEnd(editor.current)));
    };
    const threadTs = o.place?.split("|")[1] || undefined;
    openSnippet({ text: lent ? text : "", back, current, thread: Boolean(threadTs) || Boolean(o.comment), threadTs, send: sendHere });
  });

  // Whether the files put in the box are all up, for something to be done with them: one going up is waited for, and
  // one that didn't says so.
  function filesUp(): boolean {
    if (attach.failed) o.setFailed("upload_failed");
    return !attach.busy && !attach.failed;
  }
  // The box's words and files handed on together, back in it — or kept as its place's draft — when that went wrong.
  async function handAll(words: Held, begin: () => Promise<string | null | void | undefined>): Promise<boolean> {
    const box = attach.has ? attach.take() : null;
    const why = await hand(words, begin);
    if (!why) return true;
    box?.back();
    if (typeof words !== "string") words.restore(why);
    else o.setFailed(why);
    return false;
  }

  // What it says and goes with, to be sent later.
  const saidOf = (words: Exclude<Held, "refused">, files: WaitingFile[]): Said => ({
    text: words === "empty" ? "" : words.text, blocks: words === "empty" ? undefined : words.blocks, files, broadcast: o.alsoChannel,
  });

  async function send(how: "save" | "now" | "draft" = "save") {
    // What goes is all that is in the box, or nothing: a file that isn't
    // up, or words too long, stop it there.
    if (attach.has && !filesUp()) return;
    const edit = o.editing;
    if (attach.has && !edit && sharesFiles(o.files()) && current && !(await mayShare("file", reachOf(current)))) return;
    if (o.inlineEdit) {
      const words = held(), files = o.files(), shown = attach.shown(o.me), { onSave } = o.inlineEdit;
      if (words === "refused" || (words === "empty" && files.length === 0)) return;
      return void handAll(words, () => (words === "empty" ? onSave("", undefined, files, shown) : onSave(words.text, words.blocks, files, shown)));
    }
    const give = giveRef.current?.();
    if (give && current && !(await mayShare("canvas", reachOf(current)))) return;
    if (edit) {
      const words = held(), waiting = o.files();
      if (words === "refused" || (words === "empty" && waiting.length === 0)) return;
      const run = how === "now" ? edit.onSendNow : (how === "draft" && edit.onToDraft) || edit.onSave;
      return void handAll(words, async () => (await give?.()) ?? (await run(saidOf(words, waiting))));
    }
    if (attach.has && o.onSendFiles) {
      const words = held(false, o.files()), sendFiles = o.onSendFiles;
      if (words === "refused") return;
      const pictures = attach.pictures(), files = attach.files(), shown = attach.shown(o.me);
      const text = words === "empty" ? "" : words.text, blocks = words === "empty" ? undefined : words.blocks;
      const went = await handAll(words, async () => (await give?.()) ?? (files.length ? await sendFiles(text, blocks, files, shown) : await o.onSend?.(text, o.alsoChannel, blocks)));
      return went ? void attach.remind(pictures) : undefined;
    }
    const taken = held();
    if (typeof taken === "string") return;
    const command = o.slash?.run(taken.typed);
    if (command !== undefined) {
      const why = await hand(taken, async () => command);
      // A command that ran is no draft here, as a sent message isn't; one that didn't is put back.
      if (why) taken.restore(why);
      else o.onDraft?.("", "", attach.waiting());
      return;
    }
    const why = await hand(taken, async () => (give && (await give())) ?? o.onSend?.(taken.text, o.alsoChannel, taken.blocks));
    if (why) taken.restore(why);
  }

  async function schedule(at: Date) {
    o.setCustom(false);
    if (attach.has && !filesUp()) return;
    if (sharesFiles(o.files()) && current && !(await mayShare("file", reachOf(current)))) return;
    const give = giveRef.current?.();
    if (give && current && !(await mayShare("canvas", reachOf(current)))) return;
    const words = held(), waiting = o.files();
    if (words === "refused" || (words === "empty" && waiting.length === 0)) return;
    const went = await handAll(words, async () => (give && (await give())) ?? o.onSchedule?.(saidOf(words, waiting), at));
    // What is scheduled is no longer a draft here.
    if (went) o.onDraft?.("", "", attach.waiting());
  }

  return { send, schedule, giveRef, snippet };
}
