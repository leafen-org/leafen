// The messages the reader has sent that aren't in their list yet. Each stands
// at the end of its conversation, or of its thread, from the press on; goes
// to the server after those written before it there, so they come in the
// order they were written; and gives its place to the message the server
// made of it — told by its answer or, sooner, by the live line — known by
// the ID its sender's screen gave it (client_msg_id). Refused, it leaves the
// list, and its words go back to the box they were written in.
import { useCallback, useMemo, useRef, useState } from "react";

import { randomUUID } from "@leafen/shared-web/browserCrypto";

import { callMethod, type Answered, type Contracted } from "./api";
import { holdGivenBack } from "./deviceDrafts";
import type { ShownMessage } from "./Message";
import { broadcast as tell } from "./liveBus";
import { holdSend, leftUnanswered, letGoOfSend, signedIn, takeBack, type Unanswered } from "./unansweredSends";
import { partsOf } from "./waitingFiles";
import { goesFirst, holdBack, useWaitingRows, type Waiting } from "./waitingRows";

type Posted = Answered<Contracted["chat.postMessage"]>;
// Where a message goes: a conversation, or a thread in it and whether to the conversation too.
type To = { channel: string; thread?: string; broadcast?: boolean };

// The IDs of what was sent from this page, or taken up by it (leftSends.ts):
// such a message keeps its row as the server's takes its place.
export const sentHere = new Set<string>();
// Those of them being sent from a box now.
export const fromBox = new Set<string>();

/** What tells a message's row from another's, the same before and after the
 * server has a message sent here. */
export const rowKey = (message: ShownMessage): string => (message.client && sentHere.has(message.client) ? message.client : message.ts);

/** The newest of a list that the server has: what is on its way is nothing to have read. */
export function newestThere(list: ShownMessage[]): ShownMessage | undefined {
  for (let at = list.length - 1; at >= 0; at -= 1) if (!list[at]!.sending) return list[at];
  return undefined;
}

// A send with no answer may have arrived all the same: the same words sent
// again from the same box go under the same ID, and stand there once.
const unsure = new Map<string, { client: string; said: string }>();
// The server failed, or couldn't take it then: it says nothing of the message.
const serverCouldNot = (error: string) => error === "internal_error" || error === "service_unavailable" || /^http_5/.test(error);
export const noAnswer = (error: string) => error === "network" || serverCouldNot(error);
/** The sign-in a message went with had ended: nothing is wrong with the message, which is its writer's till they are back. */
export const signInOver = (error: string) => error === "not_authed" || error === "http_401";

/** What the server says of one it took under its ID that was deleted since,
 * from another device: it stays deleted, and goes from here without a word. */
export const DELETED = "message_deleted";

// The last call made in each conversation, which the next one waits for.
const last = new Map<string, Promise<unknown>>();
/** Makes a call that says something in a conversation, after those before it there. */
export function inTurn<Answer>(channel: string, go: () => Promise<Answer>): Promise<Answer> {
  const call = (last.get(channel) ?? Promise.resolve()).then(go);
  last.set(channel, call);
  return call;
}

const BUSY: Posted = { ok: false, error: "service_unavailable" };

/** Sends a message after those before it in its conversation; null where it
 * may go no more by then — asked as it goes, with the sign-in it goes with.
 * One just written (box) waits where one before it there still does. */
export function post(client: string, sent: Unanswered, may: () => boolean, box = false): Promise<Posted | null> {
  return inTurn(sent.channel, async () => {
    if (!may()) return null;
    if (box && goesFirst(sent.channel)) return BUSY;
    const said = { ...(sent.blocks ? { blocks: sent.blocks } : {}), ...(sent.thread ? { thread_ts: sent.thread, reply_broadcast: String(sent.broadcast) } : {}), client_msg_id: client };
    const parts = partsOf(sent.files), forwards = parts.forwards.length > 0 && { forwards: JSON.stringify(parts.forwards) };
    const files = parts.files.length > 0 && { files: JSON.stringify(parts.files.map(({ name: _name, size: _size, ...file }) => file)) };
    const answer: Posted = files && !forwards
      ? ((await callMethod("files.completeUploadExternal", { ...said, channel_id: sent.channel, initial_comment: sent.text, ...files })) as Posted)
      : await callMethod("chat.postMessage", { ...said, channel: sent.channel, text: sent.text, ...files, ...forwards });
    if (!answer.ok && serverCouldNot(answer.error)) holdBack(sent.channel);
    return answer;
  });
}

// What was sent from this page and isn't answered yet, those waiting for one
// before them too: whether the server takes each.
const going = new Set<Promise<boolean>>();

/**
 * Sends a message written just now, kept on this device from the press until
 * the server answers: `answer` is what it said; `settled` the same once the
 * message is let go of here — or, where it is sent on from where it is kept
 * (leftSends.ts), no longer its box's: elsewhere.
 */
export function deliver(client: string, sent: Unanswered): { answer: Promise<Posted>; settled: Promise<Posted> } {
  sentHere.add(client);
  fromBox.add(client);
  const box = `${sent.channel}|${sent.thread}`, by = signedIn();
  const held = holdSend(by, client, sent);
  // Its writer signed out or another in, the page is drawn anew: it stays theirs, kept for when they are back.
  const answer = post(client, sent, () => signedIn() === by, true).then((said) => said ?? new Promise<never>(() => undefined));
  const settled = answer.then(async (said): Promise<Posted> => {
    if (said.ok) return (void (await letGoOfSend(by, client)), said);
    if (!(await held)) return said;
    // What the server couldn't take then stays, and is sent again from where it is kept; so does one whose writer's
    // sign-in ended, once they are back. Another tab may have taken any other up meanwhile: then its words are sent, or
    // given back, there.
    if (serverCouldNot(said.error) || signInOver(said.error) || !(await takeBack(by, client, said.error))) return { ...said, elsewhere: true };
    // The words of one refused go from here only once they are kept as their box's again, its files with them: the page
    // may close before they are in it. One deleted elsewhere goes again as another message.
    if (said.error === DELETED || (await holdGivenBack(box, sent.text, sent.blocks, sent.files))) await letGoOfSend(by, client);
    return said;
  });
  const went = settled.then((said) => said.ok);
  going.add(went);
  void settled.then(() => (going.delete(went), fromBox.delete(client)));
  return { answer, settled };
}

/** Takes the row of a message sent here away, as its place is taken: by the server's message, by its box's words again,
 * or by the one that stands for it from now on where it is kept. */
export function rowGone(told: Posted, gone: () => void): void {
  if (told.ok || !told.elsewhere) return gone();
  tell({ type: "send_left" });
  window.setTimeout(gone, 1_500);
}

/** Once all of it is answered, whether the server has everything sent here,
 * what an earlier page left on its way too (leaving.ts). */
export async function allSent(): Promise<boolean> {
  const went = await Promise.all(going);
  return went.every(Boolean) && (await leftUnanswered(signedIn())).length === 0;
}

// When a message sent now stands, until the server says: after everything there.
let newest = 0;
function now(): string {
  newest = Math.max(newest + 1, Date.now() * 1000);
  return `${Math.floor(newest / 1_000_000)}.${String(newest % 1_000_000).padStart(6, "0")}`;
}

/** A list with what is still on its way to it at its end; the list itself where nothing is. */
export function withWaiting(list: ShownMessage[], waiting: Waiting[]): ShownMessage[] {
  if (waiting.length === 0) return list;
  const there = new Set(list.flatMap((message) => message.client ?? []));
  const left = waiting.filter((one) => !there.has(one.client));
  return left.length > 0 ? [...list, ...left.map((one) => one.message)] : list;
}

/** Why a message sent wasn't taken, null where it was — or another tab of the
 * browser saw to it meanwhile, its words no longer this box's. */
export const whyNotSent = (answer: Posted): string | null => (answer.ok || answer.elsewhere ? null : answer.error);

export function useOutgoing(me: { id: string; name: string } | null) {
  const [own, setOwn] = useState<Waiting[]>([]);
  const left = useWaitingRows();
  const meRef = useRef(me);
  meRef.current = me;

  /** Sends a message. `taken` hears the server's one as it answers, before
   * the one standing for it goes; answers what the server said. */
  const send = useCallback(async (to: To, text: string, blocks: string | undefined, taken: (answer: Posted & { ok: true }) => void): Promise<Posted> => {
    const { channel, thread = "", broadcast = false } = to;
    const box = `${channel}|${thread}`;
    const said = JSON.stringify([text, blocks, broadcast]);
    const before = unsure.get(box);
    const client = before?.said === said ? before.client : randomUUID();
    unsure.delete(box);
    const user = meRef.current;
    const message: ShownMessage = {
      ts: now(), client, sending: true, user: user?.id ?? "", name: user?.name ?? "", text,
      blocks: blocks ? JSON.parse(blocks) : undefined, ...(thread ? { thread } : {}), ...(thread && broadcast ? { subtype: "thread_broadcast" } : {}),
    };
    setOwn((all) => [...all, { client, channel, thread, broadcast, message }]);
    const on = deliver(client, { channel, thread, broadcast, text, blocks, at: Date.now() });
    const answer = await on.answer;
    if (answer.ok) taken(answer);
    const told = await on.settled;
    if (!told.ok && !told.elsewhere && noAnswer(told.error)) unsure.set(box, { client, said });
    rowGone(told, () => setOwn((all) => all.filter((one) => one.client !== client)));
    // Sent again by hand after the first was deleted elsewhere: it is another message.
    return !told.ok && told.error === DELETED ? send(to, text, blocks, taken) : told;
  }, []);

  // Those kept first, each once, as the reader's own.
  const waiting = useMemo(() => {
    if (left.length === 0) return own;
    const mine = { user: me?.id ?? "", name: me?.name ?? "" }, there = new Set(left.map((one) => one.client));
    return [...left.map((one) => ({ ...one, message: { ...one.message, ...mine } })), ...own.filter((one) => !there.has(one.client))];
  }, [left, own, me?.id, me?.name]);
  return { waiting, send };
}
