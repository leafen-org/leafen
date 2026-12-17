// A label as people are given it to fill in, only to look at.
import { t } from "../../i18n";
import { LabelWarning } from "../../labels/ApplyLabels";
import { LabelFields } from "../../labels/LabelFields";
import { lacks, type Field, type Label } from "../../labels/labelsApi";

export function LabelPreview({ label }: { label: Label }) {
  // A draft's fields show as they will once they are published.
  const fields = label.fields
    .filter((field) => field.lifecycle.state !== "DISABLED")
    .map((field): Field => ({ ...field, lifecycle: { state: "PUBLISHED" }, displayHints: { disabled: false, shownInApply: true } }));
  const whole = { ...label, fields };
  return (
    <div className="label-preview" inert>
      <strong>{label.properties.title}</strong>
      {label.properties.description && <small>{label.properties.description}</small>}
      {fields.length === 0 && <em>{t("admin.labels.noFields")}</em>}
      {lacks(whole, () => false) && <LabelWarning words={t("labels.hasRequired")} />}
      <LabelFields label={whole} filled={{}} onChange={() => undefined} missing />
    </div>
  );
}
