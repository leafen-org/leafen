// Installed apps' files in the drive (the server's v3/place.go): each app that
// keeps some has a place of its own, whose files belong to the app. A person
// sees there what the app gave them, reads it, downloads it and copies it to
// their own drive; whatever else is done with it is done in the app, whoever
// they are. Here is which places the person sees something in, whether an item
// is in one, and what the screens say and do of it for that: its menus keep
// their lines in their places, dimmed, and a press on one, or its keys, says
// where it is done.
import { useSyncExternalStore } from "react";
import { appPlacesRoutes, type AppPlace, type AppPlaceList } from "../appPlacesWire.generated";
import { call } from "../api";
import type { DriveFile } from "../driveTypes";
import { t } from "../i18n";
import type { DriveLine, LinedItem } from "../menuOrder";

export type { AppPlace };

let places: AppPlace[] | null = null;
const listeners = new Set<() => void>();
const shown = (next: AppPlace[]) => {
  if (JSON.stringify(next) === JSON.stringify(places)) return;
  places = next;
  listeners.forEach((listener) => listener());
};
const follow = (listener: () => void) => (listeners.add(listener), () => void listeners.delete(listener));

/** Reads the places anew; a server that has none, or doesn't answer, leaves those known. */
export function readAppPlaces(): Promise<void> {
  return call<AppPlaceList>(appPlacesRoutes.list.path).then((answer) => shown(answer.places ?? []), () => shown(places ?? []));
}

let reading: Promise<void> | null = null;
/** Waits for the places to be known, where what is shown turns on whether it is in one. */
export const placesKnown = (): Promise<void> => (places ? Promise.resolve() : (reading ??= readAppPlaces()));

/** The places the person sees something in, null until they are read. */
export const useAppPlaces = (): AppPlace[] | null => useSyncExternalStore(follow, () => places);

/** The place an item is in, undefined for any other item. */
export const appPlaceOf = (file: Pick<DriveFile, "driveId">): AppPlace | undefined => (file.driveId ? places?.find((place) => place.id === file.driveId) : undefined);
/** The place among some items' that is an app's. */
export const heldByApp = (files: readonly Pick<DriveFile, "driveId">[]): AppPlace | undefined => files.map(appPlaceOf).find(Boolean);

/** That an app manages an item, and where it is changed. */
export const appManages = (place: AppPlace): string => t(place.path ? "apps.files.manages" : "apps.files.managesGone", { app: place.name });

/** The lines of a menu that are as any item's on an app's file: what only reads it, or copies it away. */
const reads = new Set<DriveLine>(["open-with", "download", "copy", "info", "print"]);

/** Those of a menu's lines that read it: a menu that leaves out what may not be done has them alone. */
export const readingLines = (lined: readonly LinedItem[]): LinedItem[] => lined.filter((each) => each && reads.has(each[0]));

/** A menu's lines for an app's items: what isn't theirs to do is dimmed, and says why as it is pressed. */
export function appLines(lined: readonly LinedItem[], say: () => void): LinedItem[] {
  return lined.map((each): LinedItem => {
    if (!each) return each;
    const [line, item] = each;
    if (reads.has(line) || item === "separator" || "swatches" in item) return each;
    return [line, { label: item.label, icon: item.icon, shortcut: item.shortcut, dimmed: true, onSelect: say }];
  });
}
