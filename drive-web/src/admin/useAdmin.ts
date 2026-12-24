// What the console reads once, and after a change what it changed: the
// organization, its units (the top one first) with how many people each
// holds, the company's groups, the settings set on units and groups with the
// services' defaults, the allowlisted domains, the custom directories, the
// target audiences, the shared drives and the default templates. People are read a page at a time where they are shown (usePages).
import { useCallback, useEffect, useState } from "react";
import { adminApi, defaultTemplates, type AdminDrive, type AdminGroup, type CustomDirectory, type DefaultTemplate, type OrgUnit, type Overview, type Policy, type TargetAudience } from "./adminApi";
import { serviceStatus, type Values } from "./schema";
import { REAUTH_REQUIRED } from "@leafen/shared-web/reauth";
import { told, type Each } from "../files/each";
import { formatSize } from "../format";
import { t } from "../i18n";
import { ApiError, saidOf } from "../refusals";

export type AdminData = {
  organizationName: string;
  root: OrgUnit;
  units: OrgUnit[];
  overview: Overview;
  groups: AdminGroup[];
  policies: Policy[];
  defaults: Record<string, Values>;
  allowlist: string[];
  custom: CustomDirectory[];
  audiences: TargetAudience[];
  drives: AdminDrive[];
  defaultTemplates: DefaultTemplate[];
};

export type Notify = (text: string) => void;

/** What the console reads, each on its own and again by itself. */
const readers = {
  organization: () => adminApi.customer().then((customer) => ({ organizationName: customer.postalAddress.organizationName })),
  units: () => Promise.all([adminApi.root(), adminApi.units()]).then(([root, units]) => ({ root, units: [root, ...units] })),
  overview: () => adminApi.overview().then((overview) => ({ overview })),
  groups: () => adminApi.allGroups().then((groups) => ({ groups })),
  policies: () => adminApi.policies().then((policies) => ({
    policies: policies.policies, defaults: Object.fromEntries(Object.entries(policies.defaults).map(([type, value]) => [type.replace(/^settings\//, ""), value])),
  })),
  allowlist: () => adminApi.allowlist().then((allowlist) => ({ allowlist })),
  custom: () => adminApi.customDirectories().then((custom) => ({ custom })),
  audiences: () => adminApi.audiences().then((audiences) => ({ audiences })),
  drives: () => adminApi.drives().then((drives) => ({ drives })),
  defaultTemplates: () => defaultTemplates.list().then((templates) => ({ defaultTemplates: templates })),
} satisfies Record<string, () => Promise<Partial<AdminData>>>;
type Part = keyof typeof readers;

/** Reads again what a change changed, named by whoever made it. */
export type Reload = (...parts: Part[]) => void;

/** What a screen of the console is given. */
export type ScreenProps = { data: AdminData; reload: Reload; notify: Notify; open: (path: string) => void };

/** Says what went wrong, in the drive's words for a refusal (refusals.ts) or a screen's own for a reason. */
export const failed = (notify: Notify, own?: Parameters<typeof saidOf>[1]) => (error: unknown) => notify(saidOf(error, own));

/**
 * Says what one action on several (eachItem) did: what was done, in a line for how many, then what wasn't; with none
 * done, why the first wasn't. Whatever it says, the screen that asked reads its list again.
 */
export function saidEach(notify: Notify, line: (count: number) => string, outcome: Each<unknown, unknown>): void {
  if (outcome.done.length) notify(told(line(outcome.done.length), outcome.failed));
  else if (outcome.failed.length) failed(notify)(outcome.failed[0].error);
}

/** Why the console shows nothing: in words, and whether its person is to prove it is them first. */
export type Problem = { said: string; shut: boolean };

export function useAdminData(): [AdminData | null, Problem | null, Reload, () => void] {
  const [data, setData] = useState<AdminData | null>(null);
  const [problem, setProblem] = useState<Problem | null>(null);
  const load = useCallback<Reload>((...parts) => {
    Promise.all(parts.map((part): Promise<Partial<AdminData>> => readers[part]()))
      // All of it at first, then each part in the place of the one before.
      .then((read) => setData((now) => Object.assign({}, now, ...read) as AdminData),
        (error: unknown) => setProblem({ said: saidOf(error), shut: error instanceof ApiError && error.reason === REAUTH_REQUIRED }));
  }, []);
  const loadAll = useCallback(() => (setProblem(null), load(...(Object.keys(readers) as Part[]))), [load]);
  useEffect(loadAll, [loadAll]);
  return [data, problem, load, loadAll];
}

export type Pages<Row> = { rows: Row[] | null; page: number; first?: () => void; next?: () => void; previous?: () => void; again: () => void };

/**
 * A list the server answers a page at a time, gone through by its tokens:
 * read again from the first page when what is asked for (`key`) changes.
 */
export function usePages<Row>(key: string, read: (pageToken: string) => Promise<{ rows: Row[]; nextPageToken?: string }>, notify: Notify): Pages<Row> {
  const [at, setAt] = useState<{ key: string; tokens: string[] }>({ key, tokens: [""] });
  const [shown, setShown] = useState<{ key: string; token: string; rows: Row[]; next?: string } | null>(null);
  const [turn, setTurn] = useState(0);
  const tokens = at.key === key ? at.tokens : [""];
  const token = tokens[tokens.length - 1];
  useEffect(() => {
    let live = true;
    read(token).then((answer) => live && setShown({ key, token, rows: answer.rows, next: answer.nextPageToken }), (error) => live && failed(notify)(error));
    return () => {
      live = false;
    };
  }, [key, token, turn]);
  const current = shown?.key === key && shown.token === token ? shown : null;
  return {
    // A page read before stays until the next one comes.
    rows: shown?.rows ?? null,
    page: tokens.length,
    next: current?.next ? () => setAt({ key, tokens: [...tokens, current.next!] }) : undefined,
    first: tokens.length > 1 ? () => setAt({ key, tokens: [""] }) : undefined,
    previous: tokens.length > 1 ? () => setAt({ key, tokens: tokens.slice(0, -1) }) : undefined,
    again: () => setTurn((before) => before + 1),
  };
}

/** A unit's ID without the "id:" the Directory API puts before it. */
export const bareId = (unit: OrgUnit) => unit.orgUnitId.replace(/^id:/, "");

/** The policy set on a unit for a setting type, if one is. */
export function policyOn(data: AdminData, unitId: string, type: string): Policy | undefined {
  return data.policies.find((policy) => !policy.policyQuery.group && policy.policyQuery.orgUnit === `orgUnits/${unitId}` && policy.setting.type === `settings/${type}`);
}

/** The policies of a setting type on groups, the one that wins first. */
export function policiesOnGroups(data: AdminData, type: string): { group: AdminGroup; policy: Policy }[] {
  return data.policies.filter((policy) => policy.policyQuery.group && policy.setting.type === `settings/${type}`)
    .sort((a, b) => b.policyQuery.sortOrder - a.policyQuery.sortOrder)
    .flatMap((policy) => {
      const group = data.groups.find((each) => policy.policyQuery.group === `groups/${each.id}`);
      return group ? [{ group, policy }] : [];
    });
}

/** A unit's value of a setting, from the nearest unit up that sets it, else the default. */
export function effective(data: AdminData, unitId: string, type: string): Values {
  const seen = new Set<string>();
  for (let at: string | undefined = unitId; at && !seen.has(at);) {
    seen.add(at);
    const set = policyOn(data, at, type);
    if (set) return { ...data.defaults[type], ...set.setting.value };
    const unit = data.units.find((candidate) => bareId(candidate) === at);
    at = unit?.parentOrgUnitId?.replace(/^id:/, "");
  }
  return { ...data.defaults[type] };
}

/** Where a target's value of a setting comes from: the unit or group it is set on, neither for a service's own default. */
export type Source = { unit?: OrgUnit; group?: AdminGroup };

/** The nearest unit, a unit itself or one above it, that sets a setting; the top one for none, where a default holds. */
export function sourceUnit(data: AdminData, unitId: string, type: string): OrgUnit {
  for (let unit = data.units.find((each) => bareId(each) === unitId); unit && unit.orgUnitPath !== "/";) {
    if (policyOn(data, bareId(unit), type)) return unit;
    const above = unit.parentOrgUnitId;
    unit = data.units.find((each) => each.orgUnitId === above);
  }
  return data.root;
}

/** Whom Drive and Office is on for: everyone, no one, or some — a company group it is on for among them. */
export function serviceOn(data: AdminData): "all" | "none" | "some" {
  const off = data.units.filter((unit) => effective(data, bareId(unit), serviceStatus).serviceState === "DISABLED").length;
  if (off === 0) return "all";
  return off === data.units.length && !policiesOnGroups(data, serviceStatus).length ? "none" : "some";
}

/** The unit of a path, the top one for a path no unit has. */
export const unitAt = (data: AdminData, path: string) => data.units.find((unit) => unit.orgUnitPath === path) ?? data.root;

/** A unit's name as the console shows it: the organization's for the top one. */
/** The organization by the name its administrators gave it, or as the share window names one that has none. */
export const organizationOf = (data: AdminData) => data.organizationName || t("share.organizationDefault");

export const unitName = (data: AdminData, unit: OrgUnit) => (unit.orgUnitPath === "/" ? organizationOf(data) : unit.name);

/** Units in tree order, each with its depth. */
export function unitTree(data: AdminData): { unit: OrgUnit; depth: number }[] {
  const out: { unit: OrgUnit; depth: number }[] = [];
  const walk = (parent: OrgUnit, depth: number) => {
    out.push({ unit: parent, depth });
    data.units
      .filter((unit) => unit.parentOrgUnitId === parent.orgUnitId)
      .sort((a, b) => a.name.localeCompare(b.name))
      .forEach((child) => walk(child, depth + 1));
  };
  walk(data.root, 0);
  return out;
}

/** Bytes as the console says them: as the drive's own lists do, no space before the unit ("177KB"). */
export const shownBytes = (bytes: number): string => formatSize(bytes);
