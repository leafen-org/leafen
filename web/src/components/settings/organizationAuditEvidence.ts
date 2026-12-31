import { organizationDiscoveryExtents } from "@/organizationDiscoveryWire.generated";
import type { OrganizationSettingsAuditEvent } from "@/organizationWire.generated";
import { displayDate, displayDateTime } from "@/lib/displayDate";
import { labelled, listed, quoted } from "@/lib/sentenceGap";

type Translate = (key: string, options?: Record<string, unknown>) => string;

// The lines that say what they reached: a legal hold made, changed or
// released, here or through the management API, an evidence file and an audit
// log taken out, and a report of people's or pages' analytics asked for.
const REACHING = /(^|\.)legal_hold\.|^organization_discovery\.export$|^organization_audit\.export$|^notion_admin\.analytics_report\./u;

// What an analytics report tells of, by the kind the line keeps.
const REPORTED: Readonly<Record<string, string>> = { user_activity: "auditCallTarget.person", content_pages: "auditCallTarget.page" };

// From or until when: a moment, or a day where it was asked for by days.
const when = (value: string) => /^\d{4}-\d{2}-\d{2}$/u.test(value) ? displayDate(`${value}T00:00`) : displayDateTime(value);

export function saysWhatItReached(action: string) {
  return REACHING.test(action);
}

function named(value: unknown): Record<string, unknown>[] {
  return Array.isArray(value) ? value.filter((one): one is Record<string, unknown> => typeof one === "object" && one !== null) : [];
}

/**
 * What such a line reached: the whole organization, or the workspaces, pages
 * and people by name, and for a file what it was asked for — the hold, the
 * words, from when until when. The line keeps the first of many by name and
 * how many there are.
 */
export function reachedChange(event: OrganizationSettingsAuditEvent, t: Translate) {
  const { metadata } = event;
  if (!metadata) return "";
  const parts: string[] = [];
  const add = (label: string, names: string[], count: unknown) => {
    if (!names.length) return;
    const more = typeof count === "number" ? count - names.length : 0;
    parts.push(labelled(t(label), [listed(names), more > 0 ? t("auditEvidenceMore", { count: more }) : ""].filter(Boolean).join(" ")));
  };
  if (typeof metadata.legalHoldName === "string" && metadata.legalHoldName) parts.push(labelled(t("enterpriseLegalTitle"), metadata.legalHoldName));
  if (typeof metadata.query === "string" && metadata.query) parts.push(labelled(t("auditEvidenceQuery"), quoted(metadata.query)));
  const reported = REPORTED[String(metadata.reportType)];
  if (reported) parts.push(t(reported));
  if (metadata.extent === organizationDiscoveryExtents.page) parts.push(t("enterpriseDiscoveryExtentPage"));
  if (metadata.extent === organizationDiscoveryExtents.match) parts.push(t("enterpriseDiscoveryExtentMatch"));
  if (metadata.all === true) parts.push(t("enterpriseEntireOrganization"));
  const nameOf = ({ name, workspace }: Record<string, unknown>) => {
    const said = typeof name === "string" && name ? name : t(workspace ? "auditUntitled" : "auditTargetGone");
    return typeof workspace === "string" && workspace ? t("auditEvidencePage", { page: said, workspace }) : said;
  };
  add("enterpriseWorkspaces", named(metadata.workspaces).map(nameOf), metadata.workspaceCount);
  add("enterprisePages", named(metadata.pages).map(nameOf), metadata.pageCount);
  const people: unknown[] = Array.isArray(metadata.peopleNames) ? metadata.peopleNames : [];
  add("auditEvidencePeople", people.map((name) => (typeof name === "string" && name ? name : t("auditUnknownPerson"))), metadata.peopleCount);
  if (typeof metadata.since === "string") parts.push(labelled(t("auditEvidenceSince"), when(metadata.since)));
  if (typeof metadata.until === "string") parts.push(labelled(t("auditEvidenceUntil"), when(metadata.until)));
  if (metadata.withoutTrash === true) parts.push(t("auditEvidenceWithoutTrash"));
  return parts.join(" · ");
}
