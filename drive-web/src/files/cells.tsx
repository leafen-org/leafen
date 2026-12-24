// What the cells of a list's rows hold, by their column: whose an item is, when
// it was changed and — where there is room — by whom, its size, its place.
import type { ReactNode } from "react";
import { SHORTCUT, type DriveFile, type DriveUser, type SharedDrive } from "../api";
import { DriveFace } from "../drives/DriveFace";
import { formatSize, formatWhen, initials, ownerName } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import type { Column } from "./columns";
import { recency } from "./dateGroups";
import { knownFolders } from "./shown";

/** What an item is in, as its location's icon says: My Drive or a shared drive itself, nothing the person sees, or a folder. */
export type Place = "drive" | "sharedDrive" | "people" | "folder";
export const placeOf = (file: DriveFile, rootId: string): Place => {
  const parent = file.parents?.[0];
  return parent === rootId ? "drive" : !parent ? "people" : parent === file.driveId ? "sharedDrive" : "folder";
};

/** What a list tells of an item beside what the item says itself; `more`: a wide list has room to say more beside a date. */
export type Told = { owner?: string; face?: SharedDrive; more?: boolean; reason?: string; location?: string; place?: Place };

/** What an item's place does: pointed at, left, and pressed, which goes there. */
export type PlaceUse = { placePoint: (file: DriveFile, place: HTMLElement) => void; placeLeave: () => void; placeGo: (file: DriveFile) => void };

export function cell(column: Column, file: DriveFile, told: Told, use: PlaceUse): ReactNode {
  // A shortcut has no owner, date or size to show of its own — in the trash not even when it went in.
  if (file.mimeType === SHORTCUT && (column === "owner" || column === "modified" || column === "size" || column === "trashed")) return "";
  switch (column) {
    case "owner":
      if (told.owner === "") return t("size.none");
      if (told.owner === undefined) return <PersonCell person={file.owners?.[0]} name={ownerName(file)} />;
      return <>{told.face ? <DriveFace drive={told.face} size={24} round /> : <Icon name="sharedDrive" size={18} />} <span className="file-name">{told.owner}</span></>;
    case "modified": {
      const when = formatWhen(file.modifiedTime);
      const whole = file.lastModifyingUser && `${when} ${nameOf(file.lastModifyingUser)}`;
      return <span className="file-name" data-tip={whole}>{told.more && whole ? whole : when}</span>;
    }
    case "changed":
      return file.modifiedByMeTime ? formatWhen(file.modifiedByMeTime) : t("size.none");
    case "size":
      // An empty file has none to say, as a folder.
      if (!Number(file.size)) return t("size.none");
      return <span data-tip={t("tip.size", { size: formatSize(file.size), used: formatSize(file.quotaBytesUsed ?? file.size) })}>{formatSize(file.size)}</span>;
    case "sharedBy":
      return <PersonCell person={file.sharingUser ?? file.owners?.[0]} name={nameOf(file.sharingUser ?? file.owners?.[0])} />;
    case "sharedDate":
      return formatWhen(file.sharedWithMeTime);
    case "opened":
      return file.viewedByMeTime ? formatWhen(file.viewedByMeTime) : t("size.none");
    case "reason":
      return told.reason ?? "";
    case "location":
    case "origin":
      return told.location ? <PlaceButton file={file} name={told.location} place={told.place} use={use} /> : "";
    case "trashed":
      return formatWhen(file.trashedTime);
    case "used":
      return Number(file.quotaBytesUsed ?? file.size) ? formatSize(file.quotaBytesUsed ?? file.size) : "";
    case "activity":
      return "";
    case "recency": {
      const when = recency(file);
      if (!when) return t("size.none");
      const time = formatWhen(when);
      return told.more ? <span className="file-name">{t(whyRecent(file, when), { time })}</span> : time;
    }
  }
}

/** Where an item is, a button that goes there: a folder shows the way to it while pointed at (PathFlyout.tsx), any other place its name. */
function PlaceButton({ file, name, place = "folder", use }: { file: DriveFile; name: string; place?: Place; use: PlaceUse }) {
  const folder = place === "folder" ? knownFolders.get(file.parents?.[0] ?? "") : undefined;
  return (
    <button type="button" className="place-button" tabIndex={-1} data-tip={place === "folder" ? undefined : name} data-tip-place="above"
      onMouseEnter={(event) => place === "folder" && use.placePoint(file, event.currentTarget)} onMouseLeave={use.placeLeave}
      onClick={(event) => (event.stopPropagation(), use.placeGo(file))} onDoubleClick={(event) => event.stopPropagation()}>
      {place === "folder" ? <KindIcon kind="folder" size={18} color={folder?.folderColorRgb} shared={folder?.shared} /> : <Icon name={place} size={18} />}
      <span className="file-name">{name}</span>
    </button>
  );
}

/** What the person did with an item then: opened it, changed it, or made it — put in the drive, the view its making counts as theirs, or made there. */
function whyRecent(file: DriveFile, when: string) {
  if (when === file.createdTime) return file.viewedByMeTime === when ? "recent.uploaded" : "recent.created";
  return when === file.modifiedByMeTime ? "recent.modified" : "recent.opened";
}

/** A person by their round picture and their name, as the lists show one. */
export function PersonCell({ person, name }: { person?: DriveUser; name: string }) {
  if (!person) return null;
  return (
    <>
      <span className="avatar" aria-hidden>{initials(person.displayName || person.emailAddress)}</span>
      <span className="file-name" data-tip={name}>{name}</span>
    </>
  );
}

const nameOf = (person?: DriveUser) => (person?.me ? t("owner.me") : person?.displayName || person?.emailAddress || "");
