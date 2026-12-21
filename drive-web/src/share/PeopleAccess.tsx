// Who has access, a row each with their role to change: the changes wait in
// the window until they are saved. A folder whose access is limited shows
// beside them those its limit keeps out, to let one in again. Someone invited
// at an address whom no mail reached has their invitation's link on their
// row, to hand on (serverReach.tsx).
import { useRef, useState } from "react";
import { copyText } from "@leafen/shared-web/copyText";
import { api, type DriveFile, type DriveUser, type Permission } from "../api";
import { eachItem, told } from "../files/each";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";
import { ExpiryButton, inThirtyDays, writtenEnd } from "./Expiry";
import { Face, nameOf, PickButton, type Pick } from "./parts";
import { roleName, roleRank, roles } from "./roles";
import type { Ask } from "./ShareDialog";
import { UnmailedInvitation, useInvitationMail } from "./serverReach";
import { fromAbove, isFolder, isOwn, leastRole, roleOf, type Change, type Holder } from "./sharing";
import { sharingApi } from "./sharingApi";

type Props = {
  files: DriveFile[]; holders: Holder[] | null; /** Those a limited folder's limit keeps out; null for any other item. */ keptOut: Permission[] | null;
  changes: Map<string, Change>; onChanges?: (changes: Map<string, Change>) => void; onAsk?: (ask: Ask) => void; onLetter?: () => void;
  me: DriveUser; /** Only to see, as to an editor who may not share. */ shown?: boolean;
};

export function PeopleAccess({ files, holders, keptOut, changes, onChanges, onAsk, onLetter, me, shown = false }: Props) {
  const { notify, fail } = useDrive();
  const [tab, setTab] = useState<"in" | "out">("in");
  const single = files.length === 1 ? files[0] : null;
  const mail = useInvitationMail();
  // Each row's pencil by whose row it is: the role menu opens its calendar from there.
  const pencils = useRef(new Map<string, HTMLButtonElement>());
  const inDrive = files.every((file) => file.driveId);
  const others = (holders ?? []).filter((holder) => [...holder.perms.values()].every((perm) => perm.role !== "owner"));
  const change = (key: string, next: Change | null, from: { role?: string; expires?: string } = {}) => {
    const all = new Map(changes);
    // Put back as it was, nothing is left to save.
    const same = next && !next.gone && (next.role === undefined || next.role === from.role) && (next.expires === undefined || next.expires === (from.expires ?? ""));
    if (!next || same) all.delete(key);
    else all.set(key, next);
    onChanges?.(all);
  };
  const copyEmails = () => {
    const addresses = (holders ?? []).flatMap((holder) => [...holder.perms.values()][0].emailAddress || []);
    void copyText(addresses.join(", ")).then((copied) => copied && notify(t("toast.emailsCopied")));
  };

  const row = (holder: Holder) => {
    const perms = [...holder.perms.values()];
    const perm = perms[0];
    const waiting = changes.get(holder.key);
    const held = roleOf(holder, files);
    const role = waiting?.role ?? held;
    const mine = perm.id === me.permissionId;
    const owner = perms.some((each) => each.role === "owner");
    // Taken off and not yet saved, as the original's: no role is theirs, and the end of their access is gone with it, so giving a role back gives none.
    const gone = waiting?.gone === true;
    // Over several items, the end they have on every one of them.
    const ends = files.every((file) => holder.perms.get(file.id)?.expirationTime === perm.expirationTime) ? perm.expirationTime : undefined;
    const expires = gone ? "" : (waiting?.expires ?? ends ?? "");
    const least = Math.max(...perms.map(leastRole));
    const before = { role: held ?? undefined, expires: ends ?? "" };
    // As the original's: a folder's end only for a viewer, whom adding one makes of an editor; on an item, one whose role comes from above is given the next role up with it.
    const above = !perms.some(isOwn);
    const upTo = roles.find((name) => roleRank(name) > least);
    const folders = files.some(isFolder);
    const expiryHint = folders ? t("share.expiryViewers") : above ? t("share.expiryHigher") : undefined;
    // On a folder an end goes with the viewer's role alone, as the original's: given another role, or a role back once taken off, they have none.
    const without = (name: string) => (gone || (folders && name !== "reader") ? { expires: single || ends ? "" : undefined } : {});
    const picks: Pick[] = [
      ...(role === null && !gone ? ([{ label: t("share.mixedRoles"), choice: true, checked: true, disabled: true }] as Pick[]) : []),
      ...roles.map((name): Pick => ({
        label: roleName(name, inDrive), hint: name === "writer" && files.some(isFolder) ? t("share.role.writerFolder") : undefined, choice: true, checked: !gone && role === name,
        disabled: roleRank(name) < least, onPick: () => change(holder.key, { ...waiting, gone: undefined, role: name, ...without(name) }, before),
      })),
      "separator",
    ];
    // One whose access from above is already the highest has none here to end, nor one on a folder in it, as the original leaves the line out.
    if (!expires && (single ? !above || (!isFolder(single) && upTo !== undefined) : perms.every(isOwn))) {
      picks.push({
        label: t("share.addExpiration"), hint: expiryHint,
        onPick: () => change(holder.key, { ...waiting, gone: undefined, ...(folders ? { role: "reader" } : above && upTo ? { role: upTo } : {}), expires: inThirtyDays() }, before),
      });
    }
    // Where access already ends, the line is to change when, as the original's: the calendar the row's pencil opens.
    if (expires) picks.push({ label: t("share.editExpiration"), hint: folders ? expiryHint : undefined, onPick: () => pencils.current.get(holder.key)?.click() });
    if (files.every((file) => file.ownedByMe && holder.perms.has(file.id)) && perm.type === "user" && !perm.pendingInvite) {
      picks.push({
        // Not while a change of theirs waits to be saved.
        label: t("share.transfer"), disabled: waiting !== undefined,
        onPick: () => onAsk?.({ title: t("share.transferTitle"), body: t("share.transferBody"), yes: t("share.yes"), run: async () => {
          const { done, failed } = await eachItem(files, (file) => api.changePermission(file.id, perm.id, { role: "owner" }, { transferOwnership: true, leafenLeaveShortcut: true }));
          if (!done.length) throw failed[0].error;
          return told(t("share.ownerUpdated"), failed);
        } }),
      });
    }
    if (single && perm.pendingInvite) {
      picks.push({
        label: t("share.copyInvitation"),
        onPick: () => void sharingApi.invitationLink(single.id, perm.id).then(async (link) => void ((await copyText(link)) && notify(t("toast.linkCopied"))), fail),
      });
    }
    // Access that comes from a folder above ends from one item at a time, as the original's, which asks with the folder named.
    picks.push({
      // A folder the person doesn't see isn't named, nor theirs to end it on.
      label: t("share.remove"), disabled: !perms.some(isOwn) && (!single || !fromAbove(perm) || perms.some((one) => one.leafenOwnsFolder)),
      onPick: () => {
        if (perms.some(isOwn)) return change(holder.key, { gone: true });
        const folder = fromAbove(perm);
        if (!folder || !single) return;
        void api.get(folder).then(
          (parent) => onAsk?.({
            title: t("share.removeParentTitle"), body: "", yes: t("share.removeParent"), run: () => api.unshare(folder, perm.id),
            tree: { folder: parent, item: single, role: roleName(held ?? "reader", inDrive), who: holder.under || holder.name },
          }),
          fail,
        );
      },
    });
    return (
      <div key={holder.key} className={`share-row${gone ? " gone" : ""}`}>
        <Face name={holder.name} group={holder.type === "group"} unknown={perm.pendingInvite} />
        <span className="share-names">
          <span className="share-name">{mine ? t("share.you", { name: holder.name }) : holder.name}</span>
          {perm.pendingInvite && single && !shown && mail && mail !== "sent" ? <UnmailedInvitation itemId={single.id} permissionId={perm.id} mail={mail} /> : (
            <span className="share-under">{perm.pendingInvite ? t("share.waitsFor", { address: holder.under }) : holder.under}</span>
          )}
          {expires && !shown && (
            <span className="share-expires">
              {t("share.expires", { date: writtenEnd(expires) })}
              <ExpiryButton
                value={expires} onPick={(when) => change(holder.key, { ...waiting, expires: when }, before)}
                held={(button) => void (button ? pencils.current.set(holder.key, button) : pencils.current.delete(holder.key))}
              />
            </span>
          )}
        </span>
        {owner || shown ? (
          <span className="share-owner">{owner ? t("share.owner") : roleName(held ?? "reader", inDrive)}</span>
        ) : (
          <PickButton label={gone ? t("share.removed") : role === null ? t("share.mixedRoles") : roleName(role, inDrive)} picks={picks} name={t("share.roleOf", { name: holder.name })} />
        )}
      </div>
    );
  };

  const outRow = (perm: Permission) => {
    const { name, under } = nameOf(perm);
    const given = changes.get(perm.id)?.role;
    const picks = roles.map((role): Pick => ({
      label: roleName(role, inDrive), hint: role === "writer" ? t("share.role.writerFolder") : undefined, choice: true, checked: given === role, onPick: () => change(perm.id, { role }),
    }));
    if (given) picks.push("separator", { label: t("share.remove"), onPick: () => change(perm.id, null) });
    return (
      // As the original's: the name struck over the address, and the role they had struck before what adds them back.
      <div key={perm.id} className={`share-row${given ? "" : " out"}`}>
        <Face name={name} group={perm.type === "group"} />
        <span className="share-names">
          <span className="share-name">{name}</span>
          <span className="share-under">{under}</span>
        </span>
        {!given && <s className="share-was">{roleName(perm.role, inDrive)}</s>}
        <PickButton label={given ? roleName(given, inDrive) : t("share.letIn")} picks={picks} name={t("share.roleOf", { name })} />
      </div>
    );
  };

  return (
    <section className="share-people">
      <div className="share-section">
        <h3>{t(keptOut ? "details.manageAccess" : "share.peopleWithAccess")}</h3>
        {others.length > 0 && (
          <>
            <button className="icon-button" aria-label={t("share.copyEmails")} disabled={changes.size > 0} onClick={copyEmails}>
              <Icon name="copy" size={20} />
            </button>
            {onLetter && (
              <button className="icon-button" aria-label={t(isFolder(files[0]) ? "share.mailFolder" : "share.mailFile")} disabled={changes.size > 0} onClick={onLetter}>
                <Icon name="mail" size={20} />
              </button>
            )}
          </>
        )}
      </div>
      {keptOut && (
        <div className="share-tabs" role="tablist">
          {(["in", "out"] as const).map((each) => (
            <button key={each} role="tab" aria-selected={tab === each} onClick={() => setTab(each)}>
              {t(each === "in" ? "share.peopleWithAccess" : "share.accessRemoved")}
            </button>
          ))}
        </div>
      )}
      {holders === null ? <p className="muted">{t("app.loading")}</p> : keptOut && tab === "out" ? (keptOut.length ? keptOut.map(outRow) : <p className="muted share-none">{t("share.noneRemoved")}</p>) : holders.map(row)}
    </section>
  );
}
