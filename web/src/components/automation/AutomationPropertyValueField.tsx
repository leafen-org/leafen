"use client";

import { useTranslation } from "react-i18next";
import { NumberBox } from "../../../../shared-web/src/numberBox";
import type { AutomationAction, DbProperty, EditPropertyAutomationAction } from "@/lib/types";
import { usePageNames } from "@/lib/pageNames";
import { useAutomationRelationPages } from "./automationRelationRows";
import styles from "./automationActionEditor.module.css";
import { AppMultiSelect, AppSelect } from "@/components/AppSelect";
import { AutomationDateField } from "./AutomationDateValue";
import { AutomationCheckboxValues } from "./AutomationCheckboxValues";
import type { FormulaScopeName } from "@/components/database/formulaEditorModel";
import {
  AUTOMATION_WORDS_TYPES, AutomationNumberField, AutomationWordsField, automationWordsOf, automationWordsValue, type AutomationFormulaOpen,
} from "./AutomationWordsField";
import { automationWordsHoldNumber } from "./automationStepUnset";

export function AutomationPropertyValueField({
  action,
  number,
  properties,
  words,
  line,
  onChange,
}: {
  action: EditPropertyAutomationAction;
  number: number;
  properties: DbProperty[];
  /** Words take "@" and Σ (AutomationWordsField): what they mention, and Σ. */
  words?: { names: readonly FormulaScopeName[]; properties: DbProperty[]; onFormula: AutomationFormulaOpen };
  /**
   * In a page's line (a new page's, an edit's): its words say nothing while empty (a name "제목 없음") and a
   * number is their soft field with Σ; in "속성 편집"'s value window both say
   * "값 입력".
   */
  line?: boolean;
  onChange: (action: AutomationAction) => void;
}) {
  const pageNames = usePageNames();
  const { t, i18n } = useTranslation(["databaseView"]);
  const property = properties.find((candidate) => candidate.id === action.propertyId);
  const relationPages = useAutomationRelationPages(property?.config?.relationDatabaseId ?? property?.databaseId, property?.type === "relation");
  const literal = action.value.kind === "literal" ? action.value.value : undefined;
  const label = t("databaseView:valueForAction", { number });
  const updateLiteral = (value: unknown) => onChange({ ...action, value: { kind: "literal", value } });

  if (property?.type === "select" || property?.type === "status") {
    return (
      <AppSelect aria-label={label} value={typeof literal === "string" ? literal : ""} onChange={(event) => updateLiteral(event.target.value || null)}>
        <option value="">{t("databaseView:clearValue")}</option>
        {(property.config?.options ?? []).map((option) => <option key={option.id} value={option.id}>{option.name}</option>)}
      </AppSelect>
    );
  }
  if (property?.type === "multi_select") {
    const selected = Array.isArray(literal)
      ? literal.filter((item): item is string => typeof item === "string")
      : [];
    return (
      <AppMultiSelect aria-label={label} placeholder={t("databaseView:automationChooseValues")} values={selected} onChange={updateLiteral}>
        {(property.config?.options ?? []).map((option) => (
          <option key={option.id} value={option.id}>{option.name}</option>
        ))}
      </AppMultiSelect>
    );
  }
  if (property?.type === "relation") {
    const selected = Array.isArray(literal)
      ? literal.filter((item): item is string => typeof item === "string")
      : [];
    return (
      <AppMultiSelect aria-label={label} placeholder={t("databaseView:automationChooseValues")} values={selected} onChange={updateLiteral}>
        {(relationPages ?? []).map((row) => <option key={row.id} value={row.id}>{pageNames.title(row)}</option>)}
      </AppMultiSelect>
    );
  }
  // The list says "체크 표시되지 않음", "체크 표시됨" in flat rows; the sentence's chip then
  // "선택 취소됨", "선택됨".
  if (property?.type === "checkbox") return <AutomationCheckboxValues action={action} label={label} onChange={onChange} />;
  if (property?.type === "number" && line && words) {
    return <AutomationNumberField value={literal} label={label} onFormula={words.onFormula} onChange={updateLiteral} />;
  }
  // What says no number stays as it is typed, as a line's does, and the run reads it ("12원" is 12): it was the value that clears the property.
  if (property?.type === "number") {
    return <NumberBox optional language={i18n.language} aria-label={label} placeholder={t("databaseView:value")} takes={automationWordsHoldNumber}
      value={typeof literal === "number" ? literal : null} words={typeof literal === "string" ? literal : ""}
      onNumber={(typed, text) => updateLiteral(typed ?? (text.trim() ? text : null))} />;
  }
  // A date's value is a list, from a field where a line holds it (AutomationDateValue).
  if (property?.type === "date") {
    return <AutomationDateField action={action} label={label} onFormula={words?.onFormula} onChange={onChange} />;
  }
  // People are picked by name in their own window (AutomationPersonValue), from a card and from a line alike.
  if (property?.type === "verification") {
    const state = literal && typeof literal === "object" && "state" in literal
      ? String((literal as { state?: unknown }).state)
      : "unverified";
    return (
      <AppSelect
        aria-label={label}
        value={state === "verified" ? "verified" : "unverified"}
        onChange={(event) => updateLiteral({ state: event.target.value })}
      >
        <option value="unverified">{t("databaseView:unverified")}</option>
        <option value="verified">{t("databaseView:verified")}</option>
      </AppSelect>
    );
  }
  if (property?.type === "place") {
    const place = literal && typeof literal === "object" && !Array.isArray(literal)
      ? literal as { lat?: unknown; lon?: unknown }
      : {};
    // One that can't be read is kept as none that can be saved (automationStepUnset), and only an empty box takes its coordinate out.
    const updateCoordinate = (key: "lat" | "lon", typed: number | null, text: string) => {
      const parsed = typed ?? (text.trim() ? NaN : undefined);
      const lat = key === "lat" ? parsed : typeof place.lat === "number" ? place.lat : undefined;
      const lon = key === "lon" ? parsed : typeof place.lon === "number" ? place.lon : undefined;
      updateLiteral(lat === undefined && lon === undefined
        ? null
        : { ...(lat !== undefined ? { lat } : {}), ...(lon !== undefined ? { lon } : {}) });
    };
    return (
      <div className={styles.valueRow}>
        <NumberBox optional least={-90} most={90} language={i18n.language} aria-label={t("databaseView:latitudeForAction", { number })}
          value={typeof place.lat === "number" ? place.lat : null} onNumber={(lat, text) => updateCoordinate("lat", lat, text)} />
        <NumberBox optional least={-180} most={180} language={i18n.language} aria-label={t("databaseView:longitudeForAction", { number })}
          value={typeof place.lon === "number" ? place.lon : null} onNumber={(lon, text) => updateCoordinate("lon", lon, text)} />
      </div>
    );
  }
  if (words && property && AUTOMATION_WORDS_TYPES.has(property.type)) {
    return <AutomationWordsField words={automationWordsOf(action.value)} label={label} names={words.names} properties={words.properties}
      placeholder={!line ? t("databaseView:value") : property.type === "title" ? t("databaseView:untitled") : undefined} onFormula={words.onFormula} onChange={(text, spans) => onChange({ ...action, value: automationWordsValue(text, spans) })} />;
  }
  return <input aria-label={label} value={typeof literal === "string" ? literal : ""} onChange={(event) => updateLiteral(event.target.value)} />;
}
