// What the reader hasn't read, in one place, Unreads (⇧⌘A, and in the sidebar
// by Preferences › Home): each conversation with unread messages under a band
// that stays at the list's top while its messages go by — ▾ folds it (→ ←), how
// many, Mark as read (Esc for the one at the top, where its band says so) —,
// ⇧Page Up ⇧Page Down the conversation before or after, the kinds and the order
// chosen at the top, and Mark all messages as read at the bottom. A
// conversation read here stays as a line saying so, with Undo, till the last of
// them is: then the page says all is read, with Undo for them all. Which there
// are, and how many in each, is the sidebar's to say, as the page opens; what
// comes after waits for the button at the top (unreadsTaken.ts).
import { useEffect, useRef, useState, type ReactNode } from "react";
import { aheadKey } from "@leafen/shared-web/readingSides";

import { act } from "./act";
import { MarkOf } from "./channelMark";
import { conversationName, type Channel, type Conversation, type Group, type Person } from "./Frame";
import * as I from "./icons";
import { useLive } from "./liveBus";
import { Pick } from "./Pick";
import { UnreadMessages, type ActionsIn } from "./UnreadMessages";
import { WorkspaceIcon } from "./ui";
import { useTaken, type Taken, type Waiting } from "./unreadsTaken";
import { busy } from "./useShortcuts";
import { formatNumber, type Word, type Words } from "./words";
import "./unreads.css";

type Kind = "all" | "stars" | "code" | "channels" | "dms" | "apps";
type Order = "sidebar" | "alpha" | "recommended" | "newest" | "oldest";

// The kinds in their order, each with its word and what is of it.
const KINDS: [Kind, Word, (one: Waiting) => boolean][] = [
  ["all", "unreadsAll", () => true],
  ["stars", "starredSection", (one) => one.starred],
  ["code", "codeChannelKind", (one) => one.code],
  ["channels", "unreadsChannels", (one) => one.place.kind === "channel" && !one.code],
  ["dms", "unreadsDms", (one) => one.place.kind !== "channel" && !one.app],
  ["apps", "unreadsApps", (one) => one.app],
];

// The most the server counts unread in one conversation.
const COUNTED = 1000;

export function UnreadsPage(props: {
  t: Words;
  language: string;
  workspace: string;
  names: Record<string, string>;
  sidebar: { channels: Channel[]; talks: Person[]; groups: Group[] };
  muted?: Set<string>;
  placeOf: (id: string) => Conversation | null;
  lastRead: (id: string) => string;
  // One conversation read as far as the page has it; every one to its end.
  onRead: (id: string, upTo?: string) => void;
  onAllRead: () => () => void;
  onOpen: (conversation: Conversation) => void;
  actionsIn: ActionsIn;
}) {
  const { t, language, names, sidebar } = props;
  const [kind, setKind] = useState<Kind>("all");
  const [order, setOrder] = useState<Order>("recommended");
  const [folded, setFolded] = useState<Set<string>>(new Set());
  // The conversation whose band is at the list's top: Esc's, → ←'s.
  const [top, setTop] = useState("");
  const list = useRef<HTMLDivElement>(null);
  // A muted conversation waits nowhere here, a mention in it too.
  const unread = (one: { unread?: number; latest?: number; starred?: boolean }, id: string, mentions: number, more: { app?: boolean; code?: boolean } = {}): Waiting[] => {
    const place = (one.unread ?? 0) > 0 && !props.muted?.has(id) ? props.placeOf(id) : null;
    return place ? [{ id, place, latest: one.latest ?? 0, count: one.unread ?? 0, mentions, starred: Boolean(one.starred), app: Boolean(more.app), code: Boolean(more.code) }] : [];
  };
  // In the sidebar's order: its channels, then its direct messages.
  const { taken, done, filled, fresh, read, undo: unreadAgain, fill } = useTaken([
    ...sidebar.channels.flatMap((one) => unread(one, one.id, one.mentions ?? 0, { code: one.agent })),
    ...sidebar.groups.flatMap((one) => unread(one, one.id, one.unread ?? 0)),
    ...sidebar.talks.flatMap((one) => (one.conversation ? unread(one, one.conversation, one.unread ?? 0, { app: Boolean(one.bot) }) : [])),
  ], props.lastRead);
  const name = (one: Waiting) => (one.place.kind === "channel" ? one.place.name : conversationName(one.place));
  const at = KINDS.findIndex(([one]) => one === kind);
  const kept = taken.filter(KINDS[at]![2]);
  const sorted = [...kept].sort(
    order === "alpha" ? (a, b) => name(a).localeCompare(name(b), language)
      : order === "newest" ? (a, b) => b.latest - a.latest
      : order === "oldest" ? (a, b) => a.latest - b.latest
      // Recommended: who called on the reader, direct messages, then the newest.
      : order === "recommended" ? (a, b) => Number(b.mentions > 0) - Number(a.mentions > 0) || Number(b.place.kind !== "channel") - Number(a.place.kind !== "channel") || b.latest - a.latest
      : () => 0,
  );
  const left = sorted.filter((one) => !done.has(one.id));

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
  useEffect(settle, [sorted.map((one) => one.id + (done.has(one.id) ? "." : "")).join(), folded]);
  // And as the list takes its size: a page opened behind another (a phone's) has none at first.
  useEffect(() => {
    const box = list.current;
    if (!box) return;
    const watch = new ResizeObserver(onScroll);
    watch.observe(box);
    return () => watch.disconnect();
  }, []);

  const markRead = (one: Waiting) => {
    read(one.id);
    // What came since isn't on the page: it stays unread.
    props.onRead(one.id, one.latest ? one.latest.toFixed(6) : undefined);
  };
  // Undo: conversations read up to where they were before, unread again.
  const undo = (some: Taken[]) => {
    unreadAgain(some.map((one) => one.id));
    for (const one of some) void act("conversations.mark", { channel: one.id, ts: Number(one.from) > 0 ? one.from : "0.000001" }, () => read(one.id));
  };
  // Everything of the kind shown read, and what takes that back.
  const allBack = useRef<(() => void) | null>(null);
  const readAll = () => {
    const every = kind === "all" && fresh === 0;
    allBack.current = every ? props.onAllRead() : null;
    for (const one of left) every ? read(one.id) : markRead(one);
  };
  const undoAll = () => {
    const back = allBack.current;
    allBack.current = null;
    if (!back) return undo(sorted);
    back();
    unreadAgain(sorted.map((one) => one.id));
  };
  const fold = (id: string, open: boolean) => setFolded((now) => (open ? new Set([...now].filter((one) => one !== id)) : new Set([...now, id])));

  // The keys of the page: Esc (useShortcuts.ts) reads the conversation at the
  // top — or the one whose band is focused —, → ← open and fold it, ⇧Page Up
  // ⇧Page Down go to the one before or after.
  const keys = useRef({ left, top, fold, folded });
  keys.current = { left, top, fold, folded };
  const target = (from: EventTarget | null) => {
    const band = from instanceof HTMLElement && !from.closest(".m-message") ? from.closest<HTMLElement>(".m-unreads-one:not(.m-unreads-done)") : null;
    const id = band?.dataset.id ?? keys.current.top;
    return keys.current.left.find((one) => one.id === id);
  };
  useLive((event) => {
    if (event.type !== "unreads_read_current") return;
    // One folded away isn't read: its messages aren't before the reader.
    const one = target(document.activeElement);
    if (one && !keys.current.folded.has(one.id)) markRead(one);
  });
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.metaKey || event.ctrlKey || event.altKey || event.defaultPrevented || busy(event.target)) return;
      const box = list.current;
      if (event.key === "Enter" && !event.shiftKey && !(event.target instanceof HTMLElement && event.target.closest("button, a, [role=button]"))) {
        box?.querySelector<HTMLElement>("[data-fresh]")?.click();
      } else if (!event.shiftKey && (event.key === "ArrowRight" || event.key === "ArrowLeft")) {
        // On a message, → opens its thread (Message.tsx).
        if (event.target instanceof HTMLElement && event.target.closest(".m-message")) return;
        const one = target(event.target);
        if (!one) return;
        event.preventDefault();
        keys.current.fold(one.id, event.key === aheadKey());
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

  const fillAnew = () => (fill(), list.current?.scrollTo({ top: 0 }));
  const marks: Record<Kind, ReactNode> = {
    all: <span className="m-unreads-mark" aria-hidden="true"><WorkspaceIcon workspace={props.workspace} /></span>, stars: <I.Star size={16} />, code: <I.Code size={16} />,
    channels: <I.Hash size={16} />, dms: <I.Bubbles size={16} />, apps: <I.Apps size={16} />,
  };
  // On to the kind after the one shown.
  const following = kind !== "all" ? KINDS[at + 1] : undefined;
  const onward = following && <button type="button" className="m-link-button m-unreads-onward" onClick={() => setKind(following[0])}>{marks[following[0]]}{t("unreadsGoTo", { kind: t(following[1]) })}</button>;
  const [beforeEsc = "", afterEsc = ""] = t("unreadsEsc").split("Esc");
  return (
    <div className="m-unreads">
      <div className="m-header m-unreads-head" role="toolbar" aria-label={t("toolsHead")}>
        <h1>{t("unreads")}</h1>
        <Pick<Kind> value={kind} onPick={setKind} items={KINDS.map(([one, word]) => [one, t(word), marks[one]])} />
        <Pick<Order>
          value={order}
          onPick={setOrder}
          items={[["sidebar", t("unreadsBySidebar")], ["alpha", t("unreadsByName")], ["recommended", t("unreadsRecommended")], ["newest", t("unreadsNewest")], ["oldest", t("unreadsOldest")]]}
        />
        {fresh > 0 && left.length > 0 && (
          <button type="button" className="m-unreads-fresh" onClick={fillAnew}><I.Refresh size={18} />{t("unreadsNewCount", { count: fresh })}</button>
        )}
      </div>
      <div className="m-unreads-list" ref={list} onScroll={onScroll}>
        {left.length > 0 && sorted.map((one) => {
          const open = !folded.has(one.id);
          const count = { count: one.count, countAs: one.count >= COUNTED ? `${formatNumber(COUNTED)}+` : one.count };
          const label = (
            <button type="button" className="m-unreads-name" onClick={() => props.onOpen(one.place)}>
              {one.place.kind === "channel" ? <span className="m-channel-named"><MarkOf id={one.id} size={15} />{name(one)}</span> : <><span className="m-unreads-dot" /> {name(one)}</>}
            </button>
          );
          if (done.has(one.id)) {
            return (
              <section key={one.id} className="m-unreads-one m-unreads-done" data-id={one.id} aria-label={name(one)}>
                <header tabIndex={0}>
                  <span className="m-unreads-check"><I.Check size={14} /></span>
                  {label}
                  <span className="m-unreads-end">
                    <span className="m-dim">{t("unreadsMarked", count)}</span>
                    <button type="button" className="m-link-button" onClick={() => undo([one])}>{t("undo")}</button>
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
                      <span className="m-dim">{t("unreadsCount", count)}</span>
                      {one.id === top && <span className="m-dim m-unreads-esc">{beforeEsc}<kbd className="m-cap">Esc</kbd>{afterEsc}</span>}
                      <button type="button" className="m-block-button" onClick={() => markRead(one)}>{t("markAsRead")}</button>
                    </>
                  ) : (
                    <span className="m-unreads-new">{t("unreadsNewCount", count)}<span className="m-unreads-new-dot" /></span>
                  )}
                </span>
              </header>
              {open && (
                <UnreadMessages key={filled} t={t} language={language} names={names} id={one.id} place={one.place} code={one.code} from={one.from} until={one.latest} actionsIn={props.actionsIn} />
              )}
            </section>
          );
        })}
        {left.length === 0 && (
          <div className="m-unreads-none">
            <span className="m-unreads-face" aria-hidden="true">🌿</span>
            <h2>{kind !== "all" ? t("unreadsKindDone", { kind: t(KINDS[at]![1]) }) : t(sorted.length > 0 ? "unreadsDone" : "unreadsNone")}</h2>
            {kind !== "all" ? <button type="button" className="m-outline" onClick={() => setKind("all")}>{t("unreadsShowAll")}</button>
              : fresh > 0 && (
                <>
                  {/* Enter shows them too, whatever has the keys here. */}
                  <button type="button" className="m-green" data-fresh onClick={fillAnew}>{t("unreadsNewCount", { count: fresh })}</button>
                  <span className="m-dim m-unreads-enter">{t("unreadsEnter")}</span>
                </>
              )}
            {onward}
          </div>
        )}
        {left.length > 0 && (
          <div className="m-unreads-end-all">
            <button type="button" className="m-outline" onClick={readAll}>{t("unreadsReadAll")}</button>
            {onward}
          </div>
        )}
      </div>
      {left.length === 0 && sorted.length > 0 && (
        <p className="m-unreads-foot" role="status">{t("unreadsAllMarked")} <button type="button" className="m-link-button" onClick={undoAll}>{t("undo")}</button></p>
      )}
    </div>
  );
}
