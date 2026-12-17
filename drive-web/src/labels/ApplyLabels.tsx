// Applying labels: to the files picked, one label and the values its fields
// get on every one of them; and one a file carries, its values changed. As
// the original, at most a hundred files at once.
import { useState } from "react";
import type { DriveFile } from "../api";
import { Dialog } from "../dialogs/Dialog";
import { eachItem, told } from "../files/each";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";
import { LabelFields, type Filled } from "./LabelFields";
import { changeOf, heldOf, labelsApi, lacks, useLabels, type FileLabel, type Label } from "./labelsApi";
import { LabelPicker } from "./LabelPicker";

export const FILES_MOST = 100;

/** The window that puts a label on the files picked. */
export function ApplyLabels({ files, first }: { files: DriveFile[]; /** One picked already. */ first?: Label }) {
  const { closeDialog, refresh, notify, fail } = useDrive();
  const labels = useLabels();
  const [label, setLabel] = useState<Label | null>(first ?? null);
  const [filled, setFilled] = useState<Filled>({});
  const [busy, setBusy] = useState(false);
  const given = label?.fields.filter((field) => filled[field.id]?.length) ?? [];
  const apply = async () => {
    if (!label || busy) return;
    setBusy(true);
    const change = { labelId: label.id, fieldModifications: given.map((field) => changeOf(field, filled[field.id])) };
    const { done, failed } = await eachItem(files, (file) => labelsApi.modify(file.id, [change]));
    setBusy(false);
    if (!done.length) return fail(failed[0].error);
    closeDialog();
    refresh();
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
          <button className="text-button label-apply" disabled={!label || busy} onClick={() => void apply()}>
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
            {lacks(label, (field) => Boolean(filled[field.id]?.length)) && <LabelWarning words={t("labels.hasRequired")} />}
            <LabelFields label={label} filled={filled} onChange={setFilled} missing note={(field) => (filled[field.id]?.length ? t("labels.overwrites") : undefined)} />
          </>
        ) : (
          <LabelPicker labels={labels?.filter((each) => each.appliedCapabilities.canApply) ?? []} onPick={setLabel} folds />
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

/** The window that changes a label's values on a file. */
export function EditLabel({ file, label, on }: { file: DriveFile; label: Label; on?: FileLabel }) {
  const { closeDialog, refresh, fail } = useDrive();
  const [first] = useState<Filled>(() => Object.fromEntries(label.fields.map((field) => [field.id, heldOf(on?.fields[field.id])])));
  const [filled, setFilled] = useState(first);
  const [busy, setBusy] = useState(false);
  const changed = label.fields.filter((field) => filled[field.id].join("\n") !== first[field.id].join("\n"));
  const save = async () => {
    setBusy(true);
    try {
      await labelsApi.modify(file.id, [{ labelId: label.id, fieldModifications: changed.map((field) => changeOf(field, filled[field.id])) }]);
      closeDialog();
      refresh();
    } catch (error) {
      fail(error);
      setBusy(false);
    }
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
          <button className="pill-button primary" disabled={!changed.length || busy} onClick={() => void save()}>
            {t("labels.save")}
          </button>
        </>
      }
    >
      {label.properties.description && <p className="label-about">{label.properties.description}</p>}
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
