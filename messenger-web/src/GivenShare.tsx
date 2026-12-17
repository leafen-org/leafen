// Sharing a canvas or a list: people and channels it is given to — to read or to edit
// — what everyone with its link may do, and its link.
import { useState, type KeyboardEvent } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import type { ConversationObject } from "./conversationsWire.generated";
import { Over } from "./Confirm";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { Avatar } from "./ui";
import { useRead } from "./useRead";
import type { Words } from "./words";
import { calledBy } from "./peopleNames";
import { mayShare } from "./askShare";

type Place = { id: string; name: string; channel: boolean };

/** Whose a canvas or a list is, and whom it is given to. */
export type Given = {
  id: string;
  owner: string;
  users: { id: string; access: string }[];
  channels: { id?: string; access: string }[];
  everyone: string;
  channel_canvas_of?: string;
};

export function GivenShare(props: { t: Words; kind: "canvas" | "list"; names: Record<string, string>; channelName: (id: string) => string | undefined; info: Given; onClose: () => void }) {
  const { t, info, names } = props;
  const [find, setFind] = useState("");
  const [picked, setPicked] = useState<Place[]>([]);
  const [level, setLevel] = useState<"read" | "write">("write");
  const [going, setGoing] = useState(false);
  const channels = useRead<ConversationObject>("channels", async (cursor) => {
    const answer = await callMethod("conversations.list", { types: "public_channel,private_channel", exclude_archived: "true", ...(cursor ? { cursor } : {}) });
    if (!answer.ok) return { why: answer.error };
    return { items: answer.channels, next: answer.response_metadata.next_cursor };
  });
  const wanted = find.trim().toLowerCase();
  const given = new Set([info.owner, ...info.users.map((one) => one.id), ...info.channels.map((one) => one.id ?? ""), ...picked.map((one) => one.id)]);
  // Slack takes people or channels at a time, not both.
  const kind = picked[0]?.channel;
  const found: Place[] = !wanted
    ? []
    : [
        ...(kind === true ? [] : Object.entries(names).map(([id, name]) => ({ id, name, channel: false }))),
        ...(kind === false ? [] : channels.items.map((one) => ({ id: one.id, name: one.name ?? "", channel: true }))),
      ]
        .filter((one) => !given.has(one.id) && calledBy(one, wanted))
        .slice(0, 8);
  const methods = props.kind === "canvas" ? "canvases" : "slackLists";
  const named: Record<string, string> = props.kind === "canvas" ? { canvas_id: info.id } : { list_id: info.id };
  const set = (ids: Place[], access: string) =>
    act(`${methods}.access.${access ? "set" : "delete"}`, {
      ...named,
      [ids[0]!.channel ? "channel_ids" : "user_ids"]: ids.map((one) => one.id).join(","),
      ...(access ? { access_level: access } : {}),
    });
  const take = (one: Place) => {
    setPicked((now) => [...now, one]);
    setFind("");
  };
  // Enter takes who matches first, then shares; Backspace on no words the last one back.
  const onKey = (event: KeyboardEvent) => {
    if (event.nativeEvent.isComposing) return;
    if (event.key === "Enter" && (found[0] || (!wanted && picked.length > 0))) {
      event.preventDefault();
      if (found[0]) take(found[0]);
      else void give();
    } else if (event.key === "Backspace" && !find && picked.length > 0) setPicked(picked.slice(0, -1));
  };
  const give = async () => {
    const to = picked.map((one) => one.id);
    if (!(await mayShare("canvas", picked[0]?.channel ? { channels: to } : { people: to }))) return;
    setGoing(true);
    if (await set(picked, level)) setPicked([]);
    setGoing(false);
  };
  const levels = (value: string, change: (next: string) => void, away: boolean) => (
    <select value={value} aria-label={t("canvasMay")} onChange={(event) => change(event.target.value)}>
      <option value="write">{t("mayEdit")}</option>
      <option value="read">{t("mayView")}</option>
      {away && <option value="">{t("takeAway")}</option>}
    </select>
  );
  const row = (one: Place, access: string) => (
    <li key={one.id}>
      {one.channel ? <span className="m-file-mark"><I.Hash size={16} /></span> : <Avatar name={one.name} size={28} id={one.id} />}
      <span>{one.name}</span>
      {access === "owner" ? <small>{t("ownerWord")}</small> : levels(access, (next) => void set([one], next), true)}
    </li>
  );
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-canvas-share" role="dialog" aria-label={t(props.kind === "canvas" ? "shareCanvas" : "shareList")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t(props.kind === "canvas" ? "shareCanvas" : "shareList")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        {info.channel_canvas_of ? (
          <p>{t("channelCanvasShare", { channel: `#${props.channelName(info.channel_canvas_of) ?? ""}` })}</p>
        ) : (
          <>
            <div className="m-canvas-share-to">
              {picked.map((one) => (
                <span key={one.id} className="m-chip">
                  {one.channel ? `# ${one.name}` : one.name}
                  <button type="button" aria-label={t("removeRecipient", { name: one.name })} onClick={() => setPicked((now) => now.filter((other) => other.id !== one.id))}><I.Close size={14} /></button>
                </span>
              ))}
              <input autoFocus value={find} placeholder={t("shareTo")} aria-label={t("shareTo")} onChange={(event) => setFind(event.target.value)} onKeyDown={onKey} />
              {picked.length > 0 && levels(level, (next) => setLevel(next as "read" | "write"), false)}
              {picked.length > 0 && <button type="button" className="m-green" disabled={going} onClick={() => void give()}>{t("share")}</button>}
            </div>
            {found.length > 0 && (
              <div className="m-canvas-share-found" role="listbox">
                {found.map((one) => (
                  <button key={one.id} type="button" role="option" aria-selected="false" onClick={() => take(one)}>
                    {one.channel ? <I.Hash size={16} /> : <Avatar name={one.name} size={20} id={one.id} />}
                    <strong>{one.name}</strong>
                  </button>
                ))}
              </div>
            )}
            <h3>{t("whoHasAccess")}</h3>
            <ul className="m-canvas-share-list">
              {info.owner && row({ id: info.owner, name: names[info.owner] ?? "", channel: false }, "owner")}
              {info.users.map((one) => row({ id: one.id, name: names[one.id] ?? one.id, channel: false }, one.access))}
              {info.channels.map((one, i) =>
                one.id ? row({ id: one.id, name: props.channelName(one.id) ?? "", channel: true }, one.access) : <li key={`hidden-${i}`}><span className="m-file-mark"><I.Lock size={16} /></span><span>{t("privateChannelMark")}</span></li>,
              )}
            </ul>
          </>
        )}
        <h3>{t("anyoneWithLink")}</h3>
        <div className="m-canvas-share-link">
          <select
            value={info.everyone}
            aria-label={t("anyoneWithLink")}
            onChange={(event) =>
              void act(`${methods}.access.${event.target.value ? "set" : "delete"}`, { ...named, everyone: "true", ...(event.target.value ? { access_level: event.target.value } : {}) })
            }
          >
            <option value="">{t("linkNobody")}</option>
            <option value="read">{t("linkView")}</option>
            <option value="write">{t("linkEdit")}</option>
          </select>
          <button type="button" className="m-outline" onClick={() => broadcast({ type: props.kind === "canvas" ? "copy_canvas_link" : "copy_list_link", file: info.id })}><I.LinkIcon size={16} /> {t("copyLink")}</button>
        </div>
      </div>
    </Over>
  );
}
