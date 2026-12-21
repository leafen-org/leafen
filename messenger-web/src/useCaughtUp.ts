// What the live line didn't carry, read again. After it was down: all of it
// — the open conversation's newest page, its open thread, its pins, and the
// workspace with its counts, saved items, drafts and to-dos. As it first
// comes up: what changed after the screens were read and before they were
// connected, each of those alone — the server's hello says how long ago it
// last sent each kind of event, and nothing is asked for where none came
// since the page opened.
import { useRef, type RefObject } from "react";

import type { Conversation } from "./Frame";
import type { LiveEvent } from "./live";
import { broadcast } from "./liveBus";
import { prefNow, readMyPrefs } from "./myPrefs";
import type { Thread } from "./raw";

// This runs as the page does, before anything of the workspace is asked for.
const opened = performance.now();

/** The kinds of event sent since the page opened, as the line's hello tells;
 * null when the server hasn't been up that long, and can't know. */
function missed(hello: LiveEvent): string[] | null {
  if (!hello.lately || typeof hello.lately !== "object") return [];
  const ago = performance.now() - opened;
  if (Number(hello.up_for) < ago) return null;
  return Object.entries(hello.lately as Record<string, number>).filter(([, sent]) => sent < ago).map(([kind]) => kind);
}

// What each kind of event changes of what is read as the messenger opens;
// whatever else there is asks for itself as the line comes up.
const PREFS = /^pref_change$/, SECTIONS = /^channel_sections_changed$/, DRAFTS = /^draft/, TODOS = /^todo_/, ACTIVITY = /^activity_changed$/, SAVED = /^star_/;
const SAID = /^(message|reaction_|pin_|file_)/, COUNTED = /^(message|all_marked)$|_marked$/;
const WORKSPACE = /^(channel|group|mpim|im|member|team|user|workspace)_(?!sections_changed|marked|huddle|connection|typing)/;

type Read = () => unknown;

export function useCaughtUp(o: {
  current: RefObject<Conversation | null>;
  thread: RefObject<Thread | null>;
  readThread: (channel: string, thread: Thread) => void;
  messages: Read;
  pins: (channel: string) => unknown;
  workspace: Read;
  counts: Read;
  saved: Read;
  sections: Read;
  drafts: Read;
  todos: Read;
  activity: Read;
}) {
  const latest = useRef(o);
  latest.current = o;
  const here = useRef(() => {
    const { current, thread, messages, pins, readThread } = latest.current;
    const open = current.current;
    if (!open) return;
    void messages();
    void pins(open.id);
    if (thread.current) readThread(open.id, thread.current);
  });
  const all = useRef(() => {
    void latest.current.workspace();
    here.current();
  });
  const first = useRef((hello: LiveEvent) => {
    const kinds = missed(hello);
    const reads = latest.current;
    if (!kinds) return all.current();
    const came = (kind: RegExp) => kinds.some((one) => kind.test(one));
    // Everything the workspace's reading reads, the preferences and the
    // counts among them.
    const workspace = came(WORKSPACE);
    if (workspace) void reads.workspace();
    else {
      if (came(PREFS)) {
        const named = () => `${prefNow("names_author")}|${prefNow("names_mention")}`;
        const before = named();
        // The names are written by two of them.
        void readMyPrefs().then(() => named() !== before && void latest.current.workspace());
      }
      if (came(COUNTED)) void reads.counts();
      if (came(SAVED)) void reads.saved();
      if (came(DRAFTS)) void reads.drafts();
      if (came(TODOS)) void reads.todos();
    }
    if (came(SAID)) here.current();
    if (came(SECTIONS)) void reads.sections();
    if (came(ACTIVITY)) void reads.activity();
    if (kinds.length > 0) broadcast({ type: "missed", kinds });
  });
  return { all: all.current, first: first.current };
}
