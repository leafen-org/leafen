// Every channel of the workspace, to manage: whoever is in them, found by name,
// and what an administrator does to one — its members, managers, who may post
// there, its name, kept, archived or deleted.
import { useEffect, useState } from "react";

import { sayWhy } from "./adminCalls";
import { callMethod, list } from "./adminCalls";
import { AT, ChannelWords } from "../channelMark";
import { DeleteChannel } from "../ChannelPermissions";
import { Confirm, Over } from "../Confirm";
import * as I from "../icons";
import { broadcast, useLive } from "../liveBus";
import { ReadEnd } from "../ReadEnd";
import { saveAsCsv } from "../saveAsFile";
import { Under } from "../Under";
import { useRead } from "../useRead";
import type { Word } from "../words";
import { SelectField } from "../SelectField";
import { AdminHead, type AdminShared } from "./AdminPage";
import { AddMembers, EditManagers, EditPosting, RemoveMembers, RenameChannel } from "./ChannelWindows";
import { FilterGroup, SortHead, TableFilter, type Order } from "./TableTools";
import { listed } from "../namesSaid";

type Channel = {
  id: string; name: string; member_count: number; created: number; creator_id: string; last_activity_ts: number; is_private: boolean; is_archived: boolean; is_general: boolean; is_member: boolean;
  // Those in it from other servers and their servers, its managers, the canvases and lists among its tabs.
  external_user_count?: number; external_server_names?: string[]; channel_manager_count?: number; canvas_count?: number; list_count?: number;
};
type Asked = "archive" | "delete" | "private" | "public" | "keep" | "add" | "managers" | "remove" | "post" | "rename";
// The channel types (모든 채널, 조직 전체 채널, 보관된 채널, those shared with other
// organizations), then the privacy beside them.
const KINDS: [string, Word][] = [["", "adminAllChannels"], ["org_wide", "adminChOrgWide"], ["archived", "adminChArchived"], ["external_shared", "permConnect"],
  ["public", "adminChPublic"], ["private", "adminChPrivate"]];
// The most the server gives at once.
const MOST_AT_ONCE = 200;
const KEEPS = [-1, 0, 30, 90, 180, 365, 730, 1095];

export default function Channels(props: AdminShared) {
  const { t, language, say } = props;
  const [find, setFind] = useState("");
  // The filter: the channels' kind, archived ones shown or not; and the order.
  const [only, setOnly] = useState("");
  const [shown, setShown] = useState(new Set<string>());
  const [order, setOrder] = useState<Order>({ by: "name", down: false });
  const archived = shown.has("archived");
  const [menu, setMenu] = useState("");
  const [asking, setAsking] = useState<{ what: Asked; channel: Channel } | null>(null);
  // The workspace's channels, as its own admin pages list them.
  const page = async (cursor = "", limit = 50) => {
    const kinds = [only, archived || only === "archived" ? "" : "exclude_archived"].filter(Boolean).join(",");
    const answer = await callMethod("admin.conversations.search", {
      team_ids: props.place, query: find.trim(), limit: String(limit), sort: order.by, sort_dir: order.down ? "desc" : "asc", ...(kinds ? { search_channel_types: kinds } : {}), ...(cursor ? { cursor } : {}),
    });
    return answer.ok ? { items: list<Channel>(answer, "conversations") ?? [], next: String(answer.next_cursor ?? "") } : { why: answer.error };
  };
  const read = useRead<Channel>(`${props.place}|${find}|${only}|${archived}|${order.by}|${order.down}`, page);
  // Every one the table is narrowed to, read or not, as a file.
  const [saving, setSaving] = useState(false);
  const save = async () => {
    setSaving(true);
    const all: Channel[] = [];
    for (let cursor = "", more = true; more; more = Boolean(cursor)) {
      const got = await page(cursor, MOST_AT_ONCE);
      if ("why" in got) return setSaving(false), sayWhy(got.why ?? "");
      all.push(...got.items);
      cursor = got.next;
    }
    setSaving(false);
    const when = (at: number) => (at ? new Date(at * 1000).toISOString() : "");
    saveAsCsv("channels.csv", [["name", "id", "privacy", "archived", "members", "external_people", "canvases", "lists", "managers", "external_organizations", "created_by", "last_activity", "created"],
      ...all.map((one) => [one.name, one.id, one.is_private ? "private" : "public", String(one.is_archived), String(one.member_count), String(one.external_user_count ?? 0), String(one.canvas_count ?? 0),
        String(one.list_count ?? 0), String(one.channel_manager_count ?? 0), (one.external_server_names ?? []).join("; "), props.names[one.creator_id] ?? "", when(one.last_activity_ts), when(one.created)])]);
  };
  useLive((event) => {
    if (/^(channel|group)_(created|rename|archive|unarchive|deleted|converted_to_private|converted_to_public)$/.test(event.type)) read.reload();
  });
  const day = (at: number) => (at ? new Intl.DateTimeFormat(language, { dateStyle: "medium" }).format(new Date(at * 1000)) : "");
  const none = (count = 0, dash = "—") => (count ? count : <span className="m-dim">{dash}</span>);
  const run = async (method: string, channel: Channel, said: Word, args: Record<string, string> = {}) => {
    setAsking(null);
    const answer = await callMethod(method, { channel_id: channel.id, ...args });
    if (!answer.ok) return sayWhy(answer.error);
    say(t(said));
    read.reload();
  };
  // What the reader may read of a channel: a public one, or one they are in.
  const readable = (channel: Channel) => channel.is_member || !channel.is_private;
  // How long a channel keeps its messages is set by the owners, or by its
  // administrators where the owners let them (data retention's override).
  const [keeps, setKeeps] = useState(props.owner);
  useEffect(() => {
    if (!props.owner) void callMethod("admin.settings.get").then((answer) => setKeeps(answer.ok && (answer.settings as { retention_override?: string }).retention_override === "admin"));
  }, [props.owner]);
  const ask = (what: Asked, channel: Channel, word: Word, danger = false) => (
    <button type="button" role="menuitem" className={danger ? "m-danger" : undefined} onClick={() => (setMenu(""), setAsking({ what, channel }))}>{t(word)}</button>
  );
  const one = asking?.channel;
  const done = () => (setAsking(null), read.reload());
  return (
    <>
      <AdminHead title={t("adminChannels")} help={t("adminChannelsHelp")}>
        <button type="button" className="m-green" onClick={() => broadcast({ type: "new_channel" })}>{t("createChannel")}</button>
      </AdminHead>
      <div className="m-admin-bar">
        <button type="button" className="m-marker-link" disabled={!read.known || saving} aria-busy={saving || undefined} onClick={() => void save()}>{t("adminChSave")}</button>
        <span className="m-admin-bar-gap" />
        <TableFilter t={t} count={(only ? 1 : 0) + shown.size} onReset={() => (setOnly(""), setShown(new Set()))}>
          <div className="m-table-filter-group">
            <strong>{t("filterChannelType")}</strong>
            <SelectField small label={t("filterChannelType")} value={only} onChange={setOnly} options={KINDS.map(([id, word]) => ({ value: id, label: t(word) }))} />
          </div>
          <FilterGroup title={t("filterShowOptions")} chosen={shown} onChange={setShown} choices={[["archived", t("filterShowArchived")]]} />
        </TableFilter>
        <input value={find} placeholder={t("adminChFind")} aria-label={t("adminChFind")} onChange={(event) => setFind(event.target.value)} />
      </div>
      <div className="m-admin-table m-admin-rows">
        <table>
          <thead>
            <tr>
              <SortHead t={t} id="name" words={t("holdName")} order={order} onOrder={setOrder} /><th />
              <th>{t("adminChId")}</th>
              <SortHead t={t} id="member_count" words={t("adminMembers")} order={order} onOrder={setOrder} />
              <SortHead t={t} id="external_user_count" words={t("adminChOutside")} order={order} onOrder={setOrder} />
              <th>{t("adminChCanvases")}</th><th>{t("adminChLists")}</th>
              <SortHead t={t} id="channel_manager_count" words={t("adminChManagers")} order={order} onOrder={setOrder} />
              <th>{t("adminChOrgs")}</th><th>{t("adminChCreator")}</th><th>{t("adminChLast")}</th>
              <SortHead t={t} id="created" words={t("adminChCreated")} order={order} onOrder={setOrder} />
            </tr>
          </thead>
          <tbody>
            {read.items.map((channel) => (
              <tr key={channel.id} className={channel.is_archived ? "m-admin-gone" : undefined}>
                <td>
                  {/* Its name opens it, where the reader may read it. */}
                  {readable(channel) ? (
                    <button type="button" className="m-admin-channel-name" onClick={() => props.onChannel(channel.id)}>{channel.is_private ? <I.Lock size={14} /> : <I.Hash size={14} />} {channel.name}</button>
                  ) : (
                    <span>{channel.is_private ? <I.Lock size={14} /> : <I.Hash size={14} />} {channel.name}</span>
                  )}
                  {channel.is_archived && <small className="m-dim"> {t("adminArchived")}</small>}
                </td>
                <td>
                  <span className="m-menu-holder">
                    <button type="button" className="m-icon-button" aria-label={t("adminActionsFor", { name: channel.name })} aria-haspopup="menu" aria-expanded={menu === channel.id} onClick={() => setMenu(channel.id)}><I.Dots size={16} /></button>
                    {menu === channel.id && (
                      <Under label={t("adminActionsFor", { name: channel.name })} onClose={() => setMenu("")}>
                        {channel.is_archived ? (
                          <>
                            <button type="button" role="menuitem" onClick={() => (setMenu(""), void run("admin.conversations.unarchive", channel, "adminChannelDone"))}>{t("adminChUnarchive")}</button>
                            <div className="m-menu-line" role="separator" />
                            {ask("delete", channel, "deleteChannelYes", true)}
                          </>
                        ) : (
                          <>
                            {ask("add", channel, "adminChAddMembers")}
                            {readable(channel) && ask("managers", channel, "adminChEditManagers")}
                            {readable(channel) && ask("remove", channel, "adminChRemoveMembers")}
                            <div className="m-menu-line" role="separator" />
                            {readable(channel) && ask("post", channel, "adminChPosting")}
                            {keeps && ask("keep", channel, "adminKeepMessages")}
                            <div className="m-menu-line" role="separator" />
                            {ask("rename", channel, "adminChRename")}
                            {!channel.is_general && (channel.is_private ? ask("public", channel, "adminMakePublic") : ask("private", channel, "makePrivate"))}
                            {!channel.is_general && ask("archive", channel, "archiveYes")}
                            {!channel.is_general && <div className="m-menu-line" role="separator" />}
                            {!channel.is_general && ask("delete", channel, "deleteChannelYes", true)}
                          </>
                        )}
                      </Under>
                    )}
                  </span>
                </td>
                <td className="m-dim">{channel.id}</td>
                <td>{channel.member_count}</td>
                <td>{none(channel.external_user_count)}</td>
                <td>{channel.canvas_count ?? 0}</td>
                <td>{channel.list_count ?? 0}</td>
                <td>{none(channel.channel_manager_count, "–")}</td>
                <td>{channel.external_server_names?.length ? listed(channel.external_server_names) : <span className="m-dim">–</span>}</td>
                <td>{props.names[channel.creator_id] ?? ""}</td>
                <td>{day(channel.last_activity_ts)}</td>
                <td>{day(channel.created)}</td>
              </tr>
            ))}
          </tbody>
        </table>
        <ReadEnd t={t} read={read} words={t("channelsFailed")} />
        {read.known && read.items.length === 0 && <p className="m-empty">{t("kitNone")}</p>}
      </div>
      {asking?.what === "archive" && <Confirm t={t} title={t("archiveTitle")} help={t("adminArchiveHelp", { channel: `#${one!.name}` })} yes={t("archiveYes")} onClose={() => setAsking(null)} onYes={() => void run("admin.conversations.archive", one!, "adminChannelDone")} />}
      {asking?.what === "private" && <Confirm t={t} danger title={t("makePrivateTitle")} help={t("makePrivateHelp", { channel: `#${one!.name}` })} yes={t("makePrivateYes")} onClose={() => setAsking(null)} onYes={() => void run("admin.conversations.convertToPrivate", one!, "adminChannelDone")} />}
      {asking?.what === "public" && <Confirm t={t} danger title={t("adminMakePublicAsk")} help={t("adminMakePublicHelp")} yes={t("adminMakePublic")} onClose={() => setAsking(null)} onYes={() => void run("admin.conversations.convertToPublic", one!, "adminChannelDone")} />}
      {asking?.what === "delete" && <DeleteChannel t={t} onClose={() => setAsking(null)} onArchive={() => setAsking({ what: "archive", channel: one! })} onYes={() => void run("admin.conversations.delete", one!, "adminChannelDone")} />}
      {asking?.what === "add" && <AddMembers t={t} channel={one!} people={props.people} onClose={() => setAsking(null)} onDone={() => (say(t("adminChannelDone")), done())} />}
      {asking?.what === "managers" && <EditManagers t={t} channel={one!} onClose={() => setAsking(null)} onDone={() => (say(t("adminSaved")), done())} />}
      {asking?.what === "remove" && <RemoveMembers t={t} channel={one!} me={props.me} onClose={() => setAsking(null)} onDone={() => (say(t("adminChannelDone")), done())} />}
      {asking?.what === "post" && <EditPosting t={t} channel={one!} people={props.people} onClose={() => setAsking(null)} />}
      {asking?.what === "rename" && <RenameChannel t={t} channel={one!} onClose={() => setAsking(null)} onDone={() => (say(t("adminChannelDone")), done())} />}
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
          <h2><ChannelWords said={t("adminKeepOf", { channel: AT })} name={channel.name} locked={channel.is_private} size={18} /></h2>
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
