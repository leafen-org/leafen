// The messages an earlier page left on their way (unansweredSends.ts). Each
// shows in its conversation, or its thread, until the server has it, and is
// sent again: as the messenger opens, as the live line or the network comes
// back, and after a while otherwise, waiting longer each time. One written
// more than ten minutes ago goes only when its writer says so — it may have
// reached the server all the same, which is asked before it is said not to
// have been sent. The server
// takes each once, whichever tabs send it; refused, its words are the draft
// where they were written, or stay here where none can be kept.
import { useCallback, useEffect, useRef, useState } from "react";

import { sayWhy } from "./act";
import { callMethod, type Answered, type Contracted } from "./api";
import { listen } from "./liveBus";
import { shownKept } from "./sendFiles";
import { DELETED, fromBox, noAnswer, post, sentHere, signInOver } from "./outgoing";
import {
  beginSend, dropSend, goesByItself, leftUnanswered, letGoOfSend, onTabsTold, refuseSend, sendAnew, signedIn, stillWaits, tellTabs, type Unanswered,
} from "./unansweredSends";
import { setWaitingRows, type Waiting } from "./waitingRows";

/** One left: waits goes by itself, or isn't known about yet; else it wasn't sent. */
export type Left = { client: string; sent: Unanswered; waits: boolean };

type Doing = {
  // Whether the drafts are read: till then no words can go back to them.
  ready: boolean;
  // The server's message for one, as it is taken.
  arrived: (sent: Unanswered, answer: Contracted["chat.postMessage"]) => void;
  // Puts a refused one's words back as the draft there; whether the server has it.
  giveBack: (sent: Unanswered) => Promise<boolean>;
  // The draft at its place, as it is sent: what to do once it is — one of other words kept, one of its own gone.
  beside: (sent: Unanswered) => () => void;
  // Its words are nobody's draft any more: another tab sent or deleted it.
  gone: (sent: Unanswered) => void;
};

// Nothing the server says of the message itself: it is asked again.
const LATER = new Set(["http_429", "ratelimited"]);
const asksAgain = (answer: Answered<unknown> | null) => !answer || (!answer.ok && (noAnswer(answer.error) || signInOver(answer.error) || LATER.has(answer.error)));

const rowOf = ({ client, sent, waits }: Left): Waiting => ({
  client, channel: sent.channel, thread: sent.thread, broadcast: sent.broadcast,
  message: {
    ts: (sent.at / 1000).toFixed(6), client, sending: true, left: waits ? "waits" : "not", refused: sent.refused, user: "", name: "", text: sent.text,
    blocks: sent.blocks ? JSON.parse(sent.blocks) : undefined, ...(sent.files ? { files: sent.files.map(shownKept) } : {}),
    ...(sent.thread ? { thread: sent.thread } : {}), ...(sent.thread && sent.broadcast ? { subtype: "thread_broadcast" } : {}),
  },
});

const FIRST_WAIT_MS = 2_000;
const LONGEST_WAIT_MS = 30_000;

export function useLeftSends() {
  const [left, setLeft] = useState<Left[]>([]);
  const now = useRef(left);
  now.current = left;
  const doing = useRef<Doing | null>(null);
  // Those too old to go by themselves: what the server said of each, "" where it has none, "unasked" where it had no answer.
  const told = useRef(new Map<string, "" | "unasked">());
  const busy = useRef(false);
  const asked = useRef(false);
  const timer = useRef(0);
  const wait = useRef(FIRST_WAIT_MS);

  useEffect(() => setWaitingRows("left", left.map(rowOf)), [left]);

  const read = useCallback(async (by: string): Promise<Left[]> => {
    const all = (await leftUnanswered(by)).filter(([client]) => !fromBox.has(client));
    for (const [client] of all) sentHere.add(client);
    const next = all.map(([client, sent]) => ({ client, sent, waits: goesByItself(sent) || (!sent.refused && !told.current.has(client)) }));
    setLeft((was) => (was.length === 0 && next.length === 0 ? was : next));
    return next;
  }, []);

  const round = useCallback(async (): Promise<Left[]> => {
    const by = signedIn();
    // A conversation's messages go in the order they were written: those after one with no answer wait too.
    const stopped = new Set<string>();
    for (const { client, sent } of await read(by)) {
      if (sent.refused || !doing.current?.ready || stopped.has(sent.channel)) continue;
      if (!goesByItself(sent)) {
        if (told.current.get(client) === "" || signedIn() !== by) continue;
        const answer = await callMethod("chat.postMessage", { channel: sent.channel, text: sent.text || sent.files?.[0]?.name || "", client_msg_id: client, sent_already: "true" });
        if (answer.ok || answer.error === DELETED) {
          doing.current.gone(sent);
          tellTabs(sent);
          await letGoOfSend(by, client);
        } else told.current.set(client, asksAgain(answer) ? "unasked" : "");
        await read(by);
        continue;
      }
      if (!(await beginSend(by, client))) continue;
      const kept = doing.current.beside(sent);
      const answer = await post(client, sent, () => signedIn() === by && goesByItself(sent));
      if (answer?.ok || answer?.error === DELETED) {
        if (answer.ok) doing.current.arrived(sent, answer);
        kept();
        tellTabs(sent);
        if (await letGoOfSend(by, client)) tellTabs();
      } else if (asksAgain(answer)) {
        stopped.add(sent.channel);
        await stillWaits(by, client);
      } else if (answer && (await refuseSend(by, client, answer.error))) {
        sayWhy(answer.error);
        // Its files gone from the server, the row that says it wasn't sent names them.
        if (answer.error !== "file_not_found" && (await doing.current.giveBack(sent))) await letGoOfSend(by, client);
        tellTabs();
      }
      await read(by);
    }
    return read(by);
  }, [read]);

  const run = useCallback(async () => {
    asked.current = true;
    if (busy.current) return;
    busy.current = true;
    window.clearTimeout(timer.current);
    let all: Left[] = [];
    while (asked.current) {
      asked.current = false;
      all = await round();
    }
    busy.current = false;
    if (!all.some((one) => one.waits || told.current.get(one.client) === "unasked")) return;
    timer.current = window.setTimeout(() => void run(), wait.current);
    wait.current = Math.min(wait.current * 2, LONGEST_WAIT_MS);
  }, [round]);

  useEffect(() => {
    const soon = () => {
      wait.current = FIRST_WAIT_MS;
      void run();
    };
    const hear = (gone: Unanswered | null) => {
      if (gone) doing.current?.gone(gone);
      soon();
    };
    const stops = [listen((event) => (event.type === "hello" || event.type === "send_left") && soon()), onTabsTold(hear)];
    window.addEventListener("online", soon);
    return () => {
      for (const stop of stops) stop();
      window.removeEventListener("online", soon);
      window.clearTimeout(timer.current);
    };
  }, [run]);

  /** Sends one again, its writer asking. */
  const again = useCallback(async (client: string) => {
    setLeft((all) => all.map((one) => (one.client === client ? { ...one, waits: true } : one)));
    if (await sendAnew(signedIn(), client)) tellTabs();
    wait.current = FIRST_WAIT_MS;
    await run();
  }, [run]);

  /** Deletes one: no tab sends it any more. */
  const drop = useCallback(async (client: string) => {
    const gone = now.current.find((one) => one.client === client)?.sent;
    setLeft((all) => all.filter((one) => one.client !== client));
    if (await dropSend(signedIn(), client)) tellTabs(gone);
    else await run();
  }, [run]);

  return { left, doing, run, again, drop };
}
