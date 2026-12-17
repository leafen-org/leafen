// 환경설정 › VIP, as Slack's: whether VIPs are heard of while notifications
// are paused, and the sidebar's section of their unread messages; the VIP
// list — people and apps put first — to add to by searching or from those
// one talks with most, and to take one off. (Slack also takes workflows.)
import { useContext, useState, type ReactNode } from "react";

import * as I from "./icons";
import type { ConversationObject } from "./conversationsWire.generated";
import { PeopleContext } from "./usePeople";
import { Avatar } from "./ui";
import { setVip, useVips } from "./vips";
import type { Words } from "./words";
import { ReadFailed } from "./FailedLine";
import { useEvery } from "./useEvery";

export function VipPreferences(o: { t: Words; me: string; prefs: Record<string, string>; set: (name: string, value: string) => Promise<boolean> }) {
  const { t, prefs } = o;
  const users = useContext(PeopleContext).users;
  const vips = useVips().ids;
  const [query, setQuery] = useState("");
  // Those the reader talked with lately, by their direct messages.
  const ims = useEvery<ConversationObject>("conversations.list", "channels", { types: "im" });
  const recent = ims.items.filter((one) => one.user && Number(one.latest?.ts ?? 0) > 0).sort((a, b) => Number(b.latest?.ts ?? 0) - Number(a.latest?.ts ?? 0)).map((one) => one.user ?? "");
  const nameOf = (id: string) => users[id]?.profile?.display_name || users[id]?.real_name || users[id]?.name || id;
  const putVips = (ids: string[]) => {
    const added = ids.find((id) => !vips.includes(id));
    return added ? setVip(added, true) : setVip(vips.find((id) => !ids.includes(id)) ?? "", false);
  };
  const wanted = query.trim().toLowerCase();
  const found = wanted
    ? Object.values(users).filter((one) => !one.deleted && one.id !== o.me && !vips.includes(one.id) && nameOf(one.id).toLowerCase().includes(wanted)).slice(0, 8)
    : [];
  const suggested = recent.filter((id) => id !== o.me && !vips.includes(id) && users[id] && !users[id]?.deleted && !users[id]?.is_bot).slice(0, 3);
  const row = (id: string, end: ReactNode, note?: string) => (
    <div key={id} className="m-vip-row">
      <Avatar name={nameOf(id)} size={36} id={id} />
      <strong>{nameOf(id)}</strong>
      {users[id]?.is_bot && <span className="m-bot-word">{t("appWord")}</span>}
      {note && <span className="m-dim">{note}</span>}
      <span className="m-vip-end">{end}</span>
    </div>
  );
  return (
    <section>
      <h3>{t("vipNotifications")}</h3>
      <label className="m-preferences-choice">
        <input type="checkbox" checked={prefs.vip_always === "true"} onChange={() => void o.set("vip_always", prefs.vip_always === "true" ? "" : "true")} />
        <span><strong>{t("vipAlways")}</strong><br />{t("vipAlwaysHint")}</span>
      </label>
      <label className="m-preferences-choice">
        <input type="checkbox" checked={prefs.vip_section !== "false"} onChange={() => void o.set("vip_section", prefs.vip_section === "false" ? "" : "false")} />
        <span><strong>{t("vipSection")}</strong><br />{t("vipSectionHint")}</span>
      </label>
      <hr className="m-preferences-line" />
      <h3>{t("vipList")}</h3>
      <p>{t("vipListHint")}</p>
      <label className="m-directory-field m-vip-find">
        <I.Search size={16} />
        <input value={query} placeholder={t("vipFind")} onChange={(event) => setQuery(event.target.value)} />
      </label>
      {found.map((one) => row(one.id, (
        <button type="button" className="m-plain m-small" onClick={() => void putVips([...vips, one.id]).then(() => setQuery(""))}>{t("add")}</button>
      )))}
      {vips.map((id) => row(id, <button type="button" className="m-plain m-small" onClick={() => void putVips(vips.filter((one) => one !== id))}>{t("remove")}</button>))}
      {ims.why && <ReadFailed t={t} why={ims.why} words={t("vipSuggestedFailed")} onRetry={ims.again} />}
      {suggested.length > 0 && <p className="m-field-label">{t("vipSuggested")}</p>}
      {suggested.map((id) => row(id, <button type="button" className="m-plain m-small" onClick={() => void putVips([...vips, id])}>{t("add")}</button>, t("vipFrequent")))}
    </section>
  );
}
