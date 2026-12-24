// A label in the label manager: what it says and asks, saved as a draft as
// it is changed, beside how it looks, who may use it and how it stands.
import { useState, type MouseEvent } from "react";
import { startOf } from "@leafen/shared-web/readingSides";
import { ConfirmDialog } from "../../dialogs/ConfirmDialog";
import { formatDay } from "../../format";
import { t, type MessageKey } from "../../i18n";
import { Icon } from "../../icons";
import { readLabels, type CopyMode } from "../../labels/labelsApi";
import { Menu, type MenuItem } from "../../Menu";
import { useDrive } from "../../state";
import { called, ConsoleLink, Crumbs } from "../parts";
import type { ScreenProps } from "../useAdmin";
import { AddFields, FIELDS_MOST } from "./AddFields";
import { FieldCard } from "./FieldCard";
import { badged, inDrive, labelAdminApi, type AdminLabel } from "./labelAdminApi";
import { labelCrumbs, stateOf, useLabelActions, usePeople } from "./LabelList";
import { everyones, LabelPermissions, usePermissions } from "./LabelPermissions";
import { LabelPreview } from "./LabelPreview";
import { LabelRules } from "./LabelRules";
import { SavedText } from "./SavedText";
import { useDraft } from "./useDraft";

const copies: CopyMode[] = ["ALWAYS_COPY", "COPY_APPLIABLE", "DO_NOT_COPY"];

export function LabelEditor({ id, rules, data, open, notify }: ScreenProps & { id: string; /** Whether its rules and policies show, in place of the label. */ rules: boolean }) {
  const { openDialog, fail } = useDrive();
  const draft = useDraft(id, fail);
  const { label, gone, saving } = draft;
  const [permissions, readPermissions] = usePermissions(id);
  const [opened, setOpened] = useState<string | null>(null);
  const [about, setAbout] = useState(false);
  const [link, setLink] = useState(false);
  const [offered, setOffered] = useState(true);
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null);
  const actions = useLabelActions((what) => (what === "removed" ? open("dc/labels") : void draft.load()));
  const people = usePeople(label ? [label.creator.person, label.revisionCreator.person] : []);
  const named = (name: string) => (people[name.replace("people/", "")] ? called(people[name.replace("people/", "")]) : "");
  if (gone) return <div className="ac-page"><Crumbs steps={labelCrumbs("")} /><p>{t("admin.labels.gone")}</p></div>;
  if (!label) return <div className="ac-page muted">{t("app.loading")}</div>;
  const { title, description } = label.properties;
  const { state, hasUnpublishedChanges: changed } = label.lifecycle;
  const published = state !== "UNPUBLISHED_DRAFT" && !changed;
  const locked = Boolean(label.lockStatus?.locked);
  const setPermissions = () => permissions && openDialog(<LabelPermissions label={label} permissions={permissions} data={data} onSaved={() => (readPermissions(), readLabels(true))} />);
  const items: MenuItem[] = [
    { label: t("admin.labels.permissions.menu"), onSelect: setPermissions },
    ...(state === "PUBLISHED" ? [{ label: t("admin.labels.disable"), disabled: locked, onSelect: () => actions.disable(label) }] : []),
    ...(state === "DISABLED" ? [{ label: t("admin.labels.enable"), onSelect: () => actions.enable(label) }] : []),
    { label: t("admin.labels.delete"), disabled: state === "PUBLISHED", onSelect: () => actions.remove(label) },
  ];
  const useIn = (drive: boolean) =>
    openDialog(
      <ConfirmDialog
        title={t(drive ? "admin.labels.useAsk" : "admin.labels.stopAsk", { name: title })}
        action={t(drive ? "admin.labels.use" : "admin.labels.disable")}
        onConfirm={() => draft.after(() => labelAdminApi.useInDrive(id, drive)).then(() => readLabels(true))}
      >
        {t(drive ? "admin.labels.useWhat" : "admin.labels.stopWhat")}
      </ConfirmDialog>,
    );
  const everyone = everyones(permissions);
  return (
    <div className="label-editor">
      <header className="label-editor-head">
        <button className="icon-button" aria-label={t("admin.labels.back")} onClick={() => open("dc/labels")}>
          <Icon name="back" />
        </button>
        <h2>{title}</h2>
        <button className="pill-button" aria-haspopup="menu" onClick={(event: MouseEvent) => setMenu({ x: startOf(event.currentTarget.getBoundingClientRect()), y: event.currentTarget.getBoundingClientRect().bottom + 4 })}>
          {t("admin.labels.more")} <Icon name="down" size={16} />
        </button>
        <button className="pill-button primary" disabled={published || locked} onClick={() => void draft.after(async () => undefined).then(() => actions.publish(label))}>
          {published ? stateOf(label) : t(changed ? "admin.labels.publishChanges" : "admin.labels.publish")}
        </button>
      </header>
      {!locked && offered && state === "PUBLISHED" && inDrive(label) && label.fields.some((field) => field.selectionOptions) && (
        <p className="label-locked">
          <Icon name="tag" size={20} /> <span className="grow">{t("admin.classification.offer")}</span>
          <ConsoleLink path="dc/classification">{t("admin.classification.set")}</ConsoleLink>
          <button className="icon-button small" aria-label={t("admin.classification.offerOff")} onClick={() => setOffered(false)}>
            <Icon name="close" size={18} />
          </button>
        </p>
      )}
      {locked && (
        <p className="label-locked">
          <Icon name="lock" size={20} /> <span className="grow">{t("admin.classification.locked")}</span>
          <ConsoleLink path="dc/classification">{t("admin.classification.open")}</ConsoleLink>
        </p>
      )}
      <div className="label-editor-body">
        <nav className="label-editor-nav" aria-label={title}>
          <ConsoleLink path={`dc/labels/${id}`} className={rules ? "" : "current"}>{t("admin.labels.editLabel")}</ConsoleLink>
          <ConsoleLink path={`dc/labels/${id}/rules`} className={rules ? "current" : ""}>{t("admin.labels.rules")}</ConsoleLink>
        </nav>
        {/* The label and the card beside it; the card goes under it where the two haven't the room side by side. */}
        <div className="label-editor-panes">
          {rules ? (
            <LabelRules label={label} data={data} notify={notify} />
          ) : (
            <div className="label-editor-main" inert={locked}>
              <h1>
                {t(published || changed ? "admin.labels.editLabel" : "admin.labels.new")} <span className="label-state">{changed ? t("admin.labels.draft") : stateOf(label)}</span>
              </h1>
              <SavedText label={t("admin.labels.name")} required most={40} value={title} onSave={(words) => draft.say({ title: words })} />
              {description || about ? (
                <div className="label-optional">
                  <SavedText label={t("admin.labels.description")} most={255} value={description ?? ""} focus={about && !description} onSave={(words) => draft.say({ description: words })} />
                  <button className="icon-button" aria-label={t("admin.labels.dropDescription")} onClick={() => (setAbout(false), draft.say({ description: "" }))}>
                    <Icon name="close" />
                  </button>
                </div>
              ) : (
                <button className="outline-button" onClick={() => setAbout(true)}>
                  {t("admin.labels.addDescription")}
                </button>
              )}
              {label.fields.some(badged) &&
                (label.learnMoreUri || link ? (
                  <div className="label-optional">
                    <SavedText label={t("admin.labels.link")} web most={2048} hint={t("admin.labels.linkWhat")} value={label.learnMoreUri ?? ""} focus={link && !label.learnMoreUri} onSave={(words) => draft.say({ learnMoreUri: words })} />
                    <button className="icon-button" aria-label={t("admin.labels.dropLink")} onClick={() => (setLink(false), draft.say({ learnMoreUri: "" }))}>
                      <Icon name="close" />
                    </button>
                  </div>
                ) : (
                  <button className="outline-button" onClick={() => setLink(true)}>
                    {t("admin.labels.addLink")}
                  </button>
                ))}
              <h3>{t("admin.labels.apps")}</h3>
              <p>{t("admin.labels.appsWhat")}</p>
              <div className="label-app">
                <label className="label-check">
                  <Icon name="drive" size={22} />
                  <span className="grow">{t("admin.nav.driveDocs")}</span>
                  <input type="checkbox" checked={inDrive(label)} onChange={(event) => useIn(event.target.checked)} />
                </label>
                <label className="label-select wide">
                  <span>{t("admin.labels.onCopy")}</span>
                  <select value={label.appliedLabelPolicy?.copyMode} disabled={!inDrive(label)} onChange={(event) => void draft.after(() => labelAdminApi.copyMode(id, event.target.value as CopyMode))}>
                    {copies.map((mode) => (
                      <option key={mode} value={mode}>
                        {t(`admin.labels.copy.${mode}` as MessageKey)}
                      </option>
                    ))}
                  </select>
                </label>
              </div>
              <h3>{t("admin.labels.fields")}</h3>
              {label.fields.length > 0 && (
                <div className="label-field-cards">
                  {label.fields.map((field, at) => (
                    <FieldCard key={field.id} draft={draft} field={field} at={at} count={label.fields.length} open={opened === field.id} setOpen={(on) => setOpened(on ? field.id : null)} />
                  ))}
                </div>
              )}
              <button
                className="outline-button"
                disabled={label.fields.length >= FIELDS_MOST}
                title={label.fields.length >= FIELDS_MOST ? t("admin.labels.fieldsMost") : undefined}
                onClick={() => openDialog(<AddFields label={label} onAdd={(fields) => void draft.send(fields.map((field) => ({ createField: { field } })))} />)}
              >
                {t("admin.labels.addField")}
              </button>
            </div>
          )}
          <aside className="label-editor-side">
            <section>
              <h3>{t("admin.labels.preview")}</h3>
              {!inDrive(label) && (
                <p className="label-off-note">
                  <Icon name="info" size={18} /> {t("admin.labels.notUsed", { name: title })}
                </p>
              )}
              <Previewed label={label} changed={changed} />
            </section>
            <section>
              <div className="label-side-head">
                <h3>{t("admin.labels.permissions.menu")}</h3>
                <button className="text-button" onClick={setPermissions}>
                  {t("admin.labels.edit")}
                </button>
              </div>
              {permissions && (
                <span className={`label-permission-mark${everyone ? "" : " off"}`} title={t(`admin.labels.all.${everyone ?? "none"}` as MessageKey)}>
                  <Icon name={everyone ? "people" : "lock"} size={18} label={t(`admin.labels.all.${everyone ?? "none"}` as MessageKey)} />
                </span>
              )}
            </section>
            <section>
              <h3>{t("admin.labels.details")}</h3>
              <dl>
                <dt>{t("admin.labels.state")}</dt>
                <dd>{changed ? t("admin.labels.savedDraft", { state: stateOf(label) }) : stateOf(label)}</dd>
                <dt>{t("admin.labels.id")}</dt>
                <dd>{label.id}</dd>
                <dt>{t("admin.labels.creator")}</dt>
                <dd>{named(label.creator.person)}</dd>
                <dt>{t("admin.labels.changed")}</dt>
                <dd>{[formatDay(label.revisionCreateTime), named(label.revisionCreator.person)].filter(Boolean).join(" • ")}</dd>
              </dl>
            </section>
          </aside>
        </div>
      </div>
      <span className="label-saving" role="status" key={saving}>
        {saving && t(saving === "saving" ? "admin.labels.saving" : "admin.labels.saved")}
      </span>
      {menu && <Menu items={items} x={menu.x} y={menu.y} onClose={() => setMenu(null)} />}
    </div>
  );
}

/** The label as it looks; where its draft isn't what is published, either of the two. */
function Previewed({ label, changed }: { label: AdminLabel; changed: boolean }) {
  const [of, setOf] = useState<"draft" | "published">("draft");
  const [live, setLive] = useState<AdminLabel | null>(null);
  const show = (next: typeof of) => {
    setOf(next);
    if (next === "published") void labelAdminApi.get(label.id, "published").then(setLive, () => undefined);
  };
  return (
    <>
      {changed && (
        <div className="tabs" role="tablist">
          {(["draft", "published"] as const).map((each) => (
            <button key={each} role="tab" aria-selected={of === each} className={`tab${of === each ? " selected" : ""}`} onClick={() => show(each)}>
              {t(each === "draft" ? "admin.labels.draft" : "admin.labels.published")}
            </button>
          ))}
        </div>
      )}
      <LabelPreview label={changed && of === "published" && live ? live : label} />
    </>
  );
}
