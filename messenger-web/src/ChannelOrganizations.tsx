// A shared channel's organizations in its details' Settings tab: those of other
// servers connected in it, and, for an administrator of the workspace keeping
// it, removing one from this channel alone at its ⋯ — asked first; the
// organization keeps its archived copy. In another organization's channel, its
// administrator removes their own organization the same way ("remove your
// organization"), keeping theirs.
import { useEffect, useState } from "react";

import { AT, channelTextOf, ChannelWordsOf } from "./channelMark";
import { act } from "./act";
import { callMethod, list } from "./api";
import type { Info } from "./ChannelEdit";
import { Confirm } from "./Confirm";
import * as I from "./icons";
import { Under } from "./Under";
import type { Words } from "./words";

export function ChannelOrganizations(props: {
  t: Words;
  channel: Pick<Info, "id" | "name" | "connected_team_ids" | "conversation_host_id" | "context_team_id">;
  // Whether the reader looks after the workspace, and its name.
  admin: boolean;
  workspace: string;
  onRemoved: () => void;
}) {
  const { t, channel } = props;
  const ids = channel.connected_team_ids ?? [];
  const [names, setNames] = useState<Record<string, string>>({});
  const [menu, setMenu] = useState("");
  const [removing, setRemoving] = useState("");
  // Their names, as the administrator's list of connections has them.
  useEffect(() => {
    if (!props.admin || ids.length === 0) return;
    void callMethod("team.externalTeams.list").then((answer) => {
      const known = list(answer, "organizations") ?? [];
      setNames(Object.fromEntries(known.map((one) => [one.team_id, one.team_name])));
    });
  }, [props.admin, ids.join()]);
  if (!props.admin || ids.length === 0) return null;
  // The workspace keeping the channel removes another from it; one of
  // another organization's channel, itself alone.
  const keeps = !channel.conversation_host_id;
  const own = keeps ? "" : (channel.context_team_id ?? "");
  const rows = own ? [...ids, own] : ids;
  const mayRemove = (id: string) => (keeps ? true : id === own);
  // The server decides; one refused is said as any change is.
  const remove = async (team: string) => {
    setRemoving("");
    if (await act("admin.conversations.disconnectShared", { channel_id: channel.id, leaving_team_ids: team })) props.onRemoved();
  };
  const nameOf = (id: string) => (id === own ? props.workspace : (names[id] ?? id));
  return (
    <div className="m-card" role="group" aria-label={t("connOrganizations")}>
      <div className="m-card-row"><strong>{t("connOrganizations")}</strong></div>
      {rows.map((id) => (
        <div key={id} className="m-card-row">
          <span>{nameOf(id)}</span>
          {mayRemove(id) && (
            <span className="m-menu-holder">
              <button type="button" className="m-icon-button" aria-label={t("connActionsFor", { name: nameOf(id) })} aria-haspopup="menu" aria-expanded={menu === id}
                onClick={() => setMenu(id)}><I.Dots size={16} /></button>
              {menu === id && (
                <Under label={t("connActionsFor", { name: nameOf(id) })} onClose={() => setMenu("")}>
                  <button type="button" role="menuitem" className="m-danger" onClick={() => (setMenu(""), setRemoving(id))}>{t("connRemove")}</button>
                </Under>
              )}
            </span>
          )}
        </div>
      ))}
      {removing && (
        <Confirm t={t} danger title={channelTextOf(channel.id, t("connRemoveAsk", { name: nameOf(removing), channel: AT }), channel.name)}
          head={<ChannelWordsOf id={channel.id} said={t("connRemoveAsk", { name: nameOf(removing), channel: AT })} name={channel.name} size={18} />} help={t("connRemoveHelp")} yes={t("connRemoveYes")}
          onClose={() => setRemoving("")} onYes={() => void remove(removing)} />
      )}
    </div>
  );
}
