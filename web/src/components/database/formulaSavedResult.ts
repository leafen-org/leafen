import type { DbProperty } from "@/lib/types";

/**
 * A formula keeps what it gave as it was saved — the type its editor named
 * it by, a list's items' type too — so a formula whose text alone can't tell
 * (one that reads itself, in a loop) still takes a number's settings and a
 * number's sorts when it gave one.
 */
export type FormulaSavedResult = { formulaResultType?: string; formulaResultItems?: string };

const known = (type: string | undefined) => type && type !== "unknown" && type !== "undefined" ? type : undefined;

/** What a formula saved now keeps, from its editor's type; nothing it can't name. */
export function formulaSavedResult(shape: { type: string; items?: string } | null | undefined): FormulaSavedResult {
  const type = known(shape?.type);
  return { formulaResultType: type, formulaResultItems: type === "list" ? known(shape?.items) : undefined };
}

/** A formula's type and items, read from its text, else as it was saved. */
export function formulaResultOrSaved(read: { type: string; items?: string } | undefined, property: Pick<DbProperty, "config">) {
  if (known(read?.type)) return read!;
  const type = known(property.config?.formulaResultType);
  return type ? { type, items: known(property.config?.formulaResultItems) } : read;
}
