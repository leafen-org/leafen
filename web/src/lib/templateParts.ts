import type { DatabaseToolbarTemplateMetadataWire } from "@/databaseToolbarConfigWire.generated";

/**
 * The parts of a database template its editor changes, each on its own: its
 * icon, its name, its title and the value it holds for one property. What a
 * person changes is kept, sent and shown by the part (templateDraftSend.ts),
 * so one who wrote the title and another who chose a status of the same
 * template both keep theirs: sent as the whole of what the editor held, the
 * title went back to what it was when the status's editor opened.
 */
export type TemplatePart = "icon" | "name" | "title" | `property:${string}`;

/** One part as it is now: a property without a value holds null, and a text value its formatting (`spans`). */
export type TemplatePartNow = { part: TemplatePart; value: unknown; spans?: unknown[] };

/** What of a template its parts are read from and written to. */
export type TemplateHolding = Pick<DatabaseToolbarTemplateMetadataWire, "icon" | "name" | "title" | "properties" | "propertySpans">;

const WORDS = ["icon", "name", "title"] as const;
const PROPERTY = "property:";
const propertyOf = (part: TemplatePart) => part.startsWith(PROPERTY) ? part.slice(PROPERTY.length) : null;

const same = (left: unknown, right: unknown) => left === right || JSON.stringify(left) === JSON.stringify(right);

/** A part as the template holds it. */
export function templatePartOf(template: TemplateHolding, part: TemplatePart): TemplatePartNow {
  const propertyId = propertyOf(part);
  if (propertyId === null) return { part, value: template[part as (typeof WORDS)[number]] };
  const spans = template.propertySpans?.[propertyId];
  return { part, value: template.properties?.[propertyId] ?? null, ...(spans?.length ? { spans } : {}) };
}

/** Whether the template holds the part as it is here. */
export function templateHoldsPart(template: TemplateHolding, now: TemplatePartNow): boolean {
  const held = templatePartOf(template, now.part);
  return same(held.value, now.value ?? null) && same(held.spans ?? [], now.spans ?? []);
}

/** The parts that differ from one holding of a template to the next, as the next has them. */
export function templatePartsChanged(before: TemplateHolding, after: TemplateHolding): TemplatePartNow[] {
  const ids = new Set([before, after].flatMap(({ properties, propertySpans }) => [...Object.keys(properties ?? {}), ...Object.keys(propertySpans ?? {})]));
  const parts: TemplatePart[] = [...WORDS, ...[...ids].map((id): TemplatePart => `${PROPERTY}${id}`)];
  return parts.map((part) => templatePartOf(after, part)).filter((now) => !templateHoldsPart(before, now));
}

/** The template with these parts as they are here, the rest as it holds them. */
export function withTemplateParts<Template extends TemplateHolding>(template: Template, parts: readonly TemplatePartNow[]): Template {
  if (!parts.length) return template;
  const next = { ...template, properties: { ...template.properties }, propertySpans: { ...template.propertySpans } };
  for (const { part, value, spans } of parts) {
    const propertyId = propertyOf(part);
    if (propertyId === null) {
      next[part as (typeof WORDS)[number]] = String(value ?? "");
      continue;
    }
    if (value === null || value === undefined) delete next.properties[propertyId];
    else next.properties[propertyId] = value;
    if (value !== null && value !== undefined && spans?.length) next.propertySpans[propertyId] = spans;
    else delete next.propertySpans[propertyId];
  }
  return next;
}

/**
 * The change that writes these parts over the template as it is held at a
 * revision. The server takes a template's values together, so a property's
 * goes among the others the template holds then — the revision the change
 * names keeps it from landing on any other (templateDraftSend.ts).
 */
export function templatePartsWrite(template: TemplateHolding, parts: readonly TemplatePartNow[]): Partial<TemplateHolding> {
  const next = withTemplateParts(template, parts), write: Partial<TemplateHolding> = {};
  for (const { part } of parts) {
    if (propertyOf(part) === null) write[part as (typeof WORDS)[number]] = next[part as (typeof WORDS)[number]];
    else Object.assign(write, { properties: next.properties, propertySpans: next.propertySpans ?? {} });
  }
  return write;
}
