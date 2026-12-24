// The details pane's activity: what people did to an item, or to what a
// folder holds, newest first— under the day it was done, what one person did
// alike in a row told once with its items under the folder they are in, and who
// it was shared with.
import { Fragment } from "react";
import { api, type Activity, type ActivityItem, type ActivityPermission } from "../api";
import { formatDay, formatTime, initials } from "../format";
import { language, t, type MessageKey } from "../i18n";
import { Icon, type IconName } from "../icons";
import { useOrganization } from "../share/GeneralAccess";
import { roleName } from "../share/roles";
import { guideUrl } from "../shell/guide";
import { useDrive } from "../state";
import { ActivityChip, driveRoot, useChipPresses } from "./ActivityChip";
import { ListEnd, usePages } from "./pages";

type Person = { name: string; role: string; gone: boolean };

/** A shared drive's setting as a change of it left it. */
type SettingChange = { feature: string; newRestriction: string; leafenWho?: string };
type Note = { icon: IconName; said: string };
/** What a setting became, said under the change: whether content managers share folders it doesn't say. */
function settingSaid({ feature, newRestriction, leafenWho }: SettingChange): Note | null {
  const off = newRestriction === "FULLY_RESTRICTED";
  if (feature === "SHARING_OUTSIDE_DOMAIN") return { icon: off ? "noEntry" : "building", said: t(off ? "activity.drive.outsideOff" : "activity.drive.outsideOn") };
  if (feature === "DIRECT_SHARING") return { icon: off ? "noEntry" : "share", said: t(off ? "activity.drive.nonMembersOff" : "activity.drive.nonMembersOn") };
  if (feature !== "ITEM_DUPLICATION") return null;
  if (leafenWho === "managers") return { icon: "noEntry", said: t("activity.drive.copyManagers") };
  return { icon: "checkCircle", said: t(leafenWho === "writers" ? "activity.drive.copyWriters" : "activity.drive.copyEveryone") };
}

/** One line of the history: what one person did to some items. */
type Told = {
  key: MessageKey; who: string; mine: boolean; name: string; first: string; last: string; folder?: ActivityItem; items: ActivityItem[]; people: Person[];
  /** How an approval ended by it. */
  ended?: "approved" | "declined";
  /** What settings became, a line each. */
  notes?: Note[];
  /** A drive's name before it was renamed, struck through under it. */
  was?: string;
  /** How many its words count, where they count people rather than items. */
  count?: number;
  /** How many items it was done to, where not all are named; `more`: and more than were counted. */
  total?: number;
  more?: boolean;
  /** Told by the drive, not by a person: a folder's sharing changed, told on the item in it; where an item went as it was given to another. */
  byDrive?: boolean;
  /** Where the guide says why the drive did it. */
  guide?: string;
};

/** How long after something was made sharing it is still told with that. */
const MADE_SHARED_MS = 60_000;

/** How long after one action another like it is still told with it. */
const TOGETHER_MS = 10 * 60_000;

const roles: Record<string, string> = { OWNER: "owner", ORGANIZER: "organizer", FILE_ORGANIZER: "fileOrganizer", EDITOR: "writer", COMMENTER: "commenter", VIEWER: "reader" };

// The organization is told by the name its administrators gave it, as the share window tells it.
function person(permission: ActivityPermission, gone: boolean, organization: string): Person {
  const name = permission.anyone ? t("share.anyone") : permission.domain ? organization : (permission.group?.title ?? permission.user?.displayName ?? permission.user?.emailAddress ?? "");
  return { name, role: roleName(roles[permission.role] ?? "reader"), gone };
}

/** Whom a permission is for, to tell one from another. */
const whose = ({ anyone, domain, group, user }: ActivityPermission) =>
  anyone ? "anyone" : domain ? "domain" : (group?.name ?? user?.knownUser?.personName ?? user?.emailAddress ?? "");

function told(activity: Activity, organization: string): Told {
  const [kind, raw] = Object.entries(activity.primaryActionDetail)[0] ?? ["edit", {}];
  const detail = raw as Record<string, unknown> & {
    type?: string; upload?: unknown; locked?: boolean; event?: string; completed?: boolean; oldTitle?: string; newTitle?: string;
    addedParents?: { driveItem: ActivityItem }[]; removedParents?: { driveItem: ActivityItem }[]; addedPermissions?: ActivityPermission[]; removedPermissions?: ActivityPermission[];
    changes?: { types: string[] }[]; leafenInherited?: ActivityItem; leafenItems?: number; leafenMore?: boolean;
  };
  const actor = activity.actors[0]?.user?.knownUser;
  const item = activity.targets[0]?.driveItem ?? activity.targets[0]?.fileComment?.parent;
  const line: Told = {
    key: "activity.edit", who: actor?.personName ?? "", mine: actor?.isCurrentUser === true, name: actor?.displayName ?? "",
    first: activity.timestamp, last: activity.timestamp, folder: undefined, items: item ? [item] : [], people: [],
  };
  // What was done to a shared drive itself is told of the drive, whose it is.
  if (driveRoot(item)) {
    if (kind === "create") return { ...line, key: "activity.driveCreated" };
    if (kind === "rename") return { ...line, key: "activity.driveRenamed", was: detail.oldTitle };
    if (kind === "permissionChange" && !detail.leafenInherited) {
      const added = (detail.addedPermissions ?? []).map((given) => person(given, false, organization));
      const removed = (detail.removedPermissions ?? []).map((taken) => person(taken, true, organization));
      if (added.length && !removed.length) return { ...line, key: "activity.driveMembersAdded", people: added, count: added.length };
      if (removed.length && !added.length) return { ...line, key: "activity.driveMembersRemoved", people: removed, count: removed.length };
      return { ...line, key: "activity.driveMemberChanged", people: added };
    }
  }
  switch (kind) {
    case "create":
      // Made in a folder the person sees, it is told as made there.
      return { ...line, key: detail.upload ? "activity.upload" : item?.leafenParent ? "activity.createIn" : "activity.create", folder: item?.leafenParent };
    case "rename":
      return { ...line, key: "activity.rename", was: detail.oldTitle };
    case "move": {
      // A folder the person can't open isn't named: who sees only where it was is told it was taken out of there.
      const to = detail.addedParents?.[0]?.driveItem;
      const from = detail.removedParents?.[0]?.driveItem;
      if (activity.actors[0]?.system) return { ...line, byDrive: true, guide: "sharing", key: to || !from ? "activity.autoAdded" : "activity.autoRemoved", folder: to ?? from };
      return { ...line, key: to ? "activity.move" : from ? "activity.takenOut" : "activity.moved", folder: to ?? from };
    }
    case "delete":
      return { ...line, key: detail.type === "TRASH" ? "activity.trash" : "activity.deleteForever" };
    case "restore":
      return { ...line, key: "activity.restore" };
    case "comment":
      return { ...line, key: "activity.comment" };
    case "appliedLabelChange": {
      const did = detail.changes?.[0]?.types ?? [];
      return { ...line, key: did.includes("LABEL_REMOVED") ? "activity.labelRemoved" : did.includes("LABEL_ADDED") ? "activity.labelAdded" : "activity.labelChanged" };
    }
    case "leafenLock":
      return { ...line, key: detail.locked ? "activity.lock" : "activity.unlock" };
    case "settingsChange":
      return { ...line, key: "activity.settings", notes: ((detail.restrictionChanges ?? []) as SettingChange[]).flatMap((change) => settingSaid(change) ?? []) };
    case "leafenApproval": {
      // Another's approval is told apart from one's own.
      const key = detail.event === "APPROVE" && !line.mine ? "activity.approval.approvedBy" : (`activity.approval.${detail.event}` as MessageKey);
      return { ...line, key, ended: detail.event === "DECLINE" ? "declined" : detail.completed ? "approved" : undefined };
    }
    case "leafenSignature":
      return { ...line, key: `activity.signature.${detail.event}` as MessageKey };
    case "permissionChange": {
      // One whose role changed is told by the new one alone.
      const kept = new Set((detail.addedPermissions ?? []).map(whose));
      const people = [
        ...(detail.addedPermissions ?? []).map((given) => person(given, false, organization)),
        ...(detail.removedPermissions ?? []).filter((taken) => !kept.has(whose(taken))).map((taken) => person(taken, true, organization)),
      ];
      const added = detail.addedPermissions?.length ?? 0;
      const removed = detail.removedPermissions?.length ?? 0;
      if (detail.leafenInherited) {
        const items = activity.targets.flatMap((target) => target.driveItem ?? []);
        return { ...line, byDrive: true, items, total: detail.leafenItems, more: detail.leafenMore, people, key: added && !removed ? "activity.inheritedShare" : removed && !added ? "activity.inheritedUnshare" : "activity.inheritedPermission" };
      }
      return { ...line, key: added && !removed ? "activity.share" : removed && !added ? "activity.unshare" : "activity.permission", people };
    }
  }
  return line;
}

const peopleOf = (line: Told) => line.people.map((one) => `${one.name} ${one.role} ${one.gone}`).join();

/** The lines of a history: actions alike, by one person, in one place and soon after each other, told once. */
function lines(activities: Activity[], organization: string): Told[] {
  const all: Told[] = [];
  for (const activity of activities) {
    const next = told(activity, organization);
    const before = all[all.length - 1];
    // What was shared as it was made is one thing done.
    if (before?.key === "activity.share" && (next.key === "activity.create" || next.key === "activity.createIn") && before.who === next.who && before.items.length === 1 &&
      before.items[0].name === next.items[0]?.name && new Date(before.last).getTime() - new Date(next.first).getTime() < MADE_SHARED_MS) {
      Object.assign(before, { key: "activity.createShared", folder: next.folder, last: next.last });
      continue;
    }
    const alike =
      before && before.key === next.key && before.who === next.who && before.ended === next.ended && before.folder?.name === next.folder?.name && peopleOf(before) === peopleOf(next) &&
      !next.notes && !before.notes && !next.was && !before.was && !next.count && !before.count &&
      new Date(before.last).getTime() - new Date(next.first).getTime() < TOGETHER_MS;
    if (!before || !alike) {
      all.push(next);
      continue;
    }
    before.last = next.last;
    if (before.total !== undefined && next.total !== undefined) before.total += next.total;
    before.more ||= next.more;
    for (const item of next.items) if (!before.items.some((known) => known.name === item.name)) before.items.push(item);
  }
  return all;
}

/** What the reader did is told to them, in a line of its own ("You created …"): a verb may change with who it is. */
const mineKey = (key: MessageKey) => key.replace(/^activity\./u, "activity.mine.") as MessageKey;

/** How many of a line's items show before the rest are counted. */
const ITEMS_SHOWN = 5;

/** With `only`, the history of one kind of action. */
export function ActivityTab({ id, folder, version, only }: { id: string; folder: boolean; version?: string; only?: "permissionChange" }) {
  const { fail } = useDrive();
  const organization = useOrganization();
  const presses = useChipPresses();
  const { items, more } = usePages(
    (token) => api.activity(id, folder, token, only).then((answer) => ({ items: answer.activities ?? [], next: answer.nextPageToken })),
    id, version, fail,
  );
  if (items === null) return <p className="muted pad">{t("app.loading")}</p>;
  if (!items.length) return <p className="muted pad">{t("activity.empty")}</p>;
  const all = lines(items, organization);
  // A history of sharing alone, over the file's own page, only names it.
  const chip = (item: ActivityItem, findable: boolean) => <ActivityChip item={item} presses={only ? null : presses} findable={findable} />;
  return (
    <div className="activity-list">
      {all.map((line, index) => {
        const day = formatDay(line.first);
        const { folder: place } = line;
        return (
          <Fragment key={`${line.first}${index}`}>
            {(index === 0 || formatDay(all[index - 1].first) !== day) && <h3 className="activity-day">{day}</h3>}
            <div className="activity-row">
              {line.byDrive ? (
                <span className="avatar activity-drive" aria-hidden><img src="/service-icons/drive-48.png" alt="" /></span>
              ) : (
                <span className="avatar">{initials(line.name || "?")}</span>
              )}
              <div className="activity-said">
                <span>{t(line.mine && !line.byDrive ? mineKey(line.key) : line.key, { who: t("activity.someone", { name: line.name }), count: line.count ?? line.total ?? line.items.length })}</span>
                <span className="activity-when">{`${formatTime(line.first)} ${new Date(line.first).toLocaleDateString(language(), { month: "short", day: "numeric" })}`}</span>
                {line.ended && <span className={`activity-ended ${line.ended}`}>{t(line.ended === "approved" ? "activity.approval.completed" : "activity.approval.declined")}</span>}
                {place && chip(place, false)}
                {line.items.slice(0, ITEMS_SHOWN).map((item) => (
                  <span key={item.name} className={place ? "activity-inside" : "activity-alone"}>{chip(item, line.key !== "activity.deleteForever")}</span>
                ))}
                {(line.total ?? line.items.length) > ITEMS_SHOWN && (
                  <span className="muted">{t(line.more ? "activity.moreAtLeast" : "activity.more", { count: (line.total ?? line.items.length) - ITEMS_SHOWN })}</span>
                )}
                {line.guide && <a className="activity-guide" href={guideUrl(line.guide)} target="_blank" rel="noreferrer">{t("activity.guide")}</a>}
                {line.was && <span className="activity-was">{line.was}</span>}
                {line.notes?.map((note) => (
                  <span key={note.said} className="activity-note">
                    <Icon name={note.icon} size={18} /> <span>{note.said}</span>
                  </span>
                ))}
                {line.people.map((one) => (
                  <span key={`${one.name}${one.role}${one.gone}`} className="activity-person">
                    <span className="avatar small">{initials(one.name || "?")}</span>
                    <span className={one.gone ? "gone" : undefined}>
                      <span>{one.name}</span>
                      {!one.gone && <span className="muted">{one.role}</span>}
                    </span>
                  </span>
                ))}
              </div>
            </div>
          </Fragment>
        );
      })}
      <ListEnd more={more} />
    </div>
  );
}
