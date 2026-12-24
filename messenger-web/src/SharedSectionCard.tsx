// A section someone shared, on a card under their message: what it is called,
// the channels in it the reader reads — each goes there —, how many others
// there are, never which, and what adds it to the reader's own. Over its name,
// as it is pointed at, what shares it on and copies its link.
import { useEffect, useState } from "react";

import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

import "./sharedSection.css";
import { EmojiFace } from "./EmojiFace";
import * as I from "./icons";
import { broadcast, useLive } from "./liveBus";
import { useSharedSection } from "./sharedSections";
import { Under } from "./Under";
import type { Words } from "./words";

const DAY = 86400;

export function SharedSectionCard({ t, id }: { t: Words; id: string }) {
  const shared = useSharedSection(id);
  const [going, setGoing] = useState(false);
  const [menu, setMenu] = useState(false);
  // Added, or not after all: the button is itself again.
  useLive((event) => {
    if (event.type === "shared_section_settled" && event.id === id) setGoing(false);
  });
  useEffect(() => {
    if (shared?.is_added) setGoing(false);
  }, [shared?.is_added]);
  if (shared === undefined) return <div className="m-shared-section" aria-busy="true" />;
  if (shared === null) return <div className="m-shared-section m-shared-section-gone">{t("sharedSectionGone")}</div>;
  const days = shared.expires_at ? Math.max(1, Math.ceil((shared.expires_at - Date.now() / 1000) / DAY)) : 0;
  // Added without them: said as what went wrong, with why.
  const missed = shared.is_added && shared.closed_count > 0;
  return (
    <div className="m-shared-section" role="group" aria-label={t("sharedSectionLabel", { name: shared.name })}>
      <div className="m-shared-section-head">
        <span className="m-shared-section-mark">{shared.emoji ? <EmojiFace name={shared.emoji} /> : <I.BulletList size={20} />}</span>
        <span className="m-shared-section-words"><strong dir="auto">{shared.name}</strong><small>{t("sharedSectionKind")}</small></span>
        <span className={`m-shared-section-tools m-menu-holder${menu ? " m-open" : ""}`}>
          <button type="button" className="m-icon-button" aria-label={t("sectionShareDirect")} title={t("sectionShareDirect")} onClick={() => broadcast({ type: "share_section", shared })}><I.Forward size={18} /></button>
          <button type="button" className="m-icon-button" aria-label={t("moreActions")} title={t("moreActions")} aria-expanded={menu} onClick={() => setMenu(!menu)}><I.Kebab size={18} /></button>
          {menu && (
            <Under label={t("moreActions")} role="menu" onClose={() => setMenu(false)}>
              <button type="button" role="menuitem" className="m-share-choice" onClick={() => (setMenu(false), broadcast({ type: "copy_section_link", shared }))}>
                <I.LinkIcon size={18} />
                <span><span>{t("sectionCopyLink")}</span><small>{t("sectionCopyLinkHelp")}</small></span>
              </button>
            </Under>
          )}
        </span>
      </div>
      <ul className="m-shared-section-channels">
        {shared.channels.map((channel) => (
          <li key={channel.id}>
            <button type="button" onClick={() => broadcast({ type: "open_message", channel: channel.id })}>
              {channel.is_archived ? <I.Archive size={18} /> : channel.is_private ? <I.Lock size={18} label={t("privateChannelMark")} /> : <I.Hash size={18} />}
              <bdi>{channel.is_archived ? t("archivedName", { channel: channel.name }) : channel.name}</bdi>
            </button>
          </li>
        ))}
        {shared.invited_count > 0 && <li><I.Lock size={18} />{t("sharedSectionInvited", { count: shared.invited_count })}</li>}
        {shared.closed_count > 0 && (
          <li className={missed ? "m-shared-section-missed" : undefined} title={t("sharedSectionNeedsInvite")}>
            <I.Lock size={18} />
            {t("sharedSectionClosed", { count: shared.closed_count })}
            {missed && <I.Info size={16} label={t("sharedSectionNeedsInvite")} />}
          </li>
        )}
      </ul>
      <button type="button" className={shared.is_added ? "m-shared-section-added" : "m-green"} disabled={shared.is_added || going} onClick={() => (setGoing(true), broadcast({ type: "add_shared_section", id }))}>
        {shared.is_added ? <I.CheckCircle size={20} /> : <I.Plus size={20} />}
        {t(shared.is_added ? "sharedSectionAdded" : "sharedSectionAdd")}
      </button>
      {!shared.is_added && days > 0 && (
        <p className="m-shared-section-until">{sentencePlaces({ days: <strong>{t("sharedSectionDays", { count: days })}</strong> }, (at) => t("sharedSectionExpires", at))}</p>
      )}
    </div>
  );
}
