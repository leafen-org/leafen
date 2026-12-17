// The customize page's emoji tab below its one-click reactions, as Slack's:
// the workspace's own emoji, with who added each, and the two ways to add
// one — another name for an emoji, or a picture.
import { useEffect, useState } from "react";

import { callMethod, list } from "../api";
import { EmojiFace } from "../EmojiFace";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { broadcast, useLive } from "../liveBus";
import type { AdminShared } from "./AdminPage";

type Own = { name: string; alias_for?: string; user_id?: string; can_delete?: boolean };

export function CustomEmoji({ t, names, say }: AdminShared) {
  const [own, setOwn] = useState<Own[] | null>(null);
  const load = async () => {
    const answer = await callMethod("emoji.adminList");
    if (answer.ok) setOwn(list<Own>(answer, "emoji") ?? []);
    else say(whyWords(t, answer.error));
  };
  useEffect(() => void load(), []);
  useLive((event) => {
    if (event.type === "emoji_changed") void load();
  });
  const remove = async (one: Own) => {
    const answer = await callMethod("emoji.remove", { name: one.name });
    if (!answer.ok) say(whyWords(t, answer.error));
  };
  return (
    <section className="m-app-part">
      <h2>{t("catOwn")}</h2>
      {own && own.length === 0 && <p className="m-dim">{t("customizeNoEmoji")}</p>}
      {own && own.length > 0 && (
        <div className="m-admin-table">
          <table>
            <thead><tr><th>{t("customizeEmojiImage")}</th><th>{t("customizeEmojiName")}</th><th>{t("customizeEmojiBy")}</th><th /></tr></thead>
            <tbody>
              {own.map((one) => (
                <tr key={one.name}>
                  <td><span className="m-own-emoji-face"><EmojiFace name={one.name} /></span></td>
                  <td>:{one.name}:{one.alias_for && <small className="m-dim"> {t("ownEmojiStands", { name: `:${one.alias_for}:` })}</small>}</td>
                  <td>{names[one.user_id ?? ""]}</td>
                  <td>
                    {one.can_delete && (
                      <button type="button" className="m-icon-button" aria-label={t("removeOne", { name: `:${one.name}:` })} onClick={() => void remove(one)}><I.Trash size={16} /></button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <div className="m-app-buttons">
        <button type="button" className="m-plain" onClick={() => broadcast({ type: "add_emoji", mode: "alias" })}>{t("customizeAddAlias")}</button>
        <button type="button" className="m-green" onClick={() => broadcast({ type: "add_emoji" })}>{t("customizeAddEmoji")}</button>
      </div>
    </section>
  );
}
