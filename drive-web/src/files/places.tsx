// Where a search looks, as the original's window and chip list it: all, My
// Drive, what is shared with the person, what the organization sees, or a
// folder picked from a dialog.
import { useEffect, useState } from "react";
import { api } from "../api";
import { FolderPicker } from "../dialogs/FolderPicker";
import { t } from "../i18n";
import { Icon, type IconName } from "../icons";
import type { MenuItem } from "../Menu";
import { useDrive } from "../state";
import type { Place, Search } from "./searchQuery";

const icons: Record<"mine" | "shared" | "organization", IconName> = { mine: "drive", shared: "people", organization: "building" };

/** What the whole organization sees, by the name its administrators gave it, as the original names it. */
function useOrganizationPlace(): string {
  const name = useDrive().about.leafenOrganization?.name;
  return name ? t("place.organizationOf", { name }) : t("place.organization");
}

/** A place's name; a folder's is asked of the drive. */
export function usePlaceName(place: Place | undefined): string {
  const [named, setNamed] = useState<{ id: string; name: string } | null>(null);
  const id = typeof place === "object" ? place.id : undefined;
  const organization = useOrganizationPlace();
  useEffect(() => {
    if (!id) return;
    let live = true;
    api.get(id).then((folder) => live && setNamed({ id, name: folder.name }), () => undefined);
    return () => {
      live = false;
    };
  }, [id]);
  if (id) return named?.id === id ? named.name : t("place.folder");
  if (place === "organization") return organization;
  return t(place === "mine" ? "nav.myDrive" : place === "shared" ? "nav.sharedWithMe" : "place.all");
}

/**
 * The places to choose from; picking a folder opens its dialog and answers when one is picked. What the organization sees
 * isn't offered to a guest, outside it, as the original doesn't offer it to an account of no organization.
 */
export function usePlaceMenu(picked: Place | undefined, onPick: (place: Place | undefined) => void): MenuItem[] {
  const { about, openDialog } = useDrive();
  const organization = useOrganizationPlace();
  const guest = about.leafenOrganization?.outside === true;
  const row = (place: "mine" | "shared" | "organization", label: string): MenuItem => ({ label, icon: icons[place], checked: picked === place, onSelect: () => onPick(place) });
  return [
    { label: t("place.all"), checked: picked === undefined, onSelect: () => onPick(undefined) },
    row("mine", t("nav.myDrive")),
    row("shared", t("nav.sharedWithMe")),
    ...(guest ? [] : [row("organization", organization)]),
    {
      label: t("place.more"),
      icon: "move",
      onSelect: () =>
        // The folder dialog closes itself once a folder is picked: what is opened for the answer comes after.
        openDialog(<FolderPicker title={t("place.pick")} action={t("place.choose")} exclude={[]} onPick={async (folder) => void window.setTimeout(() => onPick({ id: folder.id }))} />),
    },
  ];
}

/** The shared drives' names, asked once each. */
function useDriveNames(ids: string[]): Map<string, string> {
  const [names, setNames] = useState(new Map<string, string>());
  const key = ids.join(",");
  useEffect(() => {
    let live = true;
    for (const id of key ? key.split(",") : []) {
      if (names.has(id)) continue;
      api.drive(id).then((drive) => live && setNames((now) => new Map(now).set(id, drive.name)), () => undefined);
    }
    return () => {
      live = false;
    };
    // Asked again only for drives newly found: the names already here are kept.
  }, [key]);
  return names;
}

/**
 * The search chip's places, as the original's chip lists them: all of the
 * drive, the shared drives what was found is in, My Drive, what is shared
 * with the person, the starred and the trashed — the chip named by the one
 * chosen.
 */
export function useChipPlaces(search: Search, found: string[], onChange: (patch: Partial<Search>) => void): { chosen?: string; items: MenuItem[] } {
  const name = usePlaceName(search.place);
  const drives = useDriveNames(found);
  const none: Partial<Search> = { place: undefined, starred: undefined, trashed: undefined };
  const plain = !search.starred && !search.trashed;
  // Each place's mark 24 across, as the original's chip menu draws them.
  const row = (label: string, icon: IconName, checked: boolean, patch: Partial<Search>): MenuItem => ({
    label, icon: <Icon name={icon} size={24} />, checked, onSelect: () => onChange({ ...none, ...patch }),
  });
  const items: MenuItem[] = [
    { label: t("place.everywhere"), checked: !search.place && plain, onSelect: () => onChange(none) },
    ...found.filter((id) => drives.has(id)).map((id) => row(drives.get(id) ?? "", "sharedDrive", plain && typeof search.place === "object" && search.place.id === id, { place: { id } })),
    row(t("nav.myDrive"), "drive", plain && search.place === "mine", { place: "mine" }),
    row(t("nav.sharedWithMe"), "people", plain && search.place === "shared", { place: "shared" }),
    row(t("nav.starred"), "star", Boolean(search.starred), { starred: true }),
    row(t("place.trashed"), "trash", Boolean(search.trashed), { trashed: true }),
  ];
  return { chosen: search.starred ? t("nav.starred") : search.trashed ? t("place.trashed") : search.place ? name : undefined, items };
}
