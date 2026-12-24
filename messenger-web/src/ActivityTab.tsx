// The Activity tab: over the whole width, what calls on the reader — mentions,
// replies in their threads, direct messages, reactions, invitations and
// reminders — and the newest post of each channel they hear every post of,
// newest first and by day, with its tabs and the views they made beside them
// (ActivityTabs.tsx), picking several, unread ones alone, a filter and a search
// (ActivityBar.tsx, ActivityFilter.tsx); an item opens its conversation, at its
// message, or its thread in the right half beside the list (useSplit.ts), and
// keys go through it all (activityKeys.ts). The rail's badge counts the unread
// ones (heardPosts.ts).
import { useEffect, useRef, useState } from "react";

import { copyText } from "@leafen/shared-web/copyText";

import { ActivityBar, type PickBy } from "./ActivityBar";
import { ActivityFilter, type FilterPlaces } from "./ActivityFilter";
import { ActivityRow, type FeedItem, type RowActions } from "./ActivityRow";
import { ActivityTabs, ActivityViewWindow, type ViewWindow } from "./ActivityTabs";
import { asked, newView, sameFilter, TABS, useActivityViews, viewName, type ViewFilter } from "./activityViews";
import { act, sayWhy } from "./act";
import { callMethod } from "./api";
import { commentWords } from "./commentWords";
import { broadcast } from "./liveBus";
import * as I from "./icons";
import { ReadEnd } from "./ReadEnd";
import { ClearedTip, tellsCleared } from "./ClearedTip";
import { CustomTime } from "./CustomTime";
import { useRead } from "./useRead";
import { setMyPref, useMyPrefs } from "./myPrefs";
import { dayLabel } from "./Message";
import type { Words } from "./words";
import { askTalk } from "./list/talkAsk";
import { focusItem, useActivityKeys } from "./activityKeys";
import type { ShownMessage } from "./Message";
import { shownOf, type RawMessage } from "./raw";
import { focusMessage } from "./focusPlaces";
import { useUnreadActivity } from "./heardPosts";
import { useMinute } from "./threadTime";
import { sayKept, type Say } from "./useRail";
import type { Split } from "./useSplit";
import { reminderWords, type useTodos } from "./useTodos";

// What the reader chose their Activity shows (its ⋮), by their prefs.
const SHOWS = [
  ["activity_dms", "showDms"],
  ["activity_all_posts", "showAllPosts"],
  ["activity_todos", "showTodos"],
] as const;

export function useActivityTab(o: {
  t: Words;
  language: string;
  me: string;
  names: Record<string, string>;
  placeName: (channel: string) => string;
  goTo: (channel: string, ts: string, thread?: string) => void;
  toast: Say;
  mute: (channel: string) => void;
  split: Split;
  todos: ReturnType<typeof useTodos>;
  forward: (message: ShownMessage, channel: string) => void;
  // Each conversation's unread messages, those that name the reader, and whether they hear every post of one.
  unread: Record<string, number>;
  mentioned: Record<string, number>;
  hears: (channel: string) => boolean;
  places: FilterPlaces;
}) {
  const { t } = o;
  const [on, setOn] = useState(false);
  const [tab, setTab] = useState("all");
  const [unreadOnly, setUnreadOnly] = useState(false);
  // What is picked apart from what the tab does by itself.
  const [filter, setFilter] = useState<ViewFilter | null>(null);
  const [find, setFind] = useState<string | null>(null);
  const [compact, setCompact] = useState(false);
  // Those picked, and whether that is every one there is, read or not.
  const [picked, setPicked] = useState<Set<string> | null>(null);
  const [whole, setWhole] = useState(false);
  const shows = useMyPrefs();
  const [showsMenu, setShowsMenu] = useState(false);
  const [told, setTold] = useState(false);
  // The item open beside the list, and the one whose reminder's time is asked.
  const [chosen, setChosen] = useState("");
  const opened = o.split.on ? chosen : "";
  const [asking, setAsking] = useState<FeedItem | null>(null);
  const now = useMinute();
  const views = useActivityViews();
  const [window_, setWindow] = useState<ViewWindow | null>(null);
  const view = views.views.find((one) => one.id === tab);
  const own = TABS.find((one) => one.id === tab) ?? (view ? undefined : TABS[0]);
  const base: ViewFilter = own?.filter ?? view!;
  const filtering: ViewFilter = filter ?? base;
  const changed = !sameFilter(filtering, base);
  const query = asked(view ? filtering : { ...filtering, unread: unreadOnly }, o.places.sections);
  const cleared = filtering.cleared;
  const waiting = useUnreadActivity({ unread: o.unread, mentioned: o.mentioned, hears: (id) => shows.activity_all_posts !== "0" && o.hears(id), onCome: () => on && load() });
  // When it was read last, 0 when it couldn't be or changed out of sight.
  const readAt = useRef(0);
  const reading = useRead<FeedItem>(JSON.stringify(query), async (cursor) => {
    readAt.current = performance.now();
    const answer = await callMethod("activity.feed", { ...query, limit: "100", cursor });
    if (!answer.ok) return (readAt.current = 0), { why: answer.error };
    waiting.told(answer);
    return { items: (answer.items as FeedItem[]) ?? [], next: (answer.response_metadata as { next_cursor?: string })?.next_cursor ?? "" };
  });
  const items = reading.items;
  const load = reading.reload;
  useEffect(() => {
    // Read a moment ago, as the messenger opened at it, it is not read again.
    if (on && !(readAt.current && performance.now() - readAt.current < 3000)) load();
  }, [on]);
  // The live line says when the reader's activity changed.
  const onEvent = (event: { type: string; unread_count?: unknown; unread_posts?: unknown; name?: unknown; value?: unknown }) => {
    if (event.type === "pref_change" && SHOWS.some(([name]) => name === event.name)) return load();
    if (event.type !== "activity_changed") return;
    waiting.told(event);
    if (on) load();
    else readAt.current = 0;
  };
  const mark = async (keys: string[], how: "read" | "unread" | "clear" | "restore", through = "") => {
    const gone = how === "clear" ? items.filter((one) => keys.includes(one.key)) : [];
    reading.put((now) => (how === "clear" && !cleared ? now.filter((one) => !keys.includes(one.key)) : now.map((one) => (keys.includes(one.key) ? { ...one, is_unread: how === "unread" } : one))));
    // The server takes a thousand at a time.
    const send = async () => {
      for (let at = 0; at === 0 || at < keys.length; at += 1000)
        if (!(await act("activity.mark", { keys: keys.slice(at, at + 1000).join(","), mark: how, through }))) return false;
      return true;
    };
    const sent = send();
    if (gone.length && !cleared && tellsCleared()) setTold(true);
    if (gone.length) o.toast(t("activityCleared", { count: gone.length }), false, false, { undo: () => void putBack(gone, sent) });
    await sent;
    load();
  };
  // What was just cleared, back as it was: on the list, and unread again where it waited unread.
  const putBack = async (gone: FeedItem[], sent: Promise<boolean>) => {
    reading.put((now) => [...now, ...gone].sort((a, b) => Number(b.feed_ts) - Number(a.feed_ts)));
    if (!(await sent)) return;
    for (const [how, some] of [["restore", gone.filter((one) => !one.is_unread)], ["unread", gone.filter((one) => one.is_unread)]] as const)
      if (some.length) await mark(some.map((one) => one.key), how);
    o.toast(t("activityPutBack"));
  };
  const lead = (feed: FeedItem) => {
    const { item } = feed;
    if (feed.is_unread) void mark([feed.key], "read");
    if (item.canvas_mention) return broadcast({ type: "open_canvas", file: item.canvas_mention.file, comment: item.canvas_mention.section });
    const said = item.file_comment;
    if (said && said.filetype === "list" && said.anchor) askTalk(said.anchor);
    if (said) return broadcast(said.filetype === "list" ? { type: "open_list", file: said.file, item: said.anchor } : { type: "open_canvas", file: said.file, comment: said.thread ?? said.id });
    if (item.list_record) return broadcast({ type: "open_list", file: item.list_record.list_id, item: item.list_record.id });
    // A reminder on a list's item or a day in a canvas leads there, one of a canvas or a list to it.
    const of = item.todo;
    if (of?.file_id) return broadcast(of.file_type === "list" ? { type: "open_list", file: of.file_id, item: of.record_id } : { type: "open_canvas", file: of.file_id, comment: of.record_id });
    const channel = item.channel ?? item.todo?.channel_id;
    const ts = item.message?.ts ?? item.todo?.message_ts;
    if (!channel) return;
    const thread = item.message?.thread_ts && item.message.thread_ts !== item.message.ts ? item.message.thread_ts : undefined;
    o.goTo(channel, ts ?? "", thread);
  };
  const open = (feed: FeedItem) => {
    setChosen(feed.key);
    o.split.beside(() => lead(feed));
  };
  // Set on its message then, or at a time asked for; a reminder's own is put off.
  const remind = async (feed: FeedItem, due?: Date | null) => {
    if (due === undefined) return setAsking(feed);
    const { item } = feed;
    if (item.todo) return o.todos.update(item.todo.id, { due }).then(() => load());
    if (due === null) return;
    if (!item.message || !item.channel) return;
    const set = await o.todos.add({ channel: item.channel, ts: item.message.ts }, due);
    if (set.ok) o.toast(reminderWords(t, o.language, due));
    else sayWhy(set.why);
  };
  // The to-do an item is of, or that its message has.
  const todoOf = ({ item }: FeedItem) => {
    const { message } = item;
    return item.todo?.id ?? (message && o.todos.todos.find((one) => one.channel === item.channel && one.ts === message.ts)?.id);
  };
  const keepTodo = async (feed: FeedItem) => {
    const known = todoOf(feed);
    if (known) {
      if (await o.todos.remove(known)) (sayKept(t, o.toast, "cleared"), load());
      return;
    }
    const { message, channel } = feed.item;
    if (!message || !channel) return;
    const made = await o.todos.add({ channel, ts: message.ts });
    if (made.ok) sayKept(t, o.toast, "added");
    else sayWhy(made.why);
  };
  const actions: RowActions = {
    open,
    openAtHome: (feed) => (broadcast({ type: "open_rail", tab: "home" }), lead(feed)),
    remind: (feed, due) => void remind(feed, due),
    mark: (keys, how) => void mark(keys, how),
    clearThrough: (feed) => {
      if (window.confirm(t("clearThroughConfirm"))) void mark([], "clear", feed.key);
    },
    todo: todoOf,
    addTodo: (feed) => void keepTodo(feed),
    copyLink: (feed) => {
      const { channel = feed.item.todo?.channel_id, message, todo } = feed.item;
      const ts = message?.ts ?? todo?.message_ts;
      if (!ts || !channel) return;
      void callMethod("chat.getPermalink", { channel, message_ts: ts }).then(async (answer) => {
        if (!answer.ok) return sayWhy(answer.error);
        if (await copyText(answer.permalink)) o.toast(t("linkCopied"));
      });
    },
    complete: (feed) => {
      const todo = feed.item.todo;
      if (todo) void act("todos.update", { todo_id: todo.id, status: "completed" }).then(() => load());
    },
    mute: (feed) => feed.item.channel && o.mute(feed.item.channel),
  };
  const wanted = (find ?? "").trim().toLowerCase();
  const holds = ({ item }: FeedItem) => {
    const said = [item.message?.text, item.todo?.title, item.list_record?.text, item.file_comment && commentWords(item.file_comment), item.canvas_mention?.text, o.names[item.user ?? ""]];
    return !wanted || said.join(" ").toLowerCase().includes(wanted);
  };
  const shown = items.filter(holds);
  const pick = (keys: Set<string> | null, all = false) => (setPicked(keys), setWhole(all && keys !== null));
  const pickBy = (by: PickBy | null) =>
    pick(by && new Set(shown.filter((one) => by === "all" || (by === "read" && !one.is_unread) || (by === "unread" && one.is_unread)).map((one) => one.key)));
  // Every one there is, not only those read so far.
  const pickWhole = async () => {
    const all = reading.left ? await reading.whole() : items;
    // Every one couldn't be read: the list says why, and what was picked stays.
    if (all) pick(new Set(all.filter(holds).map((one) => one.key)), true);
  };
  // Another tab opens with nothing beside its list.
  const goTab = (id: string) => (id !== tab && o.split.hide(), setTab(id), setFilter(null), pick(null));
  const days: [string, FeedItem[]][] = [];
  for (const one of shown) {
    const day = new Date(Number(one.feed_ts) * 1000);
    const label = day.toDateString() === new Date().toDateString() ? "" : dayLabel(t, o.language, day);
    if (days.length === 0 || days[days.length - 1]![0] !== label) days.push([label, []]);
    days[days.length - 1]![1].push(one);
  }
  const pickOne = (key: string) => {
    const next = new Set(picked);
    if (!next.delete(key)) next.add(key);
    pick(next);
  };
  // Marked read, they stay picked for what is done to them next.
  const markPicked = (how: "read" | "clear") => {
    if (!picked?.size) return;
    void mark([...picked], how);
    if (how === "read") o.toast(t("activityMarkedRead", { count: picked.size }));
    else pick(null);
  };
  useActivityKeys({
    on: on && !asking && !window_,
    items: shown,
    opened,
    open,
    into: (feed) => {
      open(feed);
      const { message, todo } = feed.item;
      focusMessage(message?.ts ?? todo?.message_ts);
    },
    close: () => (o.split.hide(), focusItem(chosen)),
    picked: markPicked,
    picking: picked !== null,
    press: (feed, key) => {
      const { item } = feed;
      if (key === "pick") return pickOne(feed.key);
      if (key === "read") return void mark([feed.key], feed.is_unread ? "read" : "unread");
      if (key === "clear") {
        // The keys go on to the item after it.
        const next = shown[shown.indexOf(feed) + 1] ?? shown[shown.indexOf(feed) - 1];
        void mark([feed.key], "clear");
        if (next && opened) open(next);
        return next && focusItem(next.key);
      }
      if (key === "snooze") return item.todo && actions.remind(feed);
      if (key === "todo") return actions.addTodo(feed);
      if (key === "remind") return (item.message || item.todo) && actions.remind(feed);
      if (!item.message || !item.channel) return;
      o.forward(shownOf({ ...item.message, text: item.message.text ?? "", user: item.message.user ?? item.user } as RawMessage, o.names), item.channel);
    },
  });
  const head = on ? (
    <>
      <div className="m-activity-head">
        <h1>{t("activity")}</h1>
        <span className="m-activity-views" role="group">
          <button type="button" className="m-icon-button" aria-pressed={!compact} aria-label={t("detailedView")} title={t("detailedView")} onClick={() => setCompact(false)}><I.Formatting size={16} /></button>
          <button type="button" className="m-icon-button" aria-pressed={compact} aria-label={t("singleLineView")} title={t("singleLineView")} onClick={() => setCompact(true)}><I.BulletList size={16} /></button>
        </span>
        <span className="m-menu-holder">
          <button type="button" className="m-icon-button" aria-label={t("moreActions")} aria-expanded={showsMenu} onClick={() => setShowsMenu(!showsMenu)}><I.Kebab size={16} /></button>
          {showsMenu && (
            <>
              <div className="m-menu-catch" role="presentation" onClick={() => setShowsMenu(false)} />
              <div className="m-menu m-activity-shows" role="menu">
                <div className="m-menu-group">{t("activityShows")}</div>
                {SHOWS.map(([name, word]) => (
                  <button
                    key={name}
                    type="button"
                    role="menuitemcheckbox"
                    aria-checked={shows[name] !== "0"}
                    onClick={() => void setMyPref(name, shows[name] === "0" ? "" : "0")}
                  >
                    <span className="m-menu-check">{shows[name] !== "0" && <I.Check size={14} />}</span>
                    <span>{t(word)}</span>
                  </button>
                ))}
                <div className="m-menu-line" role="separator" />
                <button type="button" role="menuitem" onClick={() => (setShowsMenu(false), broadcast({ type: "open_preferences", section: "notifications" }))}>
                  <span className="m-menu-check" />
                  <span>{t("showAllNotificationSettings")}</span>
                </button>
              </div>
            </>
          )}
        </span>
      </div>
      <ActivityTabs t={t} at={view?.id ?? own!.id} views={views.views} offered={views.offered} unread={waiting.count > 0} onTab={goTab}
        onSuggested={(made) => void views.make(views.suggest(made)).then((id) => id && goTab(id))} onMake={() => setWindow({ kind: "make", start: newView() })}
        onRename={(one) => setWindow({ kind: "rename", view: one })} onDelete={(one) => setWindow({ kind: "delete", view: one })} />
    </>
  ) : undefined;
  const list = on ? (
    <div className="m-activity">
      <ActivityBar t={t} picked={picked && picked.size} every={Boolean(picked?.size) && picked!.size >= shown.length} whole={whole} more={reading.left} of={view ? viewName(t, view) : t(own!.word)}
        onPick={pickBy} onWhole={() => void pickWhole()} onRead={() => markPicked("read")} onClear={() => markPicked("clear")}
        unread={view ? undefined : unreadOnly} onUnread={() => setUnreadOnly(!unreadOnly)} find={find} onFind={setFind}
        filter={
          <ActivityFilter t={t} me={o.names[o.me] ?? ""} filter={filtering} places={o.places} onFilter={setFilter} changed={changed} own={Boolean(view)} onReset={() => setFilter(null)}
            onMake={() => setWindow({ kind: "make", start: newView({ ...filtering, unread: view ? filtering.unread : unreadOnly }) })}
            onKeep={() => view && void views.change(view.id, filtering).then((went) => went && setFilter(null))} onDelete={() => view && setWindow({ kind: "delete", view })}
            tip={told && <ClearedTip t={t} onGone={() => setTold(false)} />} />
        } />
      <div className="m-activity-list" role="list">
        {days.map(([label, group]) => (
          <div key={label || "today"}>
            {label && <div className="m-activity-day">{label}</div>}
            {group.map((one) => (
              <ActivityRow
                key={one.key}
                t={t}
                language={o.language}
                now={now}
                feed={one}
                names={o.names}
                me={o.me}
                placeName={o.placeName}
                compact={compact}
                picking={picked !== null}
                picked={Boolean(picked?.has(one.key))}
                onPick={() => pickOne(one.key)}
                opened={opened === one.key}
                first={one === shown[0] && !opened}
                actions={actions}
              />
            ))}
          </div>
        ))}
        <ReadEnd t={t} read={reading} words={t("activityFailed")} />
        {reading.known && !reading.left && !reading.why && shown.length === 0 && (
          <div className="m-activity-empty">
            <span className="m-activity-empty-mark">✅</span>
            <strong>{t("allCaughtUp")}</strong>
            <span>{t("allCaughtUpHint")}</span>
            {(changed || unreadOnly || tab !== "all") && (
              <button type="button" className="m-link-button" onClick={() => (goTab("all"), setUnreadOnly(false))}>{t("showAllActivity")}</button>
            )}
          </div>
        )}
      </div>
      {window_ && <ActivityViewWindow t={t} me={o.names[o.me] ?? ""} window={window_} places={o.places} views={views} onClose={() => setWindow(null)} onMade={goTab}
        onDeleted={(one) => (goTab("all"), o.toast(t("activityViewDeleted", { name: viewName(t, one) })))} />}
      {asking && <CustomTime t={t} language={o.language} title={t(asking.item.todo ? "reminderAgainTitle" : "reminderTitle")} yes={asking.item.todo ? t("reminderAgain") : undefined} reminder
        onClose={() => setAsking(null)} onPick={(due) => (setAsking(null), void remind(asking, due))} />}
    </div>
  ) : undefined;
  return { on, show: () => setOn(true), hide: () => setOn(false), head, list, unread: waiting.count, onEvent, load, actions };
}
