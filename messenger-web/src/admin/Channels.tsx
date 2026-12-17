// Every channel of the workspace, as Slack's channel management: whoever is
// in them, found by name, and what an administrator does to one.
import { useState } from "react";

import { callMethod, list } from "../api";
import { DeleteChannel } from "../ChannelPermissions";
import { Confirm, Over } from "../Confirm";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { useLive } from "../liveBus";
import { ReadEnd } from "../ReadEnd";
import { Under } from "../Under";
import { useRead } from "../useRead";
import type { Word } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";

type Channel = { id: string; name: string; member_count: number; created: number; last_activity_ts: number; is_private: boolean; is_archived: boolean; is_general: boolean; is_member: boolean };
const ONLY: [string, Word][] = [["", "adminAllChannels"], ["public", "adminPublic"], ["private", "adminPrivate"], ["archived", "adminArchived"]];
const SORTS: [string, Word][] = [["name", "holdName"], ["member_count", "adminMembers"], ["created", "adminCreated"], ["last_activity_ts", "adminLastSaid"]];
const KEEPS = [-1, 0, 30, 90, 180, 365, 730, 1095];

export default function Channels(props: AdminShared) {
  const { t, say } = props;
  const [find, setFind] = useState("");
  const [only, setOnly] = useState("");
  const [sort, setSort] = useState("name");
  const [menu, setMenu] = useState("");
  const [asking, setAsking] = useState<{ what: "archive" | "delete" | "private" | "public" | "keep"; channel: Channel } | null>(null);
  const read = useRead<Channel>(`${find}|${only}|${sort}`, async (cursor) => {
    const answer = await callMethod("admin.conversations.search", {
      query: find.trim(), limit: "50", sort, sort_dir: sort === "name" ? "asc" : "desc", ...(only ? { search_channel_types: only } : {}), ...(cursor ? { cursor } : {}),
    });
    return answer.ok ? { items: list<Channel>(answer, "conversations") ?? [], next: String(answer.next_cursor ?? "") } : { why: answer.error };
  });
  useLive((event) => {
    if (/^(channel|group)_(created|rename|archive|unarchive|deleted|converted_to_private|converted_to_public)$/.test(event.type)) read.reload();
  });
  const day = (at: number) => (at ? new Intl.DateTimeFormat(props.language, { dateStyle: "medium" }).format(new Date(at * 1000)) : "");
  const run = async (method: string, channel: Channel, said: Word, args: Record<string, string> = {}) => {
    setAsking(null);
    const answer = await callMethod(method, { channel_id: channel.id, ...args });
    say(answer.ok ? t(said) : whyWords(t, answer.error));
    if (answer.ok) read.reload();
  };
  const ask = (what: NonNullable<typeof asking>["what"], channel: Channel, word: Word, danger = false) => (
    <button type="button" role="menuitem" className={danger ? "m-danger" : undefined} onClick={() => (setMenu(""), setAsking({ what, channel }))}>{t(word)}</button>
  );
  const one = asking?.channel;
  return (
    <>
      <AdminHead title={t("adminChannels")} help={t("adminChannelsHelp")} />
      <div className="m-admin-bar">
        <select aria-label={t("adminFilter")} value={only} onChange={(event) => setOnly(event.target.value)}>{ONLY.map(([id, word]) => <option key={id} value={id}>{t(word)}</option>)}</select>
        <select aria-label={t("adminSort")} value={sort} onChange={(event) => setSort(event.target.value)}>{SORTS.map(([id, word]) => <option key={id} value={id}>{t(word)}</option>)}</select>
        <input value={find} placeholder={t("searchChannels")} aria-label={t("searchChannels")} onChange={(event) => setFind(event.target.value)} />
      </div>
      <div className="m-admin-table">
        <table>
          <thead><tr><th>{t("holdName")}</th><th /><th>{t("adminMembers")}</th><th>{t("adminCreated")}</th><th>{t("adminLastSaid")}</th></tr></thead>
          <tbody>
            {read.items.map((channel) => (
              <tr key={channel.id} className={channel.is_archived ? "m-admin-gone" : undefined}>
                <td>{channel.is_private ? <I.Lock size={14} /> : <I.Hash size={14} />} {channel.name} {channel.is_archived && <small className="m-dim">{t("adminArchived")}</small>}</td>
                <td>
                  <span className="m-menu-holder">
                    <button type="button" className="m-icon-button" aria-label={t("adminActionsFor", { name: channel.name })} aria-haspopup="menu" aria-expanded={menu === channel.id} onClick={() => setMenu(channel.id)}><I.Dots size={16} /></button>
                    {menu === channel.id && (
                      <Under label={t("adminActionsFor", { name: channel.name })} onClose={() => setMenu("")}>
                        {(channel.is_member || !channel.is_private) && <button type="button" role="menuitem" onClick={() => props.onChannel(channel.id)}>{t("adminOpenChannel")}</button>}
                        {ask("keep", channel, "adminKeepMessages")}
                        {!channel.is_general && !channel.is_archived && (channel.is_private ? ask("public", channel, "adminMakePublic") : ask("private", channel, "makePrivate"))}
                        {channel.is_archived ? (
                          <button type="button" role="menuitem" onClick={() => (setMenu(""), void run("admin.conversations.unarchive", channel, "adminChannelDone"))}>{t("adminUnarchive")}</button>
                        ) : !channel.is_general && ask("archive", channel, "archiveYes")}
                        {!channel.is_general && ask("delete", channel, "deleteChannelYes", true)}
                      </Under>
                    )}
                  </span>
                </td>
                <td>{channel.member_count}</td>
                <td>{day(channel.created)}</td>
                <td>{day(channel.last_activity_ts)}</td>
              </tr>
            ))}
          </tbody>
        </table>
        <ReadEnd t={t} read={read} />
        {read.known && read.items.length === 0 && <p className="m-empty">{t("kitNone")}</p>}
      </div>
      {asking?.what === "archive" && <Confirm t={t} danger title={t("archiveTitle")} help={t("archiveHelp1")} yes={t("archiveYes")} onClose={() => setAsking(null)} onYes={() => void run("admin.conversations.archive", one!, "adminChannelDone")} />}
      {asking?.what === "private" && <Confirm t={t} danger title={t("makePrivateTitle")} help={t("makePrivateHelp", { channel: `#${one!.name}` })} yes={t("makePrivateYes")} onClose={() => setAsking(null)} onYes={() => void run("admin.conversations.convertToPrivate", one!, "adminChannelDone")} />}
      {asking?.what === "public" && <Confirm t={t} danger title={t("adminMakePublicAsk")} help={t("adminMakePublicHelp")} yes={t("adminMakePublic")} onClose={() => setAsking(null)} onYes={() => void run("admin.conversations.convertToPublic", one!, "adminChannelDone")} />}
      {asking?.what === "delete" && <DeleteChannel t={t} onClose={() => setAsking(null)} onArchive={() => setAsking({ what: "archive", channel: one! })} onYes={() => void run("admin.conversations.delete", one!, "adminChannelDone")} />}
      {asking?.what === "keep" && <Keep t={t} channel={one!} onClose={() => setAsking(null)} onSave={(days) => void run(days < 0 ? "admin.conversations.removeCustomRetention" : "admin.conversations.setCustomRetention", one!, "adminSaved", days < 0 ? {} : { duration_days: String(days) })} />}
    </>
  );
}

/** For how long one channel keeps its messages. */
function Keep({ t, channel, onClose, onSave }: { t: AdminShared["t"]; channel: Channel; onClose: () => void; onSave: (days: number) => void }) {
  const [days, setDays] = useState<number | null>(null);
  const was = useRead<{ is_policy_enabled: boolean; duration_days: number }>(channel.id, async () => {
    const answer = await callMethod("admin.conversations.getCustomRetention", { channel_id: channel.id });
    return answer.ok ? { items: [answer as unknown as { is_policy_enabled: boolean; duration_days: number }], next: "" } : { why: answer.error };
  }).items[0];
  const now = days ?? (was ? (was.is_policy_enabled ? was.duration_days : -1) : -1);
  return (
    <Over onClose={onClose}>
      <div className="m-modal m-channel-rules" role="dialog" aria-label={t("adminKeepMessages")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("adminKeepOf", { channel: channel.name })}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        <p className="m-dim">{t("adminKeepHelp")}</p>
        <select aria-label={t("adminKeepMessages")} value={now} disabled={!was} onChange={(event) => setDays(Number(event.target.value))}>
          {[...new Set([...KEEPS, now])].map((one) => <option key={one} value={one}>{one < 0 ? t("adminKeepAsWorkspace") : one === 0 ? t("ruleForGood") : t("ruleDays", { count: one })}</option>)}
        </select>
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={days === null} onClick={() => onSave(now)}>{t("save")}</button>
        </div>
      </div>
    </Over>
  );
}
