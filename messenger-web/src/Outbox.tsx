// Drafts and sent, as Slack's page: what the reader left unsent, what waits
// to be sent at a time, and the newest of what they sent, one a
// conversation or thread — each row's tools to act on it, and drafts picked
// to delete together (✎ Edit).
import { useEffect, useRef, useState, type ReactNode } from "react";

import { callMethod, nextCursor } from "./api";
import { Confirm } from "./Confirm";
import { ReadFailed, whyWords } from "./FailedLine";
import { sendFiles } from "./sendFiles";
import * as I from "./icons";
import { dayLabel } from "./Message";
import { Faces, lineText, useNamesInLines } from "./mrkdwn";
import { scheduleChoices } from "./schedule";
import { Catch } from "./Under";
import type { Draft } from "./useDrafts";
import type { Words } from "./words";
import { keep, useKept } from "./kept";
import { clockShape } from "./myPrefs";
import { mayShare } from "./askShare";

export type Scheduled = { id: string; channel: string; at: Date; text: string; blocks?: unknown; created?: number; thread?: string };

/** A scheduled message's rich text blocks to send again, when it has any. */
export function scheduledBlocks(item: { blocks?: unknown }): string | undefined {
  return Array.isArray(item.blocks) && item.blocks.length > 0 ? JSON.stringify(item.blocks) : undefined;
}
type Sent = { ts: string; channel: string; text: string; thread?: string };
type Tab = "drafts" | "scheduled" | "sent";

const CARD = "outbox-card";

export function Outbox(props: {
  t: Words;
  language: string;
  drafts: Draft[];
  scheduled: Scheduled[];
  placeName: (channel: string) => { name: string; isChannel: boolean };
  onOpen: (channel: string) => void;
  removeDraft: (id: string) => Promise<void>;
  // A message left here that wasn't sent, sent again (leftSends.ts).
  onSendAgain: (id: string) => void;
  saveDraft: (channel: string, thread: string, text: string, blocks: string) => Promise<boolean>;
  reloadScheduled: () => Promise<void>;
  // A scheduled message opened to edit, as Slack's "new message" view.
  onEditScheduled: (item: Scheduled) => void;
  // A new message started (from the empty scheduled tab).
  onCompose?: () => void;
  tab?: Tab;
  names: Record<string, string>;
}) {
  const { t, language } = props;
  const blocksOf = (draft: Draft) => (Array.isArray(draft.blocks) && draft.blocks.length > 0 ? JSON.stringify(draft.blocks) : undefined);
  const posted = (channel: string, text: string, blocks?: string, thread?: string) =>
    callMethod("chat.postMessage", { channel, text, ...(blocks ? { blocks } : {}), ...(thread ? { thread_ts: thread } : {}), client_msg_id: crypto.randomUUID() });
  const at = (date: Date) => String(Math.floor(date.getTime() / 1000));
  const unschedule = (item: Scheduled) => callMethod("chat.deleteScheduledMessage", { channel: item.channel, scheduled_message_id: item.id });
  const scheduled = (channel: string, text: string, when: Date, blocks?: string, thread?: string) =>
    callMethod("chat.scheduleMessage", { channel, text, post_at: at(when), ...(blocks ? { blocks } : {}), ...(thread ? { thread_ts: thread } : {}) });
  // Why a row's move failed, shown under it; what was written stays where it was.
  const [failedRow, setFailedRow] = useState<{ id: string; why: string } | null>(null);
  // A move puts what was written in its new place first and lets the old
  // one go only once the server has it there: a refusal (too long, a
  // channel left, the line down) leaves it where it was, saying why.
  // Should letting the old place go be refused, both stay, the row saying why.
  type Answer = { ok: boolean; error?: string };
  const move = async (id: string, to: () => Promise<Answer>, letGo: () => Promise<Answer | void>) => {
    setFailedRow(null);
    const answer = await to();
    if (!answer.ok) {
      setFailedRow({ id, why: answer.error ?? "network" });
      return;
    }
    const gone = await letGo();
    await props.reloadScheduled();
    if (gone && !gone.ok) setFailedRow({ id, why: gone.error ?? "network" });
  };
  // A sent draft goes from the server's drafts as it is sent there.
  const sendDraft = async (draft: Draft) => {
    if (draft.files.length > 0 && !(await mayShare("file", { channels: [draft.channel] }))) return;
    void move(
      draft.id,
      async () => {
        if (draft.files.length === 0) return posted(draft.channel, draft.text, blocksOf(draft), draft.thread || undefined);
        const files = draft.files.map(({ id, name, size, media, thumb }) => ({ id, name, size, title: name, ...(media && { media }), ...(thumb && { thumb }) }));
        const why = await sendFiles(draft.channel, draft.thread || undefined, draft.text, blocksOf(draft), files);
        return why ? { ok: false, error: why } : { ok: true };
      },
      async () => {},
    );
  };
  const scheduleDraft = (draft: Draft, when: Date) =>
    // Files go with a message as it is sent; one with them can't wait.
    draft.files.length > 0
      ? setFailedRow({ id: draft.id, why: "files_not_scheduled" })
      : void move(draft.id, () => scheduled(draft.channel, draft.text, when, blocksOf(draft), draft.thread || undefined), () => props.removeDraft(draft.id));
  // One whose time has come is the server's to send, never posted twice.
  const sendScheduled = (item: Scheduled) =>
    item.at.getTime() <= Date.now()
      ? void props.reloadScheduled()
      : void move(item.id, () => posted(item.channel, item.text, scheduledBlocks(item), item.thread), () => unschedule(item));
  const reschedule = (item: Scheduled, when: Date) =>
    void move(item.id, () => scheduled(item.channel, item.text, when, scheduledBlocks(item), item.thread), () => unschedule(item));
  const cancel = (item: Scheduled, toDraft: boolean) =>
    void move(
      item.id,
      async () => (toDraft ? { ok: await props.saveDraft(item.channel, item.thread ?? "", item.text, scheduledBlocks(item) ?? "") } : { ok: true }),
      () => unschedule(item),
    );
  const [tab, setTab] = useState<Tab>(props.tab ?? "drafts");
  const card = useKept(CARD) !== "closed";
  const [sent, setSent] = useState<Sent[]>([]);
  const [menu, setMenu] = useState("");
  // Drafts being picked to delete together, and asking before they go.
  const [picking, setPicking] = useState(false);
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [asking, setAsking] = useState(false);
  const pickOne = (id: string) =>
    setPicked((now) => {
      const next = new Set(now);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  const endPicking = () => {
    setPicking(false);
    setPicked(new Set());
  };
  const clock = new Intl.DateTimeFormat(language, clockShape());

  // What was sent, a page at a time to the last as the list reaches its
  // bottom (the next page's cursor, "" at the end); a failed read says so
  // with trying again, never as the end.
  const [sentNext, setSentNext] = useState("");
  const [sentWhy, setSentWhy] = useState("");
  const sentReading = useRef(false);
  const readSent = async (cursor: string) => {
    if (sentReading.current) return;
    sentReading.current = true;
    setSentWhy("");
    const answer = await callMethod("chat.sentMessages.list", cursor ? { cursor } : {});
    sentReading.current = false;
    if (!answer.ok) {
      setSentWhy(answer.error);
      return;
    }
    const page = (Array.isArray(answer.messages) ? answer.messages : []) as { ts: string; channel: string; text?: string; thread_ts?: string }[];
    const rows = page.map((item) => ({
      ts: item.ts,
      channel: item.channel,
      text: item.text ?? "",
      thread: item.thread_ts && item.thread_ts !== item.ts ? item.thread_ts : undefined,
    }));
    setSent((now) => (cursor ? [...now, ...rows] : rows));
    setSentNext(nextCursor(answer));
  };
  useEffect(() => {
    if (tab === "sent") void readSent("");
  }, [tab]);
  const readOnAtBottom = (box: HTMLElement) => {
    if (tab === "sent" && sentNext && !sentWhy && box.scrollTop + box.clientHeight >= box.scrollHeight - 200) void readSent(sentNext);
  };

  const when = (at: Date) => (at.toDateString() === new Date().toDateString() ? clock.format(at) : dayLabel(t, language, at));
  const sendsAt = (at: Date) =>
    t("sendAtLabel", { when: at.toDateString() === new Date().toDateString() ? t("todayAt", { time: clock.format(at) }) : `${dayLabel(t, language, at)} ${clock.format(at)}` });

  useNamesInLines();
  const firstLine = (text: string) => lineText(text, props.names);
  // A row's place (its icon and name, a thread's as its channel's) and the
  // first line of its words under it.
  const place = (channel: string, text: string, thread?: string) => {
    const where = props.placeName(channel);
    const name = where.isChannel ? `# ${where.name}` : where.name;
    return (
      <>
        <span className="m-outbox-icon">{where.isChannel ? <I.Hash size={16} /> : <I.Person size={16} />}</span>
        <span className="m-outbox-text">
          <strong>{thread ? t("threadOf", { channel: name }) : name}</strong>
          <span><Faces text={firstLine(text)} /></span>
        </span>
      </>
    );
  };
  const tool = (label: string, icon: ReactNode, run: () => void) => (
    <button type="button" className="m-icon-button" aria-label={label} title={label} onClick={(event) => { event.stopPropagation(); run(); }}>
      {icon}
    </button>
  );
  const timeMenu = (key: string, onPick: (at: Date) => void) =>
    menu === key && (
      <>
        <Catch onClose={() => setMenu("")} />
        <div className="m-menu m-pick-menu m-pick-right" role="menu">
          {scheduleChoices(t, language).map((choice) => (
            <button key={choice.label} type="button" role="menuitem" onClick={(event) => { event.stopPropagation(); setMenu(""); onPick(choice.at); }}>
              <span>{choice.label}</span>
            </button>
          ))}
        </div>
      </>
    );
  let lastDay = "";
  return (
    <div className="m-outbox">
      <div className="m-header">
        <span className="m-title">{t("draftsSent")}</span>
        <div className="m-header-end">
          {picking ? (
            <>
              <button type="button" className={picked.size ? "m-red m-small-red" : "m-quiet-button"} disabled={!picked.size} onClick={() => setAsking(true)}>
                {t("delete")}
              </button>
              <button type="button" className="m-plain" onClick={endPicking}>{t("doneWord")}</button>
            </>
          ) : (
            tab === "drafts" &&
            props.drafts.length > 0 && (
              <button type="button" className="m-plain m-small" onClick={() => setPicking(true)}>
                <I.Compose size={14} />
                {t("edit")}
              </button>
            )
          )}
        </div>
      </div>
      {picking ? (
        <label className="m-pick-all">
          <input
            type="checkbox"
            checked={picked.size > 0}
            onChange={() => setPicked(picked.size === props.drafts.length ? new Set() : new Set(props.drafts.map((draft) => draft.id)))}
          />
          {picked.size ? t("selectedCount", { count: picked.size }) : t("selectAll")}
        </label>
      ) : (
      <div className="m-tabs" role="tablist">
        {([["drafts", t("tabDrafts"), props.drafts.length], ["scheduled", t("tabScheduled"), props.scheduled.length], ["sent", t("tabSent"), 0]] as const).map(
          ([key, label, count]) => (
            <button key={key} type="button" role="tab" aria-selected={tab === key} className="m-tab" onClick={() => setTab(key)}>
              {label}
              {count > 0 && <span className="m-tab-count">{count}</span>}
            </button>
          ),
        )}
      </div>
      )}
      <div className="m-outbox-body" onScroll={(event) => readOnAtBottom(event.currentTarget)}>
        {card && (
          <div className="m-outbox-card">
            <div>
              <h2>{t("outboxTitle")}</h2>
              <p>{t("outboxText")}</p>
            </div>
            <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => keep(CARD, "closed")}>
              <I.Close size={18} />
            </button>
          </div>
        )}
        {tab === "drafts" && (
          <div className="m-channel-list" role="list">
            {props.drafts.map((draft) => (
              <div key={draft.id} className={picking ? "m-outbox-picking" : undefined}>
              {picking && <input type="checkbox" aria-label={firstLine(draft.text)} checked={picked.has(draft.id)} onChange={() => pickOne(draft.id)} />}
              <div role="listitem" className="m-channel-item" onClick={() => (picking ? pickOne(draft.id) : props.onOpen(draft.channel))}>
                {place(draft.channel, draft.text.trim() ? draft.text : t("filesInDraft", { count: draft.files.length }), draft.thread)}
                {failedRow?.id === draft.id && <span className="m-outbox-failed" role="alert">{whyWords(t, failedRow.why)}</span>}
                {draft.left && <span className={draft.left === "not" ? "m-outbox-failed" : "m-outbox-waits"}>{t(draft.left === "not" ? "leftNotSent" : "leftSending")}</span>}
                <span className="m-outbox-when">{when(new Date(draft.updated * 1000))}</span>
                {!picking && draft.left === "not" && <span className="m-outbox-tools m-pick">
                  {tool(t("delete"), <I.Trash size={16} />, () => void props.removeDraft(draft.id))}
                  {tool(t("leftSendAgain"), <I.Send size={16} />, () => props.onSendAgain(draft.id))}
                </span>}
                {!picking && !draft.left && <span className="m-outbox-tools m-pick">
                  {tool(t("deleteDraft"), <I.Trash size={16} />, () => void props.removeDraft(draft.id))}
                  {tool(t("editDraft"), <I.Compose size={16} />, () => props.onOpen(draft.channel))}
                  {tool(t("scheduleMessage"), <I.Clock size={16} />, () => setMenu(menu === draft.id ? "" : draft.id))}
                  {tool(t("sendMessage"), <I.Send size={16} />, () => sendDraft(draft))}
                  {timeMenu(draft.id, (when) => scheduleDraft(draft, when))}
                </span>}
              </div>
              </div>
            ))}
          </div>
        )}
        {tab === "scheduled" && props.scheduled.length === 0 && (
          <div className="m-outbox-empty">
            <span className="m-outbox-empty-art" aria-hidden="true">
              <I.Clock size={96} />
            </span>
            <h3>{t("scheduledEmptyTitle")}</h3>
            <p>{t("scheduledEmptyText")}</p>
            <button type="button" className="m-outline" onClick={props.onCompose}>{t("startNewMessage")}</button>
          </div>
        )}
        {tab === "scheduled" && props.scheduled.length > 0 && (
          <div className="m-channel-list" role="list">
            {props.scheduled.map((item) => (
              <div key={item.id} role="listitem" className="m-channel-item" onClick={() => props.onOpen(item.channel)}>
                {place(item.channel, item.text, item.thread)}
                {failedRow?.id === item.id && <span className="m-outbox-failed" role="alert">{whyWords(t, failedRow.why)}</span>}
                <span className="m-outbox-when">{sendsAt(item.at)}</span>
                <span className="m-outbox-tools m-pick">
                  {tool(t("editMessage"), <I.Compose size={16} />, () => props.onEditScheduled(item))}
                  {tool(t("reschedule"), <I.Clock size={16} />, () => setMenu(menu === item.id ? "" : item.id))}
                  {tool(t("sendMessage"), <I.Send size={16} />, () => sendScheduled(item))}
                  {tool(t("moreActions"), <I.Kebab size={16} />, () => setMenu(menu === `more-${item.id}` ? "" : `more-${item.id}`))}
                  {timeMenu(item.id, (when) => reschedule(item, when))}
                  {menu === `more-${item.id}` && <Catch onClose={() => setMenu("")} />}
                  {menu === `more-${item.id}` && (
                    <div className="m-menu m-pick-menu m-pick-right" role="menu">
                      <button type="button" role="menuitem" onClick={(event) => { event.stopPropagation(); setMenu(""); cancel(item, true); }}>
                        <span>{t("cancelToDraft")}</span>
                      </button>
                      <button type="button" role="menuitem" className="m-danger-item" onClick={(event) => { event.stopPropagation(); setMenu(""); cancel(item, false); }}>
                        <span>{t("deleteMessagePlain")}</span>
                      </button>
                    </div>
                  )}
                </span>
              </div>
            ))}
          </div>
        )}
        {tab === "sent" && (
          <div role="list">
            {sent.map((item) => {
              const at = new Date(Number(item.ts) * 1000);
              const day = at.toDateString();
              const header = day !== lastDay ? <h3 className="m-outbox-day">{dayLabel(t, language, at)}</h3> : null;
              lastDay = day;
              return (
                <div key={`${item.channel}-${item.ts}`}>
                  {header}
                  <div role="listitem" className="m-channel-item m-outbox-sent" onClick={() => props.onOpen(item.channel)}>
                    {place(item.channel, item.text, item.thread)}
                    <span className="m-outbox-when">{clock.format(at)}</span>
                  </div>
                </div>
              );
            })}
            {sentWhy ? (
              <ReadFailed t={t} why={sentWhy} words={t("listFailed")} onRetry={() => void readSent(sent.length ? sentNext : "")} />
            ) : (
              sentNext && <div className="m-older" aria-busy="true" />
            )}
          </div>
        )}
      </div>
      {asking && (
        <Confirm
          t={t}
          title={t("deleteDraftsTitle", { count: picked.size })}
          help={t("deleteDraftsHelp", { count: picked.size })}
          yes={t("delete")}
          danger
          onClose={() => setAsking(false)}
          onYes={() => {
            setAsking(false);
            for (const id of picked) void props.removeDraft(id);
            endPicking();
          }}
        />
      )}
    </div>
  );
}
