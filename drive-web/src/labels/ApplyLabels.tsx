// Applying labels: to the files picked, one label and the values its fields
// get on every one of them; and one a file carries, its values changed. At most
// a hundred files at once.
import { useState } from "react";
import type { DriveFile } from "../api";
import { Dialog } from "../dialogs/Dialog";
import { eachShown } from "../files/doing";
import { told } from "../files/each";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";
import { LabelFields, type Filled } from "./LabelFields";
import { changeOf, heldOf, labelsApi, labelUsed, lacks, putLabel, useLabels, withLabel, type Field, type FileLabel, type Label } from "./labelsApi";
import { LabelPicker } from "./LabelPicker";

export const FILES_MOST = 100;

/**
 * Puts a label on files, or changes its values on them: shown on each at once, and after the server has it as it says
 * it is — a person's name by their address —, or as it was where it was refused.
 */
export const putOn = async (files: DriveFile[], label: Label, fields: Field[], filled: Filled, refused: () => void) => {
  const change = { labelId: label.id, fieldModifications: fields.map((field) => changeOf(field, filled[field.id])) };
  const values = Object.fromEntries(fields.map((field) => [field.id, filled[field.id]]));
  const shown = ({ id, labelInfo }: DriveFile, on?: FileLabel) => {
    const labels = withLabel(labelInfo?.labels, label, values);
    return { id, labelInfo: { labels: on ? putLabel(labels, on) : labels } };
  };
  const outcome = await eachShown(files, (file) => shown(file), (file) => labelsApi.modify(file.id, [change]),
    { answered: ({ modifiedLabels }, file) => shown(file, modifiedLabels[0]), refused });
  if (outcome.done.some(({ item }) => !item.labelInfo?.labels.some((each) => each.id === label.id))) labelUsed(label.id);
  return outcome;
};

/** The window that puts a label on the files picked; it closes as it is answered, and opens again with what was filled in where none of them took it. */
export function ApplyLabels({ files, first, had }: { files: DriveFile[]; /** One picked already. */ first?: Label; /** What was filled in. */ had?: Filled }) {
  const { closeDialog, reopenDialog, refresh, notify, fail } = useDrive();
  const labels = useLabels();
  const [label, setLabel] = useState<Label | null>(first ?? null);
  const [filled, setFilled] = useState<Filled>(had ?? {});
  const given = label?.fields.filter((field) => filled[field.id]?.length) ?? [];
  const apply = async () => {
    if (!label) return;
    closeDialog();
    const { done, failed } = await putOn(files, label, given, filled, refresh);
    if (!done.length) {
      reopenDialog(<ApplyLabels files={files} first={label} had={filled} />);
      return fail(failed[0].error);
    }
    notify(told(t("labels.applied", { count: done.length }), failed));
  };
  return (
    <Dialog
      title={
        <span className="label-dialog-head">
          <span className="label-dialog-mark">
            <Icon name="tag" size={18} />
          </span>
          {t("labels.add", { count: files.length })}
        </span>
      }
      wide="options"
      actions={
        <>
          <button className="text-button" onClick={closeDialog}>
            {t("dialog.cancel")}
          </button>
          <button className="text-button label-apply" disabled={!label} onClick={() => void apply()}>
            {t("labels.applyTo", { count: files.length })}
          </button>
        </>
      }
    >
      <div className={`label-frame${label ? "" : " picking"}`}>
        {label ? (
          <>
            <div className="label-frame-head">
              <Icon name="tag" size={20} />
              <span className="label-title">{label.properties.title}</span>
              <button className="text-button" onClick={() => (setLabel(null), setFilled({}))}>
                {t("labels.another")}
              </button>
            </div>
            {/* What the label asks for, said as long as it is being filled in: what is still empty is marked on its box. */}
            {lacks(label, () => false) && <LabelWarning words={t("labels.hasRequired")} />}
            <LabelFields label={label} filled={filled} onChange={setFilled} missing note={(field) => (filled[field.id]?.length ? t("labels.overwrites") : undefined)} />
          </>
        ) : (
          <LabelPicker labels={labels?.filter((each) => each.appliedCapabilities.canApply) ?? []} onPick={setLabel} stands="folds" />
        )}
      </div>
      {given.length > 0 && (
        <p className="label-note">
          <Icon name="info" size={20} /> {t("labels.overwritesFields", { count: given.length })}
        </p>
      )}
    </Dialog>
  );
}

/** The window that changes a label's values on a file; as the one above, it closes as it is answered. */
export function EditLabel({ file, label, on, had }: { file: DriveFile; label: Label; on?: FileLabel; /** What was filled in. */ had?: Filled }) {
  const { closeDialog, reopenDialog, refresh, fail } = useDrive();
  const [first] = useState<Filled>(() => Object.fromEntries(label.fields.map((field) => [field.id, heldOf(on?.fields[field.id])])));
  const [filled, setFilled] = useState(had ?? first);
  const changed = label.fields.filter((field) => filled[field.id].join("\n") !== first[field.id].join("\n"));
  const save = async () => {
    closeDialog();
    const { failed } = await putOn([file], label, changed, filled, refresh);
    if (!failed.length) return;
    reopenDialog(<EditLabel file={file} label={label} on={on} had={filled} />);
    fail(failed[0].error);
  };
  return (
    <Dialog
      title={
        <span className="label-dialog-head">
          <Icon name="tag" size={22} /> {label.properties.title}
        </span>
      }
      actions={
        <>
          <button className="text-button" onClick={closeDialog}>
            {t("dialog.cancel")}
          </button>
          <button className="pill-button primary" disabled={!changed.length} onClick={() => void save()}>
            {t("labels.save")}
          </button>
        </>
      }
    >
      {label.properties.description && <p className="label-about" data-own-words>{label.properties.description}</p>}
      {lacks(label, (field) => Boolean(filled[field.id]?.length)) && <LabelWarning words={t("labels.lacksRequired")} />}
      <LabelFields label={label} filled={filled} onChange={setFilled} />
    </Dialog>
  );
}

export function LabelWarning({ words }: { words: string }) {
  return (
    <p className="label-warning">
      <Icon name="info" size={20} /> {words}
    </p>
  );
}
