import { i18next } from "@/i18n";
import type {
  DbProperty,
  FormViewConfig,
} from "./types";
import {
  createFormQuestion,
  formAskedQuestions,
  isFormQuestionOffered,
  isFormViewProperty,
} from "./formViewModel";
import { asciiDigitsText } from "./typedDigits";
import { dateOnWritersClock } from "./writerClock";
import { readTypedNumber } from "@/components/database/numberFormat";

export function createDefaultFormViewConfig(
  properties: DbProperty[],
  overrides: Partial<Pick<FormViewConfig, "title" | "description" | "icon" | "cover">> = {},
): FormViewConfig {
  const questions = properties
    .filter(isFormQuestionOffered)
    .sort((a, b) => a.position - b.position || a.id.localeCompare(b.id))
    .map(createFormQuestion);
  return {
    version: 1,
    title: overrides.title ?? "",
    description: overrides.description ?? "",
    icon: overrides.icon ?? "",
    cover: overrides.cover ?? "",
    questions,
    // A new form's button text and thanks are empty, showing the default words
    // in the reader's language ("제출", a thanks heading, a line that the answer went in),
    // and its thanks offer no "다른 응답 제출하기".
    submit: {
      buttonLabel: "",
      confirmationTitle: "",
      confirmationBody: "",
      buttonColor: "blue",
      showSubmitAnother: false,
    },
  };
}

// Forms made before kept these English words as their defaults; they show in
// the reader's language, as the defaults now do.
const OLD_DEFAULT_BUTTON_LABEL = "Submit";
const OLD_DEFAULT_CONFIRMATION_TITLE = "Thanks for your response";

/** The submit button's label as it shows: an empty one is the default word. */
export function formSubmitButtonLabel(label: string) {
  return label === OLD_DEFAULT_BUTTON_LABEL || !label.trim() ? i18next.t("formView:defaults.submit") : label;
}

/** A sent form's thanks as it shows: an empty title or body is the default words. */
export function formConfirmationShown(confirmation: { confirmationTitle: string; confirmationBody: string }) {
  const old = confirmation.confirmationTitle === OLD_DEFAULT_CONFIRMATION_TITLE;
  return {
    confirmationTitle: old || !confirmation.confirmationTitle.trim() ? i18next.t("formView:defaults.thanks") : confirmation.confirmationTitle,
    confirmationBody: confirmation.confirmationBody.trim() ? confirmation.confirmationBody : i18next.t("formView:defaults.submitted"),
  };
}

export function formRequiresWorkspaceAudience(
  form: FormViewConfig,
  properties: Array<Pick<DbProperty, "id" | "type">>,
) {
  const byId = new Map(properties.map((property) => [property.id, property]));
  return form.questions.some((question) => {
    const type = byId.get(question.propertyId)?.type;
    return type === "person" || type === "relation";
  });
}

function normalizedText(value: unknown) {
  return typeof value === "string" ? value.trim() : "";
}

/**
 * A number question's answer as the form reads it: text of digits, points, commas,
 * minus signs and an exponent's "e" alone, read as a number cell reads what
 * is typed into it (readTypedNumber) — "5,000,000" 5000000, "1,5" 1.5,
 * "1.234,56" 1234.56, "1e3" 1000, "5-" 5, "5.000.000" 5 in English,
 * 5000000 for one who writes a decimal comma as the cell reads it.
 * With anything else in it — a currency's sign or word, a space, a plus, a
 * slash, a letter — it is no number ("€5000", "5000원", "5 000 000", "+5",
 * "1/2", "5 Mio", "abc12"), which the form says under it. Digits of any
 * script read as theirs (asciiDigitsText). Null for nothing typed, undefined
 * for no number.
 */
export function readFormNumberAnswer(raw: unknown): number | null | undefined {
  if (typeof raw === "number") return Number.isFinite(raw) ? raw : undefined;
  const text = normalizedText(raw);
  if (!text) return null;
  const typed = asciiDigitsText(text).replace(/[−–]/gu, "-");
  return /^[\d.,eE-]+$/u.test(typed) ? readTypedNumber(typed) : undefined;
}

export function buildFormSubmissionAnswers(
  form: FormViewConfig,
  properties: Array<Pick<DbProperty, "id" | "type">>,
  values: Record<string, unknown>,
): Record<string, unknown> {
  const propertiesById = new Map(properties.map((property) => [property.id, property]));
  const answers: Record<string, unknown> = {};
  for (const question of formAskedQuestions(form, values)) {
    const property = propertiesById.get(question.propertyId);
    if (!property || !isFormViewProperty(property)) continue;
    const raw = values[property.id];
    // A time answered is the moment it names on the respondent's clock (writerClock.ts).
    if (property.type === "date" && raw && typeof raw === "object") {
      answers[property.id] = dateOnWritersClock(raw);
      continue;
    }
    if (property.type === "date" && typeof raw === "string" && raw.trim()) {
      answers[property.id] = dateOnWritersClock(raw.trim());
      continue;
    }
    if (property.type === "checkbox") {
      if (typeof raw === "boolean") answers[property.id] = raw;
      continue;
    }
    if (property.type === "files") {
      // The files sent for it, by id; the server makes them the page's.
      if (Array.isArray(raw)) {
        const ids = raw.flatMap((item) => item && typeof item === "object" && typeof (item as { fileId?: unknown }).fileId === "string"
          ? [(item as { fileId: string }).fileId] : []);
        if (ids.length) answers[property.id] = ids;
      }
      continue;
    }
    if (property.type === "place") {
      // A point, with the name and address typed for it.
      const place = raw && typeof raw === "object" ? raw as { lat?: unknown; lon?: unknown; name?: unknown; address?: unknown } : null;
      if (place && typeof place.lat === "number" && typeof place.lon === "number") {
        answers[property.id] = {
          lat: place.lat, lon: place.lon,
          ...(typeof place.name === "string" && place.name.trim() ? { name: place.name.trim() } : {}),
          ...(typeof place.address === "string" && place.address.trim() ? { address: place.address.trim() } : {}),
        };
      }
      continue;
    }
    if (property.type === "number") {
      // As the form checked it (readFormNumberAnswer).
      const number = readFormNumberAnswer(raw);
      if (typeof number === "number") answers[property.id] = number;
      continue;
    }
    if (property.type === "multi_select" || property.type === "person" || property.type === "relation") {
      if (!Array.isArray(raw)) continue;
      // As many as the question takes: its own most, if it sets one.
      const selectionLimit = question.maxSelections === undefined
        ? Number.MAX_SAFE_INTEGER
        : Math.max(0, Math.floor(question.maxSelections));
      if (raw.length > selectionLimit) {
        throw new Error("Form selection exceeds its authoritative bound.");
      }
      const ids = raw
        .filter((value): value is string => typeof value === "string")
        .map((value) => value.trim())
        .filter((value, index, all) => value.length > 0 && all.indexOf(value) === index)
        .slice(0, selectionLimit);
      if (ids.length > 0) answers[property.id] = ids;
      continue;
    }
    const text = normalizedText(raw);
    if (text) answers[property.id] = text;
  }
  return answers;
}
