// Comments on canvases and lists waiting to be made at a time: the reader's
// own, read once for every place that shows them — the box they were written
// in, the canvas's margin, the page of drafts and sent — and again as they change;
// and the one being written anew, in the box of its thread.
import { useEffect, useState } from "react";

import { callMethod, failure } from "./api";
import type { ScheduledComment } from "./filesWire.generated";
import { askTalk } from "./list/talkAsk";
import { broadcast, listen } from "./liveBus";
import { itsTime, scheduledBlocks, type Said } from "./scheduled";

export type { ScheduledComment };

let all: ScheduledComment[] = [];
let edited: ScheduledComment | null = null;
const listeners = new Set<() => void>();
const tell = () => listeners.forEach((listener) => listener());

const read = () => callMethod("files.comments.scheduled.list");
let asked: { turn: number; answer: ReturnType<typeof read> } | null = null;
let turns = 0;
let shown = 0;

/**
 * Reads them again; a server from before has none. onItsWay takes the reading
 * already asked for, as the screen opens; what was just changed asks anew,
 * and an answer to an earlier reading never takes the place of a later one's.
 */
export async function reloadScheduledComments(onItsWay = false) {
  const reading = (onItsWay && asked) || (asked = { turn: ++turns, answer: read() });
  const answer = await reading.answer;
  if (asked === reading) asked = null;
  // quiet: read again with the scheduled messages; those shown stay.
  if (!answer.ok || reading.turn <= shown) return;
  shown = reading.turn;
  all = answer.scheduled_comments;
  tell();
}
listen((event) => {
  if (event.type === "scheduled_comments_changed") void reloadScheduledComments();
});

function useTold() {
  const [, redraw] = useState(0);
  useEffect(() => {
    const listener = () => redraw((now) => now + 1);
    listeners.add(listener);
    return () => void listeners.delete(listener);
  }, []);
}

/** All the reader has, soonest first: those that wait, and those that couldn't be made. */
export function useScheduledComments(): ScheduledComment[] {
  useTold();
  return all;
}

/** The one of a file's being written anew now. */
export function useEditedComment(file: string): ScheduledComment | null {
  useTold();
  return edited?.file === file ? edited : null;
}

/** Opens one to be written anew: its canvas or list, the box of its thread holding what it says. */
export function editScheduledComment(one: ScheduledComment) {
  edited = one;
  if (one.kind === "list") askTalk(one.anchor);
  broadcast(one.kind === "list" ? { type: "open_list", file: one.file, item: one.anchor } : { type: "open_canvas", file: one.file, ...(one.thread ? { comment: one.thread } : {}) });
  tell();
}
const leaveEdited = (id: string) => {
  if (edited?.id !== id) return;
  edited = null;
  tell();
};

export const whenOf = (one: ScheduledComment) => new Date(one.post_at * 1000);

type At = { file: string; thread: string; anchor: string; quote?: string };

/** Has words made a comment at a time, in the place of one waiting where that is given. */
async function put(to: At, said: Said, when: Date, replaces?: string) {
  const answer = await callMethod("files.comments.schedule", {
    file: to.file, text: said.text, ...(said.blocks ? { blocks: said.blocks } : {}), ...(to.thread ? { thread: to.thread } : { anchor: to.anchor, quote: (to.quote ?? "").slice(0, 300) }),
    ...(said.files.length ? { files: "[{}]" } : {}), post_at: String(Math.floor(when.getTime() / 1000)), ...(replaces ? { replaces } : {}),
  });
  if (answer.ok) await reloadScheduledComments();
  return answer;
}
/** The same: why it couldn't, null when it waits. */
const schedule = async (...given: Parameters<typeof put>) => failure(await put(...given));

const placeOf = (one: ScheduledComment): At => ({ file: one.file, thread: one.thread ?? "", anchor: one.anchor, quote: one.quote });
const saidOf = (one: ScheduledComment): Said => ({ text: one.text, blocks: scheduledBlocks(one), files: [] });

export const rescheduleComment = (one: ScheduledComment, when: Date) => schedule(placeOf(one), saidOf(one), when, one.id);
export const commentNow = async (one: Pick<ScheduledComment, "id">) => failure(await callMethod("files.comments.scheduled.send", { id: one.id }));
export const unscheduleComment = async (one: ScheduledComment) => failure(await callMethod("files.comments.scheduled.delete", { id: one.id }));

/** What a box that comments somewhere has to do with those that wait: those of
 * its place, scheduling one, and the one it writes anew. */
export function useCommentsLater(to: At) {
  const here = useScheduledComments().filter((one) => one.file === to.file && (to.thread ? one.thread === to.thread : !one.thread && one.anchor === to.anchor));
  const waiting = here.filter((one) => !one.refused);
  const editing = useEditedComment(to.file), mine = editing && here.find((one) => one.id === editing.id);
  const id = mine?.id;
  // Closed, it is left as it was.
  useEffect(() => (id ? () => leaveEdited(id) : undefined), [id]);
  const done = async (then: () => Promise<string | null>) => {
    if (!mine) return null;
    if (!mine.refused && itsTime({ at: whenOf(mine) })) return void reloadScheduledComments(), leaveEdited(mine.id), "already_sent";
    const why = await then();
    if (!why) leaveEdited(mine.id);
    return why;
  };
  return {
    scheduled: waiting.length > 0 ? { at: whenOf(waiting[0]!), count: waiting.length } : undefined,
    onSchedule: (said: Said, when: Date) => schedule(to, said, when),
    onSeeScheduled: () => broadcast({ type: "open_scheduled" }),
    edited: mine && {
      id: mine.id,
      blocks: scheduledBlocks(mine) ? mine.blocks : [{ type: "rich_text", elements: [{ type: "rich_text_section", elements: [{ type: "text", text: mine.text }] }] }],
      editing: {
        onSave: async (said: Said) => {
          const why = await done(() => schedule(to, said, whenOf(mine), mine.id));
          if (!why) broadcast({ type: "open_scheduled" });
          return why;
        },
        onSendNow: (said: Said) => done(async () => {
          // First what is written over it, then that at once.
          const anew = await put(to, said, new Date(Math.max(Date.now() + 60_000, whenOf(mine).getTime())), mine.id);
          return anew.ok ? commentNow(anew.scheduled_comment) : anew.error;
        }),
      },
    },
  };
}
