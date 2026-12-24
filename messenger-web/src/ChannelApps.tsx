// A channel's details' 에이전트 및 앱 and 자동화: the apps in it to find, add
// (from the workspace's apps, more in Agents and Tools) and take out; and its
// workflows, or the card leading to the workflow builder while it has none.
import { useState } from "react";

import { act } from "./act";
import { AddPeople } from "./AddPeople";
import { AT, ChannelWords } from "./channelMark";
import { mayAddAndLeave, useFrontline, useGuest } from "./guest";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { Avatar } from "./ui";
import { Catch } from "./Under";
import type { Words } from "./words";
import { useChannelList } from "./workflow/channelLists";

export function ChannelApps(o: {
  t: Words;
  channel: { id: string; name: string; is_private?: boolean };
  // The apps in it, and every app of the workspace (their bots), by ID.
  apps: string[];
  workspaceApps: { id: string; name: string }[];
  nameOf: (id: string) => string;
  joined: string[];
  onChanged: () => void;
  onClose: () => void;
}) {
  const { t } = o;
  // An app comes in as its people do: a guest adds one where they add people (guest.ts).
  const guest = useGuest();
  const frontline = useFrontline();
  const [query, setQuery] = useState("");
  const [menu, setMenu] = useState("");
  const [adding, setAdding] = useState(false);
  const wanted = query.trim().toLowerCase();
  return (
    <>
      <div className="m-members-find">
        <label className="m-directory-field">
          <I.Search size={16} />
          <input autoFocus value={query} placeholder={t("findApps")} onChange={(event) => setQuery(event.target.value)} />
        </label>
      </div>
      {mayAddAndLeave(guest, o.channel, frontline) && (
        <button type="button" className="m-member-row" onClick={() => setAdding(true)}>
          <span className="m-add-person"><I.PersonPlus size={20} /></span>
          <strong>{t("addApps")}</strong>
        </button>
      )}
      {o.apps.filter((id) => !wanted || o.nameOf(id).toLowerCase().includes(wanted)).map((id) => (
        <div key={id} className="m-member-row">
          <Avatar name={o.nameOf(id)} size={36} id={id} />
          <strong>{o.nameOf(id)}</strong>
          <span className="m-bot-word">{t("appWord")}</span>
          <span className="m-member-end">
            <span className="m-pick">
              <button type="button" className="m-icon-button m-member-menu" aria-label={t("moreActions")} aria-expanded={menu === id} onClick={() => setMenu(menu === id ? "" : id)}>
                <I.Kebab size={16} />
              </button>
              {menu === id && <Catch onClose={() => setMenu("")} />}
              {menu === id && (
                <div className="m-menu m-pick-menu m-pick-right" role="menu">
                  <button type="button" role="menuitem" className="m-danger-item"
                    onClick={() => (setMenu(""), void act("conversations.kick", { channel: o.channel.id, user: id }).then((went) => went && o.onChanged()))}>
                    <span>{t("removeFromChannel")}</span>
                  </button>
                </div>
              )}
            </span>
          </span>
        </div>
      ))}
      {adding && (
        <AddPeople t={t} channel={o.channel} people={o.workspaceApps} members={o.joined}
          title={<ChannelWords said={t("addAppsTitle", { channel: `#${AT}` })} name={o.channel.name} locked={o.channel.is_private} size={18} />}
          placeholder={t("searchApps")}
          more={{ words: t("moreApps"), run: () => (setAdding(false), o.onClose(), broadcast({ type: "open_tools", open: "apps" })) }}
          onClose={() => setAdding(false)} onAdded={() => (setAdding(false), o.onChanged())} />
      )}
    </>
  );
}

export function ChannelAutomation(o: { t: Words; channel: string; onClose: () => void }) {
  const { t } = o;
  // The channel's workflows, featured or bookmarked, each once.
  const featured = useChannelList("featured", o.channel).items, bookmarked = useChannelList("bookmarked", o.channel).items;
  const listed = [...featured, ...bookmarked.filter((one) => !featured.some((other) => other.workflow_id === one.workflow_id))];
  if (listed.length > 0) {
    return (
      <div className="m-card m-settings-list">
        {listed.map((one) => (
          <button key={`${one.origin ?? ""}${one.id}`} type="button" className="m-settings-row"
            onClick={() => (o.onClose(), broadcast({ type: "open_workflow", link: one.id, origin: one.origin ?? "" }))}>
            <I.Workflow size={18} />
            {one.title}
          </button>
        ))}
      </div>
    );
  }
  return (
    <div className="m-card m-automation-card">
      <div>
        <strong>{t("automationTitle")}</strong>
        <p>{t("automationHelp")}</p>
        <button type="button" className="m-plain m-small" onClick={() => (o.onClose(), broadcast({ type: "open_tools", open: "" }))}>{t("automationGo")}</button>
      </div>
      <span className="m-automation-art" aria-hidden="true">
        <I.Workflow size={22} />
        <I.ArrowRight size={14} />
        <I.Hash size={22} />
      </span>
    </div>
  );
}
