import catalog from "../../../internal/app/database_starter_templates.json";
import starterWords from "@/locales/en/databaseStarters.json";
import { i18next } from "@/i18n";
import type { GraphProperty, GraphRow, GraphView } from "@/contentGraph";
import { inRegionCurrency } from "./databaseStarterRegionCurrency";

export type DatabaseStarterSelection = { templateId: string; features: string[]; views: string[] };
export type DatabaseStarterAuthor = { id: string; name: string };
/** A feature: its properties, and its own icon where its chip shows one rather than its first property's type ("chart-line" for progress). */
export type DatabaseStarterFeature = { key: string; name: string; defaultOn: boolean; properties: string[]; icon?: string };
export type DatabaseStarterViewChoice = { key: string; name: string; defaultOn: boolean; id: string; retainedProperties: string[] };
export type DatabaseStarterTemplate = {
  key: string; name: string; icon: string; tone: string; description: string;
  features: DatabaseStarterFeature[]; viewChoices: DatabaseStarterViewChoice[];
  properties: GraphProperty[]; views: GraphView[]; rows: GraphRow[];
  previewPropertyIds?: string[];
  /** A template of Leafen's own, which none of the starters matches: its words take the catalogs' own words first (database_starter_own_defaults.go). */
  own?: boolean;
};
// A hidden template (the scoped "Memory" database agents make) isn't offered
// in the add window.
export const databaseStarterTemplates = (catalog.templates as unknown as readonly (DatabaseStarterTemplate & { hidden?: boolean })[])
  .filter((template) => !template.hidden);
// The new database panel's suggestions in this order, meeting notes fourth.
const SUGGESTED = ["tasks", "projects", "docs", "meetings", "brainstorm"];
const SUGGESTED_SHOWN = 3;

/**
 * Templates in their own order, those a place already holds last, so what
 * it lacks comes first: the new database panel's page (its databases and
 * full-page database sub-pages) and the add window's teamspace (the
 * full-page databases at its top) alike.
 */
export function heldTemplatesLast<T extends { key: string }>(templates: readonly T[], held: ReadonlySet<string>) {
  return [...templates.filter((template) => !held.has(template.key)), ...templates.filter((template) => held.has(template.key))];
}

/**
 * The panel's suggestions: the templates the page already shows go to the
 * end (heldTemplatesLast), then three are shown, four when meeting
 * notes is the fourth (a page holding projects shows task tracker, docs hub
 * and meeting notes; one holding projects and meeting notes shows task
 * tracker, docs hub and brainstorm). A search finds among them all and shows
 * as many.
 */
export function suggestedDatabaseStarters(used: ReadonlySet<string>, shown: (template: DatabaseStarterTemplate) => boolean) {
  const sorted = heldTemplatesLast(SUGGESTED.flatMap((key) => databaseStarterTemplates.find((candidate) => candidate.key === key) ?? []), used);
  return sorted.filter(shown).slice(0, SUGGESTED_SHOWN + (sorted[SUGGESTED_SHOWN]?.key === "meetings" ? 1 : 0));
}
// The English a template is written in, by its key in the starters' words
// (locales/<language>/databaseStarters.json): the same words the server
// makes a template with (web/starter_words.go), filled by the translation
// passes as every other catalog is.
const starterWordKeys = new Map<string, string>();
(function index(node: Record<string, unknown>, prefix: string) {
  for (const [key, value] of Object.entries(node)) {
    if (typeof value === "string") { if (!prefix) starterWordKeys.set(value, key); }
    else if (value && typeof value === "object") index(value as Record<string, unknown>, `${prefix}${key}.`);
  }
})(starterWords, "");
// The words a language says otherwise in Leafen's own templates than in the
// starters ("ownWords": the Korean "완료" where the starters keep "Done").
const ownWordKeys = new Map(Object.entries((starterWords as { ownWords?: Record<string, string> }).ownWords ?? {})
  .map(([key, value]) => [value, `ownWords.${key}`]));

/** A template's word in the screen's language: its catalog's (its own words first for a template of Leafen's own), else as written (English). */
export function databaseStarterLabel(value: string, own = false) {
  const key = (own ? ownWordKeys.get(value) : undefined) ?? starterWordKeys.get(value);
  return key ? i18next.t(`databaseStarters:${key}`, { defaultValue: value }) : value;
}
export function defaultDatabaseStarterSelection(template: DatabaseStarterTemplate): DatabaseStarterSelection {
  return { templateId: template.key, features: template.features.filter(f => f.defaultOn).map(f => f.key),
    views: template.viewChoices.filter(v => v.defaultOn).map(v => v.key) };
}
/**
 * The selection a template is made with at once, with no customize window:
 * one with nothing to choose, as meeting notes is made from the new database
 * panel's suggestion and from its template gallery alike (task tracker,
 * projects, docs hub and brainstorm open theirs).
 * Null for a template that opens its window.
 */
export function databaseStarterMadeAtOnce(template: DatabaseStarterTemplate): DatabaseStarterSelection | null {
  return template.features.length || template.viewChoices.length > 1 ? null : defaultDatabaseStarterSelection(template);
}
/**
 * The data source a template's view shows, its first view's without one: a
 * template of several sources (the CRM's companies and tasks) is previewed
 * a source at a time, as its views each show one.
 */
function previewedSource(template: DatabaseStarterTemplate, viewId?: string) {
  return (template.views.find(v => v.id === viewId) ?? template.views[0])?.dataSourceId;
}
export function databaseStarterProperties(template: DatabaseStarterTemplate, features: readonly string[], viewId?: string) {
  const removed = new Set(template.features.filter(f => !features.includes(f.key)).flatMap(f => f.properties));
  for (const id of template.viewChoices.find(v => v.id === viewId)?.retainedProperties ?? []) removed.delete(id);
  const source = previewedSource(template, viewId);
  return inRegionCurrency(template.properties.filter(p => !removed.has(p.id) && (!source || p.dataSourceId === source)), template.own);
}

/** The customization preview clears disabled feature examples even when
 * the current view retains the schema. Applying selected views keeps the data. */
export function databaseStarterPreviewRows(template: DatabaseStarterTemplate, features: readonly string[], viewId?: string) {
  const removed = new Set(template.features.filter(f => !features.includes(f.key)).flatMap(f => f.properties));
  const source = previewedSource(template, viewId);
  return template.rows.filter(row => !source || row.dataSourceId === source)
    .map(row => ({ ...row, values: Object.fromEntries(Object.entries(row.values).filter(([id]) => !removed.has(id))) }));
}

/**
 * Whether a view chosen in the customizer can be left out: one of its
 * source's others is chosen too, so the database keeps a view of each of its
 * sources and of its one (database_starter_refusals.go).
 */
export function databaseStarterViewOptional(template: DatabaseStarterTemplate, chosen: readonly string[], key: string) {
  const sourceOf = (choiceKey: string) => template.views.find(v => v.id === template.viewChoices.find(c => c.key === choiceKey)?.id)?.dataSourceId;
  const source = sourceOf(key);
  return chosen.some(other => other !== key && sourceOf(other) === source);
}

/** Project an exported view onto the current preview schema. */
export function databaseStarterPreviewView(view: GraphView | undefined, properties: readonly GraphProperty[], template: DatabaseStarterTemplate) {
  if (!view) return view;
  const removed = new Set(template.properties.filter(p => !properties.some(visible => visible.id === p.id)).map(p => p.id));
  function prune(value: unknown): unknown {
    if (Array.isArray(value)) return value.filter(item => {
      if (typeof item === "string") return !removed.has(item);
      if (item && typeof item === "object") {
        const ref = item as { propertyId?: string; id?: string };
        return !removed.has(ref.propertyId ?? "") && !removed.has(ref.id ?? "");
      }
      return true;
    }).map(prune);
    if (value && typeof value === "object") return Object.fromEntries(Object.entries(value).filter(([key, item]) =>
      !removed.has(key) && !(typeof item === "string" && removed.has(item))).map(([key, item]) => [key, prune(item)]));
    return value;
  }
  return { ...view, config: prune(view.config) as GraphView["config"] };
}
