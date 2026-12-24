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
import { heldByNone } from "../shell/keyboardPlace";
import { useDrive } from "../state";
import { EditLabel, LabelWarning, putOn } from "./ApplyLabels";
import { Badge } from "./chips";
import { LabelPicker } from "./LabelPicker";
import {
  fieldsShown, heldOf, kindOf, labelSectionShown, labelsApi, lacks, shownOf, toggleLabelSection, useLabels, useLabelSection, type Field, type FieldValues, type FileLabel, type Label,
} from "./labelsApi";

export function LabelSection({ file }: { file: DriveFile }) {
  const labels = useLabels();
  const { open, asked } = useLabelSection();
  const box = useRef<HTMLElement>(null);
  const show = () => box.current?.scrollIntoView({ block: "start" });
  const wanted = asked === file.id && Boolean(labels?.length);
  useEffect(() => void (wanted && show()), [wanted]);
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
          <LabelCards key={file.id} file={file} labels={labels} onRead={wanted ? () => (show(), labelSectionShown()) : undefined} />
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
      {labels && <LabelCards key={file.id} file={file} labels={labels} />}
    </aside>
  );
}

function LabelCards({ file, labels, onRead }: {
  file: DriveFile; labels: Label[];
  /** The section was asked for: once its labels are read the keyboard comes to the button that puts one on, and this is told. */
  onRead?: () => void;
}) {
  const { dialog, openDialog, tick, refresh, fail } = useDrive();
  const [carried, setCarried] = useState<FileLabel[] | null>(null);
  const [adding, setAdding] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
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
  useEffect(() => {
    if (!onRead || carried === null) return;
    // Where none may be put on, the button takes no key: the section's head has it.
    (button.current?.disabled === false ? button.current : button.current?.closest("section")?.querySelector<HTMLElement>(".detail-head"))?.focus({ preventScroll: true });
    onRead();
  }, [onRead, carried]);
  // A label taken off takes the button that asked for it: once its question closes, the keyboard is on the one that puts one on.
  const count = useRef(0);
  const taken = useRef(false);
  useEffect(() => {
    taken.current ||= shown.length < count.current;
    count.current = shown.length;
    if (!taken.current || dialog) return;
    taken.current = false;
    window.setTimeout(() => heldByNone() && button.current?.focus({ preventScroll: true }));
  }, [shown.length, dialog]);
  const add = async (label: Label) => {
    setAdding(false);
    const { done, failed } = await putOn([whole], label, [], {}, refresh);
    if (failed.length) return fail(failed[0].error);
    if (fieldsShown(label).length) openDialog(<EditLabel file={file} label={label} on={done[0].result.modifiedLabels[0]} />);
  };
  return (
    <>
      {adding ? (
        <LabelPicker labels={left} onPick={(label) => void add(label)} onLeave={() => setAdding(false)} />
      ) : (
        <button ref={button} className="outline-button label-add" disabled={!may || carried === null || !left.length} onClick={() => setAdding(true)}>
          <Icon name="plus" size={20} /> {t("labels.apply")}
        </button>
      )}
      {carried !== null && !shown.length && (
        <p className="label-none">
          {t("labels.noneYet")}
          <span>{t("labels.whatFor")}</span>
        </p>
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
    .then(({ failed }) => failed.length && fail(failed[0].error));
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
          {values?.user?.map((person) => {
            const name = person.displayName || person.emailAddress || t("people.unknown");
            return (
              <span key={person.permissionId} className="label-person" title={person.emailAddress || undefined}>
                <span className="avatar small" aria-hidden>
                  {initials(name)}
                </span>
                {name}
              </span>
            );
          })}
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
