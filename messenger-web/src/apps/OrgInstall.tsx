// The workspaces an app installed over the whole organization is added to as it
// is: up to five now, or none — then it is used nowhere until an administrator
// adds it to some.
import { callMethod, list, type SlackAnswer } from "../api";
import { PlacePicker } from "../PlacePicker";
import * as I from "../icons";
import { ReadEnd } from "../ReadEnd";
import type { Place } from "../sidebar";
import { useRead, type Read } from "../useRead";
import type { Words } from "../words";
import { PlaceIcon } from "../WorkspaceMenu";

/** How many workspaces it is added to as it is installed. */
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

/** Choosing the workspaces it is added to as it is installed, up to five: none chosen, it is used
 * nowhere yet. Until the organization's workspaces are read nothing is said of them, and a failed
 * read says why, with trying again — never that there are none. */
export function AddNow({ t, places, chosen, onChange }: { t: Words; places: Read<Place>; chosen: string[]; onChange: (chosen: string[]) => void }) {
  const left = places.items.filter((one) => !chosen.includes(one.id));
  return (
    <>
      <h3>{t("orgAddNow")}</h3>
      <p className="m-dim">{t("orgAddNowHelp", { n: MOST_AT_INSTALL, count: MOST_AT_INSTALL })}</p>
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
