// Who has access, a row each with their role to change: the changes wait in
// the window until they are saved. A folder whose access is limited shows
// beside them those its limit keeps out, to let one in again; an item of a
// shared drive that others than its members have too tells the two apart, by
// tabs. A member of the shared drive an item is in holds at least their role
// in the drive on it: it is raised here and never taken away, and one with
// nothing higher to be given has their role as words alone. Over several items
// what any of them has from a folder above stays as it is: one item's window
// asks about its folders. Someone invited at
// an address whom no mail reached has their invitation's link on their row, to
// hand on (serverReach.tsx).
import { useMemo, useRef, useState } from "react";
import { copyText } from "@leafen/shared-web/copyText";
import { api, type DriveFile, type DriveUser, type Permission } from "../api";
import { eachItem, told } from "../files/each";
import { t } from "../i18n";
import { Icon } from "../icons";
import { accessInParts, type AccessLine } from "../menuOrder";
import { useDrive } from "../state";
import { foldersOver, mayChangeOver, useFolders } from "./above";
import { ExpiryButton, inThirtyDays, writtenEnd } from "./Expiry";
import { Face, nameOf, PickButton, type Pick } from "./parts";
import { PeopleTabs } from "./PeopleTabs";
import { roleRank, roles, rolesFor, rolesOn } from "./roles";
import type { Ask } from "./ShareDialog";
import { UnmailedInvitation, useInvitationMail } from "./serverReach";
import { byMembership, isFolder, isOwn, leastRole, roleOf, type Change, type Holder } from "./sharing";
import { sharingApi } from "./sharingApi";

type Props = {
  files: DriveFile[]; holders: Holder[] | null; /** Those a limited folder's limit keeps out; null for any other item. */ keptOut: Permission[] | null;
  changes: Map<string, Change>; onChanges?: (changes: Map<string, Change>) => void; onAsk?: (ask: Ask) => void; onLetter?: () => void;
  me: DriveUser; /** Only to see, as to an editor who may not share. */ shown?: boolean;
};

export function PeopleAccess({ files, holders, keptOut, changes, onChanges, onAsk, onLetter, me, shown = false }: Props) {
  const { notify, fail } = useDrive();
  const [tab, setTab] = useState<"in" | "out">("in");
  const [whose, setWhose] = useState<"all" | "given" | "members">("all");
  const single = files.length === 1 ? files[0] : null;
  const mail = useInvitationMail();
  // Each row's pencil by whose row it is: the role menu opens its calendar from there.
  const pencils = useRef(new Map<string, HTMLButtonElement>());
  const folders = files.some(isFolder);
  const { named, hint } = rolesOn(files);
  const offered = rolesFor(files);
  // A member of the shared drive the items are in: what the drive gives them stays, whatever they are given here.
  const isMember = (holder: Holder) => files.some((file) => { const one = holder.perms.get(file.id); return one !== undefined && byMembership(one, file); });
  const listed = holders ?? [];
  const above = useFolders(useMemo(() => (single && !shown ? (holders ?? []).flatMap((holder) => [...holder.perms.values()]) : null), [holders, single, shown]));
  const apart = !keptOut && listed.some(isMember) && !listed.every(isMember);
  const seen = !apart || whose === "all" ? listed : listed.filter((holder) => isMember(holder) === (whose === "members"));
  const others = listed.filter((holder) => [...holder.perms.values()].every((perm) => perm.role !== "owner"));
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
    // Taken off and not yet saved: no role is theirs, and the end of their access is gone with it, so giving a role back gives none.
    const gone = waiting?.gone === true;
    // Over several items, the end they have on every one of them.
    const ends = files.every((file) => holder.perms.get(file.id)?.expirationTime === perm.expirationTime) ? perm.expirationTime : undefined;
    const expires = gone ? "" : (waiting?.expires ?? ends ?? "");
    const least = Math.max(...perms.map(leastRole));
    const before = { role: held ?? undefined, expires: ends ?? "" };
    // A folder's end is only for a viewer, whom adding one makes of an editor; on an item, one whose role comes from above is given the next role up with it.
    const inherited = !perms.some(isOwn);
    const upTo = roles.find((name) => roleRank(name) > least);
    // Whose folder the item is in edits it while it is there: their access here has no end to add and none to take off.
    const keeps = perms.some((one) => one.leafenOwnsFolder);
    const member = isMember(holder);
    const expiryHint = folders ? t("share.expiryViewers") : inherited || member ? t("share.expiryHigher") : undefined;
    // On a folder an end goes with the viewer's role alone: given another role, or a role back once taken off, they have none.
    const without = (name: string) => (gone || (folders && name !== "reader") ? { expires: single || ends ? "" : undefined } : {});
    // Less than a folder above gives, or nothing: the folder's to give, so it is asked about with the folder named, and then
    // waits for Save as any other change. One item's window asks it; in several items' it is kept, and what is less than
    // it isn't to be picked: taken off, their own shares alone would go, and the folder would open the items to them yet.
    const fromFolder = (to: string | null) => perms.some((one) => foldersOver(one, to).length > 0);
    const kept = (to: string | null) => fromFolder(to) && !(single && mayChangeOver(perm, to, above));
    const why = t(member ? "share.memberKeeps" : single ? "share.parentKeeps" : "share.severalKeep");
    const askAbove = (to: string | null) => {
      const over = foldersOver(perm, to).flatMap(({ folder, role: given }) => (folder ? [{ folder, given }] : []));
      void Promise.all(over.map(({ folder }) => api.oneOf(folder))).then((read) => {
        if (read.some((folder) => folder.capabilities?.canShare === false)) return notify(t("share.parentKeeps"));
        // An end is the item's own share's: one that comes from the folders alone has none.
        const next = to === null ? { gone: true } : { role: to, expires: inherited ? undefined : waiting?.expires, ...without(to) };
        onAsk?.({
          run: async () => change(holder.key, { ...next, above: over.map(({ folder }) => folder) }, before), waits: true,
          tree: {
            folder: read[0], item: single!, was: [rolesOn([read[0]]).named(over[0].given), named(held ?? "reader")], to: to === null ? null : named(to),
            who: holder.type === "group" ? holder.name : holder.under || holder.name,
          },
        });
      }, fail);
    };
    const picks: Pick[] = [
      ...(role === null && !gone ? ([{ label: t("share.mixedRoles"), choice: true, checked: true, disabled: true }] as Pick[]) : []),
      ...offered.map((name): Pick => ({
        label: named(name), hint: hint(name), choice: true, checked: !gone && role === name,
        disabled: kept(name), why,
        onPick: () => (fromFolder(name) ? askAbove(name) : change(holder.key, { ...waiting, gone: undefined, above: undefined, role: name, ...without(name) }, before)),
      })),
    ];
    // What else is done with their access, under the roles (menuOrder.ts).
    const deeds: [AccessLine, Pick][] = [];
    // One whose access from above is already the highest has none here to end, nor one on a folder in it, and a folder's end is a
    // viewer's, which one with more from above isn't: there the line is left out.
    if (!expires && !keeps && !(folders && (member || least > roleRank("reader"))) && (single ? !inherited || (!isFolder(single) && upTo !== undefined) : perms.every(isOwn))) {
      deeds.push(["expiry", {
        label: t("share.addExpiration"), hint: expiryHint,
        onPick: () => change(holder.key, { ...waiting, gone: undefined, above: undefined, ...(folders ? { role: "reader" } : inherited && upTo ? { role: upTo } : {}), expires: inThirtyDays() }, before),
      }]);
    }
    // Where access already ends, the line is to change when: the calendar the row's pencil opens.
    if (expires) deeds.push(["expiry", { label: t("share.editExpiration"), hint: folders ? expiryHint : undefined, onPick: () => pencils.current.get(holder.key)?.click() }]);
    if (files.every((file) => file.ownedByMe && holder.perms.has(file.id)) && perm.type === "user" && !perm.pendingInvite) {
      deeds.push(["transfer", {
        // Not while a change of theirs waits to be saved.
        label: t("share.transfer"), disabled: waiting !== undefined,
        onPick: () => onAsk?.({ title: t("share.transferTitle"), body: t("share.transferBody"), yes: t("share.yes"), run: async () => {
          const { done, failed } = await eachItem(files, (file) => api.changePermission(file.id, perm.id, { role: "owner" }, { transferOwnership: true, leafenLeaveShortcut: true }));
          if (!done.length) throw failed[0].error;
          return told(t("share.ownerUpdated"), failed);
        } }),
      }]);
    }
    if (single && perm.pendingInvite) {
      deeds.push(["copy-invitation", {
        label: t("share.copyInvitation"),
        onPick: () => void sharingApi.invitationLink(single.id, perm.id).then(async (link) => void ((await copyText(link)) && notify(t("toast.linkCopied"))), fail),
      }]);
    }
    deeds.push(["remove", {
      label: t("share.remove"), disabled: keeps || member || kept(null), why: keeps ? undefined : why,
      onPick: () => (fromFolder(null) ? askAbove(null) : change(holder.key, { gone: true })),
    }]);
    for (const { rows } of accessInParts(deeds, ([line]) => line)) picks.push("separator", ...rows.map(([, pick]) => pick));
    // With nothing in the menu to do, as for one's own row in one's folder, a member who can be given no more or an editor by a
    // folder that isn't the person's to share, the role stands alone, as the owner's.
    const fixed = !waiting && !picks.some((pick) => typeof pick === "object" && "label" in pick && !pick.disabled && !pick.checked);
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
        {owner || shown || fixed ? (
          <span className="share-owner" data-tip={!fixed || owner || shown || keeps ? undefined : why}>{owner ? t("share.owner") : named(held ?? "reader")}</span>
        ) : (
          <PickButton label={gone ? t("share.removed") : role === null ? t("share.mixedRoles") : named(role)} picks={picks} name={t("share.roleOf", { name: holder.name })} />
        )}
      </div>
    );
  };

  const outRow = (perm: Permission) => {
    const { name, under } = nameOf(perm);
    const given = changes.get(perm.id)?.role;
    const picks = offered.map((role): Pick => ({
      label: named(role), hint: hint(role), choice: true, checked: given === role, onPick: () => change(perm.id, { role }),
    }));
    if (given) picks.push("separator", { label: t("share.remove"), onPick: () => change(perm.id, null) });
    return (
      // Once taken off: the name struck over the address, and the role they had struck before what adds them back.
      <div key={perm.id} className={`share-row${given ? "" : " out"}`}>
        <Face name={name} group={perm.type === "group"} />
        <span className="share-names">
          <span className="share-name">{name}</span>
          <span className="share-under">{under}</span>
        </span>
        {!given && <s className="share-was">{named(perm.role)}</s>}
        <PickButton label={given ? named(given) : t("share.letIn")} picks={picks} name={t("share.roleOf", { name })} />
      </div>
    );
  };

  return (
    <section className="share-people">
      <div className="share-section">
        <h3>{t(keptOut ? "details.manageAccess" : "share.peopleWithAccess")}</h3>
        {/* Several items' window has none. */}
        {others.length > 0 && single && (
          <>
            <button className="icon-button" aria-label={t("share.copyEmails")} disabled={changes.size > 0} onClick={copyEmails}>
              <Icon name="copy" size={20} />
            </button>
            {onLetter && (
              <button className="icon-button" aria-label={t(isFolder(single) ? "share.mailFolder" : "share.mailFile")} disabled={changes.size > 0} onClick={onLetter}>
                <Icon name="mail" size={20} />
              </button>
            )}
          </>
        )}
      </div>
      {keptOut && (
        <PeopleTabs label={t("details.manageAccess")} shown={tab} onShow={setTab}
          tabs={[{ tab: "in", name: t("share.peopleWithAccess") }, { tab: "out", name: t("share.accessRemoved") }]} />
      )}
      {apart && (
        <PeopleTabs label={t("share.peopleWithAccess")} shown={whose} onShow={setWhose}
          tabs={[{ tab: "all", name: t("share.whose.all") }, { tab: "given", name: t("share.whose.given") }, { tab: "members", name: t("share.whose.members") }]} />
      )}
      {holders === null ? <p className="muted">{t("app.loading")}</p> : keptOut && tab === "out" ? (keptOut.length ? keptOut.map(outRow) : <p className="muted share-none">{t("share.noneRemoved")}</p>) : seen.map(row)}
    </section>
  );
}
