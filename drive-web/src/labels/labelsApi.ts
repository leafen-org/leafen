// The organization's labels as the screens ask for them: Google's Drive
// Labels API for what a label is, its Drive API for the labels on files.
import { useEffect, useSyncExternalStore } from "react";
import { call, query, type DriveFile } from "../api";
import type { FileLabel, FileLabelField as FieldValues, LabelList, ModifyLabelsResponse } from "../filesWire.generated";
import { t } from "../i18n";

export type Color = { red?: number; green?: number; blue?: number };
export type LabelState = "UNPUBLISHED_DRAFT" | "PUBLISHED" | "DISABLED";
export type Choice = {
  id: string;
  properties: { displayName: string; description?: string; badgeConfig?: { color: Color } };
  lifecycle: { state: LabelState };
  displayHints: { disabled: boolean; shownInApply: boolean; hiddenInSearch?: boolean };
};
export type FieldKind = "text" | "integer" | "date" | "selection" | "user";
export type Field = {
  id: string;
  properties: { displayName: string; required?: boolean };
  lifecycle: { state: LabelState };
  displayHints: { disabled: boolean; shownInApply: boolean; hiddenInSearch?: boolean };
  textOptions?: object;
  integerOptions?: object;
  dateOptions?: { dateFormatType: "LONG_DATE" | "SHORT_DATE" };
  selectionOptions?: { listOptions?: { maxEntries: number }; choices: Choice[] };
  userOptions?: { listOptions?: { maxEntries: number } };
};
export type Label = {
  id: string;
  revisionId: string;
  properties: { title: string; description?: string };
  learnMoreUri?: string;
  lifecycle: { state: LabelState; hasUnpublishedChanges: boolean };
  displayHints: { disabled: boolean; shownInApply: boolean; priority: string };
  enabledAppSettings: { enabledApps: { app: string }[] };
  appliedCapabilities: { canRead: boolean; canApply: boolean; canRemove: boolean };
  appliedLabelPolicy?: { copyMode: CopyMode };
  fields: Field[];
};
export type CopyMode = "DO_NOT_COPY" | "ALWAYS_COPY" | "COPY_APPLIABLE";

/** A field's values on a file, as the Drive API's LabelField, and a label on a file: the drive's contract's (contracts/drive-files-wire.json). */
export type { FileLabel, FileLabelField as FieldValues } from "../filesWire.generated";

export const kindOf = (field: Field): FieldKind =>
  field.selectionOptions ? "selection" : field.userOptions ? "user" : field.dateOptions ? "date" : field.integerOptions ? "integer" : "text";
/** How many values a field takes. */
export const mostOf = (field: Field): number => (field.selectionOptions ?? field.userOptions)?.listOptions?.maxEntries ?? 1;
/** The field whose options are the label's badge. */
export const badgeField = (label: Label): Field | undefined => label.fields.find((field) => field.selectionOptions?.choices.some((choice) => choice.properties.badgeConfig));

/** A field's values as plain words, a person's their address: what the forms hold. */
export const heldOf = (values: FieldValues | undefined): string[] =>
  values?.text ?? values?.integer ?? values?.dateString ?? values?.selection ?? values?.user?.map((person) => person.emailAddress) ?? [];

const setters = { text: "setTextValues", integer: "setIntegerValues", date: "setDateValues", selection: "setSelectionValues", user: "setUserValues" } as const;
export type FieldChange = { fieldId: string; unsetValues?: true } & Partial<Record<(typeof setters)[FieldKind], string[]>>;
export const changeOf = (field: Field, values: string[]): FieldChange => {
  const held = values.map((value) => value.trim()).filter(Boolean);
  return held.length ? { fieldId: field.id, [setters[kindOf(field)]]: held } : { fieldId: field.id, unsetValues: true };
};

export const labelsApi = {
  list: () => call<{ labels: Label[] }>(`/drive/labels/v2/labels${query({ view: "LABEL_VIEW_FULL", publishedOnly: true })}`).then((answer) => answer.labels),
  onFile: (id: string) => call<LabelList>(`/drive/v3/files/${encodeURIComponent(id)}/listLabels`).then((answer) => answer.labels),
  modify: (id: string, changes: { labelId: string; removeLabel?: boolean; fieldModifications?: FieldChange[] }[]) =>
    call<ModifyLabelsResponse>(`/drive/v3/files/${encodeURIComponent(id)}/modifyLabels`, { method: "POST", body: JSON.stringify({ labelModifications: changes }) }),
};

// ---- the labels the person sees, read again when a minute has passed ----
let labels: Label[] | null = null;
let reading: Promise<void> | null = null;
let readAt = 0;
const listeners = new Set<() => void>();

/** Reads the labels, as they may have changed: `now` whatever was read before. */
export function readLabels(now = false): void {
  if (reading || (!now && Date.now() - readAt < 60_000)) return;
  readAt = Date.now();
  reading = labelsApi
    .list()
    .then(
      (read) => {
        labels = read;
        for (const listener of listeners) listener();
      },
      () => undefined,
    )
    .finally(() => {
      reading = null;
    });
}

/** The published labels the person sees, null until they are read: none where the organization has none. */
export function useLabels(): Label[] | null {
  useEffect(() => readLabels(), []);
  return useSyncExternalStore((listener) => (listeners.add(listener), () => listeners.delete(listener)), () => labels);
}

/** Whether the organization has labels the person sees, as far as they are read: without any, nothing speaks of them. */
export const hasLabels = (): boolean => Boolean(labels?.length);

/** The labels the person may put on files, as far as they are read. */
export const labelsToApply = (): Label[] => labels?.filter((label) => label.appliedCapabilities.canApply) ?? [];

// ---- what shows of the labels a file carries ----
export type Shown = { label: Label; on: FileLabel; choice?: Choice };

/** The labels a file carries with what shows of each: first those whose badge was picked, in the labels' own order. */
export function shownOf(carried: FileLabel[] | undefined, all: Label[] | null): Shown[] {
  if (!carried?.length || !all) return [];
  const shown = carried.flatMap((on): Shown[] => {
    const label = all.find((each) => each.id === on.id);
    if (!label) return [];
    const field = badgeField(label);
    const choice = field?.selectionOptions?.choices.find((each) => each.properties.badgeConfig && on.fields[field.id]?.selection?.includes(each.id));
    return [{ label, on, choice }];
  });
  return [...shown.filter((one) => one.choice), ...shown.filter((one) => !one.choice)];
}

/** A label in a word: its badge's option, or its name. */
export const wordOf = ({ label, choice }: Shown): string => choice?.properties.displayName ?? label.properties.title;

/** A file's labels as its row says them. */
export function saidLabels(file: DriveFile): string {
  const shown = shownOf(file.labelInfo?.labels, labels);
  if (!shown.length) return "";
  return [t("labels.said", { name: wordOf(shown[0]) }), shown.length > 1 && t("labels.saidMore", { count: shown.length - 1 })].filter(Boolean).join(", ");
}

/** The fields shown of a label on a file or in a form: those taking values, a disabled one while it is let. */
export const fieldsShown = (label: Label): Field[] => label.fields.filter((field) => field.lifecycle.state !== "UNPUBLISHED_DRAFT" && field.displayHints.shownInApply);
/** Whether a field the label asks for has no value. */
export const lacks = (label: Label, has: (field: Field) => boolean): boolean => fieldsShown(label).some((field) => field.properties.required && !has(field));

// ---- the Labels section of the details, open or not, and the ask to show it ----
let section = { open: false, asked: 0 };
const watchers = new Set<() => void>();
function setSection(next: typeof section) {
  section = next;
  for (const watcher of watchers) watcher();
}
export const toggleLabelSection = () => setSection({ ...section, open: !section.open });
/** Opens the section and brings it into view. */
export const showLabelSection = () => setSection({ open: true, asked: section.asked + 1 });
export const useLabelSection = () => useSyncExternalStore((watcher) => (watchers.add(watcher), () => watchers.delete(watcher)), () => section);
