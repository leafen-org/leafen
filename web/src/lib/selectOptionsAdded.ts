import type { DatabaseRowPageNewOption } from "@/databaseRowPageWire.generated";

function listed(config: unknown) {
  const options = config && typeof config === "object" ? (config as { options?: unknown }).options : undefined;
  return Array.isArray(options) ? options as Array<{ id: string; name: string; color?: string; group?: string }> : [];
}

/**
 * The options a select's cell adds to its property, as one who only fills in its database's pages makes them: they go
 * with the value that picks one (a row's `options`), the property otherwise its database's editors' to change.
 */
export function selectOptionsAdded(held: unknown, next: unknown): DatabaseRowPageNewOption[] {
  const known = new Set(listed(held).map((option) => option.id));
  return listed(next).filter((option) => !known.has(option.id))
    .map(({ id, name, color, group }) => ({ id, name, color: color ?? "default", ...(group ? { group } : {}) }));
}
