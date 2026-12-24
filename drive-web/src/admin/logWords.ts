// What the administrators' log says of each act, in the words the console's
// own screens have for what it names.
import { fromTo } from "@leafen/shared-web/fromTo";
import { formatFull } from "../format";
import { t, type MessageKey } from "../i18n";
import type { AdminAct } from "./adminApi";
import { audienceNamed } from "./AudienceList";
import { defaultLabelsSaid } from "./labels/DefaultLabels";
import { everySection, fieldsWithin, type Field, type Group } from "./schema";
import { organizationOf, shownBytes, type AdminData } from "./useAdmin";
import { labelled, listed } from "../i18n/joined";

/** The acts the log keeps, by the Reports API's names. */
export const events = {
  CREATE_APPLICATION_SETTING: "admin.log.settingCreated", CHANGE_APPLICATION_SETTING: "admin.log.settingChanged", DELETE_APPLICATION_SETTING: "admin.log.settingDeleted",
  REORDER_GROUP_BASED_POLICIES_EVENT: "admin.log.groupsReordered", TOGGLE_SERVICE_ENABLED: "admin.log.serviceToggled",
  CREATE_ORG_UNIT: "admin.log.unitCreated", EDIT_ORG_UNIT_NAME: "admin.log.unitRenamed", EDIT_ORG_UNIT_DESCRIPTION: "admin.log.unitDescribed",
  MOVE_ORG_UNIT: "admin.log.unitMoved", REMOVE_ORG_UNIT: "admin.log.unitRemoved", MOVE_USER_TO_ORG_UNIT: "admin.log.userMoved",
  CHANGE_DIRECTORY_VISIBILITY: "admin.log.visibility", CHANGE_ORGANIZATION_NAME: "admin.log.renamed", ADD_TRUSTED_DOMAINS: "admin.log.domainAdded",
  REMOVE_TRUSTED_DOMAINS: "admin.log.domainRemoved", CREATE_CUSTOM_DIRECTORY: "admin.log.customCreated", CHANGE_CUSTOM_DIRECTORY: "admin.log.customChanged",
  DELETE_CUSTOM_DIRECTORY: "admin.log.customDeleted", TRANSFER_DOCUMENT_OWNERSHIP: "admin.transfer.title", DRIVE_DATA_RESTORE: "admin.restoreData.title",
  CREATE_TARGET_AUDIENCE: "admin.log.audienceCreated", CHANGE_TARGET_AUDIENCE: "admin.log.audienceChanged", DELETE_TARGET_AUDIENCE: "admin.log.audienceDeleted",
  CREATE_TEMPLATE_CATEGORY: "admin.log.categoryCreated", CHANGE_TEMPLATE_CATEGORY: "admin.log.categoryChanged", DELETE_TEMPLATE_CATEGORY: "admin.log.categoryDeleted",
  CREATE_OUTSIDE_EDITOR: "admin.log.editorCreated", CHANGE_OUTSIDE_EDITOR: "admin.log.editorChanged", DELETE_OUTSIDE_EDITOR: "admin.log.editorDeleted",
  CREATE_TRUST_RULE: "admin.log.trustCreated", CHANGE_TRUST_RULE: "admin.log.trustChanged", DELETE_TRUST_RULE: "admin.log.trustDeleted", TURN_TRUST_RULES_ON: "trust.turnOn", TURN_TRUST_RULES_OFF: "trust.turnOff",
  CREATE_RETENTION_RULE: "admin.log.retentionCreated", CHANGE_RETENTION_RULE: "admin.log.retentionChanged", DELETE_RETENTION_RULE: "admin.log.retentionDeleted", CHANGE_RETENTION_SETTING: "admin.log.retentionSetting",
  CREATE_MATTER: "admin.log.matterCreated", CLOSE_MATTER: "admin.log.matterClosed", REOPEN_MATTER: "admin.log.matterReopened", DELETE_MATTER: "admin.log.matterDeleted", UNDELETE_MATTER: "admin.log.matterRestored",
  CREATE_HOLD: "admin.log.holdCreated", CHANGE_HOLD: "admin.log.holdChanged", DELETE_HOLD: "admin.log.holdDeleted", SEARCH_MATTER: "admin.log.matterSearched", VIEW_MATTER_FILE: "admin.log.matterFileViewed",
  CREATE_EXPORT: "admin.log.exportCreated", DOWNLOAD_EXPORT: "admin.log.exportDownloaded",
  CREATE_DATA_PROTECTION_RULE: "admin.log.ruleCreated", CHANGE_DATA_PROTECTION_RULE: "admin.log.ruleChanged", DELETE_DATA_PROTECTION_RULE: "admin.log.ruleDeleted",
  CREATE_DATA_PROTECTION_DETECTOR: "admin.log.detectorCreated", CHANGE_DATA_PROTECTION_DETECTOR: "admin.log.detectorChanged", DELETE_DATA_PROTECTION_DETECTOR: "admin.log.detectorDeleted",
  CREATE_LABEL: "admin.log.labelCreated", PUBLISH_LABEL: "admin.log.labelPublished", CHANGE_LABEL: "admin.log.labelChanged", DISABLE_LABEL: "admin.log.labelDisabled",
  ENABLE_LABEL: "admin.log.labelEnabled", DELETE_LABEL: "admin.log.labelDeleted", CHANGE_LABEL_PERMISSION: "admin.log.labelPermission",
  MOVE_SHARED_DRIVE_TO_ORG_UNIT: "admin.log.driveMoved", DELETE_SHARED_DRIVE: "admin.log.driveDeleted", RESTORE_SHARED_DRIVE: "admin.log.driveRestored",
} satisfies Record<string, MessageKey>;

export const eventName = (act: AdminAct) => (act.name in events ? t(events[act.name as keyof typeof events]) : act.name);
const parameter = (act: AdminAct, name: string) => act.parameters.find((each) => each.name === name)?.value ?? "";

const groups: Group[] = everySection.flatMap(({ section }) => section.groups);

/** A setting as the console's screens call it, from its name in the log: its type and field. */
function settingNamed(data: AdminData, name: string): { title: string; field?: Field } {
  const whole = groups.find((group) => group.type === name);
  if (whole) return { title: t(whole.title) };
  const at = name.lastIndexOf(".");
  const group = groups.find((each) => each.type === name.slice(0, at));
  const key = name.slice(at + 1);
  const field = group && fieldsWithin(group.fields).find((each) => each.key === key || (each.kind === "limit" && each.amount === key));
  if (field?.kind === "labels") return { title: t("admin.classification.title"), field };
  if (!group || !field) return { title: name };
  return { title: "label" in field && field.label ? `${t(group.title)} — ${t(field.label, { org: organizationOf(data) })}` : t(group.title), field };
}

/** A setting's value as the console's screens say it. */
function valueNamed(data: AdminData, value: string, field?: Field): string {
  if (field?.kind === "radio") {
    const option = field.options.find((each) => each.value === value);
    return option ? t(option.label, { org: organizationOf(data) }) : value;
  }
  if (field?.kind === "onoff") return t(value === "true" ? "admin.on" : "admin.off");
  if (field?.kind === "check") return t((value === "true") !== Boolean(field.invert) ? "admin.on" : "admin.off");
  if (field?.kind === "limit") return value === "true" || value === "false" ? t(value === "true" ? "admin.on" : "admin.off") : shownBytes(Number(value));
  if (field?.kind === "template") return data.defaultTemplates.find((each) => each.id === value)?.name ?? (value || t("admin.defaultTemplate.none"));
  if (field?.kind === "custom") return data.custom.find((each) => each.id === value)?.name ?? value;
  if (field?.kind === "audiences") return listed(value.split(", ").filter(Boolean).map((id) => audienceNamed(data, id)));
  if (field?.kind === "labels") return listed(defaultLabelsSaid(value.split(", ").filter(Boolean)).map((label) => labelled(label.name, label.value))) || t("admin.classification.none");
  if (field?.kind === "unit") return data.units.find((unit) => unit.orgUnitId === `id:${value}`)?.orgUnitPath ?? value;
  return value;
}

/** What was done to a label: what of it changed, or who may do what with it now. */
function labelTold(act: AdminAct): string {
  const of = (name: string) => parameter(act, name);
  const value = of("NEW_VALUE");
  const said: string[] = [];
  if (act.name === "CHANGE_LABEL_PERMISSION") {
    const roles: Record<string, MessageKey> = { READER: "admin.labels.may.READER", APPLIER: "admin.labels.may.APPLIER", NONE: "admin.log.labelRoleTaken" };
    said.push(fromTo(of("USER_EMAIL") || of("GROUP_NAME") || t("admin.log.everyone"), value in roles ? t(roles[value]) : value));
  } else if (of("LABEL_SETTING") === "COPY_MODE") said.push(t(`admin.labels.copy.${value as "ALWAYS_COPY"}`));
  else if (of("LABEL_SETTING") === "IN_DRIVE") said.push(labelled(t("admin.nav.driveDocs"), t(value === "true" ? "admin.on" : "admin.off")));
  else if (value) said.push(fromTo(t("admin.labels.rank"), value));
  return [of("LABEL_NAME"), ...said].filter(Boolean).join(" · ");
}

const retentionScopes = { DEFAULT: "vault.scope.default", ORG_UNIT: "vault.scope.unit", ALL_SHARED_DRIVES: "vault.scope.allDrives", SHARED_DRIVES: "vault.scope.drives" } as const;

/** What an act did, in a line: what it names and the value it left. */
export function told(data: AdminData, act: AdminAct): string {
  const of = (name: string) => parameter(act, name);
  if (of("LABEL_NAME")) return labelTold(act);
  // What was moved between units is what the act was done to; else the unit or group a setting was set on.
  const moved = of("USER_EMAIL") || of("SHARED_DRIVE_NAME");
  const target = moved || of("CATEGORY_NAME") || of("EDITOR_NAME") || of("RULE_NAME") || of("DETECTOR_NAME") || [of("MATTER_NAME"), of("HOLD_NAME") || of("EXPORT_NAME") || of("FILE_NAME")].filter(Boolean).join(" · ") || of("GROUP_NAME") || of("ORG_UNIT_NAME") || of("DOMAIN_NAME") || of("CUSTOM_DIRECTORY_NAME") || of("TARGET_AUDIENCE_NAME");
  const said: string[] = [];
  if (act.name === "TOGGLE_SERVICE_ENABLED") {
    const value = of("NEW_VALUE");
    said.push(labelled(t("admin.nav.driveDocs"), value === "INHERITED" ? t("admin.unset") : t(value === "true" ? "admin.on" : "admin.off")));
  } else if (act.name === "CHANGE_DIRECTORY_VISIBILITY") said.push(t(of("NEW_VALUE") === "true" ? "admin.groups.shown" : "admin.groups.hidden"));
  else if (of("SETTING_NAME")) {
    const { title, field } = settingNamed(data, of("SETTING_NAME"));
    const changed = act.parameters.some((each) => each.name === "OLD_VALUE") && act.name === "CHANGE_APPLICATION_SETTING";
    const now = of("NEW_VALUE") || changed ? valueNamed(data, of("NEW_VALUE"), field) : "";
    said.push(changed ? labelled(title, fromTo(valueNamed(data, of("OLD_VALUE"), field), now)) : now ? labelled(title, now) : title);
    if (of("GROUP_PRIORITIES")) said.push(of("GROUP_PRIORITIES"));
  } else if (of("BEGIN_DATE_TIME")) said.push(`${formatFull(of("BEGIN_DATE_TIME"))} – ${formatFull(of("END_DATE_TIME"))}`);
  else if (of("RULE_NAME") && of("NEW_VALUE")) said.push(t(of("NEW_VALUE") === "ACTIVE" ? "dlp.active" : "dlp.inactive"));
  else if (of("RULE_SCOPE")) {
    const scope = t(retentionScopes[of("RULE_SCOPE") as keyof typeof retentionScopes]), days = of("NEW_VALUE");
    said.push(days ? labelled(scope, days === "0" ? t("vault.forever") : t("vault.forDays", { days: Number(days), count: Number(days) })) : scope);
  }
  else if (act.name === "CHANGE_RETENTION_SETTING") said.push(t(of("NEW_VALUE") === "true" ? "vault.collaboratorsOn" : "vault.collaboratorsOff"));
  else if (act.name === "SEARCH_MATTER") said.push(of("NEW_VALUE"));
  else if (of("NEW_VALUE")) said.push(fromTo(moved && of("ORG_UNIT_NAME"), of("NEW_VALUE")));
  return [target, ...said].filter(Boolean).join(" · ");
}

/** What something was done through: the person's own hands, an agent's or a program's key, a synced folder, or an app. */
export const through = (caller: string) => t(caller === "USER" ? "admin.log.byHand" : caller === "KEY" ? "admin.log.byAgent" : caller === "DEVICE" ? "admin.log.byDevice" : "admin.log.byApp");
