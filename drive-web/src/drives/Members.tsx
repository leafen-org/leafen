// A shared drive's members: its managers add people and groups in the drive's
// five roles, change a member's role or take it away — changes that wait for
// Save, which closes the window — and reach the drive's settings behind the
// gear; everyone else sees who is in it. Those invited at an address whom no
// mail reached have their invitation's link on their row for its managers, as
// in the sharing window (share/serverReach.tsx), which stays open on them after
// adding, and on a server only its computer or its network opens the window
// says who can open those links. One taken out who still opens the drive or
// items of it, by a group or a link, is told of as it is saved.
import { useCallback, useEffect, useState } from "react";
import { api, type Asking, type Permission, type SharedDrive } from "../api";
import { t } from "../i18n";
import { namesTogether } from "../i18n/joined";
import { AddPeople } from "../share/AddPeople";
import { Face, nameOf, PickButton, ShareWindow, type Pick } from "../share/parts";
import { PeopleField, type Chip } from "../share/PeopleField";
import { invitedNotice, ReachNote, UnmailedInvitation, useInvitationMail } from "../share/serverReach";
import { driveRoleHint, driveRoles, roleName, rolesNote } from "../share/roles";
import type { Change } from "../share/sharing";
import { useDrive } from "../state";
import { eachItem } from "../files/each";
import { driveFolder } from "./drivesShown";
import { DriveSettings } from "./DriveSettings";
import "../share/share.css";

const asking = (administrator: boolean): Asking => (administrator ? { useDomainAdminAccess: true } : {});

/** `administrator` is the admin console's: they manage every shared drive, a member of it or not. */
export function Members({ drive: given, start, administrator = false }: { drive: SharedDrive; start: "main" | "settings"; administrator?: boolean }) {
  const { about, closeDialog, notify, fail, refresh } = useDrive();
  const [drive, setDrive] = useState(given);
  const [members, setMembers] = useState<Permission[] | null>(null);
  const [page, setPage] = useState<{ kind: "main" } | { kind: "add"; chips: Chip[] } | { kind: "settings" }>({ kind: start });
  const [changes, setChanges] = useState<Map<string, Change>>(new Map());
  const [busy, setBusy] = useState(false);
  const manager = drive.capabilities.canManageMembers;
  const mail = useInvitationMail();

  const load = useCallback(async () => {
    const [fresh, answer] = await Promise.all([api.drive(given.id, asking(administrator)), api.permissions(given.id, asking(administrator))]);
    setDrive(fresh);
    const people = answer.permissions.filter((perm) => perm.type === "user" || perm.type === "group");
    setMembers([...people.filter((perm) => perm.id === about.user.permissionId), ...people.filter((perm) => perm.id !== about.user.permissionId)]);
  }, [given.id, administrator, about.user.permissionId]);
  useEffect(() => {
    load().catch(fail);
  }, [load, fail]);
  const finish = (said = t("share.updated")) => {
    refresh();
    closeDialog();
    // Said of members added, changed or taken away.
    notify(said);
  };
  const back = () => setPage({ kind: "main" });
  /** Added: closed, or back at the members where those invited got no mail. */
  const added = (unmailed: string[]) => {
    if (!unmailed.length || !mail || mail === "sent") return finish();
    back();
    refresh();
    load().catch(fail);
    notify(invitedNotice(unmailed, mail));
  };

  if (page.kind === "add") {
    return <AddPeople members as={asking(administrator)} files={[driveFolder(drive)]} title={t("drives.manageMembers")} first={page.chips} onBack={back} onSettings={() => setPage({ kind: "settings" })} onShared={added} />;
  }
  if (page.kind === "settings") {
    return (
      <DriveSettings
        drive={drive} onBack={start === "settings" ? undefined : back}
        onChange={async (restrictions, said) => {
          try {
            setDrive(await api.updateDrive(drive.id, { restrictions }, asking(administrator)));
            notify(said);
          } catch (error) {
            fail(error);
          }
          refresh();
        }}
      />
    );
  }

  const change = (perm: Permission, next: Change | null) => {
    const all = new Map(changes);
    if (!next || (next.role === perm.role && !next.gone)) all.delete(perm.id);
    else all.set(perm.id, next);
    setChanges(all);
  };
  const save = async () => {
    setBusy(true);
    const byGroup: string[] = [], onItems: string[] = [];
    const { failed } = await eachItem((members ?? []).filter((perm) => changes.has(perm.id)), async (perm) => {
      const { role, gone } = changes.get(perm.id) ?? {};
      if (!gone) return void (await api.changePermission(drive.id, perm.id, { role }, asking(administrator)));
      const left = await api.takeOut(drive.id, perm.id, asking(administrator));
      if (left?.leafenStillHas) byGroup.push(nameOf(perm).name);
      else if (left?.leafenStillOpensItems) onItems.push(nameOf(perm).name);
    });
    const stays = byGroup.length ? t("drives.stillByGroup", { who: namesTogether(byGroup) }) : onItems.length ? t("drives.stillOnItems", { who: namesTogether(onItems) }) : undefined;
    if (!failed.length) return finish(stays);
    // What was saved leaves what waits, so saving again saves the rest only.
    setChanges(new Map(failed.map(({ item }) => [item.id, changes.get(item.id) ?? {}])));
    fail(failed[0].error);
    await load().catch(fail);
    refresh();
    setBusy(false);
  };
  const pending = changes.size > 0;
  return (
    <ShareWindow
      // The window has one name for every member, and lists the person first.
      title={t("drives.manageMembers")} onSettings={() => setPage({ kind: "settings" })}
      foot={
        <>
          {pending && <em className="share-waiting">{t("share.pendingChanges")}</em>}
          <button className="share-pill filled" disabled={busy} onClick={() => (pending ? void save() : closeDialog())}>
            {t(pending ? "share.save" : "drives.done")}
          </button>
        </>
      }
    >
      {manager && <PeopleField label={t("drives.addMembers")} chips={[]} onChips={(chips) => setPage({ kind: "add", chips })} focus={!pending} />}
      <section className="share-people drive-people">
        {members === null && <p className="muted">{t("app.loading")}</p>}
        {members?.map((perm) => {
          const { name, under } = nameOf(perm);
          const me = perm.id === about.user.permissionId;
          const waiting = changes.get(perm.id);
          const role = waiting?.role ?? perm.role;
          const picks: Pick[] = [
            ...driveRoles.map((each): Pick => ({ label: roleName(each, true), hint: driveRoleHint(each), choice: true, checked: !waiting?.gone && role === each, onPick: () => change(perm, { role: each }) })),
            "separator",
            { label: t("drives.removeAccess"), hint: t("drives.removeAccessHint"), onPick: () => change(perm, { gone: true }) },
            rolesNote(),
          ];
          return (
            <div key={perm.id} className={`share-row${waiting?.gone ? " gone" : ""}`}>
              <Face name={name} group={perm.type === "group"} unknown={perm.pendingInvite} />
              <span className="share-names">
                <span className="share-name">{me ? t("share.you", { name }) : name}</span>
                {perm.pendingInvite && manager && mail && mail !== "sent" ? <UnmailedInvitation itemId={drive.id} permissionId={perm.id} mail={mail} /> : (
                  <span className="share-under">{perm.pendingInvite ? t("share.waitsFor", { address: under }) : under}</span>
                )}
              </span>
              {!manager ? (
                <span className="share-owner">{roleName(perm.role, true)}</span>
              ) : (
                // One whose access is to be taken away still has the whole menu, no role marked: a role picked keeps them.
                <PickButton menuClass="picks-drive" label={waiting?.gone ? t("share.removed") : roleName(role, true)} picks={picks} name={t("share.roleOf", { name })} />
              )}
            </div>
          );
        })}
      </section>
      {manager && <ReachNote />}
    </ShareWindow>
  );
}
