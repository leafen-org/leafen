// Who sees a label and who puts it on files: the whole organization, and
// people and groups by name. It holds at once, whatever is published.
import { useEffect, useState } from "react";
import { endOf } from "@leafen/shared-web/readingSides";
import { Dialog } from "../../dialogs/Dialog";
import { eachItem } from "../../files/each";
import { initials } from "../../format";
import { t, type MessageKey } from "../../i18n";
import { Icon } from "../../icons";
import { Menu, type MenuItem } from "../../Menu";
import { saidOf } from "../../refusals";
import { useDrive } from "../../state";
import { adminApi, type AdminUser } from "../adminApi";
import { called } from "../parts";
import { organizationOf, type AdminData } from "../useAdmin";
import { labelAdminApi, type AdminLabel, type LabelPermission, type Role } from "./labelAdminApi";

// A person is named by their account (people/ID), as the console lists them, whether or not their address is proven.
type Found = { key: string; name: string; note: string; group?: string; person?: string; email?: string };
type Given = Found & { role: Role };

const keyOf = (one: { group?: string; person?: string; email?: string }) => one.group ?? one.person ?? one.email ?? "";
const whom = (one: Found) => (one.group ? { group: one.group } : one.person ? { person: one.person } : { email: one.email ?? "" });

type Saved = { all: Role | ""; ones: Given[] };
/** One change to save, with whom it is for, by the name the dialog shows. */
type Step = { who: string; act: () => Promise<unknown>; after: (now: Saved) => Saved };

/** The permissions of a label as they are read, and read again after a change. */
export function usePermissions(id: string): [LabelPermission[] | null, () => void] {
  const { fail } = useDrive();
  const [permissions, setPermissions] = useState<LabelPermission[] | null>(null);
  const load = () => void labelAdminApi.permissions(id).then(setPermissions, fail);
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(load, [id]);
  return [permissions, load];
}

export const everyones = (permissions: LabelPermission[] | null) => permissions?.find((one) => one.audience)?.role;

export function LabelPermissions({ label, permissions, data, onSaved }: { label: AdminLabel; permissions: LabelPermission[]; data: AdminData; onSaved: () => void }) {
  const { closeDialog, notify } = useDrive();
  const [all, setAll] = useState<Role | "">(everyones(permissions) ?? "");
  const groupName = (id = "") => data.groups.find((group) => group.id === id.replace("groups/", ""))?.name ?? id;
  const [first] = useState<Given[]>(() =>
    permissions
      .filter((one) => !one.audience)
      .map(({ group, person, email = "", leafenName, role }) =>
        group
          ? { key: group, name: groupName(group), note: t("admin.groups"), group, role }
          : { key: keyOf({ person, email }), name: leafenName || email, note: email, person, email, role },
      ),
  );
  const [given, setGiven] = useState(first);
  // What the server holds by now: as read, and then as saved.
  const [saved, setSaved] = useState<Saved>(() => ({ all: everyones(permissions) ?? "", ones: first }));
  const [text, setText] = useState("");
  const [people, setPeople] = useState<AdminUser[]>([]);
  const [menu, setMenu] = useState<{ items: MenuItem[]; end: number; y: number } | null>(null);
  const [busy, setBusy] = useState(false);
  const asked = text.trim();
  useEffect(() => {
    if (!asked) return setPeople([]);
    let live = true;
    // Those who may be given a label, as the server takes them: anyone the console lists but a suspended account.
    const find = () => adminApi.users({ text: asked, fields: { isSuspended: "false" }, most: 6 });
    const wait = window.setTimeout(() => void find().then((answer) => live && setPeople(answer.users), () => undefined), 150);
    return () => {
      live = false;
      window.clearTimeout(wait);
    };
  }, [asked]);
  const found: Found[] = asked
    ? [
        ...people.map((user) => ({ key: `people/${user.id}`, name: called(user), note: user.primaryEmail, person: `people/${user.id}`, email: user.primaryEmail })),
        ...data.groups.filter((group) => group.name.toLowerCase().includes(asked.toLowerCase())).slice(0, 6).map((group) => ({ key: `groups/${group.id}`, name: group.name, note: t("admin.groups"), group: `groups/${group.id}` })),
      ].filter((one) => !given.some((each) => each.key === one.key))
    : [];
  const add = (one: Found) => (setGiven([...given, { ...one, role: "APPLIER" }]), setText(""));
  const roleMenu = (role: Role | "", pick: (role: Role) => void, last: MenuItem[]) => (event: React.MouseEvent) => {
    const at = event.currentTarget.getBoundingClientRect();
    const items: MenuItem[] = [
      ...(["READER", "APPLIER"] as const).map((each) => ({ label: t(`admin.labels.may.${each}` as MessageKey), hint: t(`admin.labels.mayWhat.${each}` as MessageKey), checked: role === each, onSelect: () => pick(each) })),
      "separator",
      ...last,
    ];
    setMenu({ items, end: endOf(at), y: at.bottom + 2 });
  };
  // Each change is tried (eachItem): one refused doesn't stop the rest, and what was saved leaves what waits, so saving again saves the rest only.
  const save = async () => {
    setBusy(true);
    const steps: Step[] = [];
    if (all !== saved.all) {
      const act = () => (all ? labelAdminApi.permit(label.id, { audience: "audiences/default" }, all) : labelAdminApi.forbid(label.id, permissions.find((one) => one.audience)!));
      steps.push({ who: organizationOf(data), act, after: (now) => ({ ...now, all }) });
    }
    for (const one of given) {
      if (saved.ones.find((each) => each.key === one.key)?.role === one.role) continue;
      const act = () => labelAdminApi.permit(label.id, whom(one), one.role);
      steps.push({ who: one.name, act, after: (now) => ({ ...now, ones: [...now.ones.filter((each) => each.key !== one.key), one] }) });
    }
    for (const one of saved.ones) {
      if (given.some((each) => each.key === one.key)) continue;
      const act = () => labelAdminApi.forbid(label.id, permissions.find((each) => !each.audience && keyOf(each) === one.key)!);
      steps.push({ who: one.name, act, after: (now) => ({ ...now, ones: now.ones.filter((each) => each.key !== one.key) }) });
    }
    const { done, failed } = await eachItem(steps, (step) => step.act());
    onSaved();
    if (!failed.length) return void (closeDialog(), notify(t("admin.labels.permissionsSaved")));
    setSaved(done.reduce((now, { item }) => item.after(now), saved));
    // Whom the first change not saved was for, and why: one the server won't give a label to is said so.
    const [{ item, error }] = failed;
    const said = t("refused.about", { said: saidOf(error, { invalid: "admin.labels.notGiven" }), who: item.who });
    notify(failed.length > 1 ? t("toast.notAll", { count: failed.length, message: said }) : said);
    setBusy(false);
  };
  return (
    <Dialog
      title={
        <span className="label-dialog-head">
          <span className="label-dialog-mark">
            <Icon name="share" size={18} />
          </span>
          {t("admin.labels.permissions")}
        </span>
      }
      wide
      actions={
        <>
          <button className="text-button" onClick={closeDialog}>
            {t("dialog.cancel")}
          </button>
          <button className="pill-button primary" disabled={busy} onClick={() => void save()}>
            {t("admin.labels.save")}
          </button>
        </>
      }
    >
      <div className="label-permission">
        <span className={`label-permission-mark${all ? "" : " off"}`}>
          <Icon name={all ? "people" : "lock"} size={18} />
        </span>
        <strong className="grow">{organizationOf(data)}</strong>
        <button className="text-button" aria-haspopup="menu" onClick={roleMenu(all, setAll, [{ label: t("admin.labels.restricted"), hint: t("admin.labels.mayWhat.none"), checked: !all, onSelect: () => setAll("") }])}>
          {t(all ? (`admin.labels.may.${all}` as MessageKey) : "admin.labels.restricted")} <Icon name="down" size={16} />
        </button>
        <p>{t(`admin.labels.all.${all || "none"}` as MessageKey)}</p>
      </div>
      <div className="label-permission-more">
        <h3>{t("admin.labels.advanced")}</h3>
        <p className="muted">{t("admin.labels.advancedWhat")}</p>
        <div className="label-permission-find" onBlur={(event) => !event.currentTarget.contains(event.relatedTarget) && setText("")}>
          <input role="combobox" aria-expanded={found.length > 0} aria-label={t("admin.labels.addPeople")} placeholder={t("admin.labels.addPeople")} value={text} onChange={(event) => setText(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === "Enter" && found[0]) (event.preventDefault(), add(found[0]));
              if (event.key === "Escape" && text) (event.stopPropagation(), setText(""));
            }} />
          {found.length > 0 && (
            <div className="label-permission-found" role="listbox" aria-label={t("admin.labels.addPeople")}>
              {found.map((one) => (
                <button key={one.key} role="option" aria-selected={false} onClick={() => add(one)}>
                  <span className="avatar">{one.group ? <Icon name="people" size={16} /> : initials(one.name)}</span>
                  <span>
                    {one.name}
                    <small>{one.note}</small>
                  </span>
                </button>
              ))}
            </div>
          )}
        </div>
        {given.map((one) => (
          <div key={one.key} className="label-permission">
            <span className="avatar">{one.group ? <Icon name="people" size={16} /> : initials(one.name)}</span>
            <span className="grow">
              {one.name}
              <small>{one.note}</small>
            </span>
            <button
              className="text-button"
              aria-haspopup="menu"
              aria-label={t("admin.labels.roleOf", { name: one.name })}
              onClick={roleMenu(
                one.role,
                (role) => setGiven(given.map((each) => (each.key === one.key ? { ...each, role } : each))),
                [{ label: t("admin.labels.takeAway"), onSelect: () => setGiven(given.filter((each) => each.key !== one.key)) }],
              )}
            >
              {t(`admin.labels.may.${one.role}` as MessageKey)} <Icon name="down" size={16} />
            </button>
          </div>
        ))}
      </div>
      <p className="label-note">{t("admin.labels.permissionsNow")}</p>
      {menu && <Menu items={menu.items} end={menu.end} y={menu.y} onClose={() => setMenu(null)} />}
    </Dialog>
  );
}
