// The invitations page's "초대 링크" tab, as Slack's: the workspace's links
// — who made each, its code, how many came by it, when it was made and
// until when it works —, each turned off, or all at once.
import { useState } from "react";

import { sayWhy } from "./adminCalls";
import { callMethod, list } from "./adminCalls";
import { Confirm } from "../Confirm";
import { useLive } from "../liveBus";
import { ReadEnd } from "../ReadEnd";
import { Avatar } from "../ui";
import { useRead } from "../useRead";
import type { AdminShared } from "./AdminPage";

type Link = { id: string; code?: string; created_by?: string; date_created: number; date_expires: number; uses: number; is_expired: boolean };

export function InviteLinks({ t, language, names }: AdminShared) {
  const [ending, setEnding] = useState(false);
  const read = useRead<Link>("invite-links", async () => {
    const answer = await callMethod("users.invites.links");
    return answer.ok ? { items: list<Link>(answer, "links") ?? [], next: "" } : { why: answer.error };
  });
  // A link made, changed, turned off or used — here or anywhere.
  useLive((event) => {
    if (event.type === "invites_changed") read.reload();
  });
  const day = (at: number) => new Intl.DateTimeFormat(language, { dateStyle: "long" }).format(new Date(at * 1000));
  // A link is turned off as an invitation is withdrawn — each person's own,
  // or all of them.
  const off = async (links: Link[]) => {
    for (const one of links) {
      const answer = await callMethod("users.invites.revoke", { invite_id: one.id });
      if (!answer.ok) sayWhy(answer.error);
    }
    read.reload();
  };
  return (
    <>
      {read.items.length > 0 && (
        <div className="m-admin-bar m-admin-bar-end">
          <button type="button" className="m-red" onClick={() => setEnding(true)}>{t("adminLinksOff")}</button>
        </div>
      )}
      <div className="m-admin-table">
        <table>
          <thead>
            <tr>
              <th>{t("adminLinkBy")}</th><th>{t("adminLinkCode")}</th><th>{t("adminLinkUses")}</th><th>{t("adminLinkMade")}</th><th>{t("adminUntil")}</th><th>{t("adminLinkManage")}</th>
            </tr>
          </thead>
          <tbody>
            {read.items.map((one) => {
              const by = names[one.created_by ?? ""] ?? "";
              return (
                <tr key={one.id}>
                  <td><span className="m-admin-who"><Avatar name={by} size={20} id={one.created_by ?? ""} /> {by}</span></td>
                  <td>{one.code ?? one.id}</td>
                  <td>{one.uses}</td>
                  <td>{day(one.date_created)}</td>
                  <td>{one.is_expired ? t("adminExpired") : day(one.date_expires)}</td>
                  <td><button type="button" className="m-plain m-small" onClick={() => void off([one])}>{t("adminLinkOff")}</button></td>
                </tr>
              );
            })}
          </tbody>
        </table>
        <ReadEnd t={t} read={read} words={t("inviteLinksFailed")} />
        {read.known && read.items.length === 0 && <p className="m-empty">{t("adminNoLinks")}</p>}
      </div>
      {ending && (
        <Confirm t={t} danger title={t("adminLinksOff")} help={t("adminLinksOffHelp")} yes={t("adminLinksOff")} onClose={() => setEnding(false)} onYes={() => (setEnding(false), void off(read.items))} />
      )}
    </>
  );
}
