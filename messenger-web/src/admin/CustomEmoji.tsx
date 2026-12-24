// The customize page's emoji tab below its one-click reactions: the workspace's
// own emoji, with who added each, and the two ways to add one — another name
// for an emoji, or a picture.
import { useEffect, useState } from "react";

import { sayWhy } from "./adminCalls";
import { callMethod, list } from "./adminCalls";
import { EmojiFace } from "../EmojiFace";
import * as I from "../icons";
import { broadcast, useLive } from "../liveBus";
import { RemoveEmoji } from "../OwnEmoji";
import { SortHead, type Order } from "./TableTools";
import type { AdminShared } from "./AdminPage";
import type { OwnEmoji as Own } from "../emojiWire.generated";


export function CustomEmoji({ t, names, language }: AdminShared) {
  const [own, setOwn] = useState<Own[] | null>(null);
  const [find, setFind] = useState("");
  const [order, setOrder] = useState<Order>({ by: "name", down: false });
  const [leaving, setLeaving] = useState<Own | null>(null);
  const load = async () => {
    const answer = await callMethod("emoji.adminList");
    if (answer.ok) setOwn(list(answer, "emoji") ?? []);
    else sayWhy(answer.error);
  };
  useEffect(() => void load(), []);
  useLive((event) => {
    if (event.type === "emoji_changed") void load();
  });
  const remove = async (one: Own) => {
    const answer = await callMethod("emoji.remove", { name: one.name });
    if (!answer.ok) sayWhy(answer.error);
  };
  const wanted = find.trim().replace(/^:|:$/g, "").toLowerCase();
  const shown = (own ?? []).filter((one) => one.name.includes(wanted) || one.alias_for.includes(wanted))
    .sort((a, b) => (order.down ? -1 : 1) * (order.by === "date" ? a.created - b.created : a.name.localeCompare(b.name)));
  const day = new Intl.DateTimeFormat(language, { dateStyle: "medium" });
  const add = (
    <div className="m-app-buttons">
      <button type="button" className="m-plain" onClick={() => broadcast({ type: "add_emoji", mode: "alias" })}>{t("customizeAddAlias")}</button>
      <button type="button" className="m-green" onClick={() => broadcast({ type: "add_emoji" })}>{t("customizeAddEmoji")}</button>
    </div>
  );
  return (
    <section className="m-app-part">
      {own && own.length === 0 && <><h2>{t("customizeNoEmoji")}</h2><p className="m-dim">{t("customizeNoEmojiHelp")}</p>{add}</>}
      {own && own.length > 0 && (
        <>
          <div className="m-own-emoji-head"><h2>{t("customizeEmojiCount", { count: own.length })}</h2>{add}</div>
          <div className="m-admin-bar m-admin-bar-find">
            <label className="m-dms-find"><I.Search size={14} /><input value={find} placeholder={t("customizeEmojiFind")} onChange={(event) => setFind(event.target.value)} /></label>
          </div>
          <div className="m-admin-table m-admin-rows">
            <table>
              <thead><tr><th>{t("customizeEmojiImage")}</th><SortHead t={t} id="name" words={t("customizeEmojiName")} order={order} onOrder={setOrder} />
                <SortHead t={t} id="date" words={t("customizeEmojiDate")} order={order} onOrder={setOrder} /><th>{t("customizeEmojiBy")}</th><th /></tr></thead>
              <tbody>
                {shown.map((one) => (
                  <tr key={one.name}>
                    <td><span className="m-own-emoji-face"><EmojiFace name={one.name} /></span></td>
                    <td>:{one.name}:{one.alias_for && <small className="m-dim"> {t("ownEmojiStands", { name: `:${one.alias_for}:` })}</small>}</td>
                    <td>{day.format(new Date(one.created * 1000))}</td>
                    <td>{names[one.user_id]}</td>
                    <td>
                      {one.can_delete && (
                        <button type="button" className="m-icon-button" aria-label={t("removeOne", { name: `:${one.name}:` })} onClick={() => setLeaving(one)}><I.Trash size={16} /></button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            {shown.length === 0 && <p className="m-empty">{t("kitNone")}</p>}
          </div>
        </>
      )}
      {leaving && <RemoveEmoji t={t} one={leaving} own={own ?? []} onClose={() => setLeaving(null)} onYes={() => (setLeaving(null), void remove(leaving))} />}
    </section>
  );
}
