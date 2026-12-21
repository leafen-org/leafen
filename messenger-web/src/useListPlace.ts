// Where the reader is in a conversation's list, kept as it changes: older
// messages put above keep them where they were; a new one below brings them
// along while they are at the end (or wrote it), and is counted while they
// read further up; pictures and previews loading don't move them; a message
// gone to comes to the middle.
import { useEffect, useLayoutEffect, useRef, useState } from "react";

import type { ShownMessage } from "./Message";
import { newestThere, rowKey } from "./outgoing";
import { useSeen } from "./seen";

// How near the end counts as at it.
const NEAR = 40;

export function useListPlace(o: {
  messages: ShownMessage[];
  key: string;
  me: string;
  start: boolean;
  behind: boolean;
  jump?: { ts: string; n: number; top?: boolean };
  onOlder?: () => Promise<void>;
  onNewer?: () => Promise<void>;
  onSeen?: (ts: string) => void;
  apart?: boolean;
}) {
  const { messages, key, behind, jump } = o;
  const end = useRef<HTMLDivElement>(null);
  const box = useRef<HTMLDivElement>(null);
  // The list's edges and size as last drawn.
  const drawn = useRef({ key: "", first: "", last: "", lastAt: "", height: 0, top: 0, behind: false });
  const jumped = useRef("");
  // Whether the reader is at the newest message: they stay at it as a
  // picture or a link's preview loads, the box below grows or the window
  // narrows, until they scroll up themselves.
  const atEnd = useRef(true);
  // What came below while they read further up: how many, and the first.
  const [below, setBelow] = useState({ count: 0, first: "" });
  const newest = newestThere(messages)?.ts;
  const look = useSeen(newest, () => atEnd.current && !drawn.current.behind, o.onSeen, !o.apart);
  const toEnd = () => {
    if (atEnd.current && !drawn.current.behind) end.current?.scrollIntoView({ block: "end" });
  };
  useEffect(() => {
    const list = box.current;
    if (!list) return;
    const sized = new ResizeObserver(toEnd);
    sized.observe(list);
    // The room its end mark keeps under the last message, as a card over the list's bottom comes and goes (early.css).
    if (end.current) sized.observe(end.current, { box: "border-box" });
    // What a message gets once it is read (the card of a canvas it links to) makes the list taller, not its box.
    const grown = new MutationObserver(() => list.scrollHeight !== drawn.current.height && toEnd());
    grown.observe(list, { childList: true, subtree: true });
    list.addEventListener("load", toEnd, true);
    return () => {
      sized.disconnect();
      grown.disconnect();
      list.removeEventListener("load", toEnd, true);
    };
  }, []);
  const older = () => {
    const list = box.current;
    if (!list || o.start || !o.onOlder) return;
    if (list.scrollTop < 400 || list.scrollHeight <= list.clientHeight) void o.onOlder();
  };
  const newer = () => {
    const list = box.current;
    if (!list || !behind || !o.onNewer) return;
    if (list.scrollHeight - list.scrollTop - list.clientHeight < 400) void o.onNewer();
  };
  useLayoutEffect(() => {
    const list = box.current;
    if (!list) return;
    const first = messages[0]?.ts ?? "";
    const lowest = messages.at(-1);
    const last = lowest ? rowKey(lowest) : "";
    const before = drawn.current;
    const goTo = jump ? `${key}|${jump.ts}|${jump.n}` : "";
    const target = jump && jumped.current !== goTo ? list.querySelector<HTMLElement>(`[data-ts="${jump.ts}"]`) : null;
    if (before.key !== key) setBelow({ count: 0, first: "" });
    if (target) {
      // Pictures above it that load later would push it out of view: it is
      // brought back as each loads, for a few seconds or until the reader
      // scrolls.
      const keep = () => target.scrollIntoView({ block: jump?.top ? "start" : "center" });
      const stop = () => (list.removeEventListener("load", keep, true), list.removeEventListener("wheel", stop));
      keep();
      list.addEventListener("load", keep, true);
      list.addEventListener("wheel", stop, { once: true });
      window.setTimeout(stop, 3000);
      jumped.current = goTo;
      atEnd.current = list.scrollHeight - list.scrollTop - list.clientHeight < NEAR;
    } else if (before.key === key && last === before.last && first !== before.first && before.height) {
      list.scrollTop = list.scrollHeight - before.height + before.top;
    } else if (before.key === key && first === before.first && before.behind) {
      // Newer messages read on below the reader stay below.
    } else if (before.key !== key || !before.last) {
      atEnd.current = true;
      end.current?.scrollIntoView({ block: "end" });
    } else if (last !== before.last) {
      // What was last may be gone (deleted, or a send refused): then what is newer than it was.
      const was = messages.findIndex((message) => rowKey(message) === before.last);
      const came = was >= 0 ? messages.slice(was + 1) : messages.filter((message) => Number(message.ts) > Number(before.lastAt));
      if (atEnd.current || came.some((message) => message.user === o.me)) {
        atEnd.current = true;
        end.current?.scrollIntoView({ block: "end" });
      } else if (came.length > 0) setBelow((now) => ({ count: now.count + came.length, first: now.first || came[0]!.ts }));
    } else toEnd();
    drawn.current = { key, first, last, lastAt: lowest?.ts ?? "", height: list.scrollHeight, top: list.scrollTop, behind };
    older();
    newer();
  }, [messages, key, o.start, jump]);
  return {
    box,
    end,
    below: below.count,
    /** To the first message that came below, as the pill says. */
    toNew: () => {
      const first = box.current?.querySelector<HTMLElement>(`[data-ts="${below.first}"]`);
      (first ?? end.current)?.scrollIntoView({ block: first ? "start" : "end" });
      setBelow({ count: 0, first: "" });
    },
    /** The pill's ✕: what came is read without going to it. */
    dismiss: () => {
      setBelow({ count: 0, first: "" });
      if (newest) o.onSeen?.(newest);
    },
    onScroll: () => {
      const list = box.current;
      if (list) {
        // A scroll of the reader's own: what the list holds is as tall as it was.
        if (list.scrollHeight === drawn.current.height) atEnd.current = list.scrollHeight - list.scrollTop - list.clientHeight < NEAR;
        drawn.current = { ...drawn.current, height: list.scrollHeight, top: list.scrollTop };
        if (atEnd.current && below.count > 0) setBelow({ count: 0, first: "" });
      }
      older();
      newer();
      look();
    },
  };
}
