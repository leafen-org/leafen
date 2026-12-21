// Installing an app over the whole organization, as Slack's installing page
// asks it of an app that may be (org-ready): where it is used — the
// organization —, and the workspaces to add it to now, up to five, or none:
// then it is used nowhere until an administrator adds it to some.
import { useState } from "react";

import { callMethod, list, type SlackAnswer } from "../api";
import { PlacePicker } from "../ChannelDialog";
import { Over } from "../Confirm";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { ReadEnd } from "../ReadEnd";
import type { Place } from "../sidebar";
import { useRead, type Read } from "../useRead";
import type { Words } from "../words";
import { PlaceIcon } from "../WorkspaceMenu";

/** How many workspaces it is added to as it is installed, as Slack's page lets one choose. */
export const MOST_AT_INSTALL = 5;

type ListedPlace = Omit<Place, "icon"> & { icon?: string | { image_68?: string; image_default?: boolean } };

/** The organization's workspaces as admin.teams.list answers them: each with
 * its picture at one size, none where it has the default. */
export function orgPlaces(answer: SlackAnswer): Place[] {
  return (list<ListedPlace>(answer, "teams") ?? []).map((one) => ({
    ...one,
    icon: typeof one.icon === "string" ? one.icon : one.icon?.image_default ? undefined : one.icon?.image_68,
  }));
}

/** The organization's workspaces, as its administrators list them; none read
 * while not asked for (on false). */
export function useOrgPlaces(on = true): Read<Place> {
  return useRead<Place>(on ? "org-places" : "", async () => {
    const answer = await callMethod("admin.teams.list");
    return answer.ok ? { items: orgPlaces(answer), next: "" } : { why: answer.error };
  });
}

/** The workspaces chosen, each with a way to take it out again. */
export function ChosenPlaces({ t, places, chosen, onChange }: { t: Words; places: Place[]; chosen: string[]; onChange: (chosen: string[]) => void }) {
  if (chosen.length === 0) return <p className="m-dim">{t("orgNoPlacesYet")}</p>;
  return (
    <ul className="m-org-places">
      {chosen.map((id) => {
        const place = places.find((one) => one.id === id) ?? { id, name: id };
        return (
          <li key={id}>
            <span className="m-place-chip-icon"><PlaceIcon place={place} /></span>
            <span>{place.name}</span>
            <button type="button" className="m-icon-button" aria-label={t("orgPlaceTakeOut", { workspace: place.name })} onClick={() => onChange(chosen.filter((one) => one !== id))}><I.Close size={14} /></button>
          </li>
        );
      })}
    </ul>
  );
}

/** Whether the organization's workspaces are read to choose among. */
export const placesRead = (places: Read<Place>) => places.known && !places.why;

/** Choosing the workspaces it is added to as it is installed, up to five, as
 * Slack's installing page asks: none chosen, it is used nowhere yet. Until
 * the organization's workspaces are read nothing is said of them, and a
 * failed read says why, with trying again — never that there are none. */
export function AddNow({ t, places, chosen, onChange }: { t: Words; places: Read<Place>; chosen: string[]; onChange: (chosen: string[]) => void }) {
  const left = places.items.filter((one) => !chosen.includes(one.id));
  return (
    <>
      <h3>{t("orgAddNow")}</h3>
      <p className="m-dim">{t("orgAddNowHelp", { n: MOST_AT_INSTALL })}</p>
      {chosen.length < MOST_AT_INSTALL && left.length > 0 && <PlacePicker t={t} places={left} place="" placeholder={t("orgFindPlaces")} onPick={(id) => onChange([...chosen, id])} />}
      <ReadEnd t={t} read={places} words={t("workspacesFailed")} />
      {placesRead(places) && (
        <>
          <h4>{t("orgAddedPlaces")}</h4>
          <ChosenPlaces t={t} places={places.items} chosen={chosen} onChange={onChange} />
        </>
      )}
    </>
  );
}

export function OrgInstall(props: { t: Words; app: { id: string; name: string }; org: string; onClose: () => void; onInstalled: (answer: Record<string, unknown>) => void }) {
  const { t, app } = props;
  const places = useOrgPlaces();
  const [chosen, setChosen] = useState<string[]>([]);
  const [going, setGoing] = useState(false);
  const [why, setWhy] = useState("");
  const install = async () => {
    setGoing(true);
    setWhy("");
    const answer = await callMethod("apps.install", { app_id: app.id, is_enterprise_install: "true", ...(chosen.length ? { team_ids: chosen.join(",") } : {}) });
    setGoing(false);
    if (answer.ok) props.onInstalled(answer as Record<string, unknown>);
    else setWhy(answer.error);
  };
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-edit-dialog m-org-install" role="dialog" aria-label={t("appAsks", { app: app.name })} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("appAsks", { app: app.name })}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <h3>{t("appAsksWhere", { app: app.name })}</h3>
        <label className="m-org-where"><input type="radio" checked readOnly /> {t("orgAnOrganization")}</label>
        <div className="m-allow-place">{props.org}</div>
        <AddNow t={t} places={places} chosen={chosen} onChange={setChosen} />
        <p className="m-allow-warn" role="note"><I.Warning size={20} /><span>{t("orgInstallUpdates")}</span></p>
        <p className="m-dim">{t("orgInstallApproves")}</p>
        {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={going || !placesRead(places)} onClick={() => void install()}>{t("appAllow")}</button>
        </div>
      </div>
    </Over>
  );
}
