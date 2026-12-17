// How the reader's workspaces show, as Slack's Grid: the one the sidebar
// keeps to ("" for every workspace shown), and which of them show and in
// what order ("Edit and reorder workspaces"). Kept on this device — a
// reload opens as it was; a workspace the reader is no longer in, or the
// only one, shows all.
import { useCallback, useMemo, useState } from "react";

import type { Place } from "./sidebar";

const VIEW = "messenger.placeView";
const SHOWN = "messenger.placesShown";

function read(key: string): string {
  try {
    return window.localStorage.getItem(key) ?? "";
  } catch {
    return "";
  }
}
function write(key: string, value: string) {
  try {
    if (value) window.localStorage.setItem(key, value);
    else window.localStorage.removeItem(key);
  } catch {
    // A device that keeps nothing opens on every workspace.
  }
}

/** Shows every workspace again from the next time the messenger opens: a
 * workspace just made opens among them, not behind the one kept to. */
export const showAllPlaces = () => write(VIEW, "");

export function usePlaceView(places: Place[]): {
  view: string;
  setView: (place: string) => void;
  // The workspaces shown, in the reader's order; all when they chose none.
  shown: Place[];
  setShown: (ids: string[]) => void;
  // What the frame is given of them.
  frame: { places: Place[]; allPlaces: Place[]; placeView: string; onPlaceView: (place: string) => void; onPlacesShown: (ids: string[]) => void };
} {
  const [kept, setKept] = useState(() => read(VIEW));
  const [order, setOrder] = useState(() => read(SHOWN));
  const setView = useCallback((place: string) => (setKept(place), write(VIEW, place)), []);
  const setShown = useCallback((ids: string[]) => {
    const value = ids.join(",");
    setOrder(value);
    write(SHOWN, value);
  }, []);
  const shown = useMemo(() => {
    const ids = order ? order.split(",") : [];
    const picked = ids.map((id) => places.find((one) => one.id === id)).filter((one): one is Place => Boolean(one));
    return picked.length > 0 ? picked : places;
  }, [order, places]);
  const view = shown.length > 1 && shown.some((one) => one.id === kept) ? kept : "";
  return { view, setView, shown, setShown, frame: { places: shown, allPlaces: places, placeView: view, onPlaceView: setView, onPlacesShown: setShown } };
}

/** What the messenger is called at its top — the switcher's mark, the head
 * of the sidebar, the search box, the tab's title — as Slack names it: the
 * organization (the server's name, else the alias it was made with) once the
 * reader is in more than one of its workspaces, as a Grid shows itself;
 * else the one workspace, as a workspace on its own shows itself. */
export function orgShown(workspace: string, org: string | undefined, places: number): string {
  return places > 1 ? org || workspace : workspace;
}

/** orgShown for the frame, by the workspaces it was given (all of them, else those shown). */
export const orgOf = (frame: { workspace: string; org?: string; places?: Place[]; allPlaces?: Place[] }) =>
  orgShown(frame.workspace, frame.org, (frame.allPlaces ?? frame.places ?? []).length);
