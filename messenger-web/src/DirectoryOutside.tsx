// The directory's "외부" tab, as Slack's: the people of other organizations
// one works with, as the people tab shows its own; while there are none,
// what working with them is and where to begin — a channel with them, a
// direct message, and for administrators the settings that keep it safe.
// Slack's pictures and its customers' words are its own and not shown.
import { useContext, useEffect, useState } from "react";

import { readIncoming } from "./ConnectWindows";
import { DirectoryPeople } from "./DirectoryPeople";
import * as I from "./icons";
import { broadcast, useLive } from "./liveBus";
import { ReceivedInvites, type Incoming } from "./ReceivedInvites";
import { PeopleContext } from "./usePeople";
import type { Words } from "./words";

export function DirectoryOutside(props: {
  t: Words;
  language: string;
  me: string;
  query: string;
  recent: string[];
  workspace: string;
  admin: boolean;
  onNewChannel: () => void;
  onCompose: () => void;
}) {
  const { t, workspace } = props;
  const people = useContext(PeopleContext);
  if (Object.values(people.users).some((user) => user.is_external && !user.deleted)) {
    return (
      <>
        <Waiting t={t} />
        <DirectoryPeople t={t} language={props.language} me={props.me} query={props.query} recent={props.recent} outside />
      </>
    );
  }
  const steps: [string, string][] = [
    [t("outsideStep1"), t("outsideStep1Text", { workspace })],
    [t("outsideStep2"), t("outsideStep2Text")],
    [t("outsideStep3"), t("outsideStep3Text")],
  ];
  return (
    <div className="m-outside">
      <Waiting t={t} />
      <section className="m-outside-hero">
        <h2>{t("outsideHeroTitle", { workspace })}</h2>
        <p>{t("outsideHeroText")}</p>
        <div className="m-outside-cards">
          <div className="m-outside-card">
            <strong>{t("outsideChannelsTitle")}</strong>
            <small>{t("outsideChannelsText", { workspace })}</small>
            <button type="button" className="m-green" onClick={props.onNewChannel}>{t("outsideNewChannel")}</button>
          </div>
          <div className="m-outside-card">
            <strong>{t("outsideDmTitle")}</strong>
            <small>{t("outsideDmText", { workspace })}</small>
            <button type="button" className="m-outline" onClick={props.onCompose}>{t("outsideStartDm")}</button>
          </div>
        </div>
      </section>
      {props.admin && (
        <section className="m-outside-setup">
          <h3>{t("outsideSetupTitle", { workspace })}</h3>
          {(
            [
              ["rules", t("outsideSettings"), t("outsideSettingsText")],
              ["connections", t("outsideRequests"), t("outsideRequestsText")],
              ["connections", t("outsideConnections"), t("outsideConnectionsText")],
            ] as const
          ).map(([part, title, text]) => (
            <button key={title} type="button" className="m-outside-row" onClick={() => broadcast({ type: "open_admin", part })}>
              <span className="m-outside-row-icon"><I.External size={18} /></span>
              <span>
                <strong>{title}</strong>
                <small>{text}</small>
              </span>
            </button>
          ))}
        </section>
      )}
      <section className="m-outside-how">
        <h3>{t("outsideHowTitle")}</h3>
        <ol>
          {steps.map(([title, text], at) => (
            <li key={title}>
              <span className="m-outside-step">{at + 1}</span>
              <strong>{title}</strong>
              <small>{text}</small>
            </li>
          ))}
        </ol>
      </section>
    </div>
  );
}

// The invitations other organizations sent the reader, over the tab's people,
// as Slack's: read as the tab opens and as one comes; nothing while none wait.
function Waiting({ t }: { t: Words }) {
  const [list, setList] = useState<Incoming[]>([]);
  const read = async () => {
    const got = await readIncoming();
    if (typeof got !== "string") setList(got);
  };
  useEffect(() => void read(), []);
  useLive((event) => {
    if (event.type === "connect_invite_received") void read();
  });
  return <div className="m-outside-waiting"><ReceivedInvites t={t} list={list} changed={() => void read()} /></div>;
}

/** The "외부" tab's gear, as Slack's: to the settings, the connections, the
 * channels and the invitations — the administration pages. */
export function OutsideGear(props: { t: Words }) {
  const { t } = props;
  const [open, setOpen] = useState(false);
  const go = (part: string) => () => (setOpen(false), broadcast({ type: "open_admin", part }));
  return (
    <span className="m-menu-holder">
      <button type="button" className="m-icon-button" aria-label={t("outsideGear")} aria-expanded={open} onClick={() => setOpen(!open)}><I.Gear size={18} /></button>
      {open && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={() => setOpen(false)} />
          <div className="m-menu" role="menu">
            <button type="button" role="menuitem" onClick={go("rules")}><span>{t("outsideGearSettings")}</span></button>
            <button type="button" role="menuitem" onClick={go("connections")}><span>{t("outsideGearConnections")}</span></button>
            <button type="button" role="menuitem" onClick={go("channels")}><span>{t("outsideGearChannels")}</span></button>
            <button type="button" role="menuitem" onClick={go("connections")}><span>{t("outsideGearInvites")}</span></button>
          </div>
        </>
      )}
    </span>
  );
}
