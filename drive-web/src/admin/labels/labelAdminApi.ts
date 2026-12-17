// The label manager's calls: Google's Drive Labels API with the
// administrator's access, which reads and writes a label's draft.
import { call, query } from "../../api";
import type { Choice, Color, CopyMode, Field, Label } from "../../labels/labelsApi";

export type AdminLabel = Label & { /** Whether it is put on new files by default, and so can't be changed. */ lockStatus?: { locked: boolean }; creator: { person: string }; createTime: string; revisionCreator: { person: string }; revisionCreateTime: string };
export type Role = "READER" | "APPLIER";
export type LabelPermission = { name: string; role: Role; audience?: string; person?: string; group?: string; email?: string; leafenName?: string };

type ChoiceProperties = { displayName: string; description?: string; badgeConfig?: { color: Color }; insertBeforeChoice?: string };
type KindOptions = {
  textOptions?: object;
  integerOptions?: object;
  dateOptions?: { dateFormatType: string };
  userOptions?: object;
  selectionOptions?: { listOptions?: { maxEntries: number }; choices: { properties: ChoiceProperties }[] };
};
export type NewField = { properties: { displayName: string; required?: boolean } } & KindOptions;
/** The changes a delta makes, by their names in the API. */
export type Change =
  | { updateLabel: { properties: { title: string; description: string }; learnMoreUri: string } }
  | { createField: { field: NewField } }
  | { updateField: { id: string; updateMask?: string; properties: { displayName: string; required: boolean; insertBeforeField?: string } } }
  | { updateFieldType: { id: string } & KindOptions }
  | { enableField: { id: string } }
  | { disableField: { id: string; disabledPolicy: { hideInSearch: boolean; showInApply: boolean } } }
  | { deleteField: { id: string } }
  | { createSelectionChoice: { fieldId: string; choice: { properties: ChoiceProperties } } }
  | { updateSelectionChoiceProperties: { fieldId: string; id: string; updateMask?: string; properties: ChoiceProperties } }
  | { enableSelectionChoice: { fieldId: string; id: string } }
  | { disableSelectionChoice: { fieldId: string; id: string; disabledPolicy: { hideInSearch: boolean; showInApply: boolean } } }
  | { deleteSelectionChoice: { fieldId: string; id: string } };

const labels = "/drive/labels/v2/labels";
const admin = query({ useAdminAccess: true, view: "LABEL_VIEW_FULL" });
const post = <T = AdminLabel>(path: string, body: object = {}) => call<T>(`${labels}${path}${admin}`, { method: "POST", body: JSON.stringify({ useAdminAccess: true, ...body }) });
const apps = (drive: boolean) => ({ enabledApps: drive ? [{ app: "DRIVE" }] : [] });

export const labelAdminApi = {
  list: () => call<{ labels: AdminLabel[] }>(`${labels}${admin}`).then((answer) => answer.labels),
  /** What is published of each. */
  published: () => call<{ labels: AdminLabel[] }>(`${labels}${admin}&publishedOnly=true`).then((answer) => answer.labels),
  /** A label's draft, or what is published of it. */
  get: (id: string, revision: "latest" | "published" = "latest") => call<AdminLabel>(`${labels}/${encodeURIComponent(id)}@${revision}${admin}`),
  create: (title: string) => post("", { labelType: "ADMIN", properties: { title }, enabledAppSettings: apps(false) }),
  delta: (id: string, requests: Change[]) => post<{ updatedLabel: AdminLabel }>(`/${id}:delta`, { requests }).then((answer) => answer.updatedLabel),
  publish: (id: string) => post(`/${id}:publish`),
  disable: (id: string) => post(`/${id}:disable`, { disabledPolicy: { hideInSearch: false, showInApply: false } }),
  enable: (id: string) => post(`/${id}:enable`),
  copyMode: (id: string, copyMode: CopyMode) => post(`/${id}:updateLabelCopyMode`, { copyMode }),
  useInDrive: (id: string, drive: boolean) => post(`/${id}:updateLabelEnabledAppSettings`, { enabledAppSettings: apps(drive) }),
  rank: (id: string, rank: number) => post(`/${id}:leafenRank`, { rank }),
  remove: (id: string) => call(`${labels}/${encodeURIComponent(id)}${admin}`, { method: "DELETE" }),
  permissions: (id: string) => call<{ labelPermissions: LabelPermission[] }>(`${labels}/${encodeURIComponent(id)}/permissions${admin}`).then((answer) => answer.labelPermissions),
  permit: (id: string, who: { audience: string } | { email: string } | { group: string }, role: Role) => post<unknown>(`/${id}/permissions`, { ...who, role }),
  forbid: (id: string, permission: LabelPermission) => call(`${labels}/${encodeURIComponent(id)}/permissions/${encodeURIComponent(permission.name.split("/").pop() ?? "")}${admin}`, { method: "DELETE" }),
};

export const inDrive = (label: Label) => label.enabledAppSettings.enabledApps.some((each) => each.app === "DRIVE");
/** Whether a label's field is its badge's list. */
export const badged = (field: Field) => Boolean(field.selectionOptions?.choices.some((choice) => choice.properties.badgeConfig));

/** The colours a badge is given, the original's ten: their names and parts of red, green and blue. */
const tint = (red: number, green: number, blue: number): Color => ({ red: red / 255, green: green / 255, blue: blue / 255 });
export const badgeColors = [
  { name: "lightGray", color: tint(189, 193, 198) },
  { name: "lightGreen", color: tint(168, 218, 181) },
  { name: "sky", color: tint(174, 203, 250) },
  { name: "lightYellow", color: tint(253, 226, 147) },
  { name: "lightRed", color: tint(246, 174, 169) },
  { name: "darkGray", color: tint(60, 64, 67) },
  { name: "darkGreen", color: tint(24, 128, 56) },
  { name: "darkBlue", color: tint(26, 115, 232) },
  { name: "darkYellow", color: tint(251, 188, 4) },
  { name: "darkRed", color: tint(217, 48, 37) },
] as const;
const near = (one: Color, other: Color) => (["red", "green", "blue"] as const).every((part) => Math.abs((one[part] ?? 0) - (other[part] ?? 0)) < 0.02);
export const colorName = (choice: Choice) => badgeColors.find((each) => choice.properties.badgeConfig && near(each.color, choice.properties.badgeConfig.color))?.name;

/** What a choice says, as a change takes it back. */
export const choiceProperties = ({ properties: { displayName, description, badgeConfig } }: Choice): ChoiceProperties => ({
  displayName,
  description,
  badgeConfig: badgeConfig && { color: badgeConfig.color },
});
