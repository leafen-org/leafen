// The workspace's apps: those installed, each opened to talk with it, and
// those one looks after, set up; with making one and the configuration
// tokens apps are made with — but for a guest, who makes no app, and a
// frontline member, who installs none (guest.ts).
import { useState } from "react";

import * as I from "../icons";
import { whyWords } from "../FailedLine";
import type { AppLine, Offers } from "../kit/useOffers";
import type { Choice } from "../PeoplePicker";
import type { Place } from "../sidebar";
import type { Words } from "../words";
import { useFrontline, useGuest } from "../guest";
import { AppMark } from "./AppMark";
import { AppPage } from "./AppPage";
import { ConfigTokens } from "./ConfigTokens";
import { NewApp } from "./NewApp";

export default function AppsPage(props: {
  t: Words;
  language: string;
  offers: Offers;
  people: Choice[];
  channels: Choice[];
  // The reader's workspaces an app may be made in, the one they are in, and its name.
  places: Place[];
  team: string;
  place: string;
  // The app being set up, "" for the list.
  open: string;
  say: (text: string) => void;
  onOpen: (id: string) => void;
  onTalk: (bot: string, name: string) => void;
}) {
  const { t, offers } = props;
  const [making, setMaking] = useState(false);
  const guest = useGuest();
  const makes = !guest && !useFrontline();
  const [find, setFind] = useState("");
  const wanted = find.trim().toLowerCase();
  const shown = offers.apps.filter((one) => one.name.toLowerCase().includes(wanted));
  if (props.open) return <AppPage key={props.open} {...props} id={props.open} onClose={() => props.onOpen("")} />;
  const line = (app: AppLine) => (
    <div key={app.id} className="m-wf-line">
      <AppMark app={app} size={36} />
      <button type="button" onClick={() => (app.is_installed && app.bot_user ? props.onTalk(app.bot_user, app.name) : props.onOpen(app.id))}>
        <strong>{app.name}</strong>
        <small>{[app.description, app.is_installed ? "" : t("appNotInstalled")].filter(Boolean).join(" · ")}</small>
      </button>
      {/* Whose settings are others' to open, it says so there, and whom to ask. */}
      {(app.can_manage || app.settings_kept) && <button type="button" className="m-plain m-small" onClick={() => props.onOpen(app.id)}>{t("appSetUp")}</button>}
    </div>
  );
  return (
    <div className="m-page m-wf-page">
      <div className="m-page-head">
        <h1>{t("apps")}</h1>
        {makes && <button type="button" className="m-green" onClick={() => setMaking(true)}><I.Plus size={14} /> {t("appNew")}</button>}
      </div>
      <label className="m-dms-find"><I.Search size={14} /><input value={find} placeholder={t("appFind")} onChange={(event) => setFind(event.target.value)} /></label>
      <div className="m-wf-list">
        {shown.map(line)}
        {offers.why && !offers.known && <p role="alert">{whyWords(t, offers.why)}</p>}
        {offers.known && offers.apps.length === 0 && (
          <div className="m-wf-none"><I.Apps size={36} /><p>{t("appNoneYet")}</p>{makes && <button type="button" className="m-green" onClick={() => setMaking(true)}>{t("appNew")}</button>}</div>
        )}
      </div>
      {makes && <ConfigTokens t={t} />}
      {making && <NewApp t={t} team={props.team} places={props.places.length ? props.places : [{ id: props.team, name: props.place }]}
        onClose={() => setMaking(false)} onMade={(id) => (setMaking(false), props.onOpen(id))} />}
    </div>
  );
}
