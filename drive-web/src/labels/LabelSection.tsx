// The labels on a file, in a section of its details and in a panel of its
// preview: the button that puts another on, and each label a card with its
// values, to change or take off.
import { useEffect, useRef, useState } from "react";
import type { DriveFile } from "../api";
import { ConfirmDialog } from "../dialogs/ConfirmDialog";
import { eachShown } from "../files/doing";
import { edited, fileEdits } from "../files/shown";
import { initials } from "../format";
import { language, t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";
import { EditLabel, LabelWarning } from "./ApplyLabels";
import { Badge } from "./chips";
import { LabelPicker } from "./LabelPicker";
import { fieldsShown, heldOf, kindOf, labelsApi, lacks, shownOf, toggleLabelSection, useLabels, useLabelSection, type Field, type FieldValues, type FileLabel, type Label } from "./labelsApi";

export function LabelSection({ file }: { file: DriveFile }) {
  const labels = useLabels();
  const { open, asked } = useLabelSection();
  const box = useRef<HTMLElement>(null);
  useEffect(() => {
    if (asked) box.current?.scrollIntoView({ block: "start" });
  }, [asked, file.id]);
  if (!labels?.length) return null;
  return (
    <section className="detail-part" ref={box}>
      <button className="detail-head" aria-expanded={open} onClick={toggleLabelSection}>
        <Icon name="tag" size={20} />
        <span className="grow">{t("labels.title")}</span>
        <Icon name={open ? "up" : "down"} size={18} />
      </button>
      {open && (
        <div className="detail-inside label-cards">
          <LabelCards file={file} labels={labels} />
        </div>
      )}
    </section>
  );
}

/** The preview's panel of labels. */
export function LabelPanel({ file, onClose }: { file: DriveFile; onClose: () => void }) {
  const labels = useLabels();
  return (
    <aside className="details" aria-label={t("labels.title")}>
      <div className="details-head">
        <span className="details-title">{t("labels.title")}</span>
        <button className="icon-button small" aria-label={t("details.close")} onClick={onClose}>
          <Icon name="close" size={18} />
        </button>
      </div>
      {labels && <LabelCards file={file} labels={labels} />}
    </aside>
  );
}

function LabelCards({ file, labels }: { file: DriveFile; labels: Label[] }) {
  const { openDialog, tick, refresh, fail } = useDrive();
  const [carried, setCarried] = useState<FileLabel[] | null>(null);
  const [adding, setAdding] = useState(false);
  useEffect(() => {
    let live = true;
    labelsApi.onFile(file.id).then((read) => live && setCarried(read), () => live && setCarried([]));
    return () => {
      live = false;
    };
  }, [file.id, file.version, tick]);
  // What is done to them shows here as in the lists, before the server has it.
  useEffect(() => fileEdits.listen((edit) => setCarried((now) => now && (edited({ ...file, labelInfo: { labels: now } }, edit).labelInfo?.labels ?? now))), [file]);
  // The file with every label it carries, as they show here.
  const whole = { ...file, labelInfo: { labels: carried ?? [] } };
  const may = file.capabilities?.canModifyLabels === true;
  const shown = shownOf(carried ?? undefined, labels);
  const left = labels.filter((label) => label.appliedCapabilities.canApply && !shown.some((each) => each.label.id === label.id));
  const add = async (label: Label) => {
    setAdding(false);
    try {
      const { modifiedLabels } = await labelsApi.modify(file.id, [{ labelId: label.id }]);
      refresh();
      if (fieldsShown(label).length) openDialog(<EditLabel file={file} label={label} on={modifiedLabels[0]} />);
    } catch (error) {
      fail(error);
    }
  };
  return (
    <>
      {adding ? (
        <LabelPicker labels={left} onPick={(label) => void add(label)} onLeave={() => setAdding(false)} />
      ) : (
        <button className="outline-button label-add" disabled={!may || carried === null || !left.length} onClick={() => setAdding(true)}>
          <Icon name="plus" size={20} /> {t("labels.apply")}
        </button>
      )}
      {shown.map(({ label, on }) => (
        <LabelCard key={label.id} file={whole} label={label} on={on} may={may} />
      ))}
    </>
  );
}

function LabelCard({ file, label, on, may }: { file: DriveFile; label: Label; on: FileLabel; may: boolean }) {
  const { openDialog } = useDrive();
  const [open, setOpen] = useState(true);
  const { title, description } = label.properties;
  const lacking = label.appliedCapabilities.canApply && lacks(label, (field) => heldOf(on.fields[field.id]).length > 0);
  const tool = (name: string, icon: "edit" | "trash", allowed: boolean, onClick: () => void) => (
    <button className="icon-button" aria-label={name} title={name} disabled={!may || !allowed} onClick={onClick}>
      <Icon name={icon} size={20} />
    </button>
  );
  return (
    <section className={`label-card${lacking ? " lacking" : ""}`} aria-label={title}>
      {lacking && <span className="label-card-review">{t("labels.review")}</span>}
      <span className="label-card-how">{t(on.leafenByDefault ? "labels.byDefault" : "labels.byHand")}</span>
      <div className="label-card-head">
        <Icon name="tag" size={18} />
        <span className="label-title">{title}</span>
        {fieldsShown(label).length > 0 && tool(t("labels.editNamed", { name: title }), "edit", label.appliedCapabilities.canApply, () => openDialog(<EditLabel file={file} label={label} on={on} />))}
        {tool(t("labels.removeNamed", { name: title }), "trash", label.appliedCapabilities.canRemove, () => openDialog(<RemoveLabel file={file} label={label} />))}
        <button className="icon-button" aria-label={t(open ? "details.fold" : "details.unfold")} aria-expanded={open} onClick={() => setOpen(!open)}>
          <Icon name={open ? "up" : "down"} size={18} />
        </button>
      </div>
      {open && (
        <div className="label-card-body">
          {lacking && <LabelWarning words={t("labels.hasRequired")} />}
          {description && <p>{description}</p>}
          {label.learnMoreUri && (
            <a className="text-link" href={label.learnMoreUri} target="_blank" rel="noopener noreferrer">
              {t("labels.learnMore")}
            </a>
          )}
          <dl>
            {label.fields.filter((field) => fieldsShown(label).includes(field) || heldOf(on.fields[field.id]).length > 0).map((field) => (
              <div key={field.id}>
                <dt>{field.properties.displayName}</dt>
                <dd>
                  <ShownValue field={field} values={on.fields[field.id]} />
                </dd>
              </div>
            ))}
          </dl>
        </div>
      )}
    </section>
  );
}

function RemoveLabel({ file, label }: { file: DriveFile; label: Label }) {
  const { refresh, fail } = useDrive();
  const without = { id: file.id, labelInfo: { labels: file.labelInfo?.labels.filter((each) => each.id !== label.id) ?? [] } };
  const remove = () => void eachShown([file], () => without, () => labelsApi.modify(file.id, [{ labelId: label.id, removeLabel: true }]), { refused: refresh })
    .then(({ failed }) => (failed.length ? fail(failed[0].error) : refresh()));
  return (
    <ConfirmDialog danger title={t("labels.removeAsk", { name: label.properties.title })} action={t("labels.remove")} onConfirm={remove}>
      {t("labels.removeWhat")}
    </ConfirmDialog>
  );
}

function ShownValue({ field, values }: { field: Field; values: FieldValues | undefined }) {
  const held = heldOf(values);
  if (!held.length) return <>{t("labels.notSet")}</>;
  switch (kindOf(field)) {
    case "selection":
      return (
        <>
          {held.map((id) => {
            const choice = field.selectionOptions?.choices.find((each) => each.id === id);
            return choice && <Badge key={id} name={choice.properties.displayName} color={choice.properties.badgeConfig?.color} />;
          })}
        </>
      );
    case "user":
      return (
        <>
          {values?.user?.map((person) => (
            <span key={person.emailAddress} className="label-person" title={person.emailAddress}>
              <span className="avatar small" aria-hidden>
                {initials(person.displayName || person.emailAddress)}
              </span>
              {person.displayName || person.emailAddress}
            </span>
          ))}
        </>
      );
    case "date":
      return <>{dayOf(held[0], field.dateOptions?.dateFormatType === "SHORT_DATE")}</>;
    default:
      return <>{held[0]}</>;
  }
}

/** A day (YYYY-MM-DD) as the label has days shown. */
function dayOf(day: string, short: boolean): string {
  const [year, month, date] = day.split("-").map(Number);
  return new Date(year, month - 1, date).toLocaleDateString(language(), { dateStyle: short ? "short" : "long" });
}
