// The label manager: the organization's labels in their places, who made
// each and how it stands, and the way to a new one.
import { useEffect, useState, type MouseEvent } from "react";
import { endOf } from "@leafen/shared-web/readingSides";
import { ConfirmDialog } from "../../dialogs/ConfirmDialog";
import { formatDay } from "../../format";
import { t } from "../../i18n";
import { Icon } from "../../icons";
import { readLabels } from "../../labels/labelsApi";
import { Menu, type MenuItem } from "../../Menu";
import { useDrive } from "../../state";
import { adminApi, type AdminUser } from "../adminApi";
import { called, ConsoleLink, Crumbs, Photo } from "../parts";
import type { ScreenProps } from "../useAdmin";
import { inDrive, labelAdminApi, type AdminLabel } from "./labelAdminApi";
import "./labelAdmin.css";

/** The people some resource names (people/ID), by ID, as they are read. */
export function usePeople(names: string[]): Record<string, AdminUser> {
  const [people, setPeople] = useState<Record<string, AdminUser>>({});
  const wanted = [...new Set(names.map((name) => name.replace("people/", "")))].sort().join(" ");
  useEffect(() => {
    let live = true;
    for (const id of wanted.split(" ").filter(Boolean)) adminApi.user(id).then((user) => live && setPeople((all) => ({ ...all, [id]: user })), () => undefined);
    return () => {
      live = false;
    };
  }, [wanted]);
  return people;
}

/** How a label stands, in words. */
export const stateOf = (label: AdminLabel) => t(label.lifecycle.state === "PUBLISHED" ? "admin.labels.published" : label.lifecycle.state === "DISABLED" ? "admin.labels.disabled" : "admin.labels.draft");

/** What is done to a whole label, each asked first where people feel it. */
export function useLabelActions(after: (what: "changed" | "removed") => void) {
  const { openDialog, notify, fail } = useDrive();
  const done = (words: string, what: "changed" | "removed" = "changed") => (notify(words), readLabels(true), after(what));
  const name = (label: AdminLabel) => label.properties.title;
  const publish = (label: AdminLabel) => labelAdminApi.publish(label.id).then(() => done(t("admin.labels.nowPublished", { name: name(label) })));
  return {
    publish: (label: AdminLabel) =>
      label.lifecycle.state === "UNPUBLISHED_DRAFT"
        ? openDialog(
            <ConfirmDialog title={t("admin.labels.publishAsk", { name: name(label) })} action={t("admin.labels.publish")} onConfirm={() => publish(label)}>
              {t("admin.labels.publishWhat")}
            </ConfirmDialog>,
          )
        : void publish(label).catch(fail),
    disable: (label: AdminLabel) =>
      openDialog(
        <ConfirmDialog title={t("admin.labels.disableAsk", { name: name(label) })} action={t("admin.labels.disableShow")} onConfirm={() => labelAdminApi.disable(label.id).then(() => done(t("admin.labels.nowDisabled", { name: name(label) })))}>
          {t("admin.labels.disableWhat")}
        </ConfirmDialog>,
      ),
    enable: (label: AdminLabel) =>
      openDialog(
        <ConfirmDialog title={t("admin.labels.enableAsk", { name: name(label) })} action={t("admin.labels.enable")} onConfirm={() => labelAdminApi.enable(label.id).then(() => done(t("admin.labels.nowEnabled", { name: name(label) })))}>
          {t("admin.labels.enableWhat")}
        </ConfirmDialog>,
      ),
    remove: (label: AdminLabel) =>
      openDialog(
        <ConfirmDialog danger title={t("admin.labels.deleteAsk", { name: name(label) })} action={t("admin.labels.deleteForever")} onConfirm={() => labelAdminApi.remove(label.id).then(() => done(t("admin.labels.nowDeleted", { name: name(label) }), "removed"))}>
          {t("admin.labels.deleteWhat")}
        </ConfirmDialog>,
      ),
  };
}

export const labelCrumbs = (last?: string) => [{ name: t("admin.nav.security") }, { name: t("admin.labels.place") }, last === undefined ? { name: t("admin.labels.manager") } : { path: "dc/labels", name: t("admin.labels.manager") }, ...(last === undefined ? [] : [{ name: last }])];

export function LabelList({ open }: ScreenProps) {
  const { fail } = useDrive();
  const [labels, setLabels] = useState<AdminLabel[] | null>(null);
  const [text, setText] = useState("");
  const [making, setMaking] = useState(false);
  const [menu, setMenu] = useState<{ items: MenuItem[]; end: number; y: number } | null>(null);
  const load = () => void labelAdminApi.list().then(setLabels, fail);
  useEffect(load, []);
  const actions = useLabelActions(load);
  const people = usePeople((labels ?? []).flatMap((label) => [label.creator.person, label.revisionCreator.person]));
  const person = (name: string) => people[name.replace("people/", "")];
  const asked = text.trim().toLowerCase();
  const shown = labels?.filter((label) => label.properties.title.toLowerCase().includes(asked));
  const make = async () => {
    setMaking(true);
    try {
      open(`dc/labels/${(await labelAdminApi.create(t("admin.labels.new"))).id}`);
    } catch (error) {
      fail(error);
      setMaking(false);
    }
  };
  const openMenu = (label: AdminLabel) => (event: MouseEvent) => {
    event.stopPropagation();
    const at = event.currentTarget.getBoundingClientRect();
    const state = label.lifecycle.state;
    const items: MenuItem[] = [];
    if (state === "UNPUBLISHED_DRAFT" || label.lifecycle.hasUnpublishedChanges) items.push({ label: t("admin.labels.publish"), onSelect: () => actions.publish(label) });
    const locked = Boolean(label.lockStatus?.locked);
    if (state === "PUBLISHED") items.push({ label: t("admin.labels.disable"), disabled: locked, hint: locked ? t("admin.classification.locked") : undefined, onSelect: () => actions.disable(label) });
    if (state === "DISABLED") items.push({ label: t("admin.labels.enable"), onSelect: () => actions.enable(label) });
    items.push({ label: t("admin.labels.delete"), disabled: state === "PUBLISHED", hint: state === "PUBLISHED" ? t("admin.labels.deleteFirst") : undefined, onSelect: () => actions.remove(label) });
    setMenu({ items, end: endOf(at), y: at.bottom + 2 });
  };
  const move = (label: AdminLabel, by: number) => (event: MouseEvent) => {
    event.stopPropagation();
    labelAdminApi.rank(label.id, Number(label.displayHints.priority) + by).then(load, fail);
  };
  return (
    <div className="ac-page label-manager">
      <Crumbs steps={labelCrumbs()} />
      <div className="label-manager-head">
        <div>
          <h2>{t("admin.labels.title")}</h2>
          <p>{t("admin.labels.about")}</p>
        </div>
        <button className="pill-button primary" disabled={making} onClick={() => void make()}>
          <Icon name="plus" size={20} /> {t("admin.labels.new")}
        </button>
      </div>
      <label className="label-manager-find">
        <Icon name="search" size={20} />
        <input type="search" value={text} onChange={(event) => setText(event.target.value)} placeholder={t("admin.labels.find")} aria-label={t("admin.labels.find")} />
      </label>
      <table className="ac-table">
        <thead>
          <tr>
            <th className="label-rank">{t("admin.labels.rank")}</th>
            <th>{t("admin.labels.label")}</th>
            <th>{t("admin.labels.creator")}</th>
            <th>{t("admin.labels.changed")}</th>
            <th>{t("admin.labels.apps")}</th>
            <th>{t("admin.labels.state")}</th>
            <th />
          </tr>
        </thead>
        <tbody>
          {shown?.length === 0 && (
            <tr>
              <td colSpan={7} className="muted label-manager-none">{t(asked ? "admin.labels.noneFound" : "admin.labels.none")}</td>
            </tr>
          )}
          {shown?.map((label) => {
            const [creator, changer] = [person(label.creator.person), person(label.revisionCreator.person)];
            const rank = Number(label.displayHints.priority);
            return (
              <tr key={label.id} className="ac-opens label-row" onClick={() => open(`dc/labels/${label.id}`)}>
                <td>{rank}.</td>
                <td>
                  <ConsoleLink path={`dc/labels/${label.id}`} className="label-row-name">
                    <strong>{label.properties.title}</strong> • {t("admin.labels.fieldCount", { count: label.fields.length })}
                  </ConsoleLink>
                </td>
                <td>
                  {creator && (
                    <span className="ac-person">
                      <Photo name={called(creator)} photo={creator.thumbnailPhotoUrl} size={24} /> {called(creator)}
                    </span>
                  )}
                </td>
                <td>{[formatDay(label.revisionCreateTime), changer && called(changer)].filter(Boolean).join(" • ")}</td>
                <td>{inDrive(label) && <Icon name="drive" size={18} label={t("app.name")} />}</td>
                <td>
                  {stateOf(label)}
                  {label.lifecycle.hasUnpublishedChanges && <>, <span className="label-new-draft">{t("admin.labels.newDraft")}</span></>}
                </td>
                <td className="ac-actions">
                  {!asked && (
                    <span className="label-row-moves">
                      <button className="icon-button small" aria-label={t("admin.labels.moveUp", { name: label.properties.title })} disabled={rank <= 1} onClick={move(label, -1)}>
                        <Icon name="up" size={18} />
                      </button>
                      <button className="icon-button small" aria-label={t("admin.labels.moveDown", { name: label.properties.title })} disabled={rank >= (labels?.length ?? 0)} onClick={move(label, 1)}>
                        <Icon name="down" size={18} />
                      </button>
                    </span>
                  )}
                  <button className="icon-button small" aria-label={t("admin.labels.actionsOf", { name: label.properties.title })} aria-haspopup="menu" onClick={openMenu(label)}>
                    <Icon name="more" size={18} />
                  </button>
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
      {menu && <Menu items={menu.items} end={menu.end} y={menu.y} onClose={() => setMenu(null)} />}
    </div>
  );
}
