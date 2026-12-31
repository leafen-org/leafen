import { request } from "@/apiTransport";
import type { AppGroup, AppGroupList, AppTenancyPeople } from "@/appPlatformWire.generated";
import {
  organizationOperations, type OrganizationApp, type OrganizationAppGrant, type OrganizationAppList, type OrganizationAppSettings,
  type OrganizationAppSettingsInput,
} from "@/organizationWire.generated";
import type { Session } from "@/types";

export type { OrganizationApp, OrganizationAppGrant, OrganizationAppSettings } from "@/organizationWire.generated";

/** Who may use an app from now on, or the app turned off (on: false) or on again for those it was for (on: true). */
export type OrganizationAppChange = OrganizationAppGrant | { on: boolean };

// An organization's settings › Apps: the server's installed apps as this
// organization uses them, which its owner and IT admin turn on or off.
const path = (template: string, organizationId: string, installId = "") =>
  template.replace("{organizationId}", encodeURIComponent(organizationId)).replace("{installId}", encodeURIComponent(installId));

function organizationIdOf(tenancy: string) {
  return tenancy.startsWith("org:") ? tenancy.slice("org:".length) : tenancy;
}

/** The server's installed apps as this organization uses them. */
export function listOrganizationApps(session: Session, organizationId: string, signal?: AbortSignal) {
  return request<OrganizationAppList>(path(organizationOperations.listApps.path, organizationId),
    { method: organizationOperations.listApps.method, signal }, session);
}

/** Gives an app to everyone in the organization or to chosen people and groups, or turns it off or on again; off, its data and those it is for stay. */
export function setOrganizationAppGrant(session: Session, organizationId: string, installId: string, change: OrganizationAppChange) {
  return request<OrganizationApp>(path(organizationOperations.setAppGrant.path, organizationId, installId),
    { method: organizationOperations.setAppGrant.method, body: JSON.stringify(change) }, session);
}

/** Puts the organization's apps under strict mode or oversight, or takes them out. */
export function setOrganizationAppSettings(session: Session, organizationId: string, input: OrganizationAppSettingsInput) {
  return request<OrganizationAppSettings>(path(organizationOperations.setAppSettings.path, organizationId),
    { method: organizationOperations.setAppSettings.method, body: JSON.stringify(input) }, session);
}

/** The organization's people, for choosing who may use an app (the tenancy is the organization's own),
 * by name in the order the screen's language reads names (<html lang> follows it). */
export function listOrganizationAppPeople(session: Session, tenancy: string, query: string) {
  const search = new URLSearchParams({ q: query.trim(), ...(document.documentElement.lang ? { locale: document.documentElement.lang } : {}) });
  return request<AppTenancyPeople>(`${path(organizationOperations.appPeople.path, organizationIdOf(tenancy))}?${search}`,
    { method: organizationOperations.appPeople.method }, session);
}

/** The organization's groups, every window of them. */
export async function listOrganizationAppGroups(session: Session, tenancy: string, signal?: AbortSignal) {
  const groups: AppGroup[] = [];
  let cursor = "";
  do {
    const search = cursor ? `?${new URLSearchParams({ cursor })}` : "";
    const read = await request<AppGroupList>(`${path(organizationOperations.appGroups.path, organizationIdOf(tenancy))}${search}`,
      { method: organizationOperations.appGroups.method, signal }, session);
    groups.push(...read.groups);
    cursor = read.nextCursor ?? "";
  } while (cursor);
  return groups;
}
