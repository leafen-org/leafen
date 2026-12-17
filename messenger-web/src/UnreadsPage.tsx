// What the reader hasn't read, in one place, as Slack's Unreads (⇧⌘A, and
// in the sidebar by Preferences › Home): each conversation with unread
// messages under a band that stays at the list's top while its messages go
// by — ▾ folds it (→ ←), how many, Mark as read (Esc for the one at the top,
// where its band says so) —, ⇧Page Up ⇧Page Down the conversation before or
// after, the kinds and the order chosen at the top, and Mark all messages as
// read at the bottom. A conversation read here stays as a line saying so,
// with Undo, while the page is open. Which there are, and how many in each,
// is the sidebar's to say. Slack's "Code channels" kind is Slack Code's; the
// messenger has none.
import { useEffect, useRef, useState } from "react";

import { act } from "./act";
import { conversationName, type Channel, type Conversation, type Group, type Person } from "./Frame";
import * as I from "./icons";
import { useLive } from "./liveBus";
import { Pick } from "./Pick";
import { UnreadMessages, type ActionsIn } from "./UnreadMessages";
import { busy } from "./useShortcuts";
import type { Words } from "./words";

type Kind = "all" | "channels" | "dms" | "apps";
type Order = "sidebar" | "alpha" | "recommended" | "newest" | "oldest";
type Waiting = { id: string; place: Conversation; latest: number; count: number; mentions: number; app: boolean };
// A conversation read on the page, and where it was read to before.
type Done = Waiting & { before: string };
type Shown = Waiting & { done?: Done; from?: string };

// The most the server counts unread in one conversation.
const COUNTED = 1000;

export function UnreadsPage(props: {
  t: Words;
  language: string;
  names: Record<string, string>;
  sidebar: { channels: Channel[]; people: Person[]; groups: Group[] };
  placeOf: (id: string) => Conversation | null;
  lastRead: (id: string) => string;
  // One conversation read to its end; every one.
  onRead: (id: string) => void;
  onAllRead: () => void;
  onOpen: (conversation: Conversation) => void;
  actionsIn: ActionsIn;
}) {
  const { t, language, names, sidebar } = props;
  const [kind, setKind] = useState<Kind>("all");
  const [order, setOrder] = useState<Order>("recommended");
  const [folded, setFolded] = useState<Set<string>>(new Set());
  const [done, setDone] = useState<Map<string, Done>>(new Map());
  // Conversations put back unread (Undo) until the sidebar counts them again.
  const [back, setBack] = useState<Map<string, Done>>(new Map());
  // The conversation whose band is at the list's top: Esc's, → ←'s.
  const [top, setTop] = useState("");
  const list = useRef<HTMLDivElement>(null);
  const unread = <One extends { id: string; unread?: number; latest?: number }>(one: One, id: string, mentions: number, app: boolean): Waiting[] => {
    const place = (one.unread ?? 0) > 0 ? props.placeOf(id) : null;
    return place ? [{ id, place, latest: one.latest ?? 0, count: one.unread ?? 0, mentions, app }] : [];
  };
  // In the sidebar's order: its channels, then its direct messages.
  const waiting = [
    ...sidebar.channels.flatMap((one) => unread(one, one.id, one.mentions ?? 0, false)),
    ...sidebar.groups.flatMap((one) => unread(one, one.id, one.unread ?? 0, false)),
    ...sidebar.people.flatMap((one) => (one.conversation ? unread(one, one.conversation, one.unread ?? 0, Boolean(one.bot)) : [])),
  ];
  const counted = new Set(waiting.map((one) => one.id));
  // Read here, a conversation stays a line saying so — unless something came since.
  const newer = new Set(waiting.filter((one) => done.has(one.id) && one.latest > done.get(one.id)!.latest).map((one) => one.id));
  const all: Shown[] = [
    ...waiting.filter((one) => !done.has(one.id) || newer.has(one.id)).map((one) => ({ ...one, from: back.get(one.id)?.before })),
    ...[...back.values()].filter((one) => !counted.has(one.id)).map((one) => ({ ...one, from: one.before })),
    ...[...done.values()].filter((one) => !newer.has(one.id)).map((one) => ({ ...one, done: one })),
  ];
  useEffect(() => {
    if ([...back.keys()].some((id) => counted.has(id))) setBack((now) => new Map([...now].filter(([id]) => !counted.has(id))));
  });
  const name = (one: Waiting) => (one.place.kind === "channel" ? one.place.name : conversationName(one.place));
  const kept = all.filter((one) =>
    kind === "all" || (kind === "channels" ? one.place.kind === "channel" : kind === "apps" ? one.app : one.place.kind !== "channel" && !one.app));
  const sorted = [...kept].sort(
    order === "alpha" ? (a, b) => name(a).localeCompare(name(b), language)
      : order === "newest" ? (a, b) => b.latest - a.latest
      : order === "oldest" ? (a, b) => a.latest - b.latest
      // Recommended: who called on the reader, direct messages, then the newest.
      : order === "recommended" ? (a, b) => Number(b.mentions > 0) - Number(a.mentions > 0) || Number(b.place.kind !== "channel") - Number(a.place.kind !== "channel") || b.latest - a.latest
      : () => 0,
  );
  const left = sorted.filter((one) => !one.done);

  // The band at the top: the first conversation not read here whose
  // messages still reach below the list's top edge.
  const settle = () => {
    const box = list.current;
    if (!box) return;
    const edge = box.getBoundingClientRect().top + 1;
    const first = [...box.querySelectorAll<HTMLElement>(".m-unreads-one:not(.m-unreads-done)")].find((one) => one.getBoundingClientRect().bottom > edge);
    setTop(first?.dataset.id ?? "");
  };
  const settling = useRef(0);
  const onScroll = () => {
    cancelAnimationFrame(settling.current);
    settling.current = requestAnimationFrame(settle);
  };
  useEffect(settle, [sorted.map((one) => one.id + (one.done ? "." : "")).join(), folded]);
  // And as the list takes its size: a page opened behind another (a phone's) has none at first.
  useEffect(() => {
    const box = list.current;
    if (!box) return;
    const watch = new ResizeObserver(onScroll);
    watch.observe(box);
    return () => watch.disconnect();
  }, []);

  const markRead = (one: Waiting) => {
    setDone((now) => new Map(now).set(one.id, { ...one, before: props.lastRead(one.id) }));
    setBack((now) => (now.has(one.id) ? new Map([...now].filter(([id]) => id !== one.id)) : now));
    props.onRead(one.id);
  };
  // Undo: the conversation read up to where it was before, unread again.
  const undo = (one: Done) => {
    const without = (map: Map<string, Done>) => new Map([...map].filter(([id]) => id !== one.id));
    setDone(without);
    setBack((now) => new Map(now).set(one.id, one));
    void act("conversations.mark", { channel: one.id, ts: Number(one.before) > 0 ? one.before : "0.000001" }, () => {
      setBack(without);
      setDone((now) => new Map(now).set(one.id, one));
    });
  };
  const fold = (id: string, open: boolean) => setFolded((now) => (open ? new Set([...now].filter((one) => one !== id)) : new Set([...now, id])));

  // The keys of the page, as Slack's: Esc (useShortcuts.ts) reads the
  // conversation at the top — or the one whose band is focused —, → ← open
  // and fold it, ⇧Page Up ⇧Page Down go to the one before or after.
  const keys = useRef({ sorted, top, fold });
  keys.current = { sorted, top, fold };
  const target = (from: EventTarget | null) => {
    const band = from instanceof HTMLElement && !from.closest(".m-message") ? from.closest<HTMLElement>(".m-unreads-one:not(.m-unreads-done)") : null;
    const id = band?.dataset.id ?? keys.current.top;
    return keys.current.sorted.find((one) => one.id === id && !one.done);
  };
  useLive((event) => {
    if (event.type !== "unreads_read_current") return;
    const one = target(document.activeElement);
    if (one) markRead(one);
  });
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.metaKey || event.ctrlKey || event.altKey || event.defaultPrevented || busy(event.target)) return;
      const box = list.current;
      if (!event.shiftKey && (event.key === "ArrowRight" || event.key === "ArrowLeft")) {
        // On a message, → opens its thread (Message.tsx).
        if (event.target instanceof HTMLElement && event.target.closest(".m-message")) return;
        const one = target(event.target);
        if (!one) return;
        event.preventDefault();
        keys.current.fold(one.id, event.key === "ArrowRight");
      } else if (event.shiftKey && (event.key === "PageUp" || event.key === "PageDown") && box) {
        event.preventDefault();
        const sections = [...box.querySelectorAll<HTMLElement>(".m-unreads-one")];
        const edge = box.getBoundingClientRect().top;
        const at = sections.findIndex((one) => one.dataset.id === (target(event.target)?.id ?? keys.current.top));
        // Back: to the start of the one at the top when it is scrolled into, else the one before.
        const into = at >= 0 && sections[at]!.getBoundingClientRect().top < edge - 1;
        const next = sections[event.key === "PageDown" ? at + 1 : into ? at : Math.max(at - 1, 0)];
        if (next) box.scrollTop += next.getBoundingClientRect().top - edge;
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const [beforeEsc = "", afterEsc = ""] = t("unreadsEsc").split("Esc");
  return (
    <div className="m-unreads">
      <div className="m-header m-unreads-head">
        <h1>{t("unreads")}</h1>
        <Pick<Kind> value={kind} onPick={setKind} items={[["all", t("unreadsAll")], ["channels", t("unreadsChannels")], ["dms", t("unreadsDms")], ["apps", t("unreadsApps")]]} />
        <Pick<Order>
          value={order}
          onPick={setOrder}
          items={[["sidebar", t("unreadsBySidebar")], ["alpha", t("unreadsByName")], ["recommended", t("unreadsRecommended")], ["newest", t("unreadsNewest")], ["oldest", t("unreadsOldest")]]}
        />
      </div>
      <div className="m-unreads-list" ref={list} onScroll={onScroll}>
        {sorted.map((one) => {
          const open = !folded.has(one.id);
          const count = one.count >= COUNTED ? `${COUNTED.toLocaleString(language)}+` : one.count;
          const label = (
            <button type="button" className="m-unreads-name" onClick={() => props.onOpen(one.place)}>
              {one.place.kind === "channel" ? <I.Hash size={15} /> : <span className="m-unreads-dot" />} {name(one)}
            </button>
          );
          if (one.done) {
            const read = one.done;
            return (
              <section key={one.id} className="m-unreads-one m-unreads-done" data-id={one.id} aria-label={name(one)}>
                <header tabIndex={0}>
                  <span className="m-unreads-check"><I.Check size={14} /></span>
                  {label}
                  <span className="m-unreads-end">
                    <span className="m-dim">{t("unreadsMarked", { count })}</span>
                    <button type="button" className="m-link-button" onClick={() => undo(read)}>{t("undo")}</button>
                  </span>
                </header>
              </section>
            );
          }
          return (
            <section key={one.id} className="m-unreads-one" data-id={one.id} aria-label={name(one)}>
              <header tabIndex={0}>
                <button type="button" className="m-icon-button" aria-expanded={open} aria-label={name(one)} onClick={() => fold(one.id, !open)}>
                  <I.Caret size={14} />
                </button>
                {label}
                <span className="m-unreads-end">
                  {open ? (
                    <>
                      <span className="m-dim">{t("unreadsCount", { count })}</span>
                      {one.id === top && <span className="m-dim m-unreads-esc">{beforeEsc}<kbd className="m-cap">Esc</kbd>{afterEsc}</span>}
                      <button type="button" className="m-block-button" onClick={() => markRead(one)}>{t("markAsRead")}</button>
                    </>
                  ) : (
                    <span className="m-unreads-new">{t("unreadsNewCount", { count })}<span className="m-unreads-new-dot" /></span>
                  )}
                </span>
              </header>
              {open && <UnreadMessages t={t} language={language} names={names} id={one.id} place={one.place} from={one.from ?? props.lastRead(one.id)} actionsIn={props.actionsIn} />}
            </section>
          );
        })}
        {left.length === 0 && (
          <div className="m-threads-none">
            <I.CheckCircle size={40} />
            <h2>{t("unreadsNone")}</h2>
          </div>
        )}
        {left.length > 0 && (
          <button type="button" className="m-outline m-unreads-all" onClick={() => (kind === "all" ? props.onAllRead() : left.forEach((one) => props.onRead(one.id)))}>
            {t("unreadsReadAll")}
          </button>
        )}
      </div>
    </div>
  );
}
