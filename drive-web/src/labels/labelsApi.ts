// The organization's labels as the screens ask for them: Google's Drive
// Labels API for what a label is, its Drive API for the labels on files.
import { useEffect, useSyncExternalStore } from "react";
import { call, query, type DriveFile } from "../api";
import type { FileLabel, FileLabelField as FieldValues, LabelList, LabelModification, ModifyLabelsRequest, ModifyLabelsResponse } from "../filesWire.generated";
import type {
  Label as DriveLabel, LabelAppliedPolicy, LabelBadgeConfig, LabelChoice, LabelChoiceProperties, LabelColor, LabelField, LabelFieldDisplayHints, LabelLifecycle,
  LabelSelectionOptions, ListLabelsResponse,
} from "../labelsWire.generated";
import { t } from "../i18n";
import { meet, nameOf } from "../people";
import { listed } from "../i18n/joined";

export type Color = LabelColor;
export type LabelState = LabelLifecycle["state"];
/** An option as the screens show it: as the server answers it, or as a draft's change makes it. */
export type Choice = Omit<LabelChoice, "properties"> & {
  properties: Omit<LabelChoiceProperties, "badgeConfig"> & { badgeConfig?: Pick<LabelBadgeConfig, "color"> & Partial<LabelBadgeConfig> };
};
export type FieldKind = "text" | "integer" | "date" | "selection" | "user";
/** A field as the screens show it: as the server answers it, or as a draft's preview makes it. */
export type Field = Omit<LabelField, "displayHints" | "selectionOptions"> & {
  displayHints: Pick<LabelFieldDisplayHints, "disabled" | "shownInApply"> & Partial<LabelFieldDisplayHints>;
  selectionOptions?: Omit<LabelSelectionOptions, "choices"> & { choices: Choice[] };
};
/** A label as the screens read it, whole (view=LABEL_VIEW_FULL). */
export type Label = Omit<DriveLabel, "fields" | "lifecycle"> & { fields: Field[]; lifecycle: LabelLifecycle & { hasUnpublishedChanges: boolean } };
export type CopyMode = LabelAppliedPolicy["copyMode"];

/** A field's values on a file, as the Drive API's LabelField, and a label on a file: the drive's contract's (contracts/drive-files-wire.json). */
export type { FileLabel, FileLabelField as FieldValues } from "../filesWire.generated";

export const kindOf = (field: Field): FieldKind =>
  field.selectionOptions ? "selection" : field.userOptions ? "user" : field.dateOptions ? "date" : field.integerOptions ? "integer" : "text";
/** How many values a field takes. */
export const mostOf = (field: Field): number => (field.selectionOptions ?? field.userOptions)?.listOptions?.maxEntries ?? 1;
/** The field whose options are the label's badge. */
export const badgeField = (label: Label): Field | undefined => label.fields.find((field) => field.selectionOptions?.choices.some((choice) => choice.properties.badgeConfig));

/** A field's values as plain words, a person's their account: what the forms hold. */
export const heldOf = (values: FieldValues | undefined): string[] =>
  values?.text ?? values?.integer ?? values?.dateString ?? values?.selection ?? values?.user?.map((person) => person.permissionId) ?? [];

const setters = { text: "setTextValues", integer: "setIntegerValues", date: "setDateValues", selection: "setSelectionValues", user: "setUserValues" } as const;
export type FieldChange = { fieldId: string; unsetValues?: true } & Partial<Record<(typeof setters)[FieldKind], string[]>>;
export const changeOf = (field: Field, values: string[]): FieldChange => {
  const held = values.map((value) => value.trim()).filter(Boolean);
  return held.length ? { fieldId: field.id, [setters[kindOf(field)]]: held } : { fieldId: field.id, unsetValues: true };
};

const kinds = { text: "text", integer: "integer", date: "dateString", selection: "selection", user: "user" } as const;
/** A field's values as they will be on a file: a person by the name they were picked by. */
function valuesOf(field: Field, values: string[]): FieldValues {
  const held = values.map((value) => value.trim()).filter(Boolean);
  const kind = kinds[kindOf(field)];
  const people = held.map((permissionId) => ({ kind: "drive#user" as const, displayName: nameOf(permissionId), emailAddress: "", me: false, permissionId }));
  return { kind: "drive#labelField", id: field.id, valueType: kind, [kind]: kind === "user" ? people : held };
}

/** A file's labels as they are with one on it, those of its fields filled in changed and the others as they were. */
export function withLabel(carried: FileLabel[] | undefined, label: Label, filled: Record<string, string[]>): FileLabel[] {
  const all = carried ?? [];
  const on = all.find((each) => each.id === label.id) ?? { kind: "drive#label" as const, id: label.id, revisionId: label.revisionId, fields: {} };
  const fields = { ...on.fields };
  for (const field of label.fields) {
    if (!filled[field.id]) continue;
    if (filled[field.id].some((value) => value.trim())) fields[field.id] = valuesOf(field, filled[field.id]);
    else delete fields[field.id];
  }
  return putLabel(all, { ...on, fields, leafenByDefault: undefined });
}

/** A file's labels with one of them as the server says it is, or with it put on. */
export const putLabel = (carried: FileLabel[], on: FileLabel): FileLabel[] =>
  carried.some((each) => each.id === on.id) ? carried.map((each) => (each.id === on.id ? on : each)) : [...carried, on];

/** Labels as they were read, those their fields hold met: the forms hold them by their accounts alone. */
const meeting = (labels: FileLabel[]): FileLabel[] => {
  meet(labels.flatMap((label) => Object.values(label.fields).flatMap((field) => field.user ?? [])));
  return labels;
};

export const labelsApi = {
  list: () => call<ListLabelsResponse>(`/drive/labels/v2/labels${query({ view: "LABEL_VIEW_FULL", publishedOnly: true })}`).then((answer) => answer.labels as Label[]),
  onFile: (id: string) => call<LabelList>(`/drive/v3/files/${encodeURIComponent(id)}/listLabels`).then((answer) => meeting(answer.labels)),
  modify: (id: string, changes: LabelModification[]) =>
    // Its window closes before the answer: the change goes on though the page, or the editor's pane it is in, is left meanwhile.
    call<ModifyLabelsResponse>(`/drive/v3/files/${encodeURIComponent(id)}/modifyLabels`, { method: "POST", keepalive: true, body: JSON.stringify({ labelModifications: changes } satisfies ModifyLabelsRequest) })
      .then((answer) => (meeting(answer.modifiedLabels), answer)),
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

/** Whether there may be labels: some read, or none read yet. */
export const labelsMayBe = (): boolean => labels === null || labels.length > 0;

/** How many labels are offered as those used lately. */
const LATELY = 5;
/** Of labels, those the person put on files themselves lately, the last first: offered before the others wherever one is picked. */
export const usedLately = (of: Label[]): Label[] => {
  const when = (label: Label) => label.leafenAppliedByMeTime ?? "";
  return of.filter(when).sort((one, other) => (when(one) < when(other) ? 1 : when(one) > when(other) ? -1 : 0)).slice(0, LATELY);
};
/** Says the person has just put a label on a file, before the labels are read again. */
export function labelUsed(id: string): void {
  labels = labels?.map((label) => (label.id === id ? { ...label, leafenAppliedByMeTime: new Date().toISOString() } : label)) ?? null;
  for (const listener of listeners) listener();
}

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
  return listed([t("labels.said", { name: wordOf(shown[0]) }), ...(shown.length > 1 ? [t("labels.saidMore", { count: shown.length - 1 })] : [])]);
}

/** The fields shown of a label on a file or in a form: those taking values, a disabled one while it is let. */
export const fieldsShown = (label: Label): Field[] => label.fields.filter((field) => field.lifecycle.state !== "UNPUBLISHED_DRAFT" && field.displayHints.shownInApply);
/** Whether a field the label asks for has no value. */
export const lacks = (label: Label, has: (field: Field) => boolean): boolean => fieldsShown(label).some((field) => field.properties.required && !has(field));

// ---- the Labels section of the details, open or not, and the item it was asked to be shown of ----
let section: { open: boolean; asked: string | null } = { open: false, asked: null };
const watchers = new Set<() => void>();
function setSection(next: typeof section) {
  section = next;
  for (const watcher of watchers) watcher();
}
export const toggleLabelSection = () => setSection({ ...section, open: !section.open });
/** Opens the section of an item's details, brought into view with the keyboard on its button; the items after it open at their top. */
export const showLabelSection = (id: string) => setSection({ open: true, asked: id });
export const labelSectionShown = () => setSection({ ...section, asked: null });
export const useLabelSection = () => useSyncExternalStore((watcher) => (watchers.add(watcher), () => watchers.delete(watcher)), () => section);
