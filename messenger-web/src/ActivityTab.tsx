// The Activity tab, as Slack's: over the whole width, what calls on the
// reader — mentions, replies in their threads, direct messages, reactions,
// invitations and reminders — newest first and by day, with its tabs (전체,
// DM, 멘션, 스레드), picking several, "읽지 않은 항목", a filter and a
// search; an item opens its conversation, at its message, or its thread in
// the right half beside the list (useSplit.ts), and keys go through it all
// (activityKeys.ts). The rail's badge counts the unread ones. Its custom tabs (+), its ⋮ (what the tab
// shows) and the filter's apps and channel parts come later; its VIP part
// keeps those of the reader's VIPs.
import { useEffect, useState } from "react";

import { copyText } from "@leafen/shared-web/copyText";

import { ActivityRow, MENTION_KINDS, type FeedItem, type RowActions } from "./ActivityRow";
import { act, sayCant, sayWhy } from "./act";
import { callMethod } from "./api";
import { broadcast } from "./liveBus";
import * as I from "./icons";
import { ReadEnd } from "./ReadEnd";
import { CustomTime } from "./CustomTime";
import { useRead } from "./useRead";
import { useVips } from "./vips";
import { setMyPref, useMyPrefs } from "./myPrefs";
import { dayLabel } from "./Message";
import type { Words } from "./words";
import { askTalk } from "./list/talkAsk";
import { focusItem, useActivityKeys } from "./activityKeys";
import type { ShownMessage } from "./Message";
import { shownOf, type RawMessage } from "./raw";
import type { Split } from "./useSplit";
import { reminderWords, type useTodos } from "./useTodos";

const TABS = [
  ["all", "all", []],
  ["dm", "dms", ["dm"]],
  ["mentions", "mentions", MENTION_KINDS],
  ["threads", "threads", ["thread_v2"]],
] as const;
type Tab = (typeof TABS)[number][0];

// The filter's kinds, as Slack's lists them (멘션 opens to its own).
const KINDS = [
  ["dm", "dms"],
  ["mentions", "mentions"],
  ["thread_v2", "threads"],
  ["channel_post", "allPostsChannels"],
  ["message_reaction", "reactions"],
  ["internal_channel_invite", "invitations"],
  ["reminder", "reminders"],
] as const;
// 멘션's own: the reader by name, everyone in it.
const MENTION_PARTS = [
  ["at_user", ""],
  ["at_channel", "mentionChannel"],
  ["keyword", "keywords"],
] as const;
// What the reader chose their Activity shows (its ⋮), by their prefs.
const SHOWS = [
  ["activity_dms", "showDms"],
  ["activity_all_posts", "showAllPosts"],
  ["activity_todos", "showTodos"],
] as const;
const kindsOf = (picked: string[]) => picked.flatMap((kind) => (kind === "mentions" ? MENTION_KINDS : kind === "at_channel" ? ["at_channel", "at_everyone"] : [kind]));

export function useActivityTab(o: {
  t: Words;
  language: string;
  me: string;
  names: Record<string, string>;
  placeName: (channel: string) => string;
  goTo: (channel: string, ts: string, thread?: string) => void;
  toast: (text: string) => void;
  mute: (channel: string) => void;
  split: Split;
  todos: ReturnType<typeof useTodos>;
  forward: (message: ShownMessage, channel: string) => void;
}) {
  const { t } = o;
  const [on, setOn] = useState(false);
  const [tab, setTab] = useState<Tab>("all");
  const [unread, setUnread] = useState(0);
  const [unreadOnly, setUnreadOnly] = useState(false);
  const [filter, setFilter] = useState<string[] | null>(null);
  const [vipOnly, setVipOnly] = useState(false);
  const vips = useVips().ids;
  const [cleared, setCleared] = useState(false);
  const [filtering, setFiltering] = useState(false);
  const [find, setFind] = useState<string | null>(null);
  const [compact, setCompact] = useState(false);
  const [picked, setPicked] = useState<Set<string> | null>(null);
  const [pickMenu, setPickMenu] = useState(false);
  const shows = useMyPrefs();
  const [showsMenu, setShowsMenu] = useState(false);
  // The item open beside the list, and the one whose reminder's time is asked.
  const [chosen, setChosen] = useState("");
  const opened = o.split.on ? chosen : "";
  const [asking, setAsking] = useState<FeedItem | null>(null);
  const tabKinds = (TABS.find(([name]) => name === tab)?.[2] ?? []) as readonly string[];
  const types = filter ? kindsOf(filter) : [...tabKinds];
  const reading = useRead<FeedItem>(`${types.join(",")}|${unreadOnly}|${cleared}`, async (cursor) => {
    const answer = await callMethod("activity.feed", { types: types.join(","), unread_only: unreadOnly ? "1" : "", cleared: cleared ? "1" : "", limit: "100", cursor });
    if (!answer.ok) return { why: answer.error };
    setUnread(Number(answer.unread_count) || 0);
    return { items: (answer.items as FeedItem[]) ?? [], next: (answer.response_metadata as { next_cursor?: string })?.next_cursor ?? "" };
  });
  const items = reading.items;
  const load = reading.reload;
  useEffect(() => {
    if (on) load();
  }, [on]);
  // Esc closes the open menu, as Slack's.
  useEffect(() => {
    if (!filtering && !pickMenu) return;
    const close = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      setFiltering(false);
      setPickMenu(false);
    };
    window.addEventListener("keydown", close);
    return () => window.removeEventListener("keydown", close);
  }, [filtering, pickMenu]);
  // The live line says when the reader's activity changed.
  const onEvent = (event: { type: string; unread_count?: unknown; name?: unknown; value?: unknown }) => {
    if (event.type === "pref_change" && SHOWS.some(([name]) => name === event.name)) return load();
    if (event.type !== "activity_changed") return;
    setUnread(Number(event.unread_count) || 0);
    if (on) load();
  };
  const mark = async (keys: string[], how: "read" | "unread" | "clear", through = "") => {
    reading.put((now) => (how === "clear" && !cleared ? now.filter((one) => !keys.includes(one.key)) : now.map((one) => (keys.includes(one.key) ? { ...one, is_unread: how === "unread" } : one))));
    // The server takes a thousand at a time.
    for (let at = 0; at === 0 || at < keys.length; at += 1000)
      if (!(await act("activity.mark", { keys: keys.slice(at, at + 1000).join(","), mark: how, through }))) break;
    load();
  };
  const lead = (feed: FeedItem) => {
    const { item } = feed;
    if (feed.is_unread) void mark([feed.key], "read");
    if (item.canvas_mention) return broadcast({ type: "open_canvas", file: item.canvas_mention.file, comment: item.canvas_mention.section });
    const said = item.file_comment;
    if (said && said.filetype === "list" && said.anchor) askTalk(said.anchor);
    if (said) return broadcast(said.filetype === "list" ? { type: "open_list", file: said.file, item: said.anchor } : { type: "open_canvas", file: said.file, comment: said.thread ?? said.id });
    if (item.list_record) return broadcast({ type: "open_list", file: item.list_record.list_id, item: item.list_record.id });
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
  const remind = async (feed: FeedItem, due?: Date) => {
    if (!due) return setAsking(feed);
    const { item } = feed;
    if (item.todo) return o.todos.update(item.todo.id, { due }).then(() => load());
    if (!item.message || !item.channel) return;
    const set = await o.todos.add({ channel: item.channel, ts: item.message.ts }, due);
    if (set.ok) o.toast(reminderWords(t, o.language, due));
    else sayWhy(set.why);
  };
  const actions: RowActions = {
    open,
    openAtHome: (feed) => (broadcast({ type: "open_rail", tab: "home" }), lead(feed)),
    remind: (feed, due) => void remind(feed, due),
    mark: (keys, how) => void mark(keys, how),
    clearThrough: (feed) => {
      if (window.confirm(t("clearThroughConfirm"))) void mark([], "clear", feed.key);
    },
    addTodo: (feed) => {
      const message = feed.item.message;
      if (!message || !feed.item.channel) return;
      void callMethod("todos.create", { channel_id: feed.item.channel, message_ts: message.ts }).then((answer) =>
        answer.ok || answer.error === "already_saved" ? o.toast(t("todoAdded")) : sayCant(t("todoAddFailed")),
      );
    },
    copyLink: (feed) => {
      const message = feed.item.message;
      if (!message || !feed.item.channel) return;
      void callMethod("chat.getPermalink", { channel: feed.item.channel, message_ts: message.ts }).then(async (answer) => {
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
    if (vipOnly && !vips.includes(item.user ?? "")) return false;
    const said = [item.message?.text, item.todo?.title, item.list_record?.text, item.file_comment?.text, item.canvas_mention?.text, o.names[item.user ?? ""]];
    return !wanted || said.join(" ").toLowerCase().includes(wanted);
  };
  const shown = items.filter(holds);
  // Of every item, not only those read so far.
  const pickWhere = async (test: (one: FeedItem) => boolean) => {
    const all = reading.left ? await reading.whole() : items;
    // Every one couldn't be read: none is picked, and the list says why.
    if (!all) return;
    setPicked(new Set(all.filter((one) => holds(one) && test(one)).map((one) => one.key)));
  };
  const filtered = filter !== null || cleared || vipOnly;
  const reset = () => {
    setFilter(null);
    setCleared(false);
    setVipOnly(false);
  };
  const filterKinds = filter ?? (tab === "all" ? [] : tab === "mentions" ? ["mentions"] : [...tabKinds]);
  const toggleKind = (kind: string) => {
    const now = new Set(kindsOf(filterKinds).length ? filterKinds : []);
    const parts: string[] = MENTION_PARTS.map(([part]) => part);
    if (kind === "mentions") {
      const any = ["mentions", ...parts].some((one) => now.has(one));
      for (const one of ["mentions", ...parts]) now.delete(one);
      if (!any) now.add("mentions");
    } else if (parts.includes(kind)) {
      const on = new Set(now.has("mentions") ? parts : parts.filter((part) => now.has(part)));
      for (const one of ["mentions", ...parts]) now.delete(one);
      if (on.has(kind)) on.delete(kind);
      else on.add(kind);
      if (on.size === parts.length) now.add("mentions");
      else for (const part of on) now.add(part);
    } else if (now.has(kind)) now.delete(kind);
    else now.add(kind);
    setFilter([...now]);
  };
  const hasKind = (kind: string) => filterKinds.includes(kind) || (MENTION_PARTS.some(([part]) => part === (kind as string)) && filterKinds.includes("mentions"));
  const days: [string, FeedItem[]][] = [];
  for (const one of shown) {
    const day = new Date(Number(one.feed_ts) * 1000);
    const label = day.toDateString() === new Date().toDateString() ? "" : dayLabel(t, o.language, day);
    if (days.length === 0 || days[days.length - 1]![0] !== label) days.push([label, []]);
    days[days.length - 1]![1].push(one);
  }
  const pickOne = (key: string) => setPicked((now) => {
    const next = new Set(now);
    if (next.has(key)) next.delete(key);
    else next.add(key);
    return next;
  });
  const markPicked = (how: "read" | "clear") => {
    if (!picked?.size) return;
    void mark([...picked], how);
    setPicked(null);
  };
  useActivityKeys({
    on: on && !asking,
    items: shown,
    opened,
    open,
    close: () => (o.split.hide(), focusItem(chosen)),
    picked: markPicked,
    press: (feed, key) => {
      const { item } = feed;
      if (key === "pick") return pickOne(feed.key);
      if (key === "read") return void mark([feed.key], feed.is_unread ? "read" : "unread");
      if (key === "clear") {
        // The keys go on to the item after it.
        const next = shown[shown.indexOf(feed) + 1] ?? shown[shown.indexOf(feed) - 1];
        void mark([feed.key], "clear");
        return next && focusItem(next.key);
      }
      if (key === "snooze") return item.todo && actions.remind(feed);
      if (!item.message || !item.channel || item.type === "reminder") return;
      if (key === "todo") return actions.addTodo(feed);
      if (key === "remind") return actions.remind(feed);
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
      <div className="m-activity-tabs" role="tablist">
        {TABS.map(([name, word]) => (
          <button key={name} type="button" role="tab" aria-selected={tab === name} onClick={() => (setTab(name), reset(), setPicked(null))}>
            {name === "dm" ? <I.Bubbles size={14} /> : name === "mentions" ? <I.At size={14} /> : name === "threads" ? <I.Thread size={14} /> : null}
            <span>{t(word)}</span>
            {name === "all" && unread > 0 && <span className="m-activity-dot" />}
          </button>
        ))}
      </div>
    </>
  ) : undefined;
  const list = on ? (
    <div className="m-activity">
      <div className="m-activity-bar">
        <span className="m-activity-pickall">
          <input
            type="checkbox"
            aria-label={t("selectAll")}
            checked={Boolean(picked && picked.size > 0 && picked.size === shown.length)}
            onChange={(event) => (event.target.checked ? pickWhere(() => true) : setPicked(null))}
          />
          <button type="button" className="m-icon-button" aria-label={t("selectOptions")} onClick={() => setPickMenu(!pickMenu)}><I.Caret size={12} /></button>
          {pickMenu && (
            <>
              <div className="m-menu-catch" role="presentation" onClick={() => setPickMenu(false)} />
              <div className="m-menu m-activity-pickmenu" role="menu">
                {([["selectAll", () => true], ["selectRead", (one: FeedItem) => !one.is_unread], ["selectUnread", (one: FeedItem) => one.is_unread], ["selectCustom", () => false]] as const).map(([word, test]) => (
                  <button key={word} type="button" role="menuitem" onClick={() => (setPickMenu(false), pickWhere(test))}>{t(word)}</button>
                ))}
              </div>
            </>
          )}
        </span>
        {picked ? (
          <>
            <button type="button" className="m-activity-chip" disabled={picked.size === 0} onClick={() => markPicked("read")}><I.Check size={14} />{t("markPickedRead")}</button>
            <button type="button" className="m-activity-chip" disabled={picked.size === 0} onClick={() => markPicked("clear")}><I.Eraser size={14} />{t("clearPicked")}</button>
          </>
        ) : (
          <>
            <button type="button" className="m-activity-chip" aria-pressed={unreadOnly} onClick={() => setUnreadOnly(!unreadOnly)}><I.Bell size={14} />{t("unreadOnly")}</button>
            <span className="m-activity-filterholder">
              <button type="button" className="m-activity-chip" aria-pressed={filtered} aria-expanded={filtering} aria-label={t("filterBy")} onClick={() => setFiltering(!filtering)}>
                <I.Filter size={14} />
                {(filterKinds.length > 0 || cleared || vipOnly) && (
                  <span>({kindsOf(filterKinds).filter((one) => one !== "at_everyone").length + (cleared ? 1 : 0) + (vipOnly ? 1 : 0)})</span>
                )}
                <I.Caret size={10} />
              </button>
              {filtered && <button type="button" className="m-link-button" onClick={reset}>{t("reset")}</button>}
              {filtering && (
                <>
                  <div className="m-menu-catch" role="presentation" onClick={() => setFiltering(false)} />
                  <div className="m-menu m-activity-filter" role="menu">
                    <div className="m-activity-filter-head">
                      <strong>{t("filterBy")}</strong>
                      <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => setFiltering(false)}><I.Close size={14} /></button>
                    </div>
                    {KINDS.map(([kind, word]) => (
                      <div key={kind}>
                        <label className="m-activity-filter-kind">
                          <input type="checkbox" checked={kind === "mentions" ? hasKind("mentions") || MENTION_PARTS.some(([part]) => hasKind(part)) : hasKind(kind)} onChange={() => toggleKind(kind)} />
                          <span>{t(word)}</span>
                        </label>
                        {kind === "mentions" &&
                          MENTION_PARTS.map(([part, partWord]) => (
                            <label key={part} className="m-activity-filter-kind m-activity-filter-part">
                              <input type="checkbox" checked={hasKind(part)} onChange={() => toggleKind(part)} />
                              <span>{partWord ? t(partWord) : `@${o.names[o.me] ?? ""}`}</span>
                            </label>
                          ))}
                      </div>
                    ))}
                    <div className="m-menu-line" role="separator" />
                    <div className="m-menu-group">{t("moreFilters")}</div>
                    <label className="m-activity-filter-kind">
                      <input type="checkbox" checked={vipOnly} onChange={() => setVipOnly(!vipOnly)} />
                      <span>VIP</span>
                    </label>
                    <label className="m-activity-filter-kind">
                      <input type="checkbox" checked={cleared} onChange={() => setCleared(!cleared)} />
                      <span>{t("clearedItems")}</span>
                    </label>
                  </div>
                </>
              )}
            </span>
            <button type="button" className="m-icon-button" aria-label={t("searchActivity")} aria-pressed={find !== null} onClick={() => setFind(find === null ? "" : null)}><I.Search size={16} /></button>
          </>
        )}
      </div>
      {find !== null && (
        <label className="m-dms-find">
          <I.Search size={14} />
          <input autoFocus value={find} placeholder={t("searchActivity")} onChange={(event) => setFind(event.target.value)} />
        </label>
      )}
      {picked && <div className="m-activity-picked">{t("pickedOnPage", { count: picked.size })}</div>}
      <div className="m-activity-list" role="list">
        {days.map(([label, group]) => (
          <div key={label || "today"}>
            {label && <div className="m-activity-day">{label}</div>}
            {group.map((one) => (
              <ActivityRow
                key={one.key}
                t={t}
                language={o.language}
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
            {(filtered || unreadOnly || tab !== "all") && (
              <button type="button" className="m-link-button" onClick={() => (setTab("all"), reset(), setUnreadOnly(false))}>{t("showAllActivity")}</button>
            )}
          </div>
        )}
      </div>
      {asking && <CustomTime t={t} title={t("reminderTitle")} reminder onClose={() => setAsking(null)} onPick={(due) => (setAsking(null), void remind(asking, due))} />}
    </div>
  ) : undefined;
  return { on, show: () => setOn(true), hide: () => setOn(false), head, list, unread, onEvent, load, actions };
}
